package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// TestRestoredServer takes the user through a server that was put back to a backup, with a password that was changed since.
func TestRestoredServer(t *testing.T) {
	server := servertest.Run(t)
	const email = "ada@example.com"
	path := filepath.Join(t.TempDir(), "vault.db")
	v, recovery, err := vault.Create(path, testPassword)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(err)
	ctx := t.Context()
	write := func(v *vault.Vault, id, text string) string {
		t.Helper()
		n, ok := v.Get(id)
		if !ok {
			n = v.NewNote()
			n.Title = "Plans"
		}
		n.Text, n.Doc = text, `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"`+text+`"}]}]}`
		n, err := v.Save(n)
		check(err)
		return n.ID
	}
	sync := func(v *vault.Vault) {
		t.Helper()
		_, err := v.Sync(ctx)
		check(err)
	}
	id := write(v, "", "Buy a boat")
	check(v.Register(ctx, server.Base, email, testPassword, recovery))
	sync(v)
	other, err := vault.SignIn(ctx, filepath.Join(t.TempDir(), "other.db"), server.Base, email, testPassword)
	check(err)
	defer other.Close()
	sync(other)
	server.Backup("copy.db")
	write(v, id, "Buy a red boat")
	const newer = "a newer password"
	check(v.ChangePassword(ctx, testPassword, newer))
	sync(v)
	check(v.Close())

	server.Restore("copy.db")
	check(other.Reconnect(ctx, testPassword))
	if _, err := other.Sync(ctx); err == nil {
		t.Fatal("the other device goes on without a question")
	}
	check(other.AcceptRestore())
	sync(other)
	write(other, id, "Buy a blue boat")
	sync(other)

	var s *state
	app := startState(t, path, &s)
	app.Type("id:password", newer)
	app.Press("id:unlock")
	app.WaitFor("id:reconnect", patience)
	app.Advance(time.Second)
	app.Type("id:dialog >> id:password", newer)
	app.Press("id:reconnect")
	app.WaitFor("id:problem", patience)
	if got := app.Find("id:problem").Text; !strings.Contains(got, "the password from that time") {
		t.Errorf("after the newer password it says %q", got)
	}
	app.Clear("id:dialog >> id:password")
	app.Type("id:dialog >> id:password", testPassword)
	app.Press("id:reconnect")
	app.WaitFor("id:restored-go-on", patience)
	app.Advance(time.Second)
	app.Press("id:restored-later")
	app.WaitForGone("id:restored-go-on", patience)

	// A change waits, and does not bring the question back.
	app.Post(func() { s.syncIn(0) })
	app.Advance(2 * syncEvery)
	if app.Exists("id:restored-go-on") || !strings.HasPrefix(app.Find("id:status").Text, "Sync is paused") {
		t.Errorf("after Not now the status is %q", app.Find("id:status").Text)
	}
	app.Post(func() { s.openSettings() })
	app.Post(func() { s.page.Set(pageSync) })
	app.WaitFor("id:go-on", patience)
	app.Press("id:go-on")
	app.WaitFor("id:restored-go-on", patience)
	app.Advance(time.Second)
	app.Press("id:restored-later")
	app.Post(func() { s.backTo = panelNone; s.openPanel(panelNone) })
	app.WaitForGone("id:go-on", patience)
	app.Advance(time.Second)

	app.Press("id:sync")
	app.WaitFor("id:restored-go-on", patience)
	app.Advance(time.Second)
	app.Press("id:restored-go-on")
	app.WaitFor("id:compared-done", patience)
	if got := strings.Join(app.Texts(), " "); !strings.Contains(got, "1 note had changes on both sides") {
		t.Errorf("it says %q", got)
	}
	app.Advance(time.Second)
	app.Press("id:compared-done")
	app.WaitForGone("id:compared-done", patience)
	app.WaitUntil(patience, func() bool { return strings.HasPrefix(app.Find("id:status").Text, "Synced") })
	lockApp(app)

	sync(other)
	var texts []string
	for _, n := range other.Notes("") {
		texts = append(texts, n.Text)
	}
	if got := strings.Join(texts, ", "); len(texts) != 2 || !strings.Contains(got, "red") || !strings.Contains(got, "blue") {
		t.Errorf("the other device has %q", got)
	}
	if _, err := vault.Unlock(path, newer); err == nil {
		t.Error("the newer password still opens the vault, unlike what the question says")
	}
}
