package main

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	uirich "github.com/nsgo-dev/nsgo/ui/richeditor"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const (
	// pageWidth keeps lines short enough to read in a wide window.
	pageWidth = 760
	pageInset = 28
	// barInset is over and under what the bars of a note hold.
	barInset = 4
)

// remoteImage stands in for a picture on the web, which showing would tell its server that the note was read.
func remoteImage(cx *core.Scope, p richeditor.NodeProps) core.Node {
	return core.Text{Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted}), ContentFunc: func() string {
		if alt := p.Node().AttrStr("alt"); alt != "" {
			return sayf("[Image not loaded: %s]", alt)
		}
		return say("[Image not loaded]")
	}}
}

func (s *state) editor(cx *core.Scope, d *draft) core.Node {
	if shut(d.note) {
		return s.lockedPage(cx, d)
	}
	colors := ui.ColorsOf(cx)
	trashed, locked := !d.note.Trashed.IsZero(), locked(d.note)
	session, err := richeditor.NewSession(richeditor.SessionConfig{Extensions: notedoc.Extensions(notedoc.Options{OpenLink: func(href string) { s.openLink(cx, href) }, EditLink: func() { s.editLink(d.session) }, LinkNote: func(l notedoc.Linked) { s.linkTyped(d.session, l) }, EditFormula: func(p notedoc.Placed) { s.editFormula(d.session, p) }, EditCard: func(c notedoc.Card) { s.editCard(d.session, c) }, NoMarkdown: d.as.NoMarkdown, Misspelled: s.misspelled}), JSON: d.note.Doc, ReadOnly: locked})
	if err != nil {
		// Showing an empty editor would invite writing over the note.
		return core.View{Style: core.Style{Padding: core.All(24)}, Children: []core.Node{
			core.Text{Content: say("This note cannot be shown. A newer version of Selenote may have written it."), Style: ui.TypeBody.Merge(core.Style{Color: core.ColorDanger})}}}
	}
	d.session = session
	s.app.Post(s.spellSoon)
	if f := s.find.GetUntracked(); f.open {
		notedoc.Mark(session, f.query)
	}
	title := core.NewSignal(cx, d.note.Title)
	rev := core.NewSignal(cx, 0)
	name, text := new(core.Ref), new(core.Ref)
	toc := newContents(cx, session, rev)
	d.toc = toc
	if !d.kept {
		// Not the title's AutoFocus: the field may be the last note's, which is not mounted again.
		s.app.Post(name.Focus)
	}
	// The editor takes every key with Ctrl while it has the focus, so the menu does not hear its own.
	for key, do := range map[string]func(){keyNew: s.newNote, keyQuick: s.openQuick, keySync: s.sync, keyLock: s.lock, keyCloseLocks: s.closeLocks, keySettings: s.openSettings, keyFind: func() { s.openFind(false) }, keyReplace: func() { s.openFind(true) },
		keyLarger: func() { s.zoomBy(1) }, keySmaller: func() { s.zoomBy(-1) }, keyUsual: s.zoomBack} {
		cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, FocusWithin: text}, do)
	}
	cx.Cleanup(session.Subscribe(func(*richeditor.State, []*richeditor.Transaction) { rev.Update(func(n int) int { return n + 1 }) }))

	bar := func(border core.Edges, children ...core.Node) core.Node { return noteBar(colors, border, children...) }
	top := bar(core.Edges{Bottom: 1}, s.formatting(cx, session, rev), s.actions(d))
	switch {
	case trashed:
		top = s.trashBar(colors, d)
	case locked:
		top = bar(core.Edges{Bottom: 1},
			core.Icon{SVG: lucide.PencilOff(), Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), Margin: core.Edges{Left: 6}, FlexShrink: core.NoShrink, Color: core.ColorTextMuted}},
			core.Text{TestID: "is-read-only", Content: say("This note is read-only."), MaxLines: 1, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Padding: core.Symmetric(0, 4), Color: core.ColorTextMuted})},
			ui.Button{Text: say("Allow editing"), TestID: "allow-editing", Variant: ui.ButtonGhost, OnPress: func() { s.protect(false, d.note.ID) }},
			s.actions(d))
	}

	return core.View{Style: fill, Children: []core.Node{
		top,
		core.View{Style: fill.Merge(core.Style{Direction: core.Row}), OnLayout: func(b core.Bounds) { toc.room.Set(b.Size.Width) }, Children: []core.Node{
			core.View{Style: fill, Children: []core.Node{
				s.findBar(cx, session, rev, text),
				notePage(core.Style{Padding: core.Edges{Top: 21, Left: pageInset, Right: pageInset}, Gap: 1},
					s.placeOf(d),
					s.datesOf(d),
					ui.Input{Ref: name, Label: say("Title"), Placeholder: say("Note title"), TestID: "title", Value: title.Get, Readonly: locked,
						Style: bare.Merge(core.Style{Height: core.Pt(52), FontSize: 28, FontWeight: core.FontWeightSemibold}),
						OnChange: func(t string) {
							title.Set(t)
							d.note.Title = t
							s.changed()
						},
						OnSubmit: func(string) { session.Focus() }},
					s.tagsOf(d),
				),
				core.View{Ref: text, Style: fill, OnLayout: func(b core.Bounds) { toc.height = b.Size.Height; toc.follow() }, OnFileDrop: s.dropFiles, Children: []core.Node{s.withTextMenu(d, uirich.View{Editor: session, Ref: toc.view,
					OnScroll: func(core.ScrollEvent) { toc.follow() }, OnContentSizeChange: func(core.Size) { toc.follow() },
					TestID: "editor", Label: say("Note"), Placeholder: say("Start writing…"),
					NodeViews: s.nodeViews(), LinkHint: s.linkHint(!locked),
					OnChange: func(int) { s.changed(); s.spellSoon() }, OnPasteFiles: s.pasteFiles,
					Styles: richeditor.Styles{Marks: noteMarks(d.as.text()), Nodes: noteNodes, Content: d.as.text().Merge(core.Style{Gap: 10, Width: core.Pct(100), MaxWidth: core.Pt(pageWidth), AlignSelf: core.AlignCenter, Padding: core.Edges{Top: 10, Bottom: 48, Left: pageInset, Right: pageInset}})},
					Style:  fill})}},
			}},
			s.outlinePanel(cx, toc),
		}},
		s.troubles(colors),
		bar(core.Edges{Top: 1},
			core.Text{TestID: "words", Style: ui.TypeCaption.Merge(core.Style{Padding: core.Symmetric(0, 6), Color: core.ColorTextMuted}), ContentFunc: func() string {
				rev.Get()
				return plural(len(strings.Fields(session.Text())), "word")
			}},
			s.outlineButton(cx, toc),
			core.View{Style: core.Style{FlexGrow: 1}},
			s.linkedFrom(d),
			core.Text{TestID: "saved", MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Padding: core.Symmetric(0, 6), Color: core.ColorTextMuted}), ContentFunc: func() string {
				s.marks.Get()
				switch {
				case s.attaching.Get():
					return say("Attaching…")
				case s.saveErr.Get() != "":
					return say("Not saved")
				case s.unsaved.Get():
					return say("Saving…")
				case !d.kept:
					return say("New note")
				}
				p, at := s.prefs.Get(), d.note.Updated.Local()
				return sayf("Saved, edited %s", p.day(at)+" "+p.clock(at))
			}},
		),
	}}
}

