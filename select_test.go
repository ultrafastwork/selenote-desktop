package main

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

var (
	ctrl  = core.Modifiers{Control: true}
	shift = core.Modifiers{Shift: true}
)

func inList(title string) string { return "id:notes >> text:" + title }

// fruit is a vault whose list shows Apples, Pears, Plums and Figs, each saying "About" and its title.
func fruit(t *testing.T, notebooks ...string) (*nsgotest.App, string) {
	return openVault(t, func(v *vault.Vault) {
		var in []string
		for _, name := range notebooks {
			b, err := v.AddNotebook(name, "", "")
			if err != nil {
				t.Fatal(err)
			}
			in = append(in, b.ID)
		}
		for _, title := range []string{"Figs", "Plums", "Pears", "Apples"} {
			n := v.NewNote()
			n.Title, n.Text, n.Doc, n.Notebooks = title, "About "+title, paragraph("About "+title), in
			save(t, v, n)
			time.Sleep(2 * time.Millisecond) // the list goes by when they changed
		}
	})
}

func selectedIs(t *testing.T, app *nsgotest.App, when, want string) {
	t.Helper()
	got := ""
	if app.Exists("id:selected") {
		got = app.Find("id:selected").Text
	}
	if got != want {
		t.Errorf("%s: the bar says %q, want %q", when, got, want)
	}
}

// whole fails if a note lost its text.
func whole(t *testing.T, v *vault.Vault) map[string]vault.Note {
	t.Helper()
	out := map[string]vault.Note{}
	for _, n := range v.Notes("") {
		out[n.Title] = n
		if n.Text != "About "+n.Title || !same(t, n.Doc, paragraph("About "+n.Title)) {
			t.Errorf("%s says %q", n.Title, n.Text)
		}
	}
	return out
}

func TestSelectSeveral(t *testing.T) {
	app, path := fruit(t)
	app.Press(inList("Apples"))
	app.WaitFor("id:editor", patience)
	selectedIs(t, app, "one note", "")
	app.PressWith(inList("Plums"), shift)
	selectedIs(t, app, "a range", "3 selected")
	app.PressWith(inList("Pears"), ctrl)
	selectedIs(t, app, "one left out", "2 selected")
	if got := app.Find("id:title").Text; got != "Apples" {
		t.Errorf("selecting opened %q", got)
	}

	// What is typed is saved meanwhile, and leaves the selection.
	app.Type("id:title", "!")
	app.Advance(time.Second)
	selectedIs(t, app, "after a save", "2 selected")
	app.Clear("id:title")
	app.Type("id:title", "Apples")
	app.Advance(time.Second)

	app.Press("id:selection-menu")
	app.WaitFor("id:menu-pin", patience)
	app.Press("id:menu-pin")
	app.Advance(time.Second)
	app.Press("id:selection-menu")
	app.Press("id:menu-color")
	app.WaitFor("id:color-green", patience)
	app.Press("id:color-green")
	app.Advance(time.Second)
	app.RightClick(inList("Plums"))
	app.Press("id:menu-tags")
	app.WaitFor("id:in-new-tag", patience)
	app.Press("id:in-new-tag")
	app.WaitFor("id:tag-name", patience)
	app.Advance(time.Second)
	app.Type("id:tag-name", "#Sweet, ripe")
	app.Press("id:save-tag")
	app.WaitForGone("id:tag-name", patience)
	app.Advance(time.Second)
	selectedIs(t, app, "after the changes", "2 selected")

	app.Press("id:deselect")
	selectedIs(t, app, "cleared", "")
	if got := app.Find("id:title").Text; got != "Apples" {
		t.Errorf("clearing opened %q", got)
	}
	v := reopen(t, app, path)
	for title, n := range whole(t, v) {
		in := title == "Apples" || title == "Plums"
		if n.Pinned != in || (n.Color == "green") != in || slices.Equal(n.Tags, []string{"sweet", "ripe"}) != in {
			t.Errorf("%s has pin %v, color %q, tags %q", title, n.Pinned, n.Color, n.Tags)
		}
	}
}

// TestSelectOutOfSight: a selected note that the list stops showing is left alone.
func TestSelectOutOfSight(t *testing.T) {
	app, path := fruit(t)
	app.Press(inList("Apples"))
	app.WaitFor("id:editor", patience)
	app.PressWith(inList("Figs"), shift)
	selectedIs(t, app, "all", "4 selected")
	app.Type("id:search", "p") // all but the figs
	selectedIs(t, app, "a search", "3 selected")
	app.Press("id:trash-selected")
	app.Clear("id:search")
	app.Advance(time.Second)
	if !app.Exists(inList("Figs")) || app.Exists(inList("Pears")) {
		t.Fatalf("the list shows %q", app.Texts())
	}
	if app.Exists("id:tab") {
		t.Error("a note in the trash is still open")
	}

	app.Press("id:go-trash")
	app.Press(inList("Apples"))
	app.PressWith(inList("Pears"), ctrl)
	app.PressWith(inList("Plums"), ctrl)
	selectedIs(t, app, "the trash", "3 selected")
	app.PressWith(inList("Plums"), ctrl)
	app.Press("id:restore-selected")
	app.Advance(time.Second)
	selectedIs(t, app, "restored", "")
	app.Press("id:go-notes")
	app.PressWith(inList("Apples"), ctrl)
	app.PressWith(inList("Pears"), ctrl)
	app.Press("id:go-starred")
	selectedIs(t, app, "another section", "")

	app.Press("id:go-trash")
	app.Press(inList("Plums"))
	app.Advance(time.Second)
	v := reopen(t, app, path)
	for title, n := range whole(t, v) {
		if n.Trashed.IsZero() == (title == "Plums") {
			t.Errorf("%s: in the trash since %v", title, n.Trashed)
		}
	}
}

