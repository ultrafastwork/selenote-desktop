package main

import (
	"strings"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

func linkDoc(id string) string {
	return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","marks":[{"type":"link","attrs":{"href":"` + vault.NotePrefix + id + `"}}],"text":"there"}]}]}`
}

// TestLinkNotes links a note to two others, by typing and by the key, and goes back from one to the first.
func TestLinkNotes(t *testing.T) {
	ids := map[string]string{}
	app, path := openVault(t, func(v *vault.Vault) {
		for _, title := range []string{"Garden", "Seeds to buy", "Old seeds", "Plan"} {
			n := v.NewNote()
			n.Title, n.Text, n.Doc = title, "about "+title, paragraph("about "+title)
			if title == "Old seeds" {
				n.Trashed = time.Now()
			}
			ids[title] = save(t, v, n).ID
		}
	})
	app.Press("text:Plan")
	app.WaitFor("id:editor", patience)
	if app.Exists("id:linked-from") {
		t.Error("a note that nothing links to says otherwise")
	}
	app.Press("id:rich-editor-content")
	app.Key("mod+end")
	app.Type(textbox, " [[")
	app.WaitFor("id:link-address", patience)
	app.Advance(time.Second)
	app.Type(linkField, "seeds")
	app.Advance(time.Second)
	if !app.Exists("id:link-address >> text:Seeds to buy") || app.Exists("id:link-address >> text:Garden") || app.Exists("id:link-address >> text:Old seeds") {
		t.Errorf("the search shows %q", app.Texts())
	}
	app.Screenshot("link-note")
	app.Key("enter")
	app.WaitForGone("id:link-address", patience)
	app.Advance(time.Second)
	if !app.Find(textbox).Focused {
		t.Error("the keyboard is not back in the note")
	}
	app.Type(textbox, " and ")
	app.Key("mod+k")
	app.WaitFor("id:link-address", patience)
	app.Advance(time.Second)
	app.Type("id:link-text", "the beds")
	app.Press("id:link-address >> text:Garden")
	app.WaitForGone("id:link-address", patience)
	app.Advance(time.Second)

	app.Press("id:notes >> text:Garden")
	app.WaitFor("id:linked-from", patience)
	if got := app.Find("id:linked-count").Text; got != "Linked from 1 note" {
		t.Errorf("the note says %q", got)
	}
	app.Press("id:linked-from")
	app.WaitFor("id:linking-note", patience)
	app.Screenshot("linked-from")
	app.Press("id:linking-note")
	app.Advance(time.Second)
	if got := app.Find("id:title").Text; got != "Plan" {
		t.Errorf("the menu leads to %q", got)
	}
	if got := len(app.Query("id:tab")); got != 2 {
		t.Errorf("%d tabs are open", got)
	}
	v := reopen(t, app, path)
	n, _ := v.Get(ids["Plan"])
	if n.Text != "about Plan Seeds to buy and the beds" || !strings.Contains(n.Doc, vault.NotePrefix+ids["Seeds to buy"]) || !strings.Contains(n.Doc, vault.NotePrefix+ids["Garden"]) {
		t.Errorf("the note is saved as %q: %s", n.Text, n.Doc)
	}
}

// TestFollowLink opens a linked note, changes only a link's text, and says so when a note is gone.
func TestFollowLink(t *testing.T) {
	var s *state
	var to vault.Note
	app, path := openVaultState(t, &s, func(v *vault.Vault) {
		to = v.NewNote()
		to.Title = "Target"
		to = save(t, v, to)
		for title, id := range map[string]string{"From": to.ID, "Lost": vault.NewID()} {
			n := v.NewNote()
			n.Title, n.Text, n.Doc = title, "there", linkDoc(id)
			save(t, v, n)
		}
	})
	follow := func(id string) {
		app.Post(func() { s.openLink(s.app, vault.NotePrefix+id) })
		app.Advance(time.Second)
	}
	app.Press("id:notes >> text:From")
	app.WaitFor("id:editor", patience)
	app.Press("id:rich-editor-content")
	app.Key("mod+a")
	app.Key("mod+k")
	app.WaitFor("id:remove-link", patience)
	app.Advance(time.Second)
	if !hasText(app, "Links to the note “Target”.") {
		t.Errorf("the dialog says %q", app.Texts())
	}
	app.Clear("id:link-text")
	app.Type("id:link-text", "here")
	app.Press("id:save-link")
	app.WaitForGone("id:remove-link", patience)
	follow(to.ID)
	if got := app.Find("id:title").Text; got != "Target" {
		t.Errorf("the link leads to %q", got)
	}
	app.Press("id:notes >> text:Lost")
	app.WaitFor("id:editor", patience)
	follow(vault.NewID())
	if !app.Exists("id:notice") || app.Find("id:title").Text != "Lost" {
		t.Error("nothing says that the note is gone")
	}
	v := reopen(t, app, path)
	if n := v.LinksTo(to.ID); len(n) != 1 || n[0].Text != "here" {
		t.Errorf("the target is linked from %+v", n)
	}
}
