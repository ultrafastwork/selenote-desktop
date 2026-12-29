package vault

import (
	"bytes"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/remote"
	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

func withFile(id string) string {
	return `{"type":"doc","content":[{"type":"image","attrs":{"src":"` + ImagePrefix + id + `"}}]}`
}

func TestVersions(t *testing.T) {
	t.Parallel()
	v, _, _ := newVault(t)
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	v.now = func() time.Time { return now }
	n := v.NewNote()
	n.Title = "Plan"
	write := func(text string, later time.Duration) {
		t.Helper()
		now = now.Add(later)
		n.Text, n.Doc = text, text
		var err error
		n, err = v.Save(n)
		must(t, err)
	}
	texts := func() string {
		t.Helper()
		all, err := v.Versions(n.ID)
		must(t, err)
		var out []string
		for _, ver := range all {
			out = append(out, ver.Text)
		}
		return strings.Join(out, ",")
	}
	write("a", 0)
	write("ab", time.Second)
	if got := texts(); got != "" {
		t.Fatalf("typing leaves versions %q", got)
	}
	write("abc", time.Hour) // a rest
	if got := texts(); got != "ab" {
		t.Fatalf("after a rest the versions are %q", got)
	}
	for range 7 { // steady writing
		write(n.Text+".", time.Minute)
	}
	if got := texts(); got != "abc....,ab" {
		t.Fatalf("steady writing leaves %q", got)
	}
	long := strings.Repeat("words ", 20)
	write(long, time.Second)
	write("", time.Second)
	if got := texts(); !strings.HasPrefix(got, long+",") {
		t.Fatalf("deleting most of a note leaves %q", got)
	}
	n.Pinned = true
	n, err := v.Save(n)
	must(t, err)
	all, err := v.Versions(n.ID)
	must(t, err)
	back, err := v.Restore(n.ID, all[len(all)-1])
	must(t, err)
	if back.Text != "ab" || !back.Pinned {
		t.Fatalf("restored %+v", back)
	}
	n = back
	for range 2 * maxVersions {
		write(n.Text+"!", time.Hour)
	}
	if all, _ = v.Versions(n.ID); len(all) != maxVersions {
		t.Fatalf("%d versions are kept", len(all))
	}
	must(t, v.Delete(n.ID))
	if got := texts(); got != "" {
		t.Fatal("a deleted note keeps its versions")
	}
}

// TestContentTravels takes notebooks, colors and attachments through the real server.
func TestContentTravels(t *testing.T) {
	t.Parallel()
	base := servertest.Start(t)
	ctx := t.Context()
	a, aPath, recovery := newVault(t)
	must(t, a.Register(ctx, base, email, password, recovery))

	work, err := a.AddNotebook("Work", "", "")
	must(t, err)
	inner, err := a.AddNotebook("Projects", "", work.ID)
	must(t, err)
	picture := bytes.Repeat([]byte("a picture "), 500_000) // over the size of an item
	id, err := a.AddFile(picture)
	must(t, err)
	n := a.NewNote()
	n.Title, n.Doc, n.Color, n.Notebooks = "With a picture", withFile(id), "red", []string{inner.ID}
	n, err = a.Save(n)
	must(t, err)
	must(t, a.PinNotebook(inner.ID, true))
	must(t, a.PinTag("home", true))
	must(t, a.PinTag("home", true))
	syncNow(t, a)

	b, err := SignIn(ctx, filepath.Join(t.TempDir(), "b.db"), base, email, password)
	must(t, err)
	defer func() { b.Close() }()
	syncNow(t, b)
	got, ok := b.Get(n.ID)
	if !ok || got.Color != "red" || len(got.Notebooks) != 1 || len(b.Notes("")) != 1 {
		t.Fatalf("the other device has %+v", got)
	}
	if nbs := b.Notebooks(); len(nbs) != 2 || nbs[0].Name != "Projects" || nbs[0].Parent != work.ID || !nbs[0].Pinned || nbs[1].Pinned {
		t.Fatalf("the other device's notebooks are %+v", nbs)
	}
	if data, err := b.File(id); err != nil || !bytes.Equal(data, picture) {
		t.Fatalf("the picture did not arrive: %v", err)
	}

	// Shortcuts travel too, are no notes, and one made on two devices at once goes in one step.
	if tags := b.PinnedTags(); !slices.Equal(tags, []string{"home"}) {
		t.Fatalf("the other device's shortcuts are %q", tags)
	}
	must(t, a.PinTag("work", true))
	must(t, b.PinTag("work", true))
	syncNow(t, a)
	syncNow(t, b)
	if tags := b.PinnedTags(); !slices.Equal(tags, []string{"home", "work"}) {
		t.Fatalf("after two pins the shortcuts are %q", tags)
	}
	must(t, b.PinTag("work", false))
	must(t, b.PinNotebook(inner.ID, false))
	syncNow(t, b)
	syncNow(t, a)
	if tags := a.PinnedTags(); !slices.Equal(tags, []string{"home"}) || a.Notebooks()[0].Pinned {
		t.Fatalf("after unpinning the shortcuts are %q and %+v", tags, a.Notebooks())
	}

	// Of two names given at once one stays, without a copy.
	must(t, a.EditNotebook(work.ID, "Office", ""))
	must(t, b.EditNotebook(work.ID, "Job", ""))
	syncNow(t, a)
	syncNow(t, b)
	syncNow(t, a)
	for _, v := range []*Vault{a, b} {
		if nbs := v.Notebooks(); len(nbs) != 2 || nbs[0].Name != "Office" {
			t.Fatalf("after two renames the notebooks are %+v", nbs)
		}
	}

	// Deleting a notebook takes the ones inside and leaves the notes.
	must(t, b.DeleteNotebook(work.ID))
	syncNow(t, b)
	syncNow(t, a)
	if len(a.Notebooks()) != 0 || len(a.Notes("")) != 1 {
		t.Fatal("deleting a notebook did not go as it should")
	}

	// A picture that no note has goes away in time, here and on the server.
	must(t, a.Delete(n.ID))
	syncNow(t, a)
	must(t, a.Tidy())
	if _, err := a.File(id); err != nil {
		t.Fatal("the picture is gone too soon")
	}
	c := remote.New(base, a.account.Token)
	if files, err := c.Files(ctx); err != nil || len(files) != 1 {
		t.Fatalf("the server has %v, %v", files, err)
	}
	must(t, a.Close())
	a, err = Unlock(aPath, password)
	must(t, err)
	defer a.Close()
	a.now = func() time.Time { return time.Now().Add(keepRemote + time.Hour) }
	syncNow(t, a)
	must(t, a.Tidy())
	if _, err := a.File(id); !errors.Is(err, ErrNoFile) {
		t.Fatalf("an unused picture gives %v", err)
	}
	if files, err := c.Files(ctx); err != nil || len(files) != 0 {
		t.Fatalf("the server still has %v, %v", files, err)
	}

	// One that is needed again comes back from the device that has it.
	n = b.NewNote()
	n.Title, n.Doc = "Again", withFile(id)
	_, err = b.Save(n)
	must(t, err)
	syncNow(t, b)
	a.now = time.Now
	syncNow(t, a)
	if _, err := a.File(id); err != nil {
		t.Fatalf("the picture did not come back: %v", err)
	}
}

func TestVersionKeepsFile(t *testing.T) {
	t.Parallel()
	v, _, _ := newVault(t)
	id, err := v.AddFile([]byte("scan"))
	must(t, err)
	n := v.NewNote()
	n.Title, n.Doc = "Scan", withFile(id)
	n, err = v.Save(n)
	must(t, err)
	v.now = func() time.Time { return time.Now().Add(2 * keepUnused) }
	n.Doc = ""
	_, err = v.Save(n)
	must(t, err)
	must(t, v.Tidy())
	if _, err := v.File(id); err != nil {
		t.Fatalf("a version's file is gone: %v", err)
	}
	if _, err := v.AddFile(make([]byte, MaxFile+1)); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("a large file gives %v", err)
	}
}

