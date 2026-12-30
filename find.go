package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
)

const (
	keyFind    = "mod+f"
	keyReplace = "mod+h"
)

// finding is the bar that finds text in the open note. It stays open from note to note, and a lock forgets it.
type finding struct {
	open, replacing bool
	query           notedoc.Query
}

// openFind shows the bar with the selected text in it, or what was looked for last.
func (s *state) openFind(replacing bool) {
	d := s.draft
	if d == nil || d.session == nil || s.screen.GetUntracked() != screenNotes || s.panel.GetUntracked() != panelNone {
		return
	}
	d.toc.peek.Set(false) // in a narrow window it would lie over the bar
	f := s.find.GetUntracked()
	f.open, f.replacing = true, replacing
	if text := notedoc.Selected(d.session.State()); text != "" && !f.query.Regexp {
		f.query.Text = text
	}
	s.find.Set(f)
	notedoc.Find(d.session, f.query)
	s.app.Post(func() {
		s.findField.Focus()
		s.findField.SelectAll()
	})
}

func (s *state) closeFind() {
	s.find.Update(func(f finding) finding { f.open = false; return f })
	if d := s.draft; d != nil && d.session != nil {
		notedoc.Mark(d.session, notedoc.Query{})
		s.app.Post(d.session.Focus)
	}
}

// replaceAll keeps what the note said as a version first, as an undo ends with the editor.
func (s *state) replaceAll(session *richeditor.Session) {
	if s.flush(); s.saveErr.GetUntracked() != "" || s.draft == nil || s.draft.session != session {
		return
	}
	if session.Run(richeditor.ReplaceAll) {
		s.draft.keep = true
		s.flush()
	}
}

