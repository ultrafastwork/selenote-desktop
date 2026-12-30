package vault

import (
	"path/filepath"
	"testing"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

// TestMoveNotebook moves notebooks about on two devices, which put two of them into each other.
func TestMoveNotebook(t *testing.T) {
	t.Parallel()
	base := servertest.Start(t)
	ctx := t.Context()
	a, aPath, recovery := newVault(t)
	defer a.Close()
	must(t, a.Register(ctx, base, email, password, recovery))
	add := func(name, parent string) string {
		b, err := a.AddNotebook(name, "about "+name, parent)
		must(t, err)
		return b.ID
	}
	work, home := add("Work", ""), add("Home", "")
	inner := add("Inner", work)
	deep := add("Deep", inner)
	for _, to := range []string{work, inner, deep} {
		if a.MoveNotebook(work, to) == nil {
			t.Error("a notebook went into itself")
		}
	}
	must(t, a.MoveNotebook(inner, home))
	must(t, a.SetDefaultNotebook(inner))
	n := a.NewNote()
	n.Title, n.Notebooks = "Kept", []string{deep}
	n, err := a.Save(n)
	must(t, err)
	syncNow(t, a)
	b, err := SignIn(ctx, filepath.Join(t.TempDir(), "b.db"), base, email, password)
	must(t, err)
	defer b.Close()
	syncNow(t, b)
	if b.DefaultNotebook() != inner {
		t.Errorf("the default did not travel: %q", b.DefaultNotebook())
	}
	for _, nb := range b.Notebooks() {
		if nb.ID == inner && (nb.Parent != home || nb.Description != "about Inner") {
			t.Errorf("the moved notebook is %+v", nb)
		}
	}

	to := backup(t, a, aPath)
	must(t, a.SetDefaultNotebook(work))
	_, err = a.RestoreFrom(ctx, aPath, to, Secret{Password: password})
	must(t, err)
	if a.DefaultNotebook() != work {
		t.Error("a restore changed the default notebook")
	}

	must(t, a.MoveNotebook(work, home))
	must(t, b.MoveNotebook(home, work))
	for _, v := range []*Vault{a, b, a} {
		syncNow(t, v)
	}
	for _, v := range []*Vault{a, b} {
		if len(v.Notebooks()) != 4 {
			t.Errorf("%d notebooks are left", len(v.Notebooks()))
		}
	}
	must(t, a.MoveNotebook(work, "")) // the way out
	must(t, a.MoveNotebook(home, work))
	must(t, a.changeNotebook(work, func(n *Note) { n.Parent = home }))
	must(t, a.DeleteNotebook(work))
	if len(a.Notebooks()) != 0 || len(a.Notes("")) != 1 || a.DefaultNotebook() != "" {
		t.Errorf("deleting leaves %+v, %d notes and the default %q", a.Notebooks(), len(a.Notes("")), a.DefaultNotebook())
	}
	must(t, a.SetDefaultNotebook(""))
}
