package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// TestAttachedList finds an attachment, saves a copy of it and opens its notes, from the search and from the settings.
func TestAttachedList(t *testing.T) {
	var s *state
	app, _ := openVaultState(t, &s, func(v *vault.Vault) {
		add := func(data []byte) string {
			id, err := v.AddFile(data)
			if err != nil {
				t.Fatal(err)
			}
			return id
		}
		pic, bill := add(testPicture(t)), add([]byte("%PDF-1.7 bill"))
		node := func(src, name string) string {
			return `{"type":"image","attrs":{"src":"` + src + `","alt":"` + name + `"}}`
		}
		for title, content := range map[string]string{
			"Holiday": node(vault.ImagePrefix+pic, "beach.png"),
			"Costs":   node(vault.ImagePrefix+pic, "beach.png") + "," + node(vault.FilePrefix+bill, "bill.pdf"),
			"Empty":   `{"type":"paragraph"}`,
			"Later":   node(vault.FilePrefix+vault.NewID(), "away.zip"),
		} {
			n := v.NewNote()
			n.Title, n.Doc = title, `{"type":"doc","content":[`+content+`]}`
			save(t, v, n)
		}
	})
	show := func() {
		app.Post(s.openAttached)
		app.WaitFor("id:attachment >> nth=0", patience)
		app.Advance(time.Second)
	}
	show()
	if !hasText(app, "beach.png") || !hasText(app, "bill.pdf") || !hasText(app, "Not on this device yet") || !hasText(app, "2 notes") {
		t.Fatalf("the list shows %q", app.Texts())
	}
	app.Type("id:find-attachment", "costs PDF")
	app.WaitUntil(patience, func() bool { return !hasText(app, "beach.png") && hasText(app, "bill.pdf") })
	out := filepath.Join(t.TempDir(), "copy.pdf")
	app.SaveFile = func(f nsgotest.FileSave) string {
		if f.Name != "bill.pdf" {
			t.Errorf("the copy is named %q", f.Name)
		}
		return out
	}
	app.Press("id:copy-attachment")
	app.WaitUntil(patience, func() bool { b, _ := os.ReadFile(out); return string(b) == "%PDF-1.7 bill" })
	if !app.Exists("id:find-attachment") {
		t.Fatal("saving a copy closed the list")
	}
	app.Press("id:attachment-note")
	app.WaitForGone("id:find-attachment", patience)
	opened := func() string {
		return ask(app, func() string {
			if s.draft == nil {
				return ""
			}
			return s.draft.note.Title
		})
	}
	if got := opened(); got != "Costs" {
		t.Fatalf("the list opened %q", got)
	}

	app.Post(func() { s.page.Set(pageFiles); s.openSettings() })
	app.WaitFor("id:attachments", patience)
	app.Press("id:attachments")
	app.WaitFor("id:find-attachment", patience)
	app.Type("id:find-attachment", "beach")
	app.WaitFor("id:attachment-notes", patience)
	app.Advance(time.Second)
	app.Press("id:attachment-notes")
	app.WaitFor("id:attachment-in >> nth=0", patience)
	app.Advance(time.Second)
	app.Press("id:attachment-in >> text:Holiday")
	app.WaitForGone("id:find-attachment", patience)
	if got := opened(); got != "Holiday" || ask(app, s.panel.GetUntracked) != panelNone {
		t.Fatalf("from the settings, the list opened %q", got)
	}

	show()
	app.Type("id:find-attachment", "nothing like it")
	app.WaitFor("id:no-attachments", patience)
	app.Post(s.lock)
	app.WaitFor("id:unlock", patience)
	if app.Exists("id:find-attachment") || hasText(app, "beach.png") {
		t.Error("the list stays after a lock")
	}
}

func TestAttachmentsLike(t *testing.T) {
	all := []vault.Attachment{
		{ID: "a", Name: "Beach.png", Size: 10, Notes: []vault.Note{{Title: "Holiday"}}},
		{ID: "b", Name: "bill.pdf", Size: 30, Notes: []vault.Note{{Title: "Costs"}, {Title: "Holiday"}}},
		{ID: "c", Name: "gone.zip", Size: -1, Notes: []vault.Note{{Title: "Costs"}}},
	}
	for _, c := range []struct {
		query   string
		largest bool
		want    string
	}{{"", false, "abc"}, {"", true, "bac"}, {"holiday", true, "ba"}, {"COSTS bill", false, "b"}, {"beach costs", false, ""}} {
		got := ""
		for _, a := range attachmentsLike(all, c.query, c.largest) {
			got += a.ID
		}
		if got != c.want {
			t.Errorf("%q finds %q, not %q", c.query, got, c.want)
		}
	}
	if got := attachedSummary(all); got != "3 attachments, 1 KB" {
		t.Errorf("the summary is %q", got)
	}
}
