package vault

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// NotePrefix and a note's ID are the address of a link to it. An older version of Selenote keeps such a link and does not open it.
const NotePrefix = "selenote-note:"

// In a document's JSON a quote of the text is escaped, so only a link's address looks like this.
const linkStart = `"href":"` + NotePrefix

var noteRef = regexp.MustCompile(linkStart + `([0-9a-f]{32})"`)

// LinkedNote is the ID of the note a link's address names.
func LinkedNote(href string) (id string, ok bool) {
	id, ok = strings.CutPrefix(href, NotePrefix)
	return id, ok && len(id) == 32 && strings.Trim(id, "0123456789abcdef") == ""
}

// MapNotes returns doc with the ID of each note it links to replaced by what to says.
func MapNotes(doc string, to func(id string) string) string {
	return noteRef.ReplaceAllStringFunc(doc, func(ref string) string {
		return linkStart + to(ref[len(linkStart):len(ref)-1]) + `"`
	})
}

// LinksTo returns the notes that link to the note id names, the last changed first. It leaves out that note itself and those in the trash.
func (v *Vault) LinksTo(id string) []Note {
	ref := linkStart + id + `"`
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []Note
	for from, e := range v.notes {
		if from != id && e.note.Kind == "" && !e.note.Deleted && e.note.Trashed.IsZero() && strings.Contains(e.note.Doc, ref) {
			out = append(out, v.whole(e.note))
		}
	}
	slices.SortFunc(out, func(a, b Note) int { return cmp.Or(b.Updated.Compare(a.Updated), cmp.Compare(a.ID, b.ID)) })
	return out
}
