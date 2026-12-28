package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"sealnote.local/desktop/internal/vault"
)

// names are the first texts in the rows with an ID.
func names(app *nsgotest.App, id string) []string {
	var first func(v *nsgotest.View) string
	first = func(v *nsgotest.View) string {
		if v.Text != "" {
			return v.Text
		}
		for _, c := range v.Children {
			if s := first(c); s != "" {
				return s
			}
		}
		return ""
	}
	var out []string
	for _, v := range app.Query("id:" + id) {
		out = append(out, first(v))
	}
	return out
}

func TestSidebar(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		add := func(name, parent string) string {
			b, err := v.AddNotebook(name, "", parent)
			if err != nil {
				t.Fatal(err)
			}
			return b.ID
		}
		work := add("Work", "")
		add("Clients", work)
		home := add("Home", "")
		for _, title := range []string{"Bread", "Soup"} {
			n := v.NewNote()
			n.Title, n.Notebooks, n.Tags = title, []string{home}, []string{"food"}
			save(t, v, n)
		}
		n := v.NewNote()
		n.Title, n.Tags = "Bicycle", []string{"bike"}
		save(t, v, n)
	})
	want := func(what, id string, want ...string) {
		t.Helper()
		app.Advance(time.Second)
		if got := names(app, id); !slices.Equal(got, want) {
			t.Fatalf("%s: the sidebar shows %q, want %q", what, got, want)
		}
	}
	menu := func(row, item string) {
		t.Helper()
		app.RightClick(row)
		app.WaitFor("id:"+item, patience)
		app.Advance(time.Second)
		app.Press("id:" + item)
		app.Advance(time.Second)
	}

	app.Press("id:tab-notebooks")
	want("at first", "notebook", "Home", "Work", "Clients")
	leads := app.Query("id:notebook-lead")
	row := app.Find("id:notebook >> nth=0").Frame.Origin.X
	if len(leads) != 3 || leads[0].Frame.Origin.X != leads[1].Frame.Origin.X || leads[0].Frame.Origin.X-row > 10 || leads[2].Frame.Origin.X <= leads[1].Frame.Origin.X {
		t.Errorf("the notebooks' icons do not start at the row's edge, %v: %v, %v, %v", row, leads[0].Frame, leads[1].Frame, leads[2].Frame)
	}
	if !app.Exists("id:notebook >> text:0") {
		t.Error("an empty notebook has no 0")
	}
	app.Press("id:fold")
	want("folded", "notebook", "Home", "Work")
	if app.Find("id:section").Text != "Notes" {
		t.Error("folding a notebook opened it")
	}
	app.Type("id:filter-notebooks", "cli")
	want("filtered", "notebook", "Work", "Clients")
	app.Clear("id:filter-notebooks")
	want("no longer filtered", "notebook", "Home", "Work")
	choose(app, "sort", "sort-desc")
	want("Z to A", "notebook", "Work", "Home")
	menu("id:notebook >> nth=0", "new-inside")
	app.WaitFor("id:notebook-name", patience)
	app.Type("id:notebook-name", "Taxes")
	app.Press("id:save-notebook")
	app.WaitForGone("id:notebook-name", patience)
	want("a notebook in a folded one", "notebook", "Work", "Taxes", "Clients", "Home")
	menu("id:notebook >> nth=3", "pin-shortcut")

	app.Press("id:tab-tags")
	want("tags", "go-tag:food", "food")
	app.Type("id:filter-tags", "BI")
	want("filtered tags", "go-tag:food")
	menu("id:go-tag:bike", "pin-shortcut")
	app.Screenshot("tags")

	app.Press("id:tab-home")
	want("shortcuts", "shortcut", "Home", "bike")
	app.Press("id:shortcut >> nth=1")
	if app.Find("id:section").Text != "#bike" || !app.Exists("id:notes >> text:Bicycle") || app.Exists("id:notes >> text:Soup") {
		t.Fatalf("the shortcut shows %q", app.Texts())
	}
	menu("id:shortcut >> nth=1", "unpin")
	want("one shortcut", "shortcut", "Home")

	// A tag's name belongs in the vault only.
	for _, key := range app.Storage().Keys() {
		v, _ := app.Storage().GetItem(key)
		if s := key + v; strings.Contains(s, "bike") || strings.Contains(s, "Home") {
			t.Errorf("the open storage has %q", s)
		}
	}
	v := reopen(t, app, path)
	if tags := v.PinnedTags(); len(tags) != 0 {
		t.Errorf("the tags %q are still shortcuts", tags)
	}
	if b := v.Notebooks()[1]; b.Name != "Home" || !b.Pinned {
		t.Errorf("the vault has %+v", b)
	}
}

