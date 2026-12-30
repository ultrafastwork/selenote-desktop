package vault

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

// TestWords adds and removes words of the user's own, and takes them to another device and through a backup.
func TestWords(t *testing.T) {
	t.Parallel()
	base := servertest.Start(t)
	ctx := t.Context()
	a, aPath, recovery := newVault(t)
	must(t, a.Register(ctx, base, email, password, recovery))
	note := add(t, a, "Plan")
	for _, w := range []string{"Selenote", "ngoding", " selenote ", "", "Zed"} {
		must(t, a.AddWord(w))
	}
	check := func(what string, v *Vault, want ...string) {
		t.Helper()
		if got := v.Words(); !slices.Equal(got, want) {
			t.Errorf("%s: the words are %q, want %q", what, got, want)
		}
		if all := v.Notes(""); len(all) != 1 || all[0].Text != note.Text {
			t.Errorf("%s: the notes are %+v", what, all)
		}
	}
	check("added", a, "ngoding", "Selenote", "Zed")
	syncNow(t, a)
	b, err := SignIn(ctx, filepath.Join(t.TempDir(), "b.db"), base, email, password)
	must(t, err)
	defer b.Close()
	syncNow(t, b)
	check("elsewhere", b, "ngoding", "Selenote", "Zed")
	to := backup(t, a, aPath)

	must(t, b.DeleteWord("selenote"))
	must(t, a.DeleteWord("zed"))
	must(t, a.AddWord("both"))
	must(t, b.AddWord("Both")) // on both devices before they meet
	syncNow(t, a)
	syncNow(t, b)
	syncNow(t, a)
	if len(a.Words()) != 2 || len(b.Words()) != 2 {
		t.Errorf("the words are %q and %q", a.Words(), b.Words())
	}
	must(t, a.DeleteWord("both"))
	check("deleted", a, "ngoding")

	_, err = a.RestoreFrom(ctx, aPath, to, Secret{Password: password})
	must(t, err)
	check("restored", a, "ngoding", "Selenote", "Zed")
	if ids, _ := a.wordItems("ngoding"); len(ids) != 1 {
		t.Errorf("a word that was here is there %d times", len(ids))
	}
}