func TestSelectByKeysAndErase(t *testing.T) {
	app, path := fruit(t)
	app.Press(inList("Apples"))
	app.WaitFor("id:editor", patience)
	app.Key("shift+down")
	selectedIs(t, app, "Shift and an arrow", "2 selected")
	app.Key("mod+a")
	selectedIs(t, app, "Ctrl+A", "4 selected")
	app.Key("escape")
	selectedIs(t, app, "Escape", "")
	app.Key("mod+a")
	app.PressWith(inList("Figs"), ctrl)
	app.Press("id:trash-selected")
	app.Press("id:go-trash")
	app.Press(inList("Pears"))
	app.PressWith(inList("Plums"), ctrl)
	app.Press("id:erase-selected")
	app.Advance(time.Second)
	if !hasText(app, "Delete 2 notes forever?") {
		t.Errorf("the question is not there: %q", app.Texts())
	}
	app.Press("id:confirm-delete")
	app.WaitForGone("id:confirm-delete", patience)
	v := reopen(t, app, path)
	left := whole(t, v)
	if len(left) != 2 || left["Figs"].ID == "" || left["Apples"].Trashed.IsZero() {
		t.Errorf("%d notes are left", len(left))
	}
}

// TestMenuKeepsItsNotes takes a note out of the notebook shown, by its menu. The menu closes with the note's row; if it ever stays, the next choice must not be about the note that took the row.
func TestMenuKeepsItsNotes(t *testing.T) {
	app, path := fruit(t, "One", "Two")
	app.Press("id:tab-notebooks")
	app.Press("id:notebook >> nth=0")
	app.RightClick(inList("Apples"))
	app.Press("id:menu-notebooks")
	app.WaitFor("id:in-notebook >> nth=0", patience)
	app.Press("id:in-notebook >> nth=0")
	app.Advance(time.Second)
	if len(app.Query("id:in-notebook")) > 0 {
		app.Press("id:in-notebook >> nth=1")
		app.Advance(time.Second)
		app.Key("escape")
		app.Key("escape")
	}
	app.Advance(time.Second)
	v := reopen(t, app, path)
	for title, n := range whole(t, v) {
		if title == "Apples" && len(n.Notebooks) != 1 && len(n.Notebooks) != 0 || title != "Apples" && len(n.Notebooks) != 2 {
			t.Errorf("%s is in %d notebooks", title, len(n.Notebooks))
		}
	}
}

func TestDuplicateNotes(t *testing.T) {
	app, path := fruit(t)
	app.Press(inList("Apples"))
	app.WaitFor("id:editor", patience)
	app.Type("id:title", "Green ") // not saved yet
	title := app.Find("id:title").Text
	app.Press("id:note-menu")
	app.WaitFor("id:duplicate", patience)
	app.Press("id:duplicate")
	app.Advance(time.Second)
	if got := app.Find("id:title").Text; got != title+" (copy)" || len(app.Query("id:tab")) != 2 {
		t.Errorf("%q is open, in %d tabs", got, len(app.Query("id:tab")))
	}
	app.Press("id:rich-editor-content")
	app.Type(textbox, "Changed. ")
	app.Advance(time.Second)

	app.Press(inList("Figs"))
	app.PressWith(inList("Pears"), ctrl)
	app.RightClick(inList("Pears"))
	app.WaitFor("id:duplicate", patience)
	app.Press("id:duplicate")
	app.Advance(time.Second)
	if got := app.Find("id:title").Text; got != "Figs" {
		t.Errorf("copying several opened %q", got)
	}
	v := reopen(t, app, path)
	got := map[string]string{}
	for _, n := range v.Notes("") {
		got[n.Title] = n.Text
	}
	if len(got) != 7 || got[title] != "About Apples" || got["Figs (copy)"] != "About Figs" || got["Pears (copy)"] != "About Pears" || len(got[title+" (copy)"]) != len("About ApplesChanged. ") {
		t.Errorf("the vault has %q", got)
	}
}

// TestKeysFollowTheSelection: with several notes selected, keys must not reach the open note, where the caret was.
func TestKeysFollowTheSelection(t *testing.T) {
	app, path := fruit(t)
	app.Press(inList("Apples"))
	app.WaitFor("id:editor", patience)
	app.Press("id:rich-editor-content")
	app.PressWith(inList("Pears"), ctrl)
	selectedIs(t, app, "Ctrl and a press", "2 selected")
	app.Key("delete")
	app.Key("backspace")
	app.Key("mod+a")
	app.Advance(time.Second)
	selectedIs(t, app, "Ctrl+A", "4 selected")

	// Escape closes a menu first, and only then the selection.
	for _, open := range []func(){func() { app.Press("id:selection-menu") }, func() { app.RightClick(inList("Pears")) }} {
		open()
		app.WaitFor("id:menu-pin", patience)
		app.Advance(time.Second)
		app.Key("escape")
		app.WaitForGone("id:menu-pin", patience)
		app.Advance(time.Second)
		selectedIs(t, app, "Escape in a menu", "4 selected")
	}
	app.Key("escape")
	selectedIs(t, app, "Escape after the menu", "")

	// The same from the title and the search, with one note.
	for _, from := range []string{"id:title", "id:search"} {
		app.Focus(from)
		app.Press(inList("Figs"))
		app.Key("delete")
		app.Key("shift+up")
		app.Advance(time.Second)
		selectedIs(t, app, from, "2 selected")
	}
	whole(t, reopen(t, app, path))
}
