package vault

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ultrafastwork/selenote-desktop/internal/crypt"
	"github.com/ultrafastwork/selenote-desktop/internal/remote"
	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

const (
	password = "correct horse"
	email    = "ada@example.com"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newVault(t *testing.T) (*Vault, string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "my vault.db")
	v, recovery, err := Create(path, password)
	must(t, err)
	t.Cleanup(func() { v.Close() })
	return v, path, recovery
}

func add(t *testing.T, v *Vault, title string) Note {
	t.Helper()
	n := v.NewNote()
	n.Title, n.Doc, n.Text = title, `{"type":"doc"}`, "body of "+title
	n, err := v.Save(n)
	must(t, err)
	return n
}

func titles(v *Vault) map[string]int {
	out := map[string]int{}
	for _, n := range v.Notes("") {
		out[n.Title]++
	}
	return out
}

func TestVaultKeepsNotesEncrypted(t *testing.T) {
	t.Parallel()
	v, path, _ := newVault(t)
	n := add(t, v, "Zanzibar")
	gone := add(t, v, "Gone")
	must(t, v.Delete(gone.ID))
	must(t, v.Close())

	files, err := filepath.Glob(path + "*")
	must(t, err)
	for _, f := range files {
		b, err := os.ReadFile(f)
		must(t, err)
		if bytes.Contains(b, []byte("Zanzibar")) {
			t.Fatalf("%s holds a title in the clear", filepath.Base(f))
		}
	}
	if _, err := Unlock(path, "wrong password"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("a wrong password gives %v", err)
	}
	v, err = Unlock(path, password)
	must(t, err)
	defer v.Close()
	if got, ok := v.Get(n.ID); !ok || got.Text != "body of Zanzibar" {
		t.Fatalf("note after unlock = %+v, %v", got, ok)
	}
	if len(v.Notes("")) != 1 || len(v.Notes("BODY zan")) != 1 || len(v.Notes("zan nothing")) != 0 {
		t.Fatal("the search finds other notes than it should")
	}
	if _, _, err := Create(path, password); !errors.Is(err, ErrExists) {
		t.Fatalf("creating over a vault gives %v", err)
	}
}

func TestLocalPasswordChangeAndRecovery(t *testing.T) {
	t.Parallel()
	v, path, recovery := newVault(t)
	add(t, v, "Kept")
	ctx := t.Context()
	if err := v.ChangePassword(ctx, "wrong password", "new password 1"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("change with a wrong password gives %v", err)
	}
	must(t, v.ChangePassword(ctx, password, "new password 1"))
	must(t, v.Close())
	if _, err := Unlock(path, password); !errors.Is(err, ErrWrongPassword) {
		t.Fatal("the old password still opens the vault")
	}
	if _, err := Recover(ctx, path, "AAAA-AAAA-AAAA-AAAA-AAAA-AAAA-AAAA-AAAA", "new password 2"); !errors.Is(err, ErrWrongRecovery) {
		t.Fatal("another recovery key opens the vault")
	}
	v, err := Recover(ctx, path, recovery, "new password 2")
	must(t, err)
	must(t, v.Close())
	v, err = Unlock(path, "new password 2")
	must(t, err)
	defer v.Close()
	if titles(v)["Kept"] != 1 {
		t.Fatal("the note is gone")
	}
}

func syncNow(t *testing.T, v *Vault) bool {
	t.Helper()
	changed, err := v.Sync(t.Context())
	must(t, err)
	return changed
}

