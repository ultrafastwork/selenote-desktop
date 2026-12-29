package vault

import (
	"database/sql"
	"slices"
)

// Tagged is how many notes have a tag, those in the archive and the trash too.
func (v *Vault) Tagged(name string) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	count := 0
	for _, e := range v.notes {
		if e.note.Kind == "" && !e.note.Deleted && slices.Contains(e.note.Tags, name) {
			count++
		}
	}
	return count
}

// RenameTag gives a tag another name in all notes, and so joins it with a tag that has that name. The archive and the trash count too, or a note from there would bring the old name back. Either all notes change or none.
func (v *Vault) RenameTag(from, to string) error {
	if from == "" || to == "" || from == to {
		return nil
	}
	return v.changeTag(from, to)
}

// DeleteTag takes a tag off all notes, which stay.
func (v *Vault) DeleteTag(name string) error {
	if name == "" {
		return nil
	}
	return v.changeTag(name, "")
}

// changeTag puts to in the place of from, or nothing for "", in the notes and among the shortcuts.
func (v *Vault) changeTag(from, to string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	pinned := false // whether to is a shortcut already
	for _, e := range v.notes {
		pinned = pinned || e.note.Kind == kindTag && !e.note.Deleted && e.note.Title == to
	}
	var next []*entry
	for _, old := range v.notes {
		n := old.note
		switch {
		case n.Deleted:
			continue
		case n.Kind == "" && slices.Contains(n.Tags, from):
			n.Tags = Retag(n.Tags, from, to)
		case n.Kind == kindTag && n.Title == from:
			if to == "" || pinned {
				n = Note{ID: n.ID, Kind: kindTag, Created: n.Created, Updated: v.now().UTC(), Deleted: true, gen: n.gen}
			} else {
				n.Title, n.Updated = to, v.now().UTC()
			}
		default:
			continue
		}
		e := &entry{base: old.base, edits: old.edits + 1}
		e.set(n)
		next = append(next, e)
	}
	err := inTx(v.db, func(tx *sql.Tx) error {
		for _, e := range next {
			if err := v.put(tx, e); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, e := range next {
		v.hold(e)
	}
	return nil
}

// Retag returns tags with to in the place of from, once, or without from for "".
func Retag(tags []string, from, to string) []string {
	var out []string
	for _, t := range tags {
		if t == from {
			t = to
		}
		if t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}
