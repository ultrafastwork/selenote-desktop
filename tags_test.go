package main

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// TestTagMenu renames, combines and deletes tags in the sidebar, with a note open that has one.
func TestTagMenu(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		for title, tags := range map[string][]string{"Bread": {"food", "warm"}, "Soup": {"meal", "food"}, "Bicycle": {"bike"}} {
			n := v.NewNote()
			n.Title, n.Tags = title, tags
			save(t, v, n)
		}
		n := v.NewNote()
		n.Title, n.Tags, n.Trashed = "Gone", []string{"cold"}, time.Now()
		save(t, v, n)
	})
	menu := func(tag, item string) {
		t.Helper()
		app.RightClick("id:go-tag:" + tag)
		app.WaitFor("id:"+item, patience)
		app.Advance(time.Second)
		app.Press("id:" + item)
		app.Advance(time.Second)
	}
	rename := func(tag, to string) {
		t.Helper()
		menu(tag, "rename-tag")
		app.WaitFor("id:tag-new-name", patience)
		app.Clear("id:tag-new-name")
		app.Type("id:tag-new-name", to)
		app.Press("id:save-tag-name")
		app.Advance(time.Second)
	}
	tags := func(want ...string) {
		t.Helper()
		var got []string
		for _, name := range []string{"bike", "bikes", "cold", "food", "meal", "warm"} {
			if app.Exists("id:go-tag:" + name) {
				got = append(got, name)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("the sidebar has the tags %q, want %q", got, want)
		}
	}
	app.Press("id:tab-tags")
	app.Press("id:go-tag:bike")
	app.Press("id:notes >> text:Bicycle")
	app.WaitFor("id:editor", patience)
	app.Type("id:title", "!") // not saved yet
	rename("bike", " #Bikes ")
	tags("bikes", "food", "meal", "warm")
	if app.Find("id:section").Text != "#bikes" || !app.Exists("id:tags >> text:bikes") || hasText(app, "bike") {
		t.Fatalf("after the rename the app shows %q", app.Texts())
	}
	rename("bikes", "a, b")
	if !app.Exists("id:problem") {
		t.Error("a name with a comma was taken")
	}
	app.Clear("id:tag-new-name")
	app.Type("id:tag-new-name", "cold") // a tag that only a note in the trash has
	app.Press("id:save-tag-name")
	app.WaitFor("id:confirm-question", patience)
	app.Key("escape")
	app.WaitForGone("id:confirm-question", patience)
	tags("bikes", "food", "meal", "warm")

	rename("food", "meal")
	app.WaitFor("id:confirm-question", patience)
	app.Advance(time.Second)
	app.Screenshot("combine-tags")
	tags("bikes", "food", "meal", "warm")
	app.Press("id:confirm-question")
	app.WaitForGone("id:confirm-question", patience)
	tags("bikes", "meal", "warm")

	menu("bikes", "delete-tag")
	app.WaitFor("id:confirm-question", patience)
	app.Advance(time.Second)
	app.Press("id:confirm-question")
	app.WaitForGone("id:confirm-question", patience)
	app.Advance(time.Second)
	tags("meal", "warm")
	if app.Find("id:section").Text != "Notes" || app.Exists("id:tags >> text:bikes") {
		t.Errorf("after deleting the tag, the app shows %q", app.Texts())
	}
	hasTags(t, app, path, map[string][]string{"Bread": {"meal", "warm"}, "Soup": {"meal"}, "Bicycle!": nil, "Gone": {"cold"}})
}

// hasTags locks the app and looks at the tags the vault kept.
func hasTags(t *testing.T, app *nsgotest.App, path string, want map[string][]string) {
	t.Helper()
	all := reopen(t, app, path).Notes("")
	if len(all) != len(want) {
		t.Errorf("there are %d notes", len(all))
	}
	for _, n := range all {
		if tags, ok := want[n.Title]; !ok || !slices.Equal(n.Tags, tags) {
			t.Errorf("%s has the tags %q", n.Title, n.Tags)
		}
	}
}
