package main

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
)

// toolChoice is a button that the toolbar may have. Without it the command is still in a menu.
type toolChoice struct {
	id, label string
	icon      func() *core.SVG
	usual     bool
}

// toolChoices are in the order of the toolbar.
var toolChoices = []toolChoice{
	{"undo", later("Undo"), lucide.Undo2, true},
	{"redo", later("Redo"), lucide.Redo2, true},
	{"bold", later("Bold"), lucide.Bold, true},
	{"italic", later("Italic"), lucide.Italic, true},
	{"underline", later("Underline"), lucide.Underline, true},
	{"strike", later("Strikethrough"), lucide.Strikethrough, true},
	{"code", later("Inline code"), lucide.Code, true},
	{"highlight", later("Highlight"), lucide.Highlighter, true},
	{"color", later("Text color"), lucide.Baseline, true},
	{"link", later("Link"), lucide.Link, true},
	{string(notedoc.BulletList), later("Bulleted list"), lucide.List, false},
	{string(notedoc.OrderedList), later("Numbered list"), lucide.ListOrdered, false},
	{string(notedoc.TaskList), later("Checklist"), lucide.ListChecks, false},
	{string(notedoc.Quote), later("Quote"), lucide.TextQuote, false},
	{string(notedoc.CodeBlock), later("Code block"), lucide.SquareCode, false},
	{"attach", later("Attachment"), lucide.Paperclip, false},
	{"table", later("Table"), lucide.Table, false},
	{"clear", later("Clear formatting"), lucide.RemoveFormatting, false},
}

// noTools stands for a toolbar without any of them, as "" is the usual one.
const noTools = "none"

func usualTools() (out []string) {
	for _, t := range toolChoices {
		if t.usual {
			out = append(out, t.id)
		}
	}
	return out
}

// checkedTools leaves out the names of buttons that there are not, and puts the others in order.
func checkedTools(text string) string {
	if text == "" || text == noTools {
		return text
	}
	names := strings.Split(text, ",")
	var out []string
	for _, t := range toolChoices {
		if slices.Contains(names, t.id) {
			out = append(out, t.id)
		}
	}
	switch {
	case len(out) == 0:
		return ""
	case slices.Equal(out, usualTools()):
		return ""
	}
	return strings.Join(out, ",")
}

// hasTool reports whether the toolbar has a button.
func (p prefs) hasTool(id string) bool {
	if p.Tools == "" {
		return slices.Contains(usualTools(), id)
	}
	return slices.Contains(strings.Split(p.Tools, ","), id)
}

// setTool shows a button in the toolbar or takes it away.
func (p *prefs) setTool(id string, on bool) {
	var out []string
	for _, t := range toolChoices {
		if t.id == id && on || t.id != id && p.hasTool(t.id) {
			out = append(out, t.id)
		}
	}
	if p.Tools = strings.Join(out, ","); len(out) == 0 {
		p.Tools = noTools
	}
}

func (s *state) toolsPanel(cx *core.Scope) core.Node {
	column := func(of []toolChoice) core.Node {
		var rows []core.Node
		for _, t := range of {
			rows = append(rows, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Height: core.Pt(34)}, Children: []core.Node{
				core.Icon{SVG: t.icon(), Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), FlexShrink: core.NoShrink, Color: core.ColorTextMuted}},
				core.Text{Content: say(t.label), MaxLines: 1, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})},
				ui.Switch{Label: say(t.label), TestID: "tool-on-" + t.id, Checked: func() bool { return s.prefs.Get().hasTool(t.id) }, OnChange: func(on bool) { s.prefer(func(p *prefs) { p.setTool(t.id, on) }) }},
			}})
		}
		return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}, Children: rows}
	}
	half := (len(toolChoices) + 1) / 2
	return s.dialog(say("Toolbar buttons"), say("What has no button here is still in the toolbar's menus. A narrow window shows fewer."), []core.Node{
		ui.Button{Text: say("Use the usual ones"), TestID: "usual-tools", Variant: ui.ButtonSecondary, Disabled: func() bool { return s.prefs.Get().Tools == "" }, OnPress: func() { s.prefer(func(p *prefs) { p.Tools = "" }) }},
		ui.Button{Text: say("Done"), TestID: "close-tools", OnPress: func() { s.openPanel(panelNone) }}},
		core.View{Style: core.Style{Direction: core.Row, Gap: 28}, Children: []core.Node{column(toolChoices[:half]), column(toolChoices[half:])}},
		s.issue(cx),
	)
}
