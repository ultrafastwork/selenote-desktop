package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// TestServerDiskFull shows the user why nothing is sent, and sends it by itself once the server has room.
func TestServerDiskFull(t *testing.T) {
	server := servertest.Run(t)
	path := filepath.Join(t.TempDir(), "vault.db")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	v, recovery, err := vault.Create(path, testPassword)
	check(err)
	check(v.Register(t.Context(), server.Base, "ada@example.com", testPassword, recovery))
	n := v.NewNote()
	n.Title, n.Text, n.Doc = "Plans", "Buy a boat", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Buy a boat"}]}]}`
	_, err = v.Save(n)
	check(err)
	check(v.Close())

	server.Again("-min-free-mb", "1000000000")
	var s *state
	app := startState(t, path, &s)
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("id:status", patience)
	app.WaitUntil(patience, func() bool { return strings.Contains(app.Find("id:status").Text, "disk is almost full") })
	if got := app.Find("id:status").Text; !strings.Contains(got, "safe on this device") {
		t.Errorf("it says %q", got)
	}
	server.Again()
	app.Advance(2 * syncEvery) // nobody presses anything
	app.WaitUntil(patience, func() bool { return strings.HasPrefix(app.Find("id:status").Text, "Synced") })
	lockApp(app)

	other, err := vault.SignIn(t.Context(), filepath.Join(t.TempDir(), "other.db"), server.Base, "ada@example.com", testPassword)
	check(err)
	defer other.Close()
	_, err = other.Sync(t.Context())
	check(err)
	if all := other.Notes(""); len(all) != 1 || all[0].Text != "Buy a boat" {
		t.Errorf("another device has %+v", all)
	}
}
