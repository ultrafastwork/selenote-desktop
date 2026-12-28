package main

import (
	"archive/zip"
	"context"
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"sealnote.local/desktop/internal/notesnook"
)

const shownProblems = 100

func (s *state) openImport() {
	if s.vault == nil {
		return
	}
	s.report.Set("")
	s.openPanel(panelImport)
}

func (s *state) importPanel(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	step := core.NewSignal(cx, "")
	take := func(name string) {
		v := s.vault
		s.flush()
		var rep notesnook.Report
		step.Set("Reading the file…")
		s.work(func(ctx context.Context) error {
			r, err := zip.OpenReader(name)
			if err != nil {
				return err
			}
			defer r.Close()
			rep, err = notesnook.Import(ctx, v, &r.Reader, func(done, all int) {
				s.app.Post(func() { step.Set(fmt.Sprintf("Note %d of %d", done+1, all)) })
			})
			return err
		}, func() {
			s.refresh()
			s.syncIn(0)
			s.report.Set(describe(rep))
		})
	}
	choose := func() {
		s.app.PickFiles(core.PickFilesOptions{Types: []string{".zip"}, TypesName: "Exported notes", Title: "Choose the exported notes"}, func(files []core.File, err error) {
			switch {
			case err != nil:
				s.problem.Set(explain(err))
			case len(files) > 0 && s.vault != nil:
				take(files[0].Path)
			}
		})
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if report := s.report.Get(); report != "" {
			return s.dialog("Import finished", "", []core.Node{ui.Button{Text: "Done", TestID: "import-done", OnPress: func() { s.openPanel(panelNone) }}},
				core.Scroll{Style: core.Style{MaxHeight: core.Pt(320)}, Children: []core.Node{core.Text{TestID: "import-report", Content: report, Selectable: core.SelectableOn, Style: ui.TypeBody}}})
		}
		return s.dialog("Import from Notesnook", "In Notesnook, open Settings, go to Backup & export under Import & export, and export all notes as HTML. Then choose the zip file here. Notebooks, tags, colors, favorites, dates and attachments come along.",
			[]core.Node{s.cancel(), s.submit("Choose zip file…", "choose-export", choose)},
			core.Text{Content: "The zip file itself is not encrypted. Delete it once you have checked your notes.", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			core.Show{When: s.busy.Get, Then: func(*core.Scope) core.Node {
				return core.Text{TestID: "import-step", ContentFunc: step.Get, Style: ui.TypeBody}
			}},
			s.issue(cx),
		)
	})
}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

func describe(r notesnook.Report) string {
	out := fmt.Sprintf("Imported %s, %s and %s.", plural(r.Notes, "note"), plural(r.Notebooks, "new notebook"), plural(r.Files, "attachment"))
	if r.Known > 0 {
		out += fmt.Sprintf(" %s in the file were already here.", plural(r.Known, "note"))
	}
	if len(r.Problems) == 0 {
		return out
	}
	shown, more := r.Problems, ""
	if n := len(shown) - shownProblems; n > 0 {
		shown, more = shown[:shownProblems], fmt.Sprintf("\nand %d more", n)
	}
	return out + "\n\nNot everything came over whole:\n" + strings.Join(shown, "\n") + more
}
