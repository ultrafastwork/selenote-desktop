package vault

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

const (
	kindNotebook = "notebook"
	kindTag      = "tag"
	kindRecovery = "recovery" // see ReplaceRecovery
)

// Colors are what a note's Color can be. Notesnook uses the same names.
var Colors = []string{"red", "orange", "yellow", "green", "blue", "purple", "gray"}

// Notebook holds notes and other notebooks. It is stored and synced as a note is, so the server cannot tell the two apart.
type Notebook struct {
	ID, Name    string
	Description string
	Parent      string    // the ID of the one it is in, "" at the top
	Pinned      bool      // whether it is a shortcut in the sidebar
	Updated     time.Time // when its name or description last changed
}

// Notebooks returns all notebooks by name.
func (v *Vault) Notebooks() []Notebook {
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []Notebook
	for _, e := range v.notes {
		if e.note.Kind == kindNotebook && !e.note.Deleted {
			out = append(out, notebookOf(e.note))
		}
	}
	slices.SortFunc(out, func(a, b Notebook) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return out
}

func notebookOf(n Note) Notebook {
	return Notebook{ID: n.ID, Name: n.Title, Description: n.Text, Parent: n.Parent, Pinned: n.Pinned, Updated: n.Updated}
}

func (v *Vault) AddNotebook(name, description, parent string) (Notebook, error) {
	n := v.NewNote()
	n.Kind, n.Title, n.Text, n.Parent = kindNotebook, name, description, parent
	n, err := v.Save(n)
	return notebookOf(n), err
}

func (v *Vault) EditNotebook(id, name, description string) error {
	return v.changeNotebook(id, func(n *Note) { n.Title, n.Text = name, description })
}

// PinNotebook makes a notebook a shortcut in the sidebar, or an ordinary one again.
func (v *Vault) PinNotebook(id string, pinned bool) error {
	return v.changeNotebook(id, func(n *Note) { n.Pinned = pinned })
}

func (v *Vault) changeNotebook(id string, change func(*Note)) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	e := v.notes[id]
	if e == nil || e.note.Deleted {
		return nil
	}
	n := e.note
	change(&n)
	_, err := v.save(n, false)
	return err
}

// DeleteNotebook removes a notebook and those inside it. Their notes stay.
func (v *Vault) DeleteNotebook(id string) error {
	for _, b := range v.Notebooks() {
		if b.Parent == id && b.ID != id {
			if err := v.DeleteNotebook(b.ID); err != nil {
				return err
			}
		}
	}
	return v.Delete(id)
}

// tagItems are the items that make shortcuts of tags. A tag is only a word in its notes, so its shortcut is an item of its own, with the tag as its title. Two devices can each make one for the same tag.
func (v *Vault) tagItems(name string) (ids, names []string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for id, e := range v.notes {
		if e.note.Kind == kindTag && !e.note.Deleted && (name == "" || e.note.Title == name) {
			ids, names = append(ids, id), append(names, e.note.Title)
		}
	}
	return ids, names
}

// PinnedTags returns the tags that are shortcuts in the sidebar, by name.
func (v *Vault) PinnedTags() []string {
	_, names := v.tagItems("")
	slices.Sort(names)
	return slices.Compact(names)
}

// PinTag makes a tag a shortcut in the sidebar, or an ordinary one again.
func (v *Vault) PinTag(name string, pinned bool) error {
	if name == "" {
		return nil
	}
	ids, _ := v.tagItems(name)
	if pinned {
		if len(ids) > 0 {
			return nil
		}
		n := v.NewNote()
		n.Kind, n.Title, n.Pinned = kindTag, name, true
		_, err := v.Save(n)
		return err
	}
	for _, id := range ids {
		if err := v.Delete(id); err != nil {
			return err
		}
	}
	return nil
}
