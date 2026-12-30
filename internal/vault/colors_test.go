package vault

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

// TestPalette makes, changes and deletes a color, and takes it with its note to another device and through a backup.
func TestPalette(t *testing.T) {
	t.Parallel()
	base := servertest.Start(t)
	ctx := t.Context()
	a, aPath, recovery := newVault(t)
	must(t, a.Register(ctx, base, email, password, recovery))
	for _, bad := range []string{"", "red", "#12345", "#12345G", "#00897B "} {
		if _, err := a.AddColor("Bad", bad); err == nil {
			t.Errorf("%q was taken for a color", bad)
		}
	}
	teal, err := a.AddColor("teal", "#00897b")
	must(t, err)
	_, err = a.AddColor("Amber", "#ffb300")
	must(t, err)
	n := add(t, a, "Plan")
	n.Color = teal.ID
	n, err = a.Save(n)
	must(t, err)
	syncNow(t, a)
	b, err := SignIn(ctx, filepath.Join(t.TempDir(), "b.db"), base, email, password)
	must(t, err)
	defer b.Close()
	syncNow(t, b)

	check := func(what string, v *Vault, want ...string) {
		t.Helper()
		var got []string
		for _, c := range v.Palette() {
			got = append(got, c.Name+c.Value)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: the colors are %q, want %q", what, got, want)
		}
		if all := v.Notes(""); len(all) != 1 || all[0].Color != teal.ID || all[0].Text != n.Text {
			t.Errorf("%s: the notes are %+v", what, all)
		}
	}
	check("elsewhere", b, "Amber#ffb300", "teal#00897b")
	must(t, b.EditColor(teal.ID, "Sea", "#006064"))
	syncNow(t, b)
	syncNow(t, a)
	check("edited", a, "Amber#ffb300", "Sea#006064")
	to := backup(t, a, aPath)
	must(t, a.DeleteColor(teal.ID))
	check("deleted", a, "Amber#ffb300")
	syncNow(t, a)
	syncNow(t, b)
	check("deleted elsewhere", b, "Amber#ffb300")
	_, err = a.RestoreFrom(ctx, aPath, to, Secret{Password: password})
	must(t, err)
	check("restored", a, "Amber#ffb300", "Sea#006064")
}