// bare is a field without a frame.
var bare = core.Style{Background: core.Transparent, BorderColor: core.Transparent, Padding: core.All(core.Zero)}

// notePage centers what it holds over the text.
func notePage(style core.Style, children ...core.Node) core.Node {
	return core.View{Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(pageWidth), AlignSelf: core.AlignCenter, Padding: core.Symmetric(0, pageInset), FlexShrink: core.NoShrink}.Merge(style), Children: children}
}

func noteBar(colors ui.Colors, border core.Edges, children ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, FlexShrink: core.NoShrink, Borders: border, Padding: core.Symmetric(barInset, 10)}, StyleFunc: func() core.Style {
		return core.Style{BorderColor: colors.Line()}
	}, Children: children}
}

func (s *state) trashBar(colors ui.Colors, d *draft) core.Node {
	return noteBar(colors, core.Edges{Bottom: 1},
		core.Text{Content: say("This note is in the trash."), Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, Padding: core.Symmetric(0, 6), Color: core.ColorTextMuted})},
		ui.Button{Text: say("Restore"), Icon: lucide.RotateCcw, TestID: "restore", Variant: ui.ButtonSecondary, OnPress: func() { s.restore(d.note.ID) }},
		ui.Button{Text: say("Delete forever"), TestID: "delete-forever", Variant: ui.ButtonDanger, OnPress: func() { s.erasing.Set([]string{d.note.ID}) }})
}