// TestSidebarStrip folds the sidebar, by hand and by a narrow window.
func TestSidebarStrip(t *testing.T) {
	app, _ := openVault(t, func(v *vault.Vault) {
		b, err := v.AddNotebook("Kitchen", "", "")
		if err != nil {
			t.Fatal(err)
		}
		n := v.NewNote()
		n.Title, n.Starred, n.Notebooks = "Bread", true, []string{b.ID}
		save(t, v, n)
	})
	strip := func(what string, want bool) {
		t.Helper()
		app.Advance(time.Second)
		if app.Exists("id:open-sidebar") != want || app.Exists("id:tab-home") == want {
			t.Fatalf("%s: strip is %v, want %v", what, !want, want)
		}
	}
	strip("wide", false)
	app.Press("id:fold-sidebar")
	strip("folded by hand", true)
	app.Press("id:go-starred")
	if app.Find("id:section").Text != "Favorites" {
		t.Error("the strip did not open the favorites")
	}
	app.Press("id:open-sidebar")
	strip("opened by hand", false)

	app.Resize(900, 700)
	strip("narrow", true)
	list := app.Find("id:notes").Bounds()
	app.Press("id:strip-notebooks")
	app.WaitFor("id:notebook", patience)
	app.Advance(time.Second)
	app.Screenshot("strip")
	if got := app.Find("id:notes").Bounds(); got != list {
		t.Errorf("opening the sidebar over the list moves it from %v to %v", list, got)
	}
	app.Press("id:notebook")
	strip("after a choice", true)
	if app.Find("id:section").Text != "Kitchen" {
		t.Error("the notebook did not open")
	}
	app.Press("id:open-sidebar")
	app.WaitFor("id:tab-home", patience)
	app.PressAt("id:scrim", core.Point{X: 600, Y: 400})
	strip("after a press beside it", true)
	app.Resize(1240, 780)
	strip("wide again", false)
	lockApp(app)
}

// TestNotebookHeader makes a notebook with a description inside another, and does all that its header offers.
func TestNotebookHeader(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		work, err := v.AddNotebook("Work", "", "")
		if err != nil {
			t.Fatal(err)
		}
		for _, title := range []string{"Bread", "Soup"} {
			n := v.NewNote()
			n.Title, n.Notebooks = title, []string{work.ID}
			save(t, v, n)
		}
	})
	text := func(id, want string) {
		t.Helper()
		app.Advance(time.Second)
		if got := app.Find("id:" + id).Text; got != want {
			t.Fatalf("%s says %q, want %q", id, got, want)
		}
	}
	if app.Exists("id:notebook-header") {
		t.Fatal("all notes have a notebook's header")
	}
	app.Press("id:tab-notebooks")
	app.RightClick("id:notebook")
	app.WaitFor("id:new-inside", patience)
	app.Advance(time.Second)
	app.Press("id:new-inside")
	app.WaitFor("id:notebook-name", patience)
	app.Type("id:notebook-name", "Clients")
	app.Type("id:notebook-description", "Who pays")
	app.Press("id:save-notebook")
	app.WaitForGone("id:notebook-name", patience)
	app.Advance(time.Second)
	app.Press("id:notebook >> nth=1")
	text("section", "Clients")
	text("notebook-about", "Who pays")
	text("notebook-count", "0 notes")
	app.Press("id:new")
	app.Type("id:title", "Invoice")
	app.WaitUntil(patience, func() bool { return app.Find("id:notebook-count").Text == "1 note" })

	app.Press("id:edit-notebook")
	app.WaitFor("id:notebook-name", patience)
	app.Advance(time.Second)
	app.Clear("id:notebook-name")
	app.Type("id:notebook-name", "Customers")
	app.Clear("id:notebook-description")
	app.Press("id:save-notebook")
	app.WaitForGone("id:notebook-name", patience)
	text("section", "Customers")
	if app.Exists("id:notebook-about") {
		t.Error("an empty description still shows")
	}
	app.Press("id:header-pin")
	app.Advance(time.Second)

	app.Press("id:notebook-above")
	text("section", "Work")
	if app.Exists("id:notebook-above") {
		t.Error("a notebook at the top says it is in another")
	}
	// The search keeps the keyboard while it narrows the list.
	app.Press("id:search")
	for _, key := range "sou" {
		app.Key(string(key))
	}
	app.Advance(time.Second)
	if got := app.Find("id:search").Text; got != "sou" || !app.Exists("id:notes >> text:Soup") || app.Exists("id:notes >> text:Bread") {
		t.Fatalf("the search has %q and shows %q", got, app.Texts())
	}
	v := reopen(t, app, path)
	if b := v.Notebooks()[0]; b.Name != "Customers" || b.Description != "" || !b.Pinned {
		t.Errorf("the vault has %+v", b)
	}
}