// findBar floats under the toolbar, over the end of the title, so that it hides none of the text.
func (s *state) findBar(cx *core.Scope, session *richeditor.Session, rev *core.Signal[int], text *core.Ref) core.Node {
	colors := ui.ColorsOf(cx)
	const side, field = 28, 300
	step := func(c richeditor.Command) func() { return func() { session.Run(c) } }
	change := func(set func(*notedoc.Query)) {
		f := s.find.GetUntracked()
		set(&f.query)
		s.find.Set(f)
		notedoc.Find(session, f.query)
	}
	found := func() (at, of int, valid bool) {
		rev.Get()
		return notedoc.Found(session.State())
	}
	none := func() bool { _, of, _ := found(); return of == 0 }
	replacing := func() bool { return s.find.Get().replacing && session.Editable() }

	// box draws the rim of a field around what is in it.
	box := func(cx *core.Scope, in core.Input, after ...core.Node) core.Node {
		focused := core.NewSignal(cx, false)
		in.Style = core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Height: core.Pt(side - 2), FontSize: 13, Color: core.ColorText, PlaceholderColor: core.ColorTextMuted}
		in.NoAutoCorrect = true
		in.OnFocus, in.OnBlur = func() { focused.Set(true) }, func() { focused.Set(false) }
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 1, Width: core.Pt(field), Height: core.Pt(side), Padding: core.Edges{Left: 8, Right: 2}, Borders: core.All(1), CornerRadius: ui.RadiusControl}, StyleFunc: func() core.Style {
			switch {
			case in.Invalid != nil && in.Invalid():
				return core.Style{BorderColor: core.ColorDanger}
			case focused.Get():
				return core.Style{BorderColor: colors.Accent()}
			}
			return core.Style{BorderColor: colors.Line()}
		}, Children: append([]core.Node{in}, after...)}
	}
	option := func(label, id string, icon func() *core.SVG, of func(*notedoc.Query) *bool) core.Node {
		on := func() bool { q := s.find.Get().query; return *of(&q) }
		return ui.IconButton{Icon: icon, Label: label, Size: 22, IconSize: 15, TestID: id, Selected: on, Tint: tint(on), OnPress: func() { change(func(q *notedoc.Query) { *of(q) = !*of(q) }) }}
	}
	button := func(label, shortcut, id string, icon func() *core.SVG, disabled func() bool, press func()) core.Node {
		return ui.IconButton{Icon: icon, Label: label, Shortcut: shortcut, Size: side, IconSize: 16, TestID: id, Disabled: disabled, OnPress: press}
	}
	row := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4}
	buttons := core.Style{Direction: core.Row, Gap: 2}

	return core.Show{When: func() bool { return s.find.Get().open }, Then: func(cx *core.Scope) core.Node {
		bar := new(core.Ref)
		for _, in := range []*core.Ref{bar, text} {
			cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways, FocusWithin: in}, s.closeFind)
		}
		cx.OnKeyWith("shift+enter", core.KeyOptions{When: core.KeyAlways, FocusWithin: s.findField, Repeat: true}, step(richeditor.FindPrev))
		for key, replace := range map[string]bool{keyFind: false, keyReplace: true} {
			cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, FocusWithin: bar}, func() { s.openFind(replace) })
		}
		count := core.Text{TestID: "found", MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{MinWidth: core.Pt(38), TextAlign: core.TextAlignCenter, FlexShrink: core.NoShrink, Color: core.ColorTextMuted}), ContentFunc: func() string {
			at, of, _ := found()
			return fmt.Sprintf("%d/%d", at, of)
		}}
		return core.View{Ref: bar, Role: core.RoleGroup, Label: say("Find in note"), TestID: "find-bar",
			Style: core.Style{Position: core.Absolute, Top: core.Pt(6), Right: core.Pt(10), ZIndex: 1, Gap: 4, Padding: core.All(6), Borders: core.All(1), CornerRadius: 8,
				ShadowColor: core.RGBA(0x000000, 0.25), ShadowRadius: 14, ShadowOffset: core.Point{Y: 4}},
			StyleFunc: func() core.Style { return core.Style{Background: colors.Background(), BorderColor: colors.Line()} },
			Children: []core.Node{
				core.View{Style: row, Children: []core.Node{
					box(cx, core.Input{Ref: s.findField, Label: say("Find in note"), Placeholder: say("Find"), TestID: "find", Value: func() string { return s.find.Get().query.Text },
						Invalid:  func() bool { _, _, valid := found(); return !valid },
						OnChange: func(t string) { change(func(q *notedoc.Query) { q.Text = t }) },
						OnSubmit: func(string) { session.Run(richeditor.FindNext) }, SubmitBehavior: core.SubmitBehaviorSubmit},
						option(say("Match case"), "find-case", lucide.CaseSensitive, func(q *notedoc.Query) *bool { return &q.Case }),
						option(say("Whole words"), "find-word", lucide.WholeWord, func(q *notedoc.Query) *bool { return &q.Word }),
						option(say("Regular expression"), "find-regexp", lucide.Regex, func(q *notedoc.Query) *bool { return &q.Regexp }),
						count),
					core.View{Style: buttons, Children: []core.Node{
						core.Show{When: session.Editable, Then: func(*core.Scope) core.Node {
							return ui.IconButton{Icon: lucide.Pencil, Label: say("Replace"), Shortcut: keyReplace, Size: side, IconSize: 16, TestID: "find-replacing", Selected: replacing, Tint: tint(replacing), OnPress: func() {
								s.find.Update(func(f finding) finding { f.replacing = !f.replacing; return f })
							}}
						}},
						button(say("Previous"), "shift+enter", "find-prev", lucide.ArrowUp, none, step(richeditor.FindPrev)),
						button(say("Next"), "enter", "find-next", lucide.ArrowDown, none, step(richeditor.FindNext)),
						button(say("Close"), "escape", "find-close", lucide.X, nil, s.closeFind),
					}},
				}},
				core.Show{When: replacing, Then: func(cx *core.Scope) core.Node {
					return core.View{Style: row, Children: []core.Node{
						box(cx, core.Input{Label: say("Replace with"), Placeholder: say("Replace with"), TestID: "replace", Value: func() string { return s.find.Get().query.Replace },
							OnChange: func(t string) {
								f := s.find.GetUntracked()
								f.query.Replace = t
								s.find.Set(f)
								notedoc.Mark(session, f.query)
							},
							OnSubmit: func(string) { session.Run(richeditor.ReplaceNext) }, SubmitBehavior: core.SubmitBehaviorSubmit}),
						core.View{Style: buttons, Children: []core.Node{
							button(say("Replace this one"), "", "replace-one", lucide.Replace, none, step(richeditor.ReplaceNext)),
							button(say("Replace all"), "", "replace-all", lucide.ReplaceAll, none, func() { s.replaceAll(session) }),
						}},
					}}
				}},
			}}
	}}
}
