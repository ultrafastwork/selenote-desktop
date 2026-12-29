package main

import (
	"strings"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const teaDoc = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Tea with "},{"type":"text","marks":[{"type":"bold"}],"text":"tea"}]},{"type":"paragraph","content":[{"type":"text","text":"Steam costs 5"}]}]}`

// TestFindInNote finds, steps and replaces by keys and buttons, and finds what the note said before in its history.
func TestFindInNote(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		for title, doc := range map[string]string{"Drinks": teaDoc, "Other": paragraph("green tea")} {
			n := v.NewNote()
			n.Title, n.Text, n.Doc = title, "text", doc
			save(t, v, n)
		}
	})
	shows := func(when, want string) {
		t.Helper()
		if got := app.Find("id:found").Text; got != want {
			t.Errorf("%s: the count is %q, want %q", when, got, want)
		}
	}
	app.Key("mod+f")
	if app.Exists("id:find-bar") {
		t.Error("the bar opens without a note")
	}
	app.Press("text:Drinks")
	app.WaitFor("id:editor", patience)
	app.Press("id:rich-editor-content")
	app.Key("mod+f")
	app.WaitFor("id:find", patience)
	app.Advance(time.Second)
	if !app.Find("id:find").Focused {
		t.Fatal("the keyboard is not in the bar")
	}
	app.Type("id:find", "tea")
	app.Advance(time.Second)
	_, of, _ := strings.Cut(app.Find("id:found").Text, "/")
	if of != "3" {
		t.Errorf("found %q places", of)
	}
	if !app.Find("id:find").Focused {
		t.Fatal("finding took the keyboard away")
	}
	at := app.Find("id:found").Text
	app.Submit("id:find")
	if app.Find("id:found").Text == at || !app.Find("id:find").Focused {
		t.Error("Enter does not go on")
	}
	app.Key("shift+enter")
	shows("back again", at)
	app.Press("id:find-word")
	app.Press("id:find-case")
	shows("whole words with case", "1/1")
	app.Press("id:find-case")
	app.Press("id:find-word")

	// The bar stays for the next note, and leaves both as they were.
	app.Press("text:Other")
	app.Advance(time.Second)
	shows("another note", "0/1")
	app.Press("text:Drinks")
	app.Advance(time.Second)
	if app.Find("id:saved").Text == "Saving…" {
		t.Error("finding counts as a change")
	}

	if app.Exists("id:replace") {
		t.Error("the bar replaces before it is asked to")
	}
	app.Press("id:find-replacing")
	app.WaitFor("id:replace", patience)
	app.Type("id:replace", "$1 coffee")
	app.Press("id:replace-all")
	app.Advance(time.Second)
	shows("all replaced", "0/0")
	app.Press("id:find")
	app.Key("escape")
	app.WaitForGone("id:find-bar", patience)
	app.Advance(time.Second)
	if !app.Find(textbox).Focused {
		t.Error("the keyboard is not back in the note")
	}

	v := reopen(t, app, path)
	n := v.Notes("Drinks")[0]
	want := strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(teaDoc, "Tea", "$1 coffee"), `"tea"`, `"$1 coffee"`), "Steam", "S$1 coffeem")
	if !same(t, n.Doc, want) {
		t.Error("the note was not replaced as asked")
	}
	versions, err := v.Versions(n.ID)
	if err != nil || len(versions) == 0 || !same(t, versions[0].Doc, teaDoc) {
		t.Errorf("the history does not have the note from before: %d versions, %v", len(versions), err)
	}
	if other := v.Notes("Other")[0]; !same(t, other.Doc, paragraph("green tea")) {
		t.Error("another note changed")
	}
	v.Close()

	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("id:search", patience)
	app.Press("text:Other")
	app.WaitFor("id:editor", patience)
	if app.Exists("id:find-bar") {
		t.Error("the bar is still open after a lock")
	}
	app.Press("id:open-find")
	app.WaitFor("id:find", patience)
	if got := app.Find("id:find").Text; got != "" {
		t.Errorf("a lock left %q in the bar", got)
	}
	lockApp(app)
}

// TestFindInTrash finds in a note that cannot be changed, and offers no replacing.
func TestFindInTrash(t *testing.T) {
	app, _ := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc, n.Trashed = "Gone", "text", teaDoc, time.Now()
		save(t, v, n)
	})
	app.Press("id:go-trash")
	app.Press("text:Gone")
	app.WaitFor("id:editor", patience)
	app.Press("id:rich-editor-content")
	app.Key("mod+h")
	app.WaitFor("id:find", patience)
	app.Advance(time.Second)
	app.Type("id:find", "steam")
	if got := app.Find("id:found").Text; got != "1/1" {
		t.Errorf("the count is %q", got)
	}
	if app.Exists("id:replace") || app.Exists("id:find-replacing") {
		t.Error("a note in the trash can be replaced in")
	}
	lockApp(app)
}
