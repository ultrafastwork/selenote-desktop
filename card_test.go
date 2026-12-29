package main

import (
	"slices"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// TestCard puts a card for a video in a note, opens it, changes it and removes one.
func TestCard(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Films", "a", paragraph("a")
		save(t, v, n)
	})
	app.Press("text:Films")
	app.WaitFor("id:editor", patience)
	app.Press("id:rich-editor-content")
	choose(app, "insert-menu", "cmd-card")
	app.WaitFor("id:card-href", patience)
	app.Type("id:card-href", "javascript:alert(1)")
	app.Press("id:save-card")
	if !hasText(app, "Enter the address of a web page or video, such as example.com.") {
		t.Error("an address that is no web page is taken")
	}
	app.Clear("id:card-href")
	app.Type("id:card-href", `<iframe src="https://www.youtube.com/embed/abc"></iframe>`)
	app.Press("id:save-card")
	app.WaitForGone("id:card-href", patience)
	app.WaitFor("id:card", patience)
	if len(app.OpenedURLs) != 0 {
		t.Errorf("%q opened by themselves", app.OpenedURLs)
	}
	if got := app.Find("id:card-title").Text; got != "youtube.com" {
		t.Errorf("a card without a title is called %q", got)
	}
	app.Press("id:card-address")
	app.Advance(time.Second)
	if !slices.Equal(app.OpenedURLs, []string{"https://www.youtube.com/watch?v=abc"}) {
		t.Errorf("the card opened %q", app.OpenedURLs)
	}
	app.Press("id:edit-card")
	app.WaitFor("id:card-name", patience)
	app.Type("id:card-name", "Knots")
	app.Key("enter")
	app.WaitForGone("id:card-href", patience)
	app.Advance(2 * time.Second)
	if len(app.OpenedURLs) != 1 {
		t.Error("editing a card opens it")
	}
	v := reopen(t, app, path)
	want := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a"}]},{"type":"embed","attrs":{"href":"https://www.youtube.com/watch?v=abc","title":"Knots"}},{"type":"paragraph"}]}`
	if got := v.Notes("knots"); len(got) != 1 || !same(t, got[0].Doc, want) {
		t.Errorf("the note is %+v", got)
	}
	v.Close()
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("text:Films", patience)
	app.Press("text:Films")
	app.WaitFor("id:edit-card", patience)
	app.Press("id:edit-card")
	app.WaitFor("id:remove-card", patience)
	app.Press("id:remove-card")
	app.WaitForGone("id:card", patience)
}

// TestCardFromElsewhere has a card in a read-only note that would start a program.
func TestCardFromElsewhere(t *testing.T) {
	app, _ := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Doc = "Bad", `{"type":"doc","content":[{"type":"embed","attrs":{"href":"file:///C:/Windows/notepad.exe","title":"x"}}]}`
		save(t, v, n)
		if err := v.Protect(true, n.ID); err != nil {
			t.Fatal(err)
		}
	})
	app.Press("text:Bad")
	app.WaitFor("id:card", patience)
	app.Press("id:card")
	app.Advance(time.Second)
	if len(app.OpenedURLs) != 0 || app.Exists("id:edit-card") {
		t.Errorf("it opened %q", app.OpenedURLs)
	}
}
