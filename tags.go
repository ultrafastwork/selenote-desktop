package main

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// tagChange is a change of a tag that a dialog asks about: from joins the tag to, or goes for "".
type tagChange struct {
	from, to     string
	title, about string
	open         bool
}

// tagMenu is the menu of a tag in the sidebar.
func (s *state) tagMenu(name string, pinned func() bool) []core.Node {
	return []core.Node{
		s.pinItem(tagPrefix+name, pinned),
		ui.MenuItem{Text: "Rename…", Icon: lucide.Pencil, TestID: "rename-tag", OnSelect: func() {
			s.renaming = name
			s.openPanel(panelTagName)
		}},
		ui.MenuSeparator{},
		ui.MenuItem{Text: "Delete…", Icon: lucide.Trash, TestID: "delete-tag", Variant: ui.MenuItemDanger, OnSelect: func() {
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
			s.problem.Set("Write a name for the tag.")
			return
		case strings.Contains(to[0], ","):
			s.problem.Set("A tag cannot have a comma in it.")
			return
		}
		if !s.flushed() {
			s.problem.Set("The open note could not be saved. " + s.saveErr.GetUntracked())
			return
		}
		s.openPanel(panelNone)
		if to[0] != from && s.vault.Tagged(to[0]) > 0 {
			s.askTag(from, to[0])
			return
		}
		s.changeTag(from, to[0])
	}
	return s.dialog("Rename tag", "The new name shows in all notes that have this tag.", []core.Node{s.cancel(), s.submit("Rename", "save-tag-name", rename)},
		s.field("Name", "tag-new-name", name, false, true, rename),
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

// askTag asks before two tags become one, or one is deleted. The words are found now, so that they stay as they are while the dialog closes.
func (s *state) askTag(from, to string) {
	notes := func(name string) string { return plural(s.vault.Tagged(name), "note") }
	c := tagChange{from: from, to: to, open: true}
	if to == "" {
		c.title = "Delete #" + from + "?"
		c.about = "It comes off " + notes(from) + ", counting the archive and the trash. The notes themselves stay."
	} else {
		c.title = "Combine #" + from + " with #" + to + "?"
		c.about = fmt.Sprintf("There is a tag #%s already, on %s. The %s with #%s will have it too, and nothing tells them apart afterwards.", to, notes(to), notes(from), from)
	}
	s.retagging.Set(c)
}

func (s *state) retagDialog() core.Node {
	return ui.AlertDialog{Open: func() bool { return s.retagging.Get().open }, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			s.retagging.Update(func(c tagChange) tagChange { c.open = false; return c })
		}
	},
		TitleFunc:       func() string { return s.retagging.Get().title },
		DescriptionFunc: func() string { return s.retagging.Get().about },
		Actions: []ui.AlertAction{
			{Text: "Cancel", Variant: ui.ButtonSecondary, Role: core.AlertCancel},
			{TextFunc: func() string { return either(s.retagging.Get().to == "", "Delete", "Combine") }, Variant: ui.ButtonDanger, Role: core.AlertDestructive, TestID: "confirm-retag", OnPress: func() {
				c := s.retagging.GetUntracked()
				s.changeTag(c.from, c.to)
			}},
		}}
}
