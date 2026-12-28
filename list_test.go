package main

import (
	"slices"
	"testing"
	"time"

	"sealnote.local/desktop/internal/vault"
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
	notes := []vault.Note{ago("a", 0), trashed, ago("b", 0), starred, pinned, ago("c", 5), ago("d", 60)}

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
		sectionTrash:       {"/trashed"},
		tagPrefix + "work": {"Pinned/pinned"},
	} {
		if got := show(section); !slices.Equal(got, want) {
			t.Errorf("%s shows %q, want %q", section, got, want)
		}
	}
	c := count(notes)
	if c.notes != 6 || c.starred != 1 || c.trash != 1 || !slices.Equal(c.tags, []tagCount{{"work", 1}}) {
		t.Errorf("counts are %+v", c)
	}
}

func TestCleanTags(t *testing.T) {
	if got := cleanTags([]string{" #Work ", "work", "", "#", "to do"}); !slices.Equal(got, []string{"work", "to do"}) {
		t.Errorf("got %q", got)
	}
}
