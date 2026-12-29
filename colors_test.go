package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// TestOwnColor makes a color for a note, changes it in the sidebar and deletes it. The note stays.
func TestOwnColor(t *testing.T) {
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) {
		for _, title := range []string{"Apples", "Pears"} {
			n := v.NewNote()
			n.Title = title
			save(t, v, n)
		}
	})
	app.Press("id:notes >> text:Apples")
	app.WaitFor("id:editor", patience)
	app.Press("id:note-menu")
	app.Press("id:menu-color")
	app.WaitFor("id:new-color", patience)
	app.Press("id:new-color")
	app.WaitFor("id:color-name", patience)
	app.Advance(time.Second)
	app.Press("id:save-color")
	app.WaitFor("id:problem", patience)
	app.Type("id:color-name", "blue")
	app.Press("id:save-color")
	if !app.Exists("id:save-color") {
		t.Fatal("a second blue was made")
	}
	app.Clear("id:color-name")
	app.Type("id:color-name", "Teal")
	app.Press("id:save-color")
	app.WaitForGone("id:color-name", patience)
	app.Advance(time.Second)

	own := func() vault.Color {
		t.Helper()
		all := ask(app, func() []vault.Color { return s.palette.GetUntracked() })
		if len(all) != 1 {
			t.Fatalf("the colors are %+v", all)
		}
		return all[0]
	}
	if c := own(); c.Name != "Teal" || c.Value != "#00897b" {
		t.Errorf("the color is %+v", c)
	}
	app.Press("id:own-color")
	if app.Find("id:section").Text != "Teal" || !app.Exists("id:notes >> text:Apples") || app.Exists("id:notes >> text:Pears") {
		t.Fatalf("the color shows %q", app.Texts())
	}
	app.Press("id:new")
	app.Type("id:title", "Plums")
	app.Advance(time.Second)

	choice := func(item string) {
		t.Helper()
		app.RightClick("id:own-color")
		app.WaitFor("id:"+item, patience)
		app.Advance(time.Second)
		app.Press("id:" + item)
		app.Advance(time.Second)
	}
	choice("edit-color")
	app.WaitFor("id:color-name", patience)
	app.Clear("id:color-name")
	app.Type("id:color-name", "Sea")
	app.Press("id:save-color")
	app.WaitForGone("id:color-name", patience)
	app.Advance(time.Second)
	if got := app.Find("id:section").Text; got != "Sea" {
		t.Errorf("after the change the list is called %q", got)
	}
	id := own().ID
	choice("delete-color")
	app.WaitFor("id:confirm-question", patience)
	app.Advance(time.Second)
	app.Press("id:confirm-question")
	app.WaitForGone("id:confirm-question", patience)
	app.Advance(time.Second)
	if app.Exists("id:own-color") || app.Find("id:section").Text != "Notes" || !app.Exists("id:notes >> text:Plums") {
		t.Errorf("after deleting the color, the app shows %q", app.Texts())
	}
	v := reopen(t, app, path)
	for _, n := range v.Notes("") {
		if (n.Color == id) != (n.Title != "Pears") {
			t.Errorf("%s has the color %q", n.Title, n.Color)
		}
	}
	if len(v.Notes("")) != 3 || len(v.Palette()) != 0 {
		t.Errorf("the vault has %d notes and the colors %+v", len(v.Notes("")), v.Palette())
	}
}

func TestHexColor(t *testing.T) {
	if got := hexColor(core.RGB(0x0a0b0c)); got != "#0a0b0c" || parseHex(got) != core.RGB(0x0a0b0c) {
		t.Errorf("the color is %s", got)
	}
	if parseHex("nonsense") != swatches["gray"] {
		t.Error("a broken value has no look")
	}
	for hex, want := range map[uint32]bool{0xffffff: true, 0xfdfdf8: true, 0x000000: true, 0x141418: true, 0x00897b: false, 0xf2c200: false} {
		if faint(core.RGB(hex)) != want {
			t.Errorf("%06x is faint: %v", hex, !want)
		}
	}
}
