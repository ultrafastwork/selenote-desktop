package vault

import (
	"slices"
	"testing"
	"time"
)

// TestAttachmentList finds each attachment once with every note that has it, and says which are not here.
func TestAttachmentList(t *testing.T) {
	t.Parallel()
	v, _, _ := newVault(t)
	pic, err := v.AddFile([]byte("picture"))
	must(t, err)
	bill, err := v.AddFile(make([]byte, 50_000))
	must(t, err)
	old, err := v.AddFile([]byte("replaced"))
	must(t, err)
	_, err = v.AddFile([]byte("in no note"))
	must(t, err)
	away := NewID()

	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	v.now = func() time.Time { return at }
	image := func(src, name string) string {
		return `{"type":"image","attrs":{"src":"` + src + `","alt":"` + name + `"}}`
	}
	add := func(title, content string) Note {
		t.Helper()
		at = at.Add(time.Hour)
		n := v.NewNote()
		n.Title, n.Doc = title, `{"type":"doc","content":[`+content+`]}`
		n, err := v.Save(n)
		must(t, err)
		return n
	}
	add("Plain", `{"type":"paragraph"}`)
	add("First", image(ImagePrefix+pic, "Beach.png")+`,`+image(ImagePrefix+pic, "Beach.png")+`,`+image("https://example.com/far.png", "far"))
	kept := add("Archived", `{"type":"bulletList","content":[{"type":"listItem","content":[`+image(FilePrefix+bill, "bill.pdf")+`]}]}`)
	must(t, v.Archive(true, kept.ID))
	trashed := add("Trashed", image(ImagePrefix+pic, "Beach.png")+`,`+image(FilePrefix+away, "away.zip"))
	trashed.Trashed = at
	_, err = v.Save(trashed)
	must(t, err)
	changed := add("Changed", image(FilePrefix+old, "old.txt"))
	changed.Doc = ""
	_, err = v.Save(changed)
	must(t, err)
	gone := add("Gone", image(FilePrefix+bill, "bill.pdf"))
	must(t, v.Delete(gone.ID))

	all, err := v.Attachments()
	must(t, err)
	type entry struct {
		id, name string
		picture  bool
		notes    []string
	}
	want := []entry{{away, "away.zip", false, []string{"Trashed"}}, {pic, "Beach.png", true, []string{"Trashed", "First"}}, {bill, "bill.pdf", false, []string{"Archived"}}}
	if len(all) != len(want) {
		t.Fatalf("the attachments are %+v", all)
	}
	for i, a := range all {
		var notes []string
		for _, n := range a.Notes {
			notes = append(notes, n.Title)
		}
		if w := want[i]; a.ID != w.id || a.Name != w.name || a.Picture != w.picture || !slices.Equal(notes, w.notes) {
			t.Errorf("%+v is listed as %q in %q", w, a.Name, notes)
		}
	}
	if all[0].Size != -1 || all[1].Size <= 0 || all[2].Size < 50_000 {
		t.Errorf("the sizes are %d, %d and %d", all[0].Size, all[1].Size, all[2].Size)
	}
	if !all[2].Notes[0].Archived || all[0].Notes[0].Trashed.IsZero() {
		t.Error("the list does not say which notes are out of the way")
	}
}
