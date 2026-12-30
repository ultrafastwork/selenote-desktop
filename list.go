package main

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// The parts of the vault the list can show. A tag's and a color's are a prefix and the name, a notebook's a prefix and the ID.
const (
	sectionNotes     = "notes"
	sectionStarred   = "starred"
	sectionArchive   = "archive"
	sectionTrash     = "trash"
	sectionReminders = "reminders"
	tagPrefix        = "tag:"
	colorPrefix      = "color:"
	notebookPrefix   = "notebook:"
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
	switch section {

	case sectionNotes:
		return say("Notes")
	case sectionStarred:
		return say("Favorites")
	case sectionReminders:
		return say("Reminders")
	case sectionArchive:
		return say("Archive")
	case sectionTrash:
		return say("Trash")
	}
	return "#" + strings.TrimPrefix(section, tagPrefix)
}

func colorName(color string) string {
	if color == "" {
		return say("None")
	}
	return say(strings.ToUpper(color[:1]) + color[1:])
}

// shelved is a notebook with how deep it is in others.
type shelved struct {
	vault.Notebook
	depth int
}

// shelve puts each notebook after the one it is in. One whose own is gone goes to the top, as does the first of those that are in each other.
func shelve(notebooks []vault.Notebook) []shelved {
	in := map[string][]vault.Notebook{}
	for _, b := range notebooks {
		if !slices.ContainsFunc(notebooks, func(p vault.Notebook) bool { return p.ID == b.Parent }) {
			b.Parent = ""
		}
		in[b.Parent] = append(in[b.Parent], b)
	}
	var out []shelved
	put := map[string]bool{}
	var add func(b vault.Notebook, depth int)
	add = func(b vault.Notebook, depth int) {
		if put[b.ID] {
			return
		}
		put[b.ID] = true
		out = append(out, shelved{b, depth})
		for _, c := range in[b.ID] {
			add(c, depth+1)
		}
	}
	for _, b := range in[""] {
		add(b, 0)
	}
	for _, b := range notebooks {
		add(b, 0)
	}
	return out
}

// notebookPath names a notebook with those it is in.
func notebookPath(id string, notebooks []vault.Notebook) string {
	var names []string
	for _, b := range trail(id, notebooks) {
		names = append(names, b.Name)
	}
	return strings.Join(names, " / ")
}

// trail is a notebook after those it is in, the outermost first. Two that are in each other end it.
func trail(id string, notebooks []vault.Notebook) []vault.Notebook {
	var out []vault.Notebook
	for len(out) < len(notebooks) {
		b := notebookByID(id, notebooks)
		if b.ID == "" {
			break
		}
		out = append(out, b)
		id = b.Parent
	}
	slices.Reverse(out)
	return out
}

// notebookByID is an empty notebook if there is none.
func notebookByID(id string, notebooks []vault.Notebook) vault.Notebook {
	for _, b := range notebooks {
		if b.ID == id {
			return b
		}
	}
	return vault.Notebook{}
}

func inSection(n vault.Note, section string) bool {
	if !n.Trashed.IsZero() || section == sectionTrash {
		return !n.Trashed.IsZero() && section == sectionTrash
	}
	if section == sectionReminders {
		return !n.Reminder.IsZero() // archived or not: it rings all the same
	}
	if n.Archived || section == sectionArchive { // out of the way of all other sections
		return n.Archived && section == sectionArchive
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
	if section == sectionReminders {
		slices.SortStableFunc(out, func(a, b row) int {
			return reminderTime(a.note.Reminder, now).Compare(reminderTime(b.note.Reminder, now))
		})
		last := ""
		for i := range out {
			if g := either(out[i].note.Reminder.Due(now).IsZero(), say("Upcoming"), say("Due")); g != last {
				out[i].group, last = g, g
			}
		}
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
		return say("Pinned")
	}
	at := n.Updated.In(now.Location())
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case !at.Before(today):
		return say("Today")
	case !at.Before(today.AddDate(0, 0, -1)):
		return say("Yesterday")
	case !at.Before(today.AddDate(0, 0, -7)):
		return say("Last 7 days")
	}
	return dated(at, "January 2006")
}

type tagCount struct {
	name  string
	count int
}

// counts is how many notes each section has.
type counts struct {
	notes, starred, archived, trash, reminders, locked int
	tags                                               []tagCount
	colors, notebooks                                  map[string]int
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
		if underLock(n) {
			c.locked++
		}
		if !n.Trashed.IsZero() {
			c.trash++
			continue
		}
		if !n.Reminder.IsZero() {
			c.reminders++
		}
		if n.Archived {
			c.archived++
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
	return say("Untitled note")
}

// preview is the start of a note's text.
func preview(n vault.Note) string {
	text := []rune(n.Text)
	if len(text) > 200 {
		text = text[:200]
	}
	return strings.Join(strings.Fields(string(text)), " ")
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

// orders are how the notebooks and tags of the sidebar can be sorted.
var orders = []struct{ name, label string }{{"", later("A to Z")}, {"desc", later("Z to A")}, {"count", later("Most notes first")}}

// inOrder compares two names with their numbers of notes in one of orders.
func inOrder(order, a, b string, na, nb int) int {
	byName := cmp.Or(cmp.Compare(strings.ToLower(a), strings.ToLower(b)), cmp.Compare(a, b))
	switch order {
	case "desc":
		return -byName
	case "count":
		return cmp.Or(cmp.Compare(nb, na), byName)
	}
	return byName
}

func matches(name, filter string) bool {
	return strings.Contains(strings.ToLower(name), strings.ToLower(strings.TrimSpace(filter)))
}

// branch is a notebook the sidebar shows, whether it has others inside, and whether those are hidden.
type branch struct {
	shelved
	parent, folded bool
}

// branches are the notebooks the sidebar shows, in order. A filter shows those it matches with the ones they are in, folded or not.
func branches(notebooks []vault.Notebook, notes map[string]int, folded map[string]bool, filter, order string) []branch {
	sorted := slices.Clone(notebooks)
	slices.SortStableFunc(sorted, func(a, b vault.Notebook) int { return inOrder(order, a.Name, b.Name, notes[a.ID], notes[b.ID]) })
	filtered := strings.TrimSpace(filter) != ""
	if filtered {
		above := map[string]string{}
		for _, b := range sorted {
			above[b.ID] = b.Parent
		}
		keep := map[string]bool{}
		for _, b := range sorted {
			if matches(b.Name, filter) {
				for id := b.ID; id != "" && !keep[id]; id = above[id] {
					keep[id] = true
				}
			}
		}
		sorted = slices.DeleteFunc(sorted, func(b vault.Notebook) bool { return !keep[b.ID] })
	}
	all := shelve(sorted)
	var out []branch
	hidden := -1 // how deep the folded notebook is that the next ones may be in
	for i, b := range all {
		if hidden >= 0 && b.depth > hidden {
			continue
		}
		hidden = -1
		row := branch{shelved: b, parent: i+1 < len(all) && all[i+1].depth > b.depth}
		if row.parent && folded[b.ID] && !filtered {
			row.folded, hidden = true, b.depth
		}
		out = append(out, row)
	}
	return out
}

func tagsBy(tags []tagCount, filter, order string) []tagCount {
	out := slices.DeleteFunc(slices.Clone(tags), func(t tagCount) bool { return !matches(t.name, filter) })
	slices.SortStableFunc(out, func(a, b tagCount) int { return inOrder(order, a.name, b.name, a.count, b.count) })
	return out
}
