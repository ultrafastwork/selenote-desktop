package main

import (
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
)

const (
	outlineWidth = 220
	// outlineBelow is the width of a note under which its table of contents goes over the text, not beside it.
	outlineBelow = 640
	// outlineSlack is how far under the top a heading still counts as the one being read.
	outlineSlack = 24
)

// contents is the table of contents of the open note.
type contents struct {
	session *richeditor.Session
	view    *richeditor.Ref
	rev     *core.Signal[int]
	// moved counts the times the text scrolled or was laid out anew.
	moved *core.Signal[int]
	// room is the width that the text and the table of contents share, and height that of the text.
	room   *core.Signal[core.Points]
	height core.Points
	// peek says whether it is open over the text. Beside the text, the preferences say so for all notes.
	peek *core.Signal[bool]
}

func newContents(cx *core.Scope, session *richeditor.Session, rev *core.Signal[int]) *contents {
	return &contents{session: session, view: new(richeditor.Ref), rev: rev, moved: core.NewSignal(cx, 0), room: core.NewSignal(cx, core.Points(outlineBelow)), peek: core.NewSignal(cx, false)}
}

func (o *contents) headings() []notedoc.Heading { return notedoc.Outline(o.session.State().Doc) }

func (o *contents) follow() { o.moved.Update(func(n int) int { return n + 1 }) }

func (o *contents) over() bool { return o.room.Get() < outlineBelow }

// reading is the index of the heading that the user is under, -1 for none: by the caret while it shows, else by what is at the top.
func (o *contents) reading() int {
	all, top := o.headings(), float64(o.view.ScrollOffset().Y)
	head := o.session.State().Selection.Head()
	caret, ok := o.session.CoordsAtPos(head, 1)
	byCaret := ok && caret.Y+caret.Height > top && caret.Y < top+float64(o.height)
	at := -1
	for i, h := range all {
		if byCaret {
			if h.Pos <= head {
				at = i
			}
		} else if box, ok := o.session.CoordsAtPos(h.Pos, 1); ok && box.Y <= top+outlineSlack {
			at = i
		}
	}
	return at
}

// goTo shows a heading at the top, unfolds what hides it and leaves the caret there.
func (o *contents) goTo(i int) {
	all := o.headings()
	if i < 0 || i >= len(all) {
		return
	}
	st := o.session.State()
	o.session.Dispatch(st.Tr().SetSelection(richeditor.TextSelectionAt(st.Doc, all[i].Pos, all[i].Pos)))
	o.view.RevealPosition(all[i].Pos, core.ScrollAlignStart, true)
}

func (s *state) outlineShown(o *contents) bool {
	if o.over() {
		return o.peek.Get()
	}
	return s.prefs.Get().Outline
}

func (s *state) toggleOutline(o *contents) {
	if o.room.GetUntracked() < outlineBelow {
		o.peek.Update(func(on bool) bool { return !on })
		return
	}
	s.prefer(func(p *prefs) { p.Outline = !p.Outline })
}

// outlineButton shows and hides the table of contents. It is there once a note has a heading.
func (s *state) outlineButton(cx *core.Scope, o *contents) core.Node {
	any := core.NewMemo(cx, func() bool { o.rev.Get(); return len(o.headings()) > 0 })
	return core.Show{When: func() bool { return any.Get() || s.outlineShown(o) }, Then: func(*core.Scope) core.Node {
		return ui.IconButton{Icon: lucide.TableOfContents, TestID: "outline-button", Size: 16, IconSize: 13, Style: core.Style{Margin: core.Symmetric(0, 6), FlexShrink: core.NoShrink},
			LabelFunc: func() string {
				if s.outlineShown(o) {
					return say("Hide table of contents")
				}
				return say("Table of contents")
			},
			Tint: tint(func() bool { return s.outlineShown(o) }), OnPress: func() { s.toggleOutline(o) }}
	}}
}

// outlinePanel is the table of contents, beside the text or over it.
func (s *state) outlinePanel(cx *core.Scope, o *contents) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{When: func() bool { return s.outlineShown(o) }, Then: func(cx *core.Scope) core.Node {
		// The rows stay as they are while only their places change.
		all := core.NewMemoFunc(cx, func() []notedoc.Heading { o.rev.Get(); return o.headings() }, func(a, b []notedoc.Heading) bool {
			return slices.EqualFunc(a, b, func(x, y notedoc.Heading) bool { return x.Level == y.Level && x.Text == y.Text })
		})
		at := core.NewSignal(cx, -1)
		cx.Effect(func() {
			o.rev.Get()
			o.moved.Get()
			s.app.Post(func() { // once the change is laid out
				if s.draft != nil && s.draft.session == o.session {
					at.Set(o.reading())
				}
			})
		})
		item := func(i int) ui.SidebarItem {
			text := func() string {
				if h := all.Get(); i < len(h) {
					return h[i].Text
				}
				return ""
			}
			depth := func() int {
				h := all.Get()
				if i >= len(h) {
					return 0
				}
				return h[i].Level - slices.MinFunc(h, func(a, b notedoc.Heading) int { return a.Level - b.Level }).Level
			}
			return ui.SidebarItem{ID: strconv.Itoa(i), TextFunc: text, LabelFunc: text, TestID: "outline-heading", Content: core.View{
				Style:     core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
				StyleFunc: func() core.Style { return core.Style{Padding: core.Edges{Left: core.Points(12 * depth())}} },
				Children: []core.Node{core.Text{ContentFunc: text, MaxLines: 1, Style: core.Style{FontSize: 13}, StyleFunc: func() core.Style {
					if at.Get() == i {
						return core.Style{Color: core.ColorAccent}
					}
					return core.Style{Color: core.ColorText}
				}}}}}
		}
		return core.View{TestID: "outline", Role: core.RoleGroup, Label: say("Table of contents"), Style: core.Style{Width: core.Pt(outlineWidth), FlexShrink: core.NoShrink, MinHeight: core.Pt(0), Borders: core.Edges{Left: 1}}, StyleFunc: func() core.Style {
			style := core.Style{BorderColor: colors.Line(), Background: colors.Background()}
			if o.over() {
				style = style.Merge(core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Right: core.Pt(0), ZIndex: 1, Background: colors.Surface(),
					ShadowColor: core.RGBA(0x000000, 0.3), ShadowRadius: 16, ShadowOffset: core.Point{X: -4}})
			}
			return style
		}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Edges{Top: 10, Bottom: 4, Left: 18, Right: 8}, FlexShrink: core.NoShrink}, Children: []core.Node{
				core.Text{Content: say("Contents"), MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1, FontWeight: core.FontWeightSemibold, Color: core.ColorTextMuted})},
				ui.IconButton{Icon: lucide.X, Label: say("Hide table of contents"), TestID: "close-outline", Size: 22, IconSize: 14, OnPress: func() { s.toggleOutline(o) }},
			}},
			ui.Sidebar{TestID: "outline-headings", Selected: func() string { return strconv.Itoa(at.Get()) }, OnSelect: func(id string) {
				i, err := strconv.Atoi(id)
				if err != nil {
					return
				}
				o.goTo(i)
				if o.room.GetUntracked() < outlineBelow {
					o.peek.Set(false)
				}
			}, SectionsFunc: func() []ui.SidebarSection {
				var out ui.SidebarSection
				for i := range all.Get() {
					out.Items = append(out.Items, item(i))
				}
				if len(out.Items) == 0 {
					out.Note = nothing(say("The headings of this note show here."))
				}
				return []ui.SidebarSection{out}
			}},
		}}
	}}
}
