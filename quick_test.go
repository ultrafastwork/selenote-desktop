package main

import (
	"slices"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const quickField = "id:quick-search >> role:textbox"

// TestQuick opens notes and places and runs actions from the quick search, by the keyboard.
func TestQuick(t *testing.T) {
	var s *state
	ids := map[string]string{}
	app, path := openVaultState(t, &s, func(v *vault.Vault) {
		b, err := v.AddNotebook("Kitchen", "", "")
		if err != nil {
			t.Fatal(err)
		}
		for _, title := range []string{"Bread", "Lockers", "Gone", "Away"} {
			n := v.NewNote()
			n.Title, n.Text, n.Doc = title, "with yeast", paragraph("with yeast")
			switch title {
			case "Bread":
				n.Notebooks, n.Tags = []string{b.ID}, []string{"food"}
			case "Lockers":
				n.Text, n.Doc = "keys", paragraph("keys")
			case "Gone":
				n.Trashed = time.Now()
			}
			ids[title] = save(t, v, n).ID
		}
		if err := v.Archive(true, ids["Away"]); err != nil {
			t.Fatal(err)
		}
	})
	labels := func(query string) map[string][]string {
		out := map[string][]string{}
		for _, q := range ask(app, func() []quick { return s.quickRows(query) }) {
			out[q.Group] = append(out[q.Group], q.Label)
		}
		return out
	}
	for _, c := range []struct {
		query, group string
		want         []string
	}{
		{"lock", quickTitles, []string{"Lockers"}},
		{"lock", quickActions, []string{"Lock Selenote"}},
		{"yeast", quickTexts, []string{"Bread", "Away"}},
		{"kitchen", quickPlaces, []string{"Kitchen"}},
		{"food", quickPlaces, []string{"#food"}},
		{"this note", quickActions, nil}, // none is open
		{"dark mode", quickActions, []string{"Colors: Light", "Colors: Dark"}},
	} {
		got := labels(c.query)[c.group]
		slices.Sort(got)
		slices.Sort(c.want)
		if !slices.Equal(got, c.want) {
			t.Errorf("%q finds %q in %s, want %q", c.query, got, c.group, c.want)
		}
	}
	if got := labels(""); slices.Contains(got[quickOpen], "Gone") || slices.Contains(got[quickOpen], "Away") || len(got[quickOpen]) != 2 || len(got[quickActions]) == 0 {
		t.Errorf("before typing it shows %q", got)
	}

	run := func(query string) {
		t.Helper()
		app.Key(keyQuick)
		app.WaitFor("id:quick-search", patience)
		app.Advance(time.Second)
		app.Type(quickField, query)
		app.Advance(time.Second)
		app.Key("enter")
		app.WaitForGone("id:quick-search", patience)
		app.Advance(time.Second)
	}
	run("brea")
	if got := app.Find("id:title").Text; got != "Bread" {
		t.Fatalf("it opened %q", got)
	}
	app.Press("id:rich-editor-content") // the editor keeps the keys for itself
	app.Key("mod+end")
	app.Type(textbox, " flour")
	run("add this note to fav")
	run("find in this")
	if !app.Exists("id:find-bar") || !app.Find("id:find-bar >> role:textbox >> nth=0").Focused {
		t.Error("the find bar did not open")
	}
	app.Key("escape")
	app.Advance(time.Second)
	run("kitch")
	if got := app.Find("id:section").Text; got != "Kitchen" {
		t.Errorf("it went to %q", got)
	}
	app.Press("id:open-quick")
	app.WaitFor("id:quick-search", patience)
	app.Advance(time.Second)
	app.Key("escape")
	app.WaitForGone("id:quick-search", patience)
	app.Advance(time.Second)
	if !app.Find(textbox).Focused {
		t.Error("the keyboard is not back in the note")
	}
	run("archive this")
	run("new notebook")
	app.WaitFor("id:notebook-name", patience)
	app.Advance(time.Second)
	app.Type("id:notebook-name", "Garden")
	app.Press("id:save-notebook")
	app.WaitForGone("id:notebook-name", patience)
	run("lock selenote")
	if ask(app, func() bool { return s.vault != nil }) {
		t.Error("it did not lock")
	}
	v, err := vault.Unlock(path, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if n, _ := v.Get(ids["Bread"]); n.Text != "with yeast flour" || !n.Starred || !n.Archived {
		t.Errorf("the note is %+v", n)
	}
	if len(v.Notebooks()) != 2 {
		t.Errorf("the notebooks are %+v", v.Notebooks())
	}
}
