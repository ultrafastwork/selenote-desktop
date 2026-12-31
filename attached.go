package main

import (
	"cmp"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// openAttached lists the attachments of all notes, with what was just attached.
func (s *state) openAttached() {
	if s.vault == nil {
		return
	}
	s.flush()
	s.openPanel(panelAttached)
}

// attachmentsLike are those whose name, or the title of a note that has them, has all words of the query.
func attachmentsLike(all []vault.Attachment, query string, largest bool) []vault.Attachment {
	words := strings.Fields(strings.ToLower(query))
	var out []vault.Attachment
	for _, a := range all {
		in := strings.ToLower(a.Name)
		for _, n := range a.Notes {
			in += "\n" + strings.ToLower(heading(n))
		}
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(in, w) }) {
			out = append(out, a)
		}
	}
	if largest {
		slices.SortStableFunc(out, func(a, b vault.Attachment) int { return cmp.Compare(b.Size, a.Size) })
	}
	return out
}

func attachedSummary(all []vault.Attachment) string {
	size := 0
	for _, a := range all {
		size += max(a.Size, 0)
	}
	return plural(len(all), "attachment") + ", " + sizeText(size)
}

func (s *state) attachedPanel(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	line := func() core.Style { return core.Style{BorderColor: colors.Line()} }
	all := core.NewSignalFunc(cx, []vault.Attachment(nil), nil)
	shown := core.NewSignalFunc(cx, []vault.Attachment(nil), nil)
	query, largest := core.NewSignal(cx, ""), core.NewSignal(cx, false)
	cx.Effect(func() {
		s.rows.Get() // a note may have changed
		s.files.Get()
		if s.vault == nil {
			return
		}
		found, err := s.vault.Attachments()
		if err != nil {
			s.problem.Set(explain(err))
			return
		}
		all.Set(found)
	})
	cx.Effect(func() { shown.Set(attachmentsLike(all.Get(), query.Get(), largest.Get())) })

	list := core.List{Count: func() int { return len(shown.Get()) }, EstimatedSize: 52, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)},
		Key: func(i int) any { return shown.Get()[i].ID },
		Row: func(cx *core.Scope, row core.ListRow) core.Node {
			return core.Dynamic(func(cx *core.Scope) core.Node {
				i, of := row.Index(), shown.Get()
				if i >= len(of) {
					return core.View{}
				}
				return s.attachedRow(of[i], colors)
			})
		}}
	return ui.Dialog{Open: func() bool { return true }, Title: say("Attachments"), Description: say("The pictures and files of all your notes, also of those in the archive and the trash. What only an earlier version of a note has is not listed."), TestID: "dialog",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				s.openPanel(panelNone)
			}
		},
		Style: core.Style{Width: core.Pt(680), MaxWidth: core.Pct(100)},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				ui.Input{Label: say("Find an attachment"), Placeholder: say("Find by name or note"), TestID: "find-attachment", Value: query.Get, OnChange: query.Set, AutoFocus: true, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}},
				pick(say("Order"), "attachment-order", []choice[bool]{{false, say("By name")}, {true, say("Largest first")}}, largest.Get, largest.Set),
			}},
			core.View{Style: core.Style{Height: core.Pt(364), Borders: core.Edges{Top: 1, Bottom: 1}}, StyleFunc: line, Children: []core.Node{
				core.Show{When: func() bool { return len(shown.Get()) > 0 }, Then: func(*core.Scope) core.Node { return list }, Else: func(*core.Scope) core.Node {
					return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{
						core.Text{TestID: "no-attachments", ContentFunc: func() string {
							return either(len(all.Get()) == 0, say("Your notes have no attachments yet."), say("No attachments match."))
						}, Style: ui.TypeBody.Merge(core.Style{Color: core.ColorTextMuted})},
					}}
				}},
			}},
			core.Text{TestID: "attachment-summary", ContentFunc: func() string { return attachedSummary(shown.Get()) }, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})},
			s.issue(cx),
		},
		Footer: []core.Node{ui.Button{Text: say("Close"), TestID: "close-attachments", Variant: ui.ButtonSecondary, OnPress: func() { s.openPanel(panelNone) }}},
	}
}

// attachedRow is an attachment with the way to its notes.
func (s *state) attachedRow(a vault.Attachment, colors ui.Colors) core.Node {
	open := func(n vault.Note) func() {
		return func() {
			s.backTo = panelNone // to the note, not to the settings
			s.openLinked(n.ID)
		}
	}
	name := cmp.Or(strings.TrimSpace(a.Name), either(a.Locked, say("Locked attachment"), say("Unnamed")))
	size := say("Not on this device yet")
	if a.Size >= 0 {
		size = sizeText(a.Size)
	}
	place := func(n vault.Note) string {
		switch {
		case !n.Trashed.IsZero():
			return sayf("%s (in the trash)", heading(n))
		case n.Archived:
			return sayf("%s (archived)", heading(n))
		}
		return heading(n)
	}
	var notes core.Node
	if len(a.Notes) == 1 {
		n := a.Notes[0]
		notes = attachedIn(place(n), lucide.FileText, core.View{Role: core.RoleButton, Label: sayf("Open the note %s", place(n)), TestID: "attachment-note", OnPress: func(core.PressEvent) { open(n)() }}, colors)
	} else {
		var items []core.Node
		for _, n := range a.Notes {
			items = append(items, ui.MenuItem{Text: place(n), Icon: lucide.FileText, TestID: "attachment-in", OnSelect: open(n)})
		}
		label := plural(len(a.Notes), "note")
		notes = ui.Menu{TestID: "attachment-notes", Label: label, Align: core.AlignEnd, MaxHeight: 320, Trigger: ui.Button{Variant: ui.ButtonGhost, Style: core.Style{Height: core.Pt(26), Padding: core.Symmetric(0, 8), FlexShrink: core.NoShrink}},
			Face: attachedFace(label, lucide.Files), Children: solid(items)}
	}
	return core.View{TestID: "attachment", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, Height: core.Pt(52), Padding: core.Symmetric(0, 8), Borders: core.Edges{Bottom: 1}}, StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} }, Children: []core.Node{
		quietIcon(either(a.Locked, lucide.LockKeyhole, either(a.Picture, lucide.Image, lucide.Paperclip))),
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
			core.Text{Content: name, MaxLines: 1, Style: ui.TypeBody},
			core.Text{Content: size, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})},
		}},
		notes,
		ui.IconButton{Icon: lucide.Download, Label: say("Save a copy"), TestID: "copy-attachment", Disabled: func() bool { return a.Size < 0 || a.Locked }, OnPress: func() { s.saveCopy(a.ID, a.Name) }},
	}}
}

func attachedFace(text string, icon func() *core.SVG) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Height: core.Pct(100)}, Children: []core.Node{
		core.Icon{SVG: icon(), Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), FlexShrink: core.NoShrink, Color: core.ColorTextMuted}},
		core.Text{Content: text, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})},
	}}
}

// attachedIn makes v the button that opens the only note.
func attachedIn(text string, icon func() *core.SVG, v core.View, colors ui.Colors) core.Node {
	v.Style = core.Style{Height: core.Pt(26), Padding: core.Symmetric(0, 8), CornerRadius: ui.RadiusControl, MaxWidth: core.Pt(240), FlexShrink: core.NoShrink, JustifyContent: core.JustifyCenter}
	v.StyleFunc = func() core.Style { return core.Style{Hover: &core.Style{Background: colors.Inset()}} }
	v.Children = []core.Node{attachedFace(text, icon)}
	return v
}
