package main

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// One note selected in the list is the open one. Several are what the menus and the bar over the list act on, and only those the list shows count: nothing may happen to a note out of sight.

// inSight are the selected notes that the list shows, in its order.
func (s *state) inSight() []string {
	var out []string
	for _, r := range s.rows.Get() {
		if s.selected.Has(r.note.ID) {
			out = append(out, r.note.ID)
		}
	}
	return out
}

// chosen are the selected notes when they are several, else none.
func (s *state) chosen() []string {
	if ids := s.inSight(); len(ids) > 1 {
		return ids
	}
	return nil
}

// several says whether more than one note is selected, for code that an effect may run.
func (s *state) several() bool {
	n := 0
	s.app.Untrack(func() { n = s.selected.Len() })
	return n > 1
}

func (s *state) selectAll(ids []string) {
	keys := make([]any, len(ids))
	for i, id := range ids {
		keys[i] = id
	}
	s.selected.Set(keys...)
}

// deselect leaves only the open note selected.
func (s *state) deselect() {
	if s.draft == nil {
		s.selected.Clear()
		return
	}
	s.selected.Set(s.draft.note.ID)
}

// picked follows a press or a key in the list.
func (s *state) picked() {
	switch ids := s.inSight(); len(ids) {
	case 0:
		s.deselect()
	case 1:
		if s.selected.Len() > 1 { // the others are not in this list
			s.selected.Set(ids[0])
		}
		s.openNote(ids[0], false)
	default:
		if len(ids) != s.selected.Len() {
			s.selectAll(ids)
		}
	}
}

// prune drops what the list no longer shows from a selection of several.
func (s *state) prune() {
	if !s.several() {
		return
	}
	s.app.Untrack(func() {
		switch ids := s.inSight(); {
		case len(ids) < 2:
			s.deselect()
		case len(ids) != s.selected.Len():
			s.selectAll(ids)
		}
	})
}

// notesOf reads notes as they are now, and follows their changes. Those gone meanwhile are left out.
func (s *state) notesOf(ids []string) []vault.Note {
	s.marks.Get()
	s.rows.Get()
	var out []vault.Note
	for _, id := range ids {
		if d := s.draft; d != nil && d.note.ID == id {
			out = append(out, d.note)
		} else if s.vault != nil {
			if n, ok := s.vault.Get(id); ok {
				out = append(out, n)
			}
		}
	}
	return out
}

// every says that all notes are so. Then a menu shows a check, and choosing it takes that away from all; else all get it.
func every(notes []vault.Note, is func(vault.Note) bool) bool {
	return len(notes) > 0 && !slices.ContainsFunc(notes, func(n vault.Note) bool { return !is(n) })
}

func isPinned(n vault.Note) bool  { return n.Pinned }
func isStarred(n vault.Note) bool { return n.Starred }

// held keeps the notes a menu was opened for, whatever a choice in it or a sync does to the list and the selection meanwhile.
func (s *state) held(cx *core.Scope, now func() []string) (ids func() []string, opened func(bool, base.Reason)) {
	at := core.NewSignalFunc(cx, []string(nil), slices.Equal[[]string])
	return at.Get, func(open bool, _ base.Reason) {
		if open {
			at.Set(now())
			s.inMenu.Set(true)
			return
		}
		s.app.Post(func() { s.inMenu.Set(false) }) // after the Escape that closes it
	}
}

// noteMenu is the menu of one note in the list or of several.
func (s *state) noteMenu(cx *core.Scope, ids func() []string) core.Node {
	// Only a change of these builds the menu again, so that a submenu stays while notebooks and tags are checked.
	type about struct {
		count                    int
		trashed, pinned, starred bool
	}
	now := core.NewMemo(cx, func() about {
		notes := s.notesOf(ids())
		return about{len(notes), len(notes) > 0 && !notes[0].Trashed.IsZero(), every(notes, isPinned), every(notes, isStarred)}
	})
	return core.Dynamic(func(*core.Scope) core.Node {
		notes := now.Get()
		if notes.count == 0 {
			return nil
		}
		out := core.Group{}
		if notes.count > 1 {
			out = append(out, ui.MenuLabel{Text: plural(notes.count, "note")})
		}
		if notes.trashed {
			return append(out,
				ui.MenuItem{Text: say("Restore"), Icon: lucide.RotateCcw, TestID: "menu-restore", OnSelect: func() { s.restore(ids()...) }},
				ui.MenuItem{Text: say("Delete forever"), Icon: lucide.Trash, TestID: "menu-delete-forever", Variant: ui.MenuItemDanger, OnSelect: func() { s.erasing.Set(ids()) }})
		}
		if notes.count == 1 {
			out = append(out, ui.MenuItem{Text: say("Open in new tab"), Icon: lucide.Plus, OnSelect: func() { s.openNote(ids()[0], true) }})
		}
		pin, star := say("Pin"), say("Add to favorites")
		if notes.pinned {
			pin = say("Unpin")
		}
		if notes.starred {
			star = say("Remove from favorites")
		}
		return append(out,
			ui.MenuItem{Text: pin, Icon: lucide.Pin, TestID: "menu-pin", OnSelect: func() { s.markAll(ids(), func(n *vault.Note) { n.Pinned = !notes.pinned }) }},
			ui.MenuItem{Text: star, Icon: lucide.Star, TestID: "menu-star", OnSelect: func() { s.markAll(ids(), func(n *vault.Note) { n.Starred = !notes.starred }) }},
			core.Group(s.organize(ids)),
			ui.MenuSeparator{},
			ui.MenuItem{Text: say("Move to trash"), Icon: lucide.Trash, TestID: "menu-trash", Variant: ui.MenuItemDanger, OnSelect: func() { s.trash(ids()...) }})
	})
}

