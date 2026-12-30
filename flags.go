package main

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

func isArchived(n vault.Note) bool { return n.Archived }
func isReadOnly(n vault.Note) bool { return n.ReadOnly }

// locked says that a note's title and text cannot be changed. Its tags, color and place still can.
func locked(n vault.Note) bool { return n.ReadOnly || !n.Trashed.IsZero() }

// archive puts notes in the archive, or takes them out. An open one stays open.
func (s *state) archive(on bool, ids ...string) { s.flag((*vault.Vault).Archive, on, ids) }

// protect makes notes read-only, or not.
func (s *state) protect(on bool, ids ...string) { s.flag((*vault.Vault).Protect, on, ids) }

func (s *state) flag(set func(*vault.Vault, bool, ...string) error, on bool, ids []string) {
	if s.vault == nil {
		return
	}
	ids = slices.Clone(ids)
	at := -1
	if s.draft != nil {
		at = slices.Index(ids, s.draft.note.ID)
	}
	if at >= 0 {
		if s.flush(); s.saveErr.GetUntracked() != "" {
			return
		}
		if ids[at] = s.draft.note.ID; !s.draft.kept {
			ids = slices.Delete(ids, at, at+1) // still empty
		}
	}
	s.saveErr.Set("")
	if err := set(s.vault, on, ids...); err != nil {
		s.saveErr.Set(explain(err))
	}
	s.refresh()
	s.reopen()
	s.marks.Update(func(i int) int { return i + 1 })
	s.syncIn(syncDelay)
}

// flagItems are the menu items for both.
func (s *state) flagItems(ids func() []string) core.Node {
	archived := func() bool { return every(s.notesOf(ids()), isArchived) }
	readOnly := func() bool { return every(s.notesOf(ids()), isReadOnly) }
	return core.Group{
		core.Dynamic(func(*core.Scope) core.Node {
			text, icon, on := say("Make read-only"), lucide.PencilOff, !readOnly()
			if !on {
				text, icon = say("Allow editing"), lucide.Pencil
			}
			return ui.MenuItem{Text: text, Icon: icon, TestID: "read-only", OnSelect: func() { s.protect(on, ids()...) }}
		}),
		core.Dynamic(func(*core.Scope) core.Node {
			text, icon, on := sayAs("to do", "Archive"), lucide.Archive, !archived()
			if !on {
				text, icon = say("Take out of the archive"), lucide.ArchiveRestore
			}
			return ui.MenuItem{Text: text, Icon: icon, TestID: "archive", OnSelect: func() { s.archive(on, ids()...) }}
		}),
	}
}