// troubles are the bars that say what went wrong with the note.
func (s *state) troubles(colors ui.Colors) core.Node {
	return core.Group{
		core.Show{When: func() bool { return s.notice.Get() != "" }, Then: func(*core.Scope) core.Node {
			return noteBar(colors, core.Edges{Top: 1}, core.Text{TestID: "notice", ContentFunc: s.notice.Get, Style: ui.TypeBody.Merge(core.Style{FlexShrink: core.Shrink(1), Color: core.ColorDanger})})
		}},
		core.Show{When: func() bool { return s.saveErr.Get() != "" }, Then: func(*core.Scope) core.Node {
			return noteBar(colors, core.Edges{Top: 1}, core.Text{TestID: "save-error", ContentFunc: func() string { return sayf("Not saved. %s", s.saveErr.Get()) }, Style: ui.TypeBody.Merge(core.Style{Color: core.ColorDanger})})
		}},
	}
}

// placeOf is the line over the title that says where the note is.
func (s *state) placeOf(d *draft) core.Node {
	return core.Show{When: func() bool { return s.notebooksOf(d) != "" }, Then: func(*core.Scope) core.Node {
		return core.Text{TestID: "notebooks-of", MaxLines: 1, ContentFunc: func() string { return s.notebooksOf(d) }, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})}
	}}
}

func (s *state) tagsOf(d *draft) core.Node {
	return core.Show{When: func() bool { return d.note.Trashed.IsZero() }, Then: func(*core.Scope) core.Node {
		return ui.TagInput{Label: say("Tags"), TestID: "tags", Placeholder: say("Add a tag"),
			Tags:        func() []string { s.marks.Get(); return d.note.Tags },
			OnChange:    func(tags []string) { s.mark(d.note.ID, func(n *vault.Note) { n.Tags = cleanTags(tags) }) },
			RemoveLabel: func(tag string) string { return sayf("Remove tag %s", tag) },
			Style:       bare}
	}}
}

// notebooksOf names the notebooks a note is in, after the archive.
func (s *state) notebooksOf(d *draft) string {
	s.marks.Get()
	var out []string
	if d.note.Archived {
		out = append(out, say("Archived"))
	}
	for _, id := range d.note.Notebooks {
		if name := notebookPath(id, s.notebooks.Get()); name != "" {
			out = append(out, name)
		}
	}
	return strings.Join(out, ", ")
}

// actions are the buttons for the open note as a whole.
func (s *state) actions(d *draft) core.Node {
	is := func(f func(vault.Note) bool) func() bool {
		return func() bool { s.marks.Get(); return f(d.note) }
	}
	pinned, starred := is(func(n vault.Note) bool { return n.Pinned }), is(func(n vault.Note) bool { return n.Starred })
	label := func(on func() bool, yes, no string) func() string {
		return func() string {
			if on() {
				return yes
			}
			return no
		}
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 2, FlexShrink: core.NoShrink}, Children: []core.Node{
		core.Show{When: func() bool { return d.note.Open }, Then: func(*core.Scope) core.Node {
			return ui.IconButton{Icon: lucide.LockKeyholeOpen, Label: say("Close locked notes"), Shortcut: keyCloseLocks, TestID: "close-locked", OnPress: s.closeLocks}
		}},
		core.Show{When: func() bool { return !shut(d.note) }, Then: func(*core.Scope) core.Node {
			return ui.IconButton{Icon: lucide.Search, Label: say("Find in note"), Shortcut: keyFind, TestID: "open-find", OnPress: func() { s.openFind(false) }}
		}},
		ui.IconButton{Icon: lucide.Pin, LabelFunc: label(pinned, say("Unpin"), say("Pin")), Selected: pinned, TestID: "pin", OnPress: func() { s.mark(d.note.ID, togglePin) }},
		ui.IconButton{Icon: lucide.Star, LabelFunc: label(starred, say("Remove from favorites"), say("Add to favorites")), Selected: starred, TestID: "star", OnPress: func() { s.mark(d.note.ID, toggleStar) }},
		ui.Menu{TestID: "note-menu", Align: core.AlignEnd, Trigger: ui.Button{Icon: lucide.Ellipsis, Label: say("Notebooks, color and history"), Variant: ui.ButtonGhost, Side: 28},
			Children: solid(s.organize(func() []string { return []string{d.note.ID} }))},
		ui.IconButton{Icon: lucide.Trash, Label: say("Move to trash"), TestID: "delete", OnPress: func() { s.trashOpen(d) }},
	}}
}

// trashOpen moves the open note to the trash, or only closes it if nothing was written.
func (s *state) trashOpen(d *draft) {
	if !d.kept && !d.dirty {
		s.dropTab(d.note.ID)
		return
	}
	s.trash(d.note.ID)
}
