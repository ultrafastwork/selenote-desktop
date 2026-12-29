package main

import (
	"slices"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// TestMoveNotebook moves a notebook by its menu, there and back, and uses it for new notes.
func TestMoveNotebook(t *testing.T) {
	var s *state
	ids := map[string]string{}
	app, path := openVaultState(t, &s, func(v *vault.Vault) {
		for _, name := range []string{"Clients", "Work", "Inner"} {
			b, err := v.AddNotebook(name, "", map[string]string{"Inner": ids["Clients"]}[name])
			if err != nil {
				t.Fatal(err)
			}
			ids[name] = b.ID
		}
	})
	app.Press("id:tab-notebooks")
	depths := func() (out []int) {
		app.Advance(time.Second)
		for _, b := range ask(app, func() []shelved { return shelve(s.notebooks.Get()) }) {
			out = append(out, b.depth)
		}
		return out
	}
	menu := func(row, item string) {
		t.Helper()
		app.RightClick(row)
		app.WaitFor("id:"+item, patience)
		app.Advance(time.Second)
		app.Press("id:" + item)
		app.Advance(time.Second)
	}
	menu("id:notebook >> nth=0", "move-notebook")
	app.WaitFor("id:move-into", patience)
	if got := len(app.Query("id:move-into")); got != 1 {
		t.Errorf("a notebook can go into %d others", got)
	}
	app.Screenshot("move-notebook")
	app.Press("id:move-into")
	if got := depths(); !slices.Equal(got, []int{0, 1, 2}) {
		t.Errorf("after the move they are %v deep", got)
	}
	if got := names(app, "notebook"); !slices.Equal(got, []string{"Work", "Clients", "Inner"}) {
		t.Errorf("the sidebar shows %q", got)
	}
	menu("id:notebook >> nth=2", "use-notebook")
	app.Press("id:new")
	app.Type("id:title", "First")
	app.Advance(time.Second)
	if got := app.Find("id:notebooks-of").Text; got != "Work / Clients / Inner" {
		t.Errorf("a new note is in %q", got)
	}
	app.Press("id:notebook >> nth=0")
	app.Press("id:new") // in a notebook of its own
	app.Type("id:title", "Second")
	app.Advance(time.Second)
	menu("id:notebook >> nth=1", "move-notebook")
	app.WaitFor("id:move-to-top", patience)
	app.Press("id:move-to-top")
	if got := depths(); !slices.Equal(got, []int{0, 1, 0}) {
		t.Errorf("back at the top they are %v deep", got)
	}
	v := reopen(t, app, path)
	if v.DefaultNotebook() != ids["Inner"] {
		t.Error("the default notebook was not kept")
	}
	for title, want := range map[string]string{"First": "Inner", "Second": "Work"} {
		if n := v.Notes(title); len(n) != 1 || !slices.Equal(n[0].Notebooks, []string{ids[want]}) {
			t.Errorf("%s is %+v", title, n)
		}
	}
}
