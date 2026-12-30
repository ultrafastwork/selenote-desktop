package main

import (
	"cmp"

	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
)

// carding is the card its dialog is about.
type carding struct {
	session *richeditor.Session
	card    notedoc.Card
}

// editCard opens the dialog for a card. A sync may put another note in the editor before it does.
func (s *state) editCard(session *richeditor.Session, c notedoc.Card) {
	s.app.Post(func() {
		if s.draft != nil && s.draft.session == session {
			s.carding = carding{session, c}
			s.openPanel(panelCard)
		}
	})
}

// cardNode draws a card for a web page or video, which opens in the browser. Selenote itself never contacts the site, not even for a picture or a title: that would tell it that the note was read.
func (s *state) cardNode(cx *core.Scope, p richeditor.NodeProps) core.Node {
	colors := ui.ColorsOf(cx)
	href := func() string { return p.Node().AttrStr("href") }
	title := func() string { return cmp.Or(p.Node().AttrStr("title"), notedoc.Host(href())) }
	children := []core.Node{
		core.Icon{SVG: lucide.Globe(), Style: core.Style{Width: core.Pt(18), Height: core.Pt(18), FlexShrink: core.NoShrink, Color: core.ColorAccent}},
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
			core.Text{ContentFunc: title, TestID: "card-title", MaxLines: 1, Style: ui.TypeBody},
			core.Text{ContentFunc: href, TestID: "card-address", MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})},
		}},
	}
	if p.Editor.Editable() {
		children = append(children, ui.IconButton{Icon: lucide.Pencil, Label: say("Edit card"), TestID: "edit-card", OnPress: func() {
			if c := notedoc.CardOn(p.Editor.State(), p.Pos()); c.Exists {
				s.editCard(p.Editor, c)
			}
		}})
	}
	// It looks like something to press, and says that it leaves the app.
	children = append(children, core.Icon{SVG: lucide.ExternalLink(), Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), Margin: core.Symmetric(0, 6), FlexShrink: core.NoShrink, Color: core.ColorTextMuted}})
	return core.View{TestID: "card", Role: core.RoleLink, LabelFunc: func() string { return sayf("%s, opens in your browser", title()) },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Padding: core.Symmetric(8, 12), BorderWidth: 1, CornerRadius: ui.RadiusControl, AlignSelf: core.AlignStart, MaxWidth: core.Pct(100), Width: core.Pt(440), Cursor: core.CursorPointer, Hover: &core.Style{Background: ui.ColorInset}},
		StyleFunc: func() core.Style {
			return outline(colors, p, core.Style{BorderColor: colors.Line(), Background: colors.Surface()})
		},
		OnPress: func(core.PressEvent) { s.openLink(cx, notedoc.WebAddress(href())) }, Children: children}
}

// cardPanel writes a card.
func (s *state) cardPanel(cx *core.Scope) core.Node {
	about := s.carding
	href, title := core.NewSignal(cx, about.card.Href), core.NewSignal(cx, about.card.Title)
	change := func(c richeditor.Command) {
		// A sync may have put a newer version of the note in the editor.
		if s.draft == nil || s.draft.session != about.session || !about.session.Run(c) {
			s.problem.Set(say("The card cannot be put there. Close this and try again."))
			return
		}
		s.openPanel(panelNone)
		s.app.Post(about.session.Focus)
	}
	save := func() {
		if notedoc.WebAddress(href.GetUntracked()) == "" {
			s.problem.Set(say("Enter the address of a web page or video, such as example.com."))
			return
		}
		change(notedoc.SetCard(about.card, href.GetUntracked(), title.GetUntracked()))
	}
	heading, footer := say("Add web page or video"), []core.Node{s.cancel(), s.submit(say("Save"), "save-card", save)}
	if about.card.Exists {
		heading = say("Edit card")
		remove := ui.Button{Text: say("Remove card"), TestID: "remove-card", Variant: ui.ButtonDanger, OnPress: func() { change(notedoc.RemoveCard(about.card)) }}
		footer = append([]core.Node{remove}, footer...)
	}
	return s.dialog(heading, say("The note shows a card that opens the page in your browser. Selenote loads nothing from the site."), footer,
		s.field(say("Address or embed code"), "card-href", href, false, true, save),
		s.field(say("Title (optional)"), "card-name", title, false, false, save),
		s.issue(cx),
	)
}
