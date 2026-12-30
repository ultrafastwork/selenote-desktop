package main

import (
	"archive/zip"
	"context"
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/archive"
	"github.com/ultrafastwork/selenote-desktop/internal/notesnook"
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
	step := core.NewSignal(cx, "")
	take := func(name string) {
		v := s.vault
		s.flush()
		var rep notesnook.Report
		step.Set(say("Reading the file…"))
		s.work(func(ctx context.Context) error {
			r, err := zip.OpenReader(name)
			if err != nil {
				return err
			}
			defer r.Close()
			progress := func(done, all int) {
				s.app.Post(func() { step.Set(sayf("Note %d of %d", done+1, all)) })
			}
			if archive.Is(&r.Reader) {
				own, err := archive.Import(ctx, v, &r.Reader, progress)
				rep = notesnook.Report(own)
				return err
			}
			rep, err = notesnook.Import(ctx, v, &r.Reader, progress)
			return err
		}, func() {
			s.refresh()
			s.syncIn(0)
			s.backTo = panelNone // on to the notes, not the settings
			s.report.Set(describe(rep))
		})
	}
	choose := func() {
		s.window.PickFiles(core.PickFilesOptions{Types: []string{".zip"}, TypesName: say("Exported notes"), Title: say("Choose the exported notes")}, func(files []core.File, err error) {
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
			return s.dialog(say("Import finished"), "", []core.Node{ui.Button{Text: say("Done"), TestID: "import-done", OnPress: func() { s.openPanel(panelNone) }}},
				core.Scroll{Style: core.Style{MaxHeight: core.Pt(320)}, Children: []core.Node{core.Text{TestID: "import-report", Content: report, Selectable: core.SelectableOn, Style: ui.TypeBody}}})
		}
		return s.dialog(say("Import notes"), say("Choose a zip file that Selenote or Notesnook exported. In Notesnook, open Settings, go to Backup & export under Import & export, and export all notes as HTML. Notebooks, tags, colors, favorites, dates and attachments come along."),
			[]core.Node{s.cancel(), s.submit(say("Choose zip file…"), "choose-export", choose)},
			core.Text{Content: say("The zip file itself is not encrypted. Delete it once you have checked your notes."), Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})},
			core.Show{When: s.busy.Get, Then: func(*core.Scope) core.Node {
				return core.Text{TestID: "import-step", ContentFunc: step.Get, Style: ui.TypeBody}
			}},
			s.issue(cx),
		)
	})
}

// plural counts things by their English name.
func plural(n int, one string) string {
	if speaking() != "" {
		return fmt.Sprintf("%d %s", n, say(one)) // Indonesian has no other word for many
	}
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

func describe(r notesnook.Report) string {
	out := sayf("Imported %s, %s and %s.", plural(r.Notes, "note"), plural(r.Notebooks, "new notebook"), plural(r.Files, "attachment"))
	if r.Known > 0 {
		out += " " + sayf("%s in the file were already here.", plural(r.Known, "note"))
	}
	if len(r.Problems) == 0 {
		return out
	}
	return out + "\n\n" + say("Not everything came over whole:") + "\n" + firstOf(r.Problems)
}
