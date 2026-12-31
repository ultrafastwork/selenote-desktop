//go:build !js

package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/ultrafastwork/selenote-desktop/internal/remote"
	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// signedIn starts the app on a vault with an account, beside another device that has it too.
func signedIn(t *testing.T) (app *nsgotest.App, s *state, other *vault.Vault, base, recovery string) {
	t.Helper()
	const email = "ada@example.com"
	base = servertest.Start(t)
	path := filepath.Join(t.TempDir(), "vault.db")
	v, recovery, err := vault.Create(path, testPassword)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(err)
	n := v.NewNote()
	n.Title, n.Text, n.Doc = "Plans", "Buy a boat", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Buy a boat"}]}]}`
	_, err = v.Save(n)
	check(err)
	check(v.Register(t.Context(), base, email, testPassword, recovery))
	_, err = v.Sync(t.Context())
	check(err)
	check(v.Close())
	other, err = vault.SignIn(t.Context(), filepath.Join(t.TempDir(), "other.db"), base, email, testPassword)
	check(err)
	t.Cleanup(func() { other.Close() })
	_, err = other.Sync(t.Context())
	check(err)
	app = startState(t, path, &s)
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitUntil(patience, func() bool { return app.Exists("id:status") && strings.HasPrefix(app.Find("id:status").Text, "Synced") })
	return app, s, other, base, recovery
}

// syncSettings opens the settings at the page for sync.
func syncSettings(app *nsgotest.App, s *state) {
	app.Post(func() { s.page.Set(pageSync); s.openSettings() })
	app.WaitFor("id:page-sync", patience)
	app.Advance(time.Second)
}

func says(app *nsgotest.App, text string) bool {
	return strings.Contains(strings.Join(app.Texts(), "\n"), text)
}

// TestDevicesDialog signs out another device, and is signed out by it.
func TestDevicesDialog(t *testing.T) {
	app, s, other, _, _ := signedIn(t)
	syncSettings(app, s)
	app.Press("id:devices")
	app.WaitFor("id:sign-out-device", patience)
	app.Advance(time.Second)
	if len(app.Query("id:device")) != 2 || len(app.Query("id:this-device")) != 1 || len(app.Query("id:sign-out-device")) != 1 || !says(app, "In use now") {
		t.Errorf("the devices are %q", app.Texts())
	}
	app.Press("id:sign-out-device")
	app.WaitFor("id:sign-out", patience)
	app.Advance(time.Second)
	if !says(app, "does not erase them") || !says(app, "change your password too") {
		t.Errorf("before it signs out it says %q", app.Texts())
	}
	app.Type("id:dialog >> id:password", "wrong password")
	app.Press("id:sign-out")
	app.WaitFor("id:problem", patience)
	app.Clear("id:dialog >> id:password")
	app.Type("id:dialog >> id:password", testPassword)
	app.Press("id:sign-out")
	app.WaitForGone("id:sign-out", patience)
	app.WaitUntil(patience, func() bool { return len(app.Query("id:device")) == 1 })
	app.Advance(time.Second)
	app.Press("id:close-devices")
	app.WaitFor("id:page-sync", patience) // where it began
	app.Advance(time.Second)
	app.Press("id:close-settings")
	app.WaitForGone("id:page-sync", patience)
	app.Advance(time.Second)

	if _, err := other.Sync(t.Context()); !remote.SignedOut(err) || len(other.Notes("")) != 1 {
		t.Fatalf("the other device gets %v", err)
	}
	if err := other.Reconnect(t.Context(), testPassword); err != nil {
		t.Fatal(err)
	}
	all, err := other.Devices(t.Context())
	if err != nil || len(all) != 2 {
		t.Fatalf("there are %+v, %v", all, err)
	}
	for _, d := range all {
		if !d.Current {
			if err := other.SignOutDevice(t.Context(), d.ID, testPassword); err != nil {
				t.Fatal(err)
			}
		}
	}
	app.Press("id:sync")
	app.WaitFor("id:reconnect", patience)
	app.Advance(time.Second)
	if !says(app, "Another of your devices signed this one out") {
		t.Errorf("signed out by the other it says %q", app.Texts())
	}
	app.Press("id:dialog >> text:Cancel")
	app.WaitForGone("id:reconnect", patience)
	app.Advance(time.Second)
	syncSettings(app, s)
	if app.Enabled("id:devices") || app.Enabled("id:delete-account") {
		t.Error("signed out, the settings still offer what needs the server")
	}
	app.Press("id:sign-in-again")
	app.WaitFor("id:reconnect", patience)
	app.Advance(time.Second)
	app.Type("id:dialog >> id:password", testPassword)
	app.Press("id:reconnect")
	app.WaitForGone("id:reconnect", patience)
	app.WaitUntil(patience, func() bool { return !s.syncing.GetUntracked() && !s.signedOut.GetUntracked() })
}

