package main

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"sealnote.local/desktop/internal/vault"
)

// The parts of the vault the list can show. A tag's and a color's are a prefix and the name, a notebook's a prefix and the ID.
const (
	sectionNotes   = "notes"
	sectionStarred = "starred"
	sectionTrash   = "trash"
	tagPrefix      = "tag:"
	colorPrefix    = "color:"
	notebookPrefix = "notebook:"
)

func sectionTitle(section string, notebooks []vault.Notebook) string {
	if id, ok := strings.CutPrefix(section, notebookPrefix); ok {
		for _, b := range notebooks {
			if b.ID == id {
				return b.Name
			}
		}
		return ""
	}
	if color, ok := strings.CutPrefix(section, colorPrefix); ok {
		return colorName(color)
	}
	switch section {
	case sectionNotes:
		return "Notes"
	case sectionStarred:
		return "Favorites"
	case sectionTrash:
		return "Trash"
	}
	return "#" + strings.TrimPrefix(section, tagPrefix)
}

func colorName(color string) string {
	if color == "" {
		return "None"
	}
	return strings.ToUpper(color[:1]) + color[1:]
}

// shelved is a notebook with how deep it is in others.
type shelved struct {
	vault.Notebook
	depth int
}

// shelve puts each notebook after the one it is in. One whose own is gone goes to the top.
func shelve(notebooks []vault.Notebook) []shelved {
	in := map[string][]vault.Notebook{}
	for _, b := range notebooks {
		if !slices.ContainsFunc(notebooks, func(p vault.Notebook) bool { return p.ID == b.Parent }) {
			b.Parent = ""
		}
		in[b.Parent] = append(in[b.Parent], b)
	}
	var out []shelved
	var add func(parent string, depth int)
	add = func(parent string, depth int) {
		for _, b := range in[parent] {
			out = append(out, shelved{b, depth})
			add(b.ID, depth+1)
		}
	}
	add("", 0)
	return out
}

// notebookPath names a notebook with those it is in.
func notebookPath(id string, notebooks []vault.Notebook) string {
	for _, b := range notebooks {
		if b.ID == id {
			if above := notebookPath(b.Parent, notebooks); above != "" && b.Parent != id {
				return above + " / " + b.Name
			}
			return b.Name
		}
	}
	return ""
}

func inSection(n vault.Note, section string) bool {
	if !n.Trashed.IsZero() || section == sectionTrash {
		return !n.Trashed.IsZero() && section == sectionTrash
	}
	switch section {
	case sectionNotes:
		return true
	case sectionStarred:
		return n.Starred
	}
	if color, ok := strings.CutPrefix(section, colorPrefix); ok {
		return n.Color == color
	}
	if id, ok := strings.CutPrefix(section, notebookPrefix); ok {
		return slices.Contains(n.Notebooks, id)
	}
	return slices.Contains(n.Tags, strings.TrimPrefix(section, tagPrefix))
}

// row is a note in the list, with the name of the group it starts, if it does.
type row struct {
	note  vault.Note
	group string
}

// rows are the notes of a section in the list's order: the pinned first, then by when they changed.
func rows(notes []vault.Note, section string, now time.Time) []row {
	var out []row
	for _, n := range notes {
		if inSection(n, section) {
			out = append(out, row{note: n})
		}
	}
	if section == sectionTrash {
		slices.SortStableFunc(out, func(a, b row) int { return b.note.Trashed.Compare(a.note.Trashed) })
		return out
	}
	slices.SortStableFunc(out, func(a, b row) int {
		if a.note.Pinned == b.note.Pinned {
			return 0
		}
		if a.note.Pinned {
			return -1
		}
		return 1
	})
	last := ""
	for i := range out {
		if g := group(out[i].note, now); g != last {
			out[i].group, last = g, g
		}
	}
	return out
}

func group(n vault.Note, now time.Time) string {
	if n.Pinned {
		return "Pinned"
	}
	at := n.Updated.In(now.Location())
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case !at.Before(today):
		return "Today"
	case !at.Before(today.AddDate(0, 0, -1)):
		return "Yesterday"
	case !at.Before(today.AddDate(0, 0, -7)):
		return "Last 7 days"
	}
	return at.Format("January 2006")
}

type tagCount struct {
	name  string
	count int
}

// counts is how many notes each section has.
type counts struct {
	notes, starred, trash int
	tags                  []tagCount
	colors, notebooks     map[string]int
}

func (c counts) tagged(name string) int {
	for _, t := range c.tags {
		if t.name == name {
			return t.count
		}
	}
	return 0
}

func count(notes []vault.Note) counts {
	c := counts{colors: map[string]int{}, notebooks: map[string]int{}}
	tags := map[string]int{}
	for _, n := range notes {
		if !n.Trashed.IsZero() {
			c.trash++
			continue
		}
		c.notes++
		if n.Starred {
			c.starred++
		}
		for _, t := range n.Tags {
			tags[t]++
		}
		if n.Color != "" {
			c.colors[n.Color]++
		}
		for _, id := range n.Notebooks {
			c.notebooks[id]++
		}
	}
	for name, n := range tags {
		c.tags = append(c.tags, tagCount{name, n})
	}
	slices.SortFunc(c.tags, func(a, b tagCount) int { return cmp.Compare(a.name, b.name) })
	return c
}

// heading is what the list calls a note: its title, else its first line.
func heading(n vault.Note) string {
	if t := strings.TrimSpace(n.Title); t != "" {
		return t
	}
	if line, _, _ := strings.Cut(strings.TrimSpace(n.Text), "\n"); line != "" {
		return line
	}
	return "Untitled note"
}

// preview is the start of a note's text.
func preview(n vault.Note) string {
	text := []rune(n.Text)
	if len(text) > 200 {
		text = text[:200]
	}
	return strings.Join(strings.Fields(string(text)), " ")
}

func when(at, now time.Time) string {
	at = at.In(now.Location())
	switch {
	case now.Format(time.DateOnly) == at.Format(time.DateOnly):
		return at.Format("15:04")
	case now.Year() == at.Year():
		return at.Format("2 Jan")
	}
	return at.Format("2 Jan 2006")
}

// cleanTags lowercases tags and drops the empty and repeated ones.
func cleanTags(tags []string) []string {
	var out []string
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(t), "#")))
		if t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}
