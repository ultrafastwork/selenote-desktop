package main

import (
	"bytes"
	"context"
	"errors"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/archive"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// notEncrypted is said wherever a note leaves the vault.
const notEncrypted = "It will not be encrypted: anyone who has it can read this note."

// form is a kind of file one note can become.
type form struct {
	id, name, about, ext string
	write                func(ctx context.Context, v *vault.Vault, n vault.Note) (data []byte, problems []string, err error)
}

var forms = []form{
	{"page", later("Web page"), later("For anyone, in any browser. Pictures are inside; of other files only the name."), ".html", func(_ context.Context, v *vault.Vault, n vault.Note) ([]byte, []string, error) {
		return archive.Page(v, n, heading(n), false)
	}},
	{"markdown", later("Markdown"), later("For other editors. Of pictures and files only the name."), ".md", func(_ context.Context, _ *vault.Vault, n vault.Note) ([]byte, []string, error) {
		text, err := archive.Markdown(n)
		return []byte(text), nil, err
	}},
	{"selenote", later("Selenote file"), later("For another Selenote, which can import it. It has all of the note: attachments, tags, color and the names of its notebooks."), ".zip", func(ctx context.Context, v *vault.Vault, n vault.Note) ([]byte, []string, error) {
		var b bytes.Buffer
		rep, err := archive.ExportNote(ctx, v, n, &b)
		return b.Bytes(), rep.Problems, err
	}},
}

// share opens a dialog about one note, as it is once what was typed is saved.
func (s *state) share(p panel, id string) {
	if s.vault == nil || s.screen.GetUntracked() != screenNotes {
		return
	}
	if d := s.draft; d != nil && d.note.ID == id {
		if s.flush(); s.saveErr.GetUntracked() != "" {
			return
		}
		id = s.draft.note.ID
	}
	n, ok := s.vault.Get(id)
	if !ok {
		s.notice.Set(say("There is nothing in this note yet."))
		return
	}
	if shut(s.reveal(n)) {
		s.withLock(n, func() { s.share(p, id) })
		return
	}
	s.sharing = s.reveal(n)
	s.openPanel(p)
}

func (s *state) exportNote(id string) { s.share(panelExportNote, id) }
func (s *state) printNote(id string)  { s.share(panelPrint, id) }

// shareOpen is share for the open note.
func (s *state) shareOpen(p panel) func() {
	return func() {
		if s.draft != nil {
			s.share(p, s.draft.note.ID)
		}
	}
}

func warning(text string) core.Node {
	return core.Text{Content: text, Style: ui.TypeBody.Merge(core.Style{Color: core.ColorDanger})}
}

// exportNotePanel saves one note as a file. It asks for no password, as the export of everything does: the note can be read and copied as it is.
func (s *state) exportNotePanel(cx *core.Scope) core.Node {
	n := s.sharing
	chosen, saved, report := core.NewSignal(cx, 0), core.NewSignal(cx, ""), core.NewSignal(cx, "")
	save := func() {
		f, v := forms[chosen.GetUntracked()], s.vault
		var data []byte
		var problems []string
		s.work(func(ctx context.Context) (err error) {
			data, problems, err = f.write(ctx, v, n)
			return err
		}, func() {
			if s.vault != v || s.panel.GetUntracked() != panelExportNote {
				return
			}
			s.window.SaveFile(core.SaveOptions{Name: archive.FileName(heading(n)) + f.ext, Data: data, Title: say("Export this note")}, func(ok bool, path string, err error) {
				switch {
				case s.vault != v:
				case err != nil:
					s.problem.Set(sayf("The file was not saved: %s", err.Error()))
				case ok:
					text := sayf("Saved as %s.", path)
					if len(problems) > 0 {
						text += "\n\n" + say("Not everything is in it:") + "\n" + firstOf(problems)
					}
					report.Set(text)
					saved.Set(path)
				}
			})
		})
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if path := saved.Get(); path != "" {
			return s.dialog(say("Note exported"), say("The file is not encrypted. Anyone who has it can read this note."), []core.Node{
				ui.Button{Text: say("Show in folder"), TestID: "show-note", Variant: ui.ButtonSecondary, OnPress: func() { s.window.RevealFile(path, func(error) {}) }},
				ui.Button{Text: say("Done"), TestID: "note-exported", OnPress: func() { s.openPanel(panelNone) }},
			}, core.Text{TestID: "note-report", ContentFunc: report.Get, Selectable: core.SelectableOn, Style: ui.TypeBody})
		}
		var options []core.Node
		for i, f := range forms {
			options = append(options, ui.Radio{TestID: "form-" + f.id, Text: say(f.name), Checked: func() bool { return chosen.Get() == i }, OnChange: func(bool) { chosen.Set(i) }, Disabled: s.busy.Get})
		}
		return s.dialog(say("Export this note"), heading(n), []core.Node{s.cancel(), s.submit(say("Save as…"), "save-note", save)},
			ui.RadioGroup{Label: say("Kind of file"), Style: core.Style{Gap: 12}, Children: options},
			core.Text{TestID: "form-about", ContentFunc: func() string { return say(forms[chosen.Get()].about) }, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted, MinHeight: core.Pt(40)})},
			warning(say(notEncrypted)),
			s.issue(cx),
		)
	})
}

