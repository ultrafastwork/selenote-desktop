package main

import (
	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
)

// noteNodes fit the code under its line.
var noteNodes = map[string]core.Style{"codeBlock": {Padding: core.Edges{Top: 4, Bottom: 10, Left: 6, Right: 6}}}

// codeNode draws a code block under a line with its language and a button that copies it.
func (s *state) codeNode(cx *core.Scope, p richeditor.NodeProps) core.Node {
	language := func() string { return say(notedoc.LanguageName(p.Node().AttrStr("language"))) }
	var name core.Node = core.Text{ContentFunc: language, TestID: "code-language", MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted, Padding: core.Symmetric(0, 6)})}
	if p.Editor.Editable() {
		choose := func(id, text string) core.Node {
			return ui.MenuItem{Text: text, TestID: "language-" + id, Checked: func() bool { return notedoc.LanguageID(p.Node().AttrStr("language")) == id }, OnSelect: func() {
				var to any
				if id != "" {
					to = id
				}
				p.SetAttrs(richeditor.Attrs{"language": to})
				s.app.Post(p.Editor.Focus)
			}}
		}
		items := []core.Node{choose("", say(notedoc.LanguageName(""))), ui.MenuSeparator{}}
		for _, l := range notedoc.Languages {
			items = append(items, choose(l.ID, l.Name))
		}
		name = ui.Menu{TestID: "code-language", LabelFunc: func() string { return sayf("Language: %s", language()) }, MaxHeight: 320, Children: solid(items),
			Trigger: ui.Button{Variant: ui.ButtonGhost, Style: core.Style{Height: core.Pt(24)}},
			Face: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Height: core.Pct(100), Padding: core.Symmetric(0, 6)}, Children: []core.Node{
				core.Text{ContentFunc: language, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})},
				core.Icon{SVG: lucide.ChevronDown(), Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), Color: core.ColorTextMuted}},
			}}}
	}
	return core.View{Style: core.Style{Background: ui.ColorInset, CornerRadius: ui.RadiusControl, Padding: core.Edges{Top: 4, Right: 6, Left: 6}}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
			name,
			ui.IconButton{Icon: lucide.Copy, Label: say("Copy code"), TestID: "copy-code", Size: 24, OnPress: func() { cx.SetClipboard(p.Node().TextContent()) }},
		}},
		p.Content,
	}}
}