// TestDeleteAccountDialog has the other device delete the account and make it again, and then deletes it here.
func TestDeleteAccountDialog(t *testing.T) {
	app, s, other, base, recovery := signedIn(t)
	ctx := t.Context()
	if err := other.DeleteAccount(ctx, testPassword); err != nil {
		t.Fatal(err)
	}
	app.Press("id:sync")
	app.WaitFor("id:gone-later", patience)
	app.Advance(time.Second)
	app.Press("id:gone-later")
	app.WaitForGone("id:gone-later", patience)
	app.Post(func() { s.syncIn(0) })
	app.Advance(2 * syncEvery)
	if app.Exists("id:gone-later") || !strings.HasPrefix(app.Find("id:status").Text, "Sync is paused") {
		t.Errorf("after Not now the status is %q", app.Find("id:status").Text)
	}
	syncSettings(app, s)
	if app.Enabled("id:devices") || app.Enabled("id:delete-account") {
		t.Error("without the account the settings still offer what needs it")
	}
	app.Press("id:choose-gone")
	app.WaitFor("id:gone-sign-in", patience)
	app.Advance(time.Second)
	app.Type("id:dialog >> id:password", testPassword)
	app.Press("id:gone-sign-in")
	app.WaitFor("id:problem", patience)
	if got := app.Find("id:problem").Text; !strings.Contains(got, "no account with this email and password") {
		t.Errorf("without a new account it says %q", got)
	}
	n := other.Notes("")[0]
	n.Title, n.Text, n.Doc = "Plans", "Buy a house", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Buy a house"}]}]}`
	if _, err := other.Save(n); err != nil {
		t.Fatal(err)
	}
	if err := other.Register(ctx, base, "ada@example.com", testPassword, recovery); err != nil {
		t.Fatal(err)
	}
	if _, err := other.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	app.Press("id:gone-sign-in")
	app.WaitForGone("id:gone-sign-in", patience)
	app.WaitUntil(patience, func() bool { return strings.HasPrefix(s.status.GetUntracked(), "Synced") })
	if n := len(s.vault.Notes("")); n != 2 { // both texts
		t.Errorf("there are %d notes", n)
	}

	app.WaitFor("id:delete-account", patience)
	app.Advance(time.Second)
	app.Press("id:delete-account")
	app.WaitFor("id:delete-account-now", patience)
	app.Advance(time.Second)
	if !says(app, "Your notes stay on this device") || !says(app, "Backups of the server keep the account") {
		t.Errorf("before it deletes it says %q", app.Texts())
	}
	app.Type("id:dialog >> id:password", "wrong password")
	if app.Enabled("id:delete-account-now") {
		t.Error("it deletes without the confirmation")
	}
	app.Press("id:sure")
	app.Press("id:delete-account-now")
	app.WaitFor("id:problem", patience)
	app.Clear("id:dialog >> id:password")
	app.Type("id:dialog >> id:password", testPassword)
	app.Press("id:delete-account-now")
	app.WaitForGone("id:delete-account-now", patience)
	app.WaitFor("id:connect-sync", patience)
	if len(s.vault.Notes("")) != 2 || s.status.GetUntracked() != "On this device only" {
		t.Errorf("after it there are %d notes, and the status is %q", len(s.vault.Notes("")), s.status.GetUntracked())
	}
	if _, err := other.Sync(ctx); !errors.Is(err, vault.ErrAccountGone) {
		t.Errorf("the other device gets %v", err)
	}
}
