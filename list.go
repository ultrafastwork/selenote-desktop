package main

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"sealnote.local/desktop/internal/vault"
)

// The parts of the vault the list can show. A tag's is tagPrefix and its name.
const (
	sectionNotes   = "notes"
	sectionStarred = "starred"
	sectionTrash   = "trash"
	tagPrefix      = "tag:"
)

func sectionTitle(section string) string {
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
}

func count(notes []vault.Note) counts {
	var c counts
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