// TestTwoDevices runs through what two devices of one account meet, against the real server.
func TestTwoDevices(t *testing.T) {
	t.Parallel()
	base := servertest.Start(t)
	ctx := t.Context()
	a, aPath, recovery := newVault(t)
	shared := add(t, a, "Shared")
	for i := range 250 { // more than a page and a batch
		add(t, a, fmt.Sprint("Note ", i))
	}
	if err := a.Register(ctx, base, email, password, "AAAA-AAAA-AAAA-AAAA-AAAA-AAAA-AAAA-AAAA"); !errors.Is(err, ErrWrongRecovery) {
		t.Fatalf("registering with another recovery key gives %v", err)
	}
	must(t, a.Register(ctx, base, email, password, recovery))
	syncNow(t, a)
	if syncNow(t, a) {
		t.Fatal("a sync with nothing new changed notes")
	}

	bPath := filepath.Join(t.TempDir(), "b.db")
	if _, err := SignIn(ctx, bPath, base, email, "wrong password"); !errors.Is(err, ErrWrongPassword) || Exists(bPath) {
		t.Fatalf("a wrong sign-in gives %v", err)
	}
	b, err := SignIn(ctx, bPath, base, email, password)
	must(t, err)
	defer func() { b.Close() }()
	syncNow(t, b)
	if n := len(b.Notes("")); n != 251 {
		t.Fatalf("the second device has %d notes", n)
	}

	// An edit travels.
	n, _ := b.Get(shared.ID)
	n.Title = "Shared 2"
	n, err = b.Save(n)
	must(t, err)
	syncNow(t, b)
	onA, _ := a.Get(shared.ID) // as an editor holds it through the sync
	syncNow(t, a)
	if titles(a)["Shared 2"] != 1 {
		t.Fatal("the edit did not arrive")
	}

	// Saving what was read before the sync keeps both.
	onA.Title = "Typed late"
	late, err := a.Save(onA)
	must(t, err)
	if late.ID == shared.ID || titles(a)["Shared 2"] != 1 || titles(a)["Typed late (conflict copy)"] != 1 {
		t.Fatalf("a late save gives %v", titles(a)["Typed late (conflict copy)"])
	}

	// Edits of both devices are both kept, on both.
	n.Title = "From B"
	_, err = b.Save(n)
	must(t, err)
	n, _ = a.Get(shared.ID)
	n.Title = "From A"
	_, err = a.Save(n)
	must(t, err)
	syncNow(t, a)
	syncNow(t, b)
	syncNow(t, a)
	for name, v := range map[string]*Vault{"a": a, "b": b} {
		if got := titles(v); got["From A"] != 1 || got["From B (conflict copy)"] != 1 || got["From B"] != 0 {
			t.Fatalf("%s has lost an edit", name)
		}
	}

	// A deletion travels, but not over an edit.
	must(t, a.Delete(shared.ID))
	syncNow(t, a)
	n, _ = b.Get(shared.ID)
	n.Title = "Still needed"
	_, err = b.Save(n)
	must(t, err)
	syncNow(t, b)
	if _, ok := b.Get(shared.ID); ok || titles(b)["Still needed (conflict copy)"] != 1 {
		t.Fatal("a deletion on one device took an edit on the other")
	}

	// A changed password ends the other device's session until it is given the new one.
	must(t, a.ChangePassword(ctx, password, "new password 1"))
	syncNow(t, a)
	if _, err := b.Sync(ctx); !remote.IsUnauthorized(err) {
		t.Fatalf("sync after a password change gives %v", err)
	}
	must(t, b.Reconnect(ctx, "new password 1"))
	syncNow(t, b)
	must(t, b.Close())
	b, err = Unlock(bPath, "new password 1")
	must(t, err)
	syncNow(t, b)

	// So does a recovery.
	must(t, a.Close())
	a, err = Recover(ctx, aPath, recovery, "new password 2")
	must(t, err)
	defer a.Close()
	syncNow(t, a)
	if len(a.Notes("")) != len(b.Notes("")) {
		t.Fatalf("the devices have %d and %d notes", len(a.Notes("")), len(b.Notes("")))
	}

	// A disconnected vault keeps its notes and can start over elsewhere.
	want := len(a.Notes(""))
	must(t, a.Disconnect(ctx))
	if _, err := a.Sync(ctx); !errors.Is(err, ErrNoAccount) {
		t.Fatalf("sync after disconnecting gives %v", err)
	}
	must(t, a.Register(ctx, base, "other@example.com", "new password 2", recovery))
	syncNow(t, a)
	if len(a.Notes("")) != want {
		t.Fatal("disconnecting lost notes")
	}
}

// TestEditDuringPush saves a note while the server is answering a push of it.
func TestEditDuringPush(t *testing.T) {
	t.Parallel()
	base := servertest.Start(t)
	target, err := url.Parse(base)
	must(t, err)
	var during func()
	proxy := httputil.NewSingleHostReverseProxy(target)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == "/v1/items" && during != nil {
			f := during
			during = nil
			f()
		}
		proxy.ServeHTTP(w, r)
	}))
	defer front.Close()

	v, path, recovery := newVault(t)
	must(t, v.Register(t.Context(), front.URL, email, password, recovery))
	n := add(t, v, "First")
	during = func() {
		n.Title = "Second"
		if _, err := v.Save(n); err != nil {
			t.Error(err)
		}
	}
	syncNow(t, v)
	must(t, v.Close())
	v, err = Unlock(path, password) // the blob must open under its new revision
	must(t, err)
	defer v.Close()
	syncNow(t, v)
	b, err := SignIn(t.Context(), filepath.Join(t.TempDir(), "b.db"), base, email, password)
	must(t, err)
	defer b.Close()
	syncNow(t, b)
	if got := titles(b); len(got) != 1 || got["Second"] != 1 {
		t.Fatalf("the other device has %v", got)
	}
}

