package main

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// tagMenu is the menu of a tag in the sidebar.
func (s *state) tagMenu(name string, pinned func() bool) []core.Node {
	return []core.Node{
		s.pinItem(tagPrefix+name, pinned),
		ui.MenuItem{Text: say("Rename…"), Icon: lucide.Pencil, TestID: "rename-tag", OnSelect: func() {
			s.renaming = name
			s.openPanel(panelTagName)
		}},
		ui.MenuSeparator{},
		ui.MenuItem{Text: say("Delete…"), Icon: lucide.Trash, TestID: "delete-tag", Variant: ui.MenuItemDanger, OnSelect: func() {
			if s.flushed() {
				s.askTag(name, "")
			}
		}},
	}
}

// flushed saves the open note and says whether that went well.
func (s *state) flushed() bool {
	s.flush()
	return s.saveErr.GetUntracked() == ""
}

func (s *state) tagNamePanel(cx *core.Scope) core.Node {
	from := s.renaming
	name := core.NewSignal(cx, from)
	rename := func() {
		typed := strings.TrimSpace(name.GetUntracked())
		to := cleanTags([]string{typed})
		switch {
		case typed == from:
			s.openPanel(panelNone)
			return
		case len(to) == 0:
			s.problem.Set(say("Write a name for the tag."))
			return
		case strings.Contains(to[0], ","):
			s.problem.Set(say("A tag cannot have a comma in it."))
			return
		}
		if !s.flushed() {
			s.problem.Set(sayf("The open note could not be saved. %s", s.saveErr.GetUntracked()))
			return
		}
		s.openPanel(panelNone)
		if to[0] != from && s.vault.Tagged(to[0]) > 0 {
			s.askTag(from, to[0])
			return
		}
		s.changeTag(from, to[0])
	}
	return s.dialog(say("Rename tag"), say("The new name shows in all notes that have this tag."), []core.Node{s.cancel(), s.submit(say("Rename"), "save-tag-name", rename)},
		s.field(say("Name"), "tag-new-name", name, false, true, rename),
		s.issue(cx),
	)
}

// changeTag gives a tag another name, or deletes it for "".
func (s *state) changeTag(from, to string) {
	if s.vault == nil || !s.flushed() {
		return
	}
	var err error
	if to == "" {
		err = s.vault.DeleteTag(from)
	} else {
		err = s.vault.RenameTag(from, to)
	}
	if err != nil {
		s.saveErr.Set(explain(err))
		return
	}
	if d := s.draft; d != nil && !d.kept { // a new note that the vault does not have yet
		d.note.Tags = vault.Retag(d.note.Tags, from, to)
	}
	if to != "" && s.section.GetUntracked() == tagPrefix+from {
		s.section.Set(tagPrefix + to)
	}
	s.refresh()
	s.reopen()
	s.marks.Update(func(i int) int { return i + 1 })
	s.syncIn(syncDelay)
}

// askTag asks before two tags become one, or one is deleted.
func (s *state) askTag(from, to string) {
	notes := func(name string) string { return plural(s.vault.Tagged(name), "note") }
	q := question{open: true, title: sayf("Delete #%s?", from), action: say("Delete"), do: func() { s.changeTag(from, to) },
		about: sayf("It comes off %s, counting the archive and the trash. The notes themselves stay.", notes(from))}
	if to != "" {
		q.title, q.action = sayf("Combine #%s with #%s?", from, to), say("Combine")
		q.about = sayf("There is a tag #%s already, on %s. The %s with #%s will have it too, and nothing tells them apart afterwards.", to, notes(to), notes(from), from)
	}
	s.asking.Set(q)
}