// TestNotebookDescription changes only the description: that counts as an edit, a shortcut does not, and the search finds neither.
func TestNotebookDescription(t *testing.T) {
	v, _, err := Create(filepath.Join(t.TempDir(), "vault.db"), "correct horse")
	must(t, err)
	defer v.Close()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	v.now = func() time.Time { return at }
	b, err := v.AddNotebook("Work", "", "")
	must(t, err)
	first := at
	at = at.Add(48 * time.Hour)
	must(t, v.PinNotebook(b.ID, true))
	if got := v.Notebooks()[0]; !got.Pinned || !got.Updated.Equal(first) {
		t.Errorf("a shortcut makes it %+v", got)
	}
	must(t, v.EditNotebook(b.ID, "Work", "For the office"))
	if got := v.Notebooks()[0]; got.Description != "For the office" || !got.Pinned || !got.Updated.Equal(at) {
		t.Errorf("a new description makes it %+v", got)
	}
	if found := v.Notes("office"); len(found) != 0 {
		t.Errorf("the search finds %+v", found)
	}
}

// TestDuplicate copies a note with an attachment, and neither can harm the other after it.
func TestDuplicate(t *testing.T) {
	t.Parallel()
	v, _, _ := newVault(t)
	file, err := v.AddFile([]byte("scan"))
	must(t, err)
	n := v.NewNote()
	n.Title, n.Text, n.Doc, n.Tags, n.Color, n.Notebooks, n.Pinned, n.Starred = "Scan", "words", withFile(file), []string{"home"}, "blue", []string{NewID()}, true, true
	n, err = v.Save(n)
	must(t, err)
	c, err := v.Duplicate(n.ID)
	must(t, err)
	if c.ID == n.ID || c.Title != "Scan (copy)" || c.Doc != n.Doc || c.Text != n.Text || c.Color != "blue" || c.Pinned || c.Starred || !slices.Equal(c.Tags, n.Tags) || !slices.Equal(c.Notebooks, n.Notebooks) {
		t.Errorf("the copy is %+v", c)
	}
	if now, _ := v.Get(n.ID); !now.sameContent(n) || !now.Updated.Equal(n.Updated) {
		t.Errorf("the note became %+v", now)
	}
	c.Text, c.Tags[0] = "other words", "work"
	c, err = v.Save(c)
	must(t, err)
	if now, _ := v.Get(n.ID); now.Text != "words" || now.Tags[0] != "home" {
		t.Errorf("a change of the copy changed the note: %+v", now)
	}
	must(t, v.Delete(n.ID))
	v.now = func() time.Time { return time.Now().Add(2 * keepUnused) }
	must(t, v.Tidy())
	if data, err := v.File(file); err != nil || string(data) != "scan" {
		t.Errorf("the copy lost its attachment with the note: %v", err)
	}
	if _, err := v.Duplicate(n.ID); err == nil {
		t.Error("a deleted note was copied")
	}
	if len(v.Notes("")) != 1 {
		t.Errorf("there are %d notes", len(v.Notes("")))
	}
}
