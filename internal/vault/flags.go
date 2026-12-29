package vault

import "errors"

// Whether a note is archived or read-only is kept in items beside it, not in it: version 0.1.1 drops the fields of a note that it does not know as it saves one, and keeps items of kinds it does not know. An item's Parent is the note, and Pinned says that it is so.
const (
	kindArchived = "archived"
	kindReadOnly = "readonly"
)

type flag struct{ kind, note string }

func isFlag(n Note) bool { return n.Kind == kindArchived || n.Kind == kindReadOnly }

// hold keeps e in memory. The caller holds mu, and has written it.
func (v *Vault) hold(e *entry) {
	if isFlag(e.note) {
		v.flags = nil
	}
	v.notes[e.note.ID] = e
}

// flagItems are the items about a note, by ID. Two devices can each make one for the same note. The caller holds mu.
func (v *Vault) flagItems(kind, note string) []string {
	if v.flags == nil {
		v.flags = map[flag][]string{}
		for id, e := range v.notes {
			if isFlag(e.note) && !e.note.Deleted {
				f := flag{e.note.Kind, e.note.Parent}
				v.flags[f] = append(v.flags[f], id)
			}
		}
	}
	return v.flags[flag{kind, note}]
}

func (v *Vault) flagged(kind, note string) bool {
	for _, id := range v.flagItems(kind, note) {
		if v.notes[id].note.Pinned {
			return true
		}
	}
	return false
}

// whole returns n with what is kept beside it. The caller holds mu.
func (v *Vault) whole(n Note) Note {
	n.Archived, n.ReadOnly = v.flagged(kindArchived, n.ID), v.flagged(kindReadOnly, n.ID)
	return n
}

// Archive puts notes in the archive, or takes them out.
func (v *Vault) Archive(on bool, notes ...string) error { return v.setFlag(kindArchived, on, notes) }

// Protect makes notes read-only, or not. It is up to the app to refuse changes.
func (v *Vault) Protect(on bool, notes ...string) error { return v.setFlag(kindReadOnly, on, notes) }

func (v *Vault) setFlag(kind string, on bool, notes []string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, note := range notes {
		if v.flagged(kind, note) == on {
			continue
		}
		items := v.flagItems(kind, note)
		if len(items) == 0 {
			if e := v.notes[note]; e == nil || e.note.Deleted || e.note.Kind != "" {
				continue
			}
			if _, err := v.save(v.newFlag(kind, note), false); err != nil {
				return err
			}
			continue
		}
		for _, id := range items {
			n := v.notes[id].note
			n.Pinned = on
			if _, err := v.save(n, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func (v *Vault) newFlag(kind, note string) Note {
	n := v.NewNote()
	n.Kind, n.Parent, n.Pinned = kind, note, true
	return n
}

// newFlags are the items that a new note needs.
func (v *Vault) newFlags(n Note) (out []Note) {
	if n.Archived {
		out = append(out, v.newFlag(kindArchived, n.ID))
	}
	if n.ReadOnly {
		out = append(out, v.newFlag(kindReadOnly, n.ID))
	}
	return out
}

// dropFlags removes the items about a note that is gone.
func (v *Vault) dropFlags(note string) error {
	var errs []error
	for _, kind := range []string{kindArchived, kindReadOnly} {
		for _, id := range v.flagItems(kind, note) {
			n := v.notes[id].note
			_, err := v.save(Note{ID: id, Kind: kind, Created: n.Created, Deleted: true, gen: n.gen}, false)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
