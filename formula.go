package main

import (
	"strings"

	"github.com/caelyreth/untie"
	"github.com/nsgo-dev/nsgo-rich/formula"
	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
)

// keyFormula writes a formula, or changes the selected one.
const keyFormula = "mod+shift+m"

// writing is the formula its dialog is about.
type writing struct {
	session *richeditor.Session
	formula notedoc.Placed
}

// editFormula opens the dialog for a formula. A sync may put another note in the editor before it does.
func (s *state) editFormula(session *richeditor.Session, p notedoc.Placed) {
	s.app.Post(func() {
		if s.draft != nil && s.draft.session == session {
			s.writing = writing{session, p}
			s.openPanel(panelFormula)
		}
	})
}

// formulaNode draws a formula. A press opens it where the note can be edited.
func (s *state) formulaNode(cx *core.Scope, p richeditor.NodeProps) core.Node {
	colors := ui.ColorsOf(cx)
	block := p.Node().Type.Name == notedoc.FormulaBlock
	st := core.Style{CornerRadius: 4}
	if block {
		st = st.Merge(core.Style{Direction: core.Row, JustifyContent: core.JustifyCenter, Padding: core.Symmetric(8, 6), OverflowX: core.OverflowScroll})
	}
	var drawn core.Node = formula.View{SourceFunc: func() string { return p.Node().AttrStr("tex") }, Display: block, ErrorStyle: core.Style{Color: core.ColorDanger}}
	if !block {
		// The line around takes its baseline from the first text in here, and not from a canvas this deep.
		drawn = core.Text{Spans: []core.Span{{Attachment: drawn}}}
	}
	view := core.View{TestID: "formula", Style: st, StyleFunc: func() core.Style { return outline(colors, p, core.Style{}) }, Children: []core.Node{drawn}}
	if p.Editor.Editable() {
		view.Style.Cursor = core.CursorPointer
		view.Style.Hover = &core.Style{Background: ui.ColorInset}
		view.OnPress = func(core.PressEvent) {
			if f := notedoc.FormulaOn(p.Editor.State(), p.Pos()); f.Exists {
				s.editFormula(p.Editor, f)
			}
		}
	}
	return view
}

// notUnderstood is the first part of a formula that is no TeX the app can draw, "" when there is none.
func notUnderstood(tex string) string {
	for _, d := range untie.ParseTeX(tex, untie.Inline, untie.ParseOptions{}).Diagnostics() {
		if d.Severity == untie.SeverityError {
			from, to := min(int(d.Range.Start), len(tex)), min(int(d.Range.End), len(tex))
			if part := strings.TrimSpace(tex[from:max(from, to)]); part != "" {
				return sayf("Not understood: %s", part)
			}
			return say("Something is missing at the end, such as a closing }.")
		}
	}
	return ""
}

// formulaPanel writes a formula and shows it as it will look.
func (s *state) formulaPanel(cx *core.Scope) core.Node {
	about := s.writing
	colors := ui.ColorsOf(cx)
	tex, block := core.NewSignal(cx, about.formula.TeX), core.NewSignal(cx, about.formula.Block)
	change := func(c richeditor.Command) {
		// A sync may have put a newer version of the note in the editor.
		if s.draft == nil || s.draft.session != about.session || !about.session.Run(c) {
			s.problem.Set(say("The formula cannot be put there. Close this and try again."))
			return
		}
		s.openPanel(panelNone)
		s.app.Post(about.session.Focus)
	}
	empty := func() bool { return strings.TrimSpace(tex.Get()) == "" }
	save := func() {
		if strings.TrimSpace(tex.GetUntracked()) == "" {
			s.problem.Set(say("Write a formula first."))
			return
		}
		change(notedoc.SetFormula(about.formula, tex.GetUntracked(), block.GetUntracked()))
	}
	title, footer := say("Add formula"), []core.Node{s.cancel(), s.submit(say("Save"), "save-formula", save)}
	if about.formula.Exists {
		title = say("Edit formula")
		remove := ui.Button{Text: say("Remove formula"), TestID: "remove-formula", Variant: ui.ButtonDanger, OnPress: func() { change(notedoc.RemoveFormula(about.formula)) }}
		footer = append([]core.Node{remove}, footer...)
	}
	return s.dialog(title, say(`Write it in TeX, such as \frac{1}{2}, \sqrt{x} or x^2. Shift+Enter starts a new line, Enter saves.`), footer,
		ui.Input{Label: say("Formula"), TestID: "formula-tex", Value: tex.Get, AutoFocus: true, Multiline: true, SubmitBehavior: core.SubmitBehaviorSubmit,
			Placeholder: `x = \frac{-b \pm \sqrt{b^2 - 4ac}}{2a}`, Style: core.Style{FontFamily: core.FontMonospace, MaxHeight: core.Pt(160)},
			OnChange: func(t string) {
				s.problem.Set("")
				tex.Set(t)
			},
			OnSubmit: func(string) { save() }},
		core.View{TestID: "formula-preview", Style: core.Style{CornerRadius: ui.RadiusControl, Background: ui.ColorInset, MinHeight: core.Pt(84), MaxHeight: core.Pt(220), Padding: core.All(12), OverflowX: core.OverflowScroll, OverflowY: core.OverflowScroll, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			Children: []core.Node{
				core.Show{When: empty,
					Then: func(*core.Scope) core.Node {
						return core.Text{Content: say("The formula shows here."), Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})}
					},
					Else: func(*core.Scope) core.Node {
						return core.Dynamic(func(*core.Scope) core.Node {
							return formula.View{SourceFunc: tex.Get, Display: block.Get(), Style: core.Style{FontSize: 18, AlignSelf: core.AlignCenter}, StyleFunc: func() core.Style { return core.Style{Color: colors.Text()} }, ErrorStyle: core.Style{Color: core.ColorDanger}}
						})
					}},
			}},
		ui.Checkbox{Text: say("On a line of its own"), TestID: "formula-block", Checked: block.Get, OnChange: block.Set},
		core.Show{When: func() bool { return notUnderstood(tex.Get()) != "" }, Then: func(*core.Scope) core.Node {
			return core.Text{TestID: "formula-error", ContentFunc: func() string { return notUnderstood(tex.Get()) }, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorDanger})}
		}},
		s.issue(cx),
	)
}
