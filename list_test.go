package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

func TestRows(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	ago := func(title string, days int) vault.Note {
		return vault.Note{ID: title, Title: title, Updated: now.AddDate(0, 0, -days)}
	}
	pinned, starred, trashed := ago("pinned", 3), ago("starred", 1), ago("trashed", 0)
	pinned.Pinned, pinned.Tags = true, []string{"work"}
	starred.Starred = true
	trashed.Trashed, trashed.Starred, trashed.Tags = now, true, []string{"work"}
	archived := ago("archived", 0)
	archived.Archived, archived.Starred, archived.Pinned, archived.Tags = true, true, true, []string{"work", "past"}
	notes := []vault.Note{ago("a", 0), trashed, archived, ago("b", 0), starred, pinned, ago("c", 5), ago("d", 60)}

	show := func(section string) []string {
		var out []string
		for _, r := range rows(notes, section, now) {
			out = append(out, r.group+"/"+r.note.ID)
		}
		return out
	}
	for section, want := range map[string][]string{
		sectionNotes:       {"Pinned/pinned", "Today/a", "/b", "Yesterday/starred", "Last 7 days/c", "October 2026/d"},
		sectionStarred:     {"Yesterday/starred"},
		sectionArchive:     {"Pinned/archived"},
		sectionTrash:       {"/trashed"},
		tagPrefix + "work": {"Pinned/pinned"},
	} {
		if got := show(section); !slices.Equal(got, want) {
			t.Errorf("%s shows %q, want %q", section, got, want)
		}
	}
	c := count(notes)
	if c.notes != 6 || c.starred != 1 || c.archived != 1 || c.trash != 1 || !slices.Equal(c.tags, []tagCount{{"work", 1}}) {
		t.Errorf("counts are %+v", c)
	}
}

func TestCleanTags(t *testing.T) {
	if got := cleanTags([]string{" #Work ", "work", "", "#", "to do"}); !slices.Equal(got, []string{"work", "to do"}) {
		t.Errorf("got %q", got)
	}
}

func TestBranches(t *testing.T) {
	notebooks := []vault.Notebook{{ID: "a", Name: "alpha"}, {ID: "b", Name: "Beta"}, {ID: "b1", Name: "inner", Parent: "b"}, {ID: "b2", Name: "deep", Parent: "b1"}, {ID: "c", Name: "gamma", Parent: "gone"}}
	notes := map[string]int{"c": 3, "b": 1}
	var loop []string
	for _, b := range shelve([]vault.Notebook{{ID: "x", Parent: "y"}, {ID: "y", Parent: "x"}, {ID: "in", Parent: "y"}, {ID: "self", Parent: "self"}}) {
		loop = append(loop, strings.Repeat(">", b.depth)+b.ID)
	}
	if got := strings.Join(loop, " "); got != "x >y >>in self" {
		t.Errorf("notebooks in each other show as %q", got)
	}
	for _, c := range []struct {
		name, filter, order string
		folded              []string
		want                string
	}{
		{"all", "", "", nil, "a b+ b1+ b2 c"},
		{"folded", "", "", []string{"b", "a"}, "a b- c"},
		{"inner folded", "", "", []string{"b1"}, "a b+ b1- c"},
		{"filter looks inside", "DEEP", "", []string{"b"}, "b+ b1+ b2"},
		{"filter hides children", "beta", "", nil, "b"},
		{"no match", "zeta", "", nil, ""},
		{"Z to A", "", "desc", nil, "c b+ b1+ b2 a"},
		{"most notes", "", "count", nil, "c b+ b1+ b2 a"},
	} {
		folded := map[string]bool{}
		for _, id := range c.folded {
			folded[id] = true
		}
		var got []string
		for _, b := range branches(notebooks, notes, folded, c.filter, c.order) {
			s := b.ID
			if b.folded {
				s += "-"
			} else if b.parent {
				s += "+"
			}
			got = append(got, s)
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %q, want %q", c.name, s, c.want)
		}
	}
}