func TestServerAddress(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"notes.example.com/": "https://notes.example.com", "http://127.0.0.1:8787": "http://127.0.0.1:8787", "http://localhost:1": "http://localhost:1"} {
		if got, err := remote.NormalizeURL(in); err != nil || got != want {
			t.Errorf("%q = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "http://notes.example.com", "http://127.0.0.1.evil.com", "ftp://x", "https://user:pw@x"} {
		if got, err := remote.NormalizeURL(in); err == nil {
			t.Errorf("accepted %q as %q", in, got)
		}
	}
}

func TestSyncStopsWithContext(t *testing.T) {
	t.Parallel()
	base := servertest.Start(t)
	v, _, recovery := newVault(t)
	must(t, v.Register(t.Context(), base, email, password, recovery))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := v.Sync(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled sync gives %v", err)
	}
}

// BenchmarkVault measures a large vault: 5,000 notes of about 2 KB.
func BenchmarkVault(b *testing.B) {
	path := filepath.Join(b.TempDir(), "big.db")
	v, _, err := Create(path, password)
	if err != nil {
		b.Fatal(err)
	}
	text := strings.Repeat("lorem ipsum dolor sit amet ", 40)
	var last Note
	for i := range 5000 {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = fmt.Sprint("Note ", i), text, text
		if last, err = v.Save(n); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("Save", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			last.Title = fmt.Sprint("Edit ", i)
			if last, err = v.Save(last); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Search", func(b *testing.B) {
		for b.Loop() {
			v.Notes("lorem 4999")
		}
	})
	v.Close()
	b.Run("Unlock", func(b *testing.B) {
		for b.Loop() {
			v, err := Unlock(path, password)
			if err != nil {
				b.Fatal(err)
			}
			v.Close()
		}
	})
}

// TestMarks keeps tags, pins, stars and the trash through a save and an unlock, without making the note look edited.
func TestMarks(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "vault.db")
	v, _, err := Create(path, password)
	must(t, err)
	n := v.NewNote()
	n.Title = "Marked"
	n, err = v.Save(n)
	must(t, err)
	edited := n.Updated
	n.Tags, n.Pinned, n.Starred, n.Trashed = []string{"home", "work"}, true, true, edited.Add(1)
	n, err = v.Save(n)
	must(t, err)
	if !n.Updated.Equal(edited) {
		t.Error("a mark counts as an edit")
	}
	must(t, v.Close())
	v, err = Unlock(path, password)
	must(t, err)
	defer v.Close()
	got, ok := v.Get(n.ID)
	if !ok || !got.sameContent(n) {
		t.Fatalf("got %+v, want %+v", got, n)
	}
}

// TestReplaceRecovery replaces the recovery key on one device: from then on only the new one opens the vault, on the others too.
func TestReplaceRecovery(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	a, aPath, first := newVault(t)
	add(t, a, "Kept")
	if _, err := a.ReplaceRecovery(ctx, "wrong password"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("a wrong password gives %v", err)
	}
	second, err := a.ReplaceRecovery(ctx, password)
	must(t, err)
	base := servertest.Start(t)
	if err := a.Register(ctx, base, email, password, first); !errors.Is(err, ErrWrongRecovery) {
		t.Fatalf("the replaced key still counts: %v", err)
	}
	must(t, a.Register(ctx, base, email, password, second))
	syncNow(t, a)
	bPath := filepath.Join(t.TempDir(), "b.db")
	b, err := SignIn(ctx, bPath, base, email, password)
	must(t, err)
	syncNow(t, b)

	// Both devices replace it, one after the other.
	third, err := b.ReplaceRecovery(ctx, password)
	must(t, err)
	syncNow(t, b)
	fourth, err := a.ReplaceRecovery(ctx, password)
	must(t, err)
	syncNow(t, a)
	syncNow(t, b)
	for name, v := range map[string]*Vault{"a": a, "b": b} {
		if n := len(v.Notes("")); n != 1 {
			t.Errorf("%s has %d notes", name, n)
		}
	}
	must(t, a.Close())
	must(t, b.Close())
	for _, old := range []string{first, second, third} {
		for _, path := range []string{aPath, bPath} {
			if _, err := Recover(ctx, path, old, "new password 1"); !errors.Is(err, ErrWrongRecovery) {
				t.Fatalf("a replaced key gives %v", err)
			}
		}
	}
	b, err = Recover(ctx, bPath, fourth, "new password 1")
	must(t, err)
	defer b.Close()
	syncNow(t, b)
	if titles(b)["Kept"] != 1 {
		t.Fatal("the note is gone")
	}

	// Without the server nothing changes: the key in hand must stay good.
	b.account.Server = "http://127.0.0.1:1"
	if _, err := b.ReplaceRecovery(ctx, "new password 1"); err == nil {
		t.Fatal("the key was replaced without the server")
	}
	rkeys, err := crypt.RecoveryKeys(fourth)
	must(t, err)
	if _, err := unwrap(b.db, metaRecovery, rkeys.Wrap); err != nil {
		t.Fatalf("a failed replacement broke the key: %v", err)
	}
}
