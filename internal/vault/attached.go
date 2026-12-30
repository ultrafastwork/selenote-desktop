package vault

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
)

// Attachment is a picture or a file that notes have.
type Attachment struct {
	ID, Name string
	Picture  bool
	Locked   bool   // a closed lock keeps its name
	Size     int    // about how large it is, -1 for one that is not on this device
	Notes    []Note // those that have it, the last changed first
}

// Attachments returns what all notes have, also those in the archive and the trash, by name. What only an earlier version of a note has is left out.
func (v *Vault) Attachments() ([]Attachment, error) {
	sizes, err := v.fileSizes()
	if err != nil {
		return nil, err
	}
	v.mu.Lock()
	var notes []Note
	files := map[string][]string{}
	for id, e := range v.notes {
		if len(e.files) > 0 && e.note.Kind == "" && !e.note.Deleted {
			notes = append(notes, v.whole(e.note))
			files[id] = e.files
		}
	}
	v.mu.Unlock()
	slices.SortFunc(notes, func(a, b Note) int { return cmp.Or(b.Updated.Compare(a.Updated), cmp.Compare(a.ID, b.ID)) })

	found := map[string]*Attachment{}
	for _, n := range notes {
		for _, id := range files[n.ID] {
			a := found[id]
			if a == nil {
				a = &Attachment{ID: id, Size: -1}
				if size, ok := sizes[id]; ok {
					a.Size = size
				}
				found[id] = a
			}
			if len(a.Notes) == 0 || a.Notes[len(a.Notes)-1].ID != n.ID { // a note can have it twice
				a.Notes = append(a.Notes, n)
			}
		}
		if n.Locked != "" {
			v.mu.Lock()
			open, err := v.reveal(n)
			v.mu.Unlock()
			if err != nil {
				for _, id := range files[n.ID] {
					found[id].Locked = found[id].Name == ""
				}
				continue
			}
			n = open
		}
		var doc docNode
		if json.Unmarshal([]byte(n.Doc), &doc) == nil {
			doc.name(found)
		}
	}
	out := make([]Attachment, 0, len(found))
	for _, a := range found {
		out = append(out, *a)
	}
	slices.SortFunc(out, func(a, b Attachment) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

func (v *Vault) fileSizes() (map[string]int, error) {
	rows, err := v.db.Query(`SELECT id, length(blob) FROM files`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var size int
		if err := rows.Scan(&id, &size); err != nil {
			return nil, err
		}
		out[id] = size
	}
	return out, rows.Err()
}

// docNode is what names an attachment in a document.
type docNode struct {
	Attrs struct {
		Src any `json:"src"`
		Alt any `json:"alt"`
	} `json:"attrs"`
	Content []docNode `json:"content"`
}

// name gives the attachments in the node their names, where they have none yet.
func (d docNode) name(found map[string]*Attachment) {
	src, _ := d.Attrs.Src.(string)
	id, picture := strings.CutPrefix(src, ImagePrefix)
	if !picture {
		id = strings.TrimPrefix(src, FilePrefix)
	}
	if a := found[id]; a != nil {
		name, _ := d.Attrs.Alt.(string)
		a.Name, a.Picture = cmp.Or(a.Name, name), a.Picture || picture
	}
	for _, c := range d.Content {
		c.name(found)
	}
}
