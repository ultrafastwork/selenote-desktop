package vault

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

// TestChangeTags renames, joins and deletes tags in notes wherever they are, and takes that to another device.
func TestChangeTags(t *testing.T) {
	t.Parallel()
	base := servertest.Start(t)
	ctx := t.Context()
	a, aPath, recovery := newVault(t)
	must(t, a.Register(ctx, base, email, password, recovery))
	made := map[string]Note{}
	for title, tags := range map[string][]string{"Bread": {"food", "warm"}, "Soup": {"warm", "meal", "food"}, "Old": {"food"}, "Gone": {"food"}, "Bicycle": {"bike"}} {
		n := a.NewNote()
		n.Title, n.Doc, n.Text, n.Tags = title, "doc of "+title, "text of "+title, tags
		n, err := a.Save(n)
		must(t, err)
		made[title] = n
	}
	must(t, a.Archive(true, made["Old"].ID))
	gone := made["Gone"]
	gone.Trashed = a.now().UTC()
	_, err := a.Save(gone)
	must(t, err)
	must(t, a.PinTag("food", true))
	must(t, a.PinTag("meal", true))
	syncNow(t, a)
	b, err := SignIn(ctx, filepath.Join(t.TempDir(), "b.db"), base, email, password)
	must(t, err)
	defer b.Close()
	syncNow(t, b)

	check := func(what string, pinned []string, want map[string][]string) {
		t.Helper()
		syncNow(t, a)
		syncNow(t, b)
		for name, v := range map[string]*Vault{"here": a, "elsewhere": b} {
			all := v.Notes("")
			if len(all) != len(made) {
				t.Errorf("%s, %s: there are %d notes", what, name, len(all))
			}
			for _, n := range all {
				was := made[n.Title]
				if !slices.Equal(n.Tags, want[n.Title]) {
					t.Errorf("%s, %s: %s has the tags %q", what, name, n.Title, n.Tags)
				}
				if n.Doc != was.Doc || n.Text != was.Text || !n.Updated.Equal(was.Updated) || n.Archived != (n.Title == "Old") || n.Trashed.IsZero() == (n.Title == "Gone") {
					t.Errorf("%s, %s: more than the tags changed in %+v", what, name, n)
				}
			}
			if got := v.PinnedTags(); !slices.Equal(got, pinned) {
				t.Errorf("%s, %s: the shortcuts are %q", what, name, got)
			}
		}
	}
	if n := a.Tagged("food"); n != 4 {
		t.Errorf("%d notes have the tag", n)
	}
	must(t, a.RenameTag("food", "eating"))
	check("renamed", []string{"eating", "meal"}, map[string][]string{"Bread": {"eating", "warm"}, "Soup": {"warm", "meal", "eating"}, "Old": {"eating"}, "Gone": {"eating"}, "Bicycle": {"bike"}})
	must(t, a.RenameTag("eating", "meal"))
	check("joined", []string{"meal"}, map[string][]string{"Bread": {"meal", "warm"}, "Soup": {"warm", "meal"}, "Old": {"meal"}, "Gone": {"meal"}, "Bicycle": {"bike"}})
	must(t, a.DeleteTag("meal"))
	check("deleted", nil, map[string][]string{"Bread": {"warm"}, "Soup": {"warm"}, "Bicycle": {"bike"}})
	must(t, a.DeleteTag(""))
	must(t, a.RenameTag("bike", ""))
	must(t, a.Close())
	a, err = Unlock(aPath, password)
	must(t, err)
	defer a.Close()
	if n := a.Tagged("bike"); n != 1 || len(a.Notes("")) != len(made) {
		t.Errorf("after an unlock %d notes have the tag", n)
	}
}

// TestRenameTagAllOrNone gives up as a whole when one note cannot take the longer name.
func TestRenameTagAllOrNone(t *testing.T) {
	t.Parallel()
	v, _, _ := newVault(t)
	for _, text := range []string{"small", ""} {
		n := v.NewNote()
		n.Title, n.Text, n.Tags = "Note", text, []string{"a"}
		_, err := v.Save(n)
		must(t, err)
	}
	big := make([]byte, maxBlob)
	for i := range big {
		big[i] = 'x'
	}
	if err := v.RenameTag("a", string(big)); err != ErrTooLarge {
		t.Errorf("the rename says %v", err)
	}
	if n := v.Tagged("a"); n != 2 {
		t.Errorf("%d notes keep the tag", n)
	}
}