// selectionBar says how many notes are selected, over the list, with what can be done to them.
func (s *state) selectionBar() core.Node {
	return core.Show{When: func() bool { return s.chosen() != nil }, Then: func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		ids, opened := s.held(cx, s.chosen)
		return core.View{TestID: "selection-bar", Role: core.RoleGroup, Label: say("Selected notes"),
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 2, FlexShrink: core.NoShrink, Padding: core.Edges{Top: 4, Bottom: 4, Left: 14, Right: 12}, Borders: core.Edges{Top: 1, Bottom: 1}},
			StyleFunc: func() core.Style {
				return core.Style{BorderColor: colors.Line(), Background: colors.Surface()}
			}, Children: []core.Node{
				core.Show{When: func() bool { return !s.inMenu.Get() }, Then: func(cx *core.Scope) core.Node {
					cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyNotEditing}, s.deselect)
					return nil
				}},
				core.Text{TestID: "selected", MaxLines: 1, ContentFunc: func() string { return sayf("%d selected", len(s.chosen())) }, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})},
				core.Show{When: func() bool { return s.section.Get() == sectionTrash }, Then: func(*core.Scope) core.Node {
					return core.Group{
						ui.IconButton{Icon: lucide.RotateCcw, Label: say("Restore"), TestID: "restore-selected", OnPress: func() { s.restore(s.chosen()...) }},
						ui.IconButton{Icon: lucide.Trash, Label: say("Delete forever"), TestID: "erase-selected", OnPress: func() { s.erasing.Set(s.chosen()) }},
					}
				}, Else: func(*core.Scope) core.Node {
					return core.Group{
						ui.Menu{TestID: "selection-menu", Align: core.AlignEnd, OnOpenChange: opened, Trigger: ui.Button{Icon: lucide.Ellipsis, Label: say("Change the selected notes"), Variant: ui.ButtonGhost, Side: 28}, Children: solid([]core.Node{s.noteMenu(cx, ids)})},
						ui.IconButton{Icon: lucide.Trash, Label: say("Move to trash"), TestID: "trash-selected", OnPress: func() { s.trash(s.chosen()...) }},
					}
				}},
				ui.IconButton{Icon: lucide.X, Label: say("Clear the selection"), Shortcut: "escape", TestID: "deselect", OnPress: s.deselect},
			}}
	}}
}

// tagItems are the tags of the vault, to give to notes or take away.
func (s *state) tagItems(ids func() []string) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		var out core.Group
		for _, t := range tagsBy(s.counts.Get().tags, "", s.sortOf(tabTags)) {
			has := func(n vault.Note) bool { return slices.Contains(n.Tags, t.name) }
			out = append(out, ui.MenuItem{Text: t.name, NoCloseOnSelect: true, TestID: "in-tag",
				Checked: func() bool { return every(s.notesOf(ids()), has) },
				OnSelect: func() {
					on := !every(s.notesOf(ids()), has)
					s.markAll(ids(), func(n *vault.Note) { n.Tags = with(n.Tags, t.name, on) })
				}})
		}
		if len(out) > 0 {
			out = append(out, ui.MenuSeparator{})
		}
		return append(out, ui.MenuItem{Text: say("New tag…"), Icon: lucide.Plus, TestID: "in-new-tag", OnSelect: func() {
			s.tagging = ids()
			s.openPanel(panelTag)
		}})
	})
}

// with is a list with item in it, or without. The one given stays as it is.
func with(list []string, item string, on bool) []string {
	at := slices.Index(list, item)
	switch {
	case on && at < 0:
		return append(slices.Clone(list), item)
	case !on && at >= 0:
		return slices.Delete(slices.Clone(list), at, at+1)
	}
	return list
}

// tagPanel gives notes a tag that is typed.
func (s *state) tagPanel(cx *core.Scope) core.Node {
	ids := s.tagging
	name := core.NewSignal(cx, "")
	add := func() {
		tags := cleanTags(strings.Split(name.GetUntracked(), ","))
		if len(tags) == 0 {
			s.problem.Set(say("Write a tag."))
			return
		}
		s.openPanel(panelNone)
		s.markAll(ids, func(n *vault.Note) {
			for _, t := range tags {
				n.Tags = with(n.Tags, t, true)
			}
		})
	}
	return s.dialog(say("New tag"), sayf("Added to %s. Separate several tags with commas.", plural(len(ids), "note")), []core.Node{s.cancel(), s.submit(say("Add"), "save-tag", add)},
		s.field(say("Tag"), "tag-name", name, false, true, add),
		s.issue(cx),
	)
}
