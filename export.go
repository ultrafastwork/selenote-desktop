package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/archive"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

func (s *state) openExport() {
	if s.vault != nil {
		s.openPanel(panelExport)
	}
}

// writeExport puts the notes of v into a new file in dir and returns its path. It has its name only once it is whole.
func writeExport(ctx context.Context, v *vault.Vault, dir string, readable []string, progress func(done, all int)) (name string, rep archive.Report, err error) {
	stem := filepath.Join(dir, "Selenote export "+time.Now().Format("2006-01-02"))
	name = stem + ".zip"
	for i := 2; ; i++ {
		if _, err := os.Lstat(name); errors.Is(err, fs.ErrNotExist) {
			break
		} else if err != nil {
			return "", rep, err
		}
		name = fmt.Sprintf("%s (%d).zip", stem, i)
	}
	f, err := os.CreateTemp(dir, "Selenote export *.part") // readable by this user alone where the system knows such a thing
	if err != nil {
		return "", rep, err
	}
	rep, err = archive.Export(ctx, v, f, readable, progress)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), name)
	}
	if err != nil {
		return "", rep, errors.Join(err, os.Remove(f.Name()))
	}
	return name, rep, nil
}

func (s *state) exportPanel(cx *core.Scope) core.Node {
	password, lock, step, saved, report := core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, "")
	write := func(dir string) {
		v, l := s.vault, lock.GetUntracked()
		s.flush()
		var name string
		var rep archive.Report
		step.Set(say("Starting…"))
		s.work(func(ctx context.Context) (err error) {
			readable, err := openLocks(v, l) // here, as they may have closed since
			if err != nil {
				return err
			}
			name, rep, err = writeExport(ctx, v, dir, readable, func(done, all int) {
				s.app.Post(func() { step.Set(sayf("Note %d of %d", done+1, all)) })
			})
			return err
		}, func() {
			text := sayf("Exported %s, %s and %s to %s.", plural(rep.Notes, "note"), plural(rep.Notebooks, "notebook"), plural(rep.Files, "attachment"), name)
			if len(rep.Problems) > 0 {
				text += "\n\n" + say("Not everything is in it:") + "\n" + firstOf(rep.Problems)
			}
			s.backTo = panelNone
			s.lockOpened()
			report.Set(text)
			saved.Set(name)
		})
	}
	choose := func() {
		p, l, v := password.GetUntracked(), lock.GetUntracked(), s.vault
		step.Set("")
		s.work(func(context.Context) error {
			if err := v.CheckPassword(p); err != nil || strings.TrimSpace(l) == "" {
				return err
			}
			_, err := v.LockFor(l)
			return err
		}, func() {
			s.window.PickDirectories(core.PickDirectoriesOptions{Title: say("Choose a folder for the export"), Button: say("Export here"), Write: true}, func(dirs []core.Directory, err error) {
				switch {
				case err != nil:
					s.problem.Set(explain(err))
				case len(dirs) > 0 && s.vault == v:
					write(dirs[0].Path)
				}
			})
		})
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if name := saved.Get(); name != "" {
			return s.dialog(say("Export finished"), say("The file is not encrypted. Anyone who has it can read your notes."), []core.Node{
				ui.Button{Text: say("Show in folder"), TestID: "show-export", Variant: ui.ButtonSecondary, OnPress: func() { s.window.RevealFile(name, func(error) {}) }},
				ui.Button{Text: say("Done"), TestID: "export-done", OnPress: func() { s.openPanel(panelNone) }},
			}, core.Scroll{Style: core.Style{MaxHeight: core.Pt(320)}, Children: []core.Node{core.Text{TestID: "export-report", ContentFunc: report.Get, Selectable: core.SelectableOn, Style: ui.TypeBody}}})
		}
		return s.dialog(say("Export notes"), say("This saves all your notes and attachments in one zip file, with a web page for each note. Selenote can import it again. Old versions of notes are left out."),
			[]core.Node{s.cancel(), s.submit(say("Choose folder…"), "choose-folder", choose)},
			core.Text{Content: say("The file will not be encrypted. Anyone who has it can read your notes, so keep it somewhere safe or delete it when you are done."), Style: ui.TypeBody.Merge(core.Style{Color: core.ColorDanger})},
			s.field(say("Vault password"), "password", password, true, true, choose),
			core.Show{When: func() bool { return s.counts.Get().locked > 0 }, Then: func(*core.Scope) core.Node {
				return core.Group{s.field(say("Password of locked notes (optional)"), "lock-password", lock, true, false, choose),
					explanation(say("Without it your locked notes stay locked in the file, and open with this password once imported. With it, anyone who has the file can read them too."))}
			}},
			core.Show{When: func() bool { return s.busy.Get() && step.Get() != "" }, Then: func(*core.Scope) core.Node {
				return core.Text{TestID: "export-step", ContentFunc: step.Get, Style: ui.TypeBody}
			}},
			s.issue(cx),
		)
	})
}

// firstOf lists problems, as many as a person may read.
func firstOf(problems []string) string {
	more := ""
	if n := len(problems) - shownProblems; n > 0 {
		problems, more = problems[:shownProblems], "\n"+sayf("and %d more", n)
	}
	return strings.Join(problems, "\n") + more
}
