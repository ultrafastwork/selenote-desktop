package vault

import (
	"path/filepath"
	"testing"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

func isSo(t *testing.T, name string, v *Vault, id string, archived, readOnly bool) {
	t.Helper()
	n, ok := v.Get(id)
	if !ok || n.Archived != archived || n.ReadOnly != readOnly {
		t.Errorf("%s: archived %v and read-only %v, want %v and %v", name, n.Archived, n.ReadOnly, archived, readOnly)
	}
}

// TestFlags archives and protects a note, and takes both through saving, an unlock, a copy and deleting.
func TestFlags(t *testing.T) {
	t.Parallel()
	v, path, _ := newVault(t)
	n := v.NewNote()
	n.Title, n.Doc = "Plan", "doc"
	n, err := v.Save(n)
	must(t, err)
	must(t, v.Archive(true, n.ID, NewID()))
	must(t, v.Protect(true, n.ID))
	must(t, v.Protect(true, n.ID))
	isSo(t, "set", v, n.ID, true, true)
	if all := v.Notes(""); len(all) != 1 || !all[0].Archived || len(v.notes) != 3 {
		t.Errorf("%d items hold the notes %+v", len(v.notes), all)
	}
	n.Tags, n.Archived = []string{"work"}, false // not Save's to change
	n, err = v.Save(n)
	must(t, err)
	if !n.Archived {
		t.Error("saving takes a note out of the archive")
	}
	c, err := v.Duplicate(n.ID)
	must(t, err)
	isSo(t, "the copy", v, c.ID, false, false)
	must(t, v.Close())
	v, err = Unlock(path, password)
	must(t, err)
	defer v.Close()
	isSo(t, "unlocked", v, n.ID, true, true)
	must(t, v.Archive(false, n.ID))
	isSo(t, "taken out", v, n.ID, false, true)
	must(t, v.Archive(true, n.ID))
	if len(v.notes) != 4 {
		t.Errorf("changing back and forth leaves %d items", len(v.notes))
	}
	must(t, v.Delete(n.ID))
	for _, e := range v.notes {
		if isFlag(e.note) && !e.note.Deleted {
			t.Errorf("a deleted note leaves %+v", e.note)
		}
	}
}

// TestFlagsTravel takes both through the server and backups. A mark makes no conflict with an edit elsewhere.
func TestFlagsTravel(t *testing.T) {
	t.Parallel()
	base := servertest.Start(t)
	ctx := t.Context()
	a, aPath, recovery := newVault(t)
	defer a.Close()
	must(t, a.Register(ctx, base, email, password, recovery))
	n := a.NewNote()
	n.Title, n.Doc = "Plan", "doc"
	n, err := a.Save(n)
	must(t, err)
	syncNow(t, a)
	b, err := SignIn(ctx, filepath.Join(t.TempDir(), "b.db"), base, email, password)
	must(t, err)
	defer b.Close()
	syncNow(t, b)

	must(t, a.Archive(true, n.ID))
	must(t, b.Archive(true, n.ID)) // each makes an item
	must(t, b.Protect(true, n.ID))
	n.Doc = "new"
	_, err = a.Save(n)
	must(t, err)
	for _, v := range []*Vault{a, b, a} {
		syncNow(t, v)
	}
	for _, v := range []*Vault{a, b} {
		isSo(t, "synced", v, n.ID, true, true)
		if got, _ := v.Get(n.ID); len(v.Notes("")) != 1 || got.Doc != "new" {
			t.Errorf("there are %d notes, and it says %q", len(v.Notes("")), got.Doc)
		}
	}
	to := backup(t, a, aPath)
	must(t, a.Archive(false, n.ID))
	syncNow(t, a)
	syncNow(t, b)
	isSo(t, "taken out elsewhere", b, n.ID, false, true)

	// A restore leaves a note that is here as it is, and brings back one that is not with its marks.
	_, err = a.RestoreFrom(ctx, aPath, to, Secret{Password: password})
	must(t, err)
	isSo(t, "restored over", a, n.ID, false, true)
	must(t, a.Delete(n.ID))
	_, err = a.RestoreFrom(ctx, aPath, to, Secret{Password: password})
	must(t, err)
	isSo(t, "restored", a, n.ID, true, true)
	syncNow(t, a)
	syncNow(t, b)
	isSo(t, "restored elsewhere", b, n.ID, true, true)
	must(t, a.Disconnect(ctx))
	isSo(t, "disconnected", a, n.ID, true, true)
}
