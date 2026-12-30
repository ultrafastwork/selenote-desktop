package main

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// TestSpelling underlines words, mends one from the menu, keeps one, and follows the settings.
func TestSpelling(t *testing.T) {
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Words", "I recieve sistim catatan", paragraph("I recieve sistim catatan")
		save(t, v, n)
	})
	underlined := func(want ...string) {
		t.Helper()
		app.Advance(time.Second)
		var got []string
		ok := func() bool {
			got = nil
			for _, w := range notedoc.Words(s.draft.session.State().Doc) {
				if s.misspelled(w) && !s.prefs.GetUntracked().NoSpelling {
					got = append(got, w)
				}
			}
			return slices.Equal(got, want)
		}
		for range 50 {
			if ok() {
				return
			}
			time.Sleep(20 * time.Millisecond)
			app.Advance(100 * time.Millisecond)
		}
		t.Errorf("underlined are %q, want %q", got, want)
	}
	// menu opens the menu on a word and returns what it offers.
	menu := func(word string) (out []string) {
		t.Helper()
		doc := s.draft.session.State().Doc
		at := -1
		for pos := range doc.Content.Size {
			if w, ok := notedoc.WordAt(doc, pos); ok && w.Text == word {
				at = pos + 1
				break
			}
		}
		rect, ok := s.draft.session.PageCoordsAtPos(at, 1)
		if !ok {
			t.Fatalf("%q is nowhere", word)
		}
		box := app.Find("id:rich-editor-content").Bounds()
		app.PopupMenu = nil
		app.RightClickAt("id:rich-editor-content", core.Point{X: core.Points(rect.X) - box.Origin.X, Y: core.Points(rect.Y+rect.Height/2) - box.Origin.Y})
		app.WaitUntil(patience, func() bool { return app.PopupMenu != nil })
		for _, i := range app.PopupMenu {
			if !i.Separator {
				out = append(out, i.Label)
			}
		}
		return out
	}
	usual := []string{"Cut", "Copy", "Paste", "Select All"}
	offers := func(word string, want ...string) {
		t.Helper()
		if got := menu(word); !slices.Equal(got, append(want, usual...)) {
			t.Errorf("the menu of %q offers %q", word, got)
		}
	}

	app.Press("text:Words")
	app.WaitFor("id:editor", patience)
	underlined("recieve", "sistim", "catatan")
	lined := 0
	for _, v := range app.Query("id:rich-editor-content >> text:/recieve/") {
		for _, span := range v.Spans {
			if span.Style.DecorationColor != 0 {
				lined++
			}
		}
	}
	if lined != 3 {
		t.Errorf("%d words have a line under them", lined)
	}
	offers("sistim", "No suggestions", "Add to My Words")
	offers("recieve", "receive", "relieve", "Add to My Words")
	app.ChoosePopup("receive")
	underlined("sistim", "catatan")
	if got := s.draft.session.Text(); got != "I receive sistim catatan" {
		t.Errorf("the note says %q", got)
	}
	offers("receive")
	app.ChoosePopup("Select All")
	menu("receive")
	app.ChoosePopup("Copy")
	if app.Clipboard != "I receive sistim catatan" {
		t.Errorf("copied is %q", app.Clipboard)
	}
	menu("receive")
	app.ChoosePopup("Cut")
	if got := s.draft.session.Text(); got != "" {
		t.Errorf("after Cut the note says %q", got)
	}
	app.Clipboard = "one sistim catatan"
	app.PopupMenu = nil
	app.RightClick("id:rich-editor-content")
	app.ChoosePopup("Paste")
	underlined("sistim", "catatan")
	menu("sistim")
	app.ChoosePopup("Add to My Words")
	underlined("catatan")

	openPage(app, pageEditor)
	app.Press("id:choose-spelling")
	app.WaitFor("id:spell-id-ID", patience)
	app.Press("id:spell-id-ID")
	underlined()
	if got := s.prefs.GetUntracked().Languages; got != "en-US,id-ID" {
		t.Errorf("the languages are %q", got)
	}
	app.Press("id:spell-id-ID")
	app.Type("id:new-word", "Catatan")
	app.Press("id:add-word")
	underlined()
	app.Press("id:drop-word >> nth=0") // Catatan, the first
	underlined("catatan")
	app.Press("id:close-spelling")
	app.WaitFor("id:close-settings", patience)
	app.Press("id:spelling")
	underlined()
	app.Advance(time.Second)
	closeSettings(app)
	app.Advance(time.Second)

	v := reopen(t, app, path)
	if len(s.spelling.wrong)+len(s.spelling.own)+len(s.spelling.words.GetUntracked()) > 0 {
		t.Error("words are kept while the vault is locked")
	}
	if got := v.Words(); !slices.Equal(got, []string{"sistim"}) {
		t.Errorf("the vault has the words %q", got)
	}
}