// printAddress is where the page to print seems to be. Such a name can never exist on the web, and the page is answered before anything asks for it.
const printAddress = "https://selenote.invalid/"

// noNetwork is a proxy that nobody answers at, so that the browser engine that prints reaches nothing, whatever it wants of its own.
const noNetwork = "http://127.0.0.1:9"

// printPanel shows a note as it will be on paper and opens the window that prints it, by way of the browser engine that is part of Windows: NSGo cannot print. The engine keeps the page in memory, may load nothing, and has no way to the web.
func (s *state) printPanel(cx *core.Scope) core.Node {
	n, v := s.sharing, s.vault
	page, ready, view := core.NewSignal(cx, ""), core.NewSignal(cx, false), new(core.Ref)
	unable := say("This computer cannot show the page to print. Selenote needs Microsoft Edge WebView2 for it, which is part of Windows 11. You can export the note as a web page instead.")
	if !cx.Env().HasWebView() {
		s.problem.Set(unable)
	} else {
		s.work(func(context.Context) error {
			html, _, err := archive.Page(v, n, heading(n), true)
			if err == nil {
				s.app.Post(func() {
					if s.vault == v && s.panel.GetUntracked() == panelPrint {
						page.Set(string(html))
					}
				})
			}
			return err
		}, func() {})
	}
	print := func() {
		// Printing holds the page until its window closes, so the answer must not wait for it.
		view.Evaluate("(() => { setTimeout(() => window.print(), 0); return true })()", func(_ string, err error) {
			if err != nil && !errors.Is(err, core.ErrWebViewClosed) {
				s.problem.Set(say("The note could not be printed. Try again."))
			}
		})
	}
	tall := min(max(cx.Env().Window().Height-260, 240), 640)
	d := s.dialog(say("Print"), say("Choose a printer, or Save as PDF in the same list."), []core.Node{s.cancel(),
		ui.Button{Text: say("Print again…"), TestID: "print", Variant: ui.ButtonSecondary, Disabled: func() bool { return !ready.Get() }, OnPress: print}},
		core.Show{When: cx.Env().HasWebView, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Height: core.Pt(tall), CornerRadius: ui.RadiusControl, Overflow: core.Hidden, Background: core.RGB(0xffffff), BorderWidth: 1, BorderColor: ui.ColorFaint}, Children: []core.Node{
				core.Show{When: func() bool { return page.Get() != "" }, Then: func(*core.Scope) core.Node {
					return core.WebView{Ref: view, TestID: "print-page", Label: say("The page to print"), Style: fill, Source: core.WebHTML(page.GetUntracked(), printAddress),
						Incognito: true, Proxy: core.WebProxy{URL: noNetwork}, Subresources: &core.WebSubresources{Schemes: []string{"data"}}, AllowNavigation: []string{strings.Trim(strings.TrimPrefix(printAddress, "https://"), "/")},
						OnLoad: func(core.WebNavigation) {
							if !ready.GetUntracked() {
								ready.Set(true)
								print() // its window opens inside the page, with a preview of its own
							}
						},
						OnError: func(err error) {
							if errors.Is(err, core.ErrWebEngineMissing) || !ready.GetUntracked() {
								s.problem.Set(unable)
							}
						}}
				}},
			}}
		}},
		core.Text{Content: say("A PDF or a printed page is not encrypted."), Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})},
		s.issue(cx),
	).(ui.Dialog)
	d.Style = core.Style{Width: core.Pt(900), MaxWidth: core.Pct(100)}
	return d
}
