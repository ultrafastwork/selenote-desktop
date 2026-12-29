package main

import (
	"slices"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// TestArchive puts a note in the archive from the list, finds it there, and takes it out in the editor.
func TestArchive(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		for _, title := range []string{"Keep", "Past"} {
			n := v.NewNote()
			n.Title, n.Text, n.Doc, n.Tags = title, "about "+title, paragraph("about "+title), []string{"work"}
			save(t, v, n)
		}
	})
	listed := func(section string) (out []string) {
		app.Press("id:go-" + section)
		app.Advance(time.Second)
		for _, title := range []string{"Keep", "Past"} {
			if app.Exists("id:notes >> text:" + title) {
				out = append(out, title)
			}
		}
		return out
	}
	app.RightClick("id:notes >> text:Past")
	app.WaitFor("id:archive", patience)
	app.Press("id:archive")
	app.Advance(time.Second)
	if got := listed(sectionNotes); !slices.Equal(got, []string{"Keep"}) {
		t.Errorf("the notes are %q", got)
	}
	if got := listed(sectionArchive); !slices.Equal(got, []string{"Past"}) {
		t.Errorf("the archive has %q", got)
	}
	app.Press("id:notes >> text:Past")
	app.WaitFor("id:editor", patience)
	if got := app.Find("id:notebooks-of").Text; got != "Archived" {
		t.Errorf("the note says it is in %q", got)
	}
	app.Press("id:rich-editor-content")
	app.Key("mod+end")
	app.Type(textbox, " more") // an archived note can be written in
	app.Advance(time.Second)
	app.Press("id:note-menu")
	app.WaitFor("id:archive", patience)
	if !hasText(app, "Take out of the archive") {
		t.Error("the menu does not offer to take it out")
	}
	app.Press("id:archive")
	app.Advance(time.Second)
	if got := listed(sectionArchive); len(got) != 0 {
		t.Errorf("the archive still has %q", got)
	}
	v := reopen(t, app, path)
	for _, n := range v.Notes("Past") {
		if n.Archived || n.Text != "about Past more" || len(n.Tags) != 1 {
			t.Errorf("the note is %+v", n)
		}
	}
}

// TestReadOnly types into a note, protects it, and tries every way to change it.
func TestReadOnly(t *testing.T) {
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Rules", "one", paragraph("one")
		save(t, v, n)
	})
	app.Press("id:notes >> text:Rules")
	app.WaitFor("id:editor", patience)
	app.Press("id:rich-editor-content")
	app.Key("mod+end")
	app.Type(textbox, " two")
	app.Press("id:note-menu") // before the text is saved
	app.WaitFor("id:read-only", patience)
	app.Press("id:read-only")
	app.WaitFor("id:is-read-only", patience)
	app.Advance(time.Second)
	if app.Exists("id:open-link") || s.draft.session.Editable() {
		t.Error("the note can still be changed")
	}
	app.Press("id:title")
	app.Key("end")
	app.Key("backspace")
	app.Press("id:rich-editor-content")
	app.Key("mod+a")
	app.Key("backspace")
	app.Key("mod+h")
	app.Advance(time.Second)
	if app.Exists("id:replace") {
		t.Error("a read-only note offers to replace")
	}
	app.Post(func() { s.closeFind(); s.dropFiles(nil); s.pasteFiles([]string{"picture"}) })
	app.Advance(time.Second)
	app.Type("id:tags >> role:textbox", "work")
	app.Submit("id:tags >> role:textbox")
	app.Advance(time.Second)
	if n := s.draft.note; n.Title != "Rules" || n.Text != "one two" || len(n.Tags) != 1 || !n.ReadOnly {
		t.Errorf("the note became %+v", n)
	}
	app.Press("id:allow-editing")
	app.WaitForGone("id:is-read-only", patience)
	app.Advance(time.Second)
	app.Press("id:rich-editor-content")
	app.Key("mod+end")
	app.Type(textbox, " three")
	v := reopen(t, app, path)
	if n := v.Notes("")[0]; n.Text != "one two three" || n.ReadOnly {
		t.Errorf("the note is saved as %+v", n)
	}
}
