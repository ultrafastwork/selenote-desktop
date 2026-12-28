package vault

import (
	"cmp"
	"slices"
	"strings"
)

const kindNotebook = "notebook"

// Colors are what a note's Color can be. Notesnook uses the same names.
var Colors = []string{"red", "orange", "yellow", "green", "blue", "purple", "gray"}

// Notebook holds notes and other notebooks. It is stored and synced as a note is, so the server cannot tell the two apart.
type Notebook struct {
	ID, Name string
	Parent   string // the ID of the one it is in, "" at the top
}

// Notebooks returns all notebooks by name.
func (v *Vault) Notebooks() []Notebook {
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []Notebook
	for id, e := range v.notes {
		if e.note.Kind == kindNotebook && !e.note.Deleted {
			out = append(out, Notebook{ID: id, Name: e.note.Title, Parent: e.note.Parent})
		}
	}
	slices.SortFunc(out, func(a, b Notebook) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return out
}

func (v *Vault) AddNotebook(name, parent string) (Notebook, error) {
	n := v.NewNote()
	n.Kind, n.Title, n.Parent = kindNotebook, name, parent
	n, err := v.Save(n)
	return Notebook{ID: n.ID, Name: n.Title, Parent: n.Parent}, err
}

func (v *Vault) RenameNotebook(id, name string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	e := v.notes[id]
	if e == nil || e.note.Deleted {
		return nil
	}
	n := e.note
	n.Title = name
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
