package vault

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

func backup(t *testing.T, v *Vault, path string) string {
	t.Helper()
	to := filepath.Join(t.TempDir(), "copy of it.selenote")
	must(t, v.Backup(t.Context(), path, to))
	return to
}

// onlyFile fails when anything but the vault is beside it.
func onlyFile(t *testing.T, path string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(filepath.Dir(path), "*"))
	must(t, err)
	for _, f := range files {
		if f != path && f != path+"-wal" && f != path+"-shm" {
			t.Fatalf("%s is left behind", filepath.Base(f))
		}
	}
}

func TestBackup(t *testing.T) {
	t.Parallel()
	v, path, recovery := newVault(t)
	file, err := v.AddFile([]byte("a picture of Zanzibar"))
	must(t, err)
	n := add(t, v, "Zanzibar")
	n.Doc = withFile(file)
	n, err = v.Save(n)
	must(t, err)
	to := backup(t, v, path) // while the vault is open
	onlyFile(t, to)
	raw, err := os.ReadFile(to)
	must(t, err)
	if bytes.Contains(raw, []byte("Zanzibar")) {
		t.Fatal("a backup holds text in the clear")
	}
	if err := v.Backup(t.Context(), path, to); !errors.Is(err, os.ErrExist) {
		t.Fatalf("a backup over another gives %v", err)
	}
	add(t, v, "Later")
	must(t, v.ChangePassword(t.Context(), password, "new password 1"))

	fresh := filepath.Join(t.TempDir(), "sub", "vault.db")
	if _, err := NewFromBackup(fresh, to, Secret{Password: "new password 1"}); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("a password from after the backup gives %v", err)
	}
	onlyFile(t, fresh)
	b, err := NewFromBackup(fresh, to, Secret{Password: password})
	must(t, err)
	onlyFile(t, fresh)
	if got, _ := b.Get(n.ID); len(b.Notes("")) != 1 || got.Doc != n.Doc {
		t.Fatalf("the restored vault has %+v", b.Notes(""))
	}
	if data, err := b.File(file); err != nil || string(data) != "a picture of Zanzibar" {
		t.Fatalf("the attachment is %q, %v", data, err)
	}
	must(t, b.Close())
	b, err = Unlock(fresh, password)
	must(t, err)
	must(t, b.Close())
	if _, err := NewFromBackup(fresh, to, Secret{Password: password}); !errors.Is(err, ErrExists) {
		t.Fatalf("a restore over a vault gives %v", err)
	}

	other := filepath.Join(t.TempDir(), "vault.db")
	if _, err := NewFromBackup(other, to, Secret{Recovery: "AAAA-AAAA-AAAA-AAAA-AAAA-AAAA-AAAA-AAAA", Password: "new password 2"}); !errors.Is(err, ErrWrongRecovery) {
		t.Fatalf("another recovery key gives %v", err)
	}
	if _, err := NewFromBackup(other, to, Secret{Recovery: recovery, Password: "short"}); !errors.Is(err, ErrShortPassword) {
		t.Fatalf("a short password gives %v", err)
	}
	b, err = NewFromBackup(other, to, Secret{Recovery: recovery, Password: "new password 2"})
	must(t, err)
	must(t, b.Close())
	b, err = Unlock(other, "new password 2")
	must(t, err)
	must(t, b.Close())
	if after, err := os.ReadFile(to); err != nil || !bytes.Equal(after, raw) {
		t.Fatal("restoring changed the backup")
	}
	onlyFile(t, to)
}

func TestBackupFails(t *testing.T) {
	t.Parallel()
	v, path, _ := newVault(t)
	add(t, v, "Kept")
	if err := v.Backup(t.Context(), path, filepath.Join(t.TempDir(), "missing", "a")); err == nil {
		t.Fatal("a backup in a missing folder works")
	}
	to := filepath.Join(t.TempDir(), "a")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := v.Backup(ctx, path, to); err == nil {
		t.Fatal("a cancelled backup works")
	}
	if left, _ := filepath.Glob(filepath.Dir(to) + "/*"); len(left) != 0 {
		t.Fatalf("it leaves %q", left)
	}
	for name, content := range map[string]string{"empty": "", "text": "Some notes about a lot of things", "broken": "SQLite format 3\x00 and then nothing of use"} {
		bad := filepath.Join(t.TempDir(), name)
		must(t, os.WriteFile(bad, []byte(content), 0o600))
		if _, err := NewFromBackup(filepath.Join(t.TempDir(), "vault.db"), bad, Secret{Password: password}); !errors.Is(err, ErrNotBackup) {
			t.Fatalf("a file that is %s gives %v", name, err)
		}
		if _, err := v.RestoreFrom(t.Context(), path, bad, Secret{Password: password}); !errors.Is(err, ErrNotBackup) {
			t.Fatalf("a file that is %s gives %v", name, err)
		}
	}
	onlyFile(t, path)
	if titles(v)["Kept"] != 1 {
		t.Fatal("the note is gone")
	}
}

func TestState(t *testing.T) {
	t.Parallel()
	v, path, _ := newVault(t)
	state := func() string {
		t.Helper()
		s, err := State(t.Context(), path)
		must(t, err)
		return s
	}
	seen := map[string]string{}
	differs := func(what string) {
		t.Helper()
		if was, ok := seen[state()]; ok {
			t.Fatalf("%s leaves the state of %s", what, was)
		}
		seen[state()] = what
	}
	differs("nothing")
	n := add(t, v, "A note")
	differs("a note")
	n.Pinned = true
	_, err := v.Save(n)
	must(t, err)
	differs("a pin")
	_, err = v.AddFile([]byte("x"))
	must(t, err)
	differs("a file")
	must(t, v.ChangePassword(t.Context(), password, "new password 1"))
	differs("a password")
	before := state()
	b := Backups{Every: "day", Dir: `D:\Zanzibar`, Keep: 5, Tag: "ab12cd", Last: time.Unix(1_800_000_000, 0).UTC(), State: before}
	must(t, v.SetBackups(b))
	if got, err := v.Backups(); err != nil || got != b {
		t.Fatalf("the backup settings are %+v, %v", got, err)
	}
	if state() != before {
		t.Fatal("noting a backup counts as a change")
	}
	must(t, v.Close())
	raw, err := os.ReadFile(path)
	must(t, err)
	if bytes.Contains(raw, []byte("Zanzibar")) {
		t.Fatal("the folder is in the clear")
	}
}

func TestRestoreFrom(t *testing.T) {
	t.Parallel()
	v, path, _ := newVault(t)
	at := time.Now().Add(-48 * time.Hour)
	v.now = func() time.Time { return at }
	file, err := v.AddFile([]byte("photo"))
	must(t, err)
	book, err := v.AddNotebook("Recipes", "", "")
	must(t, err)
	must(t, v.PinTag("home", true))
	must(t, v.PinTag("work", true))
	same, changed, gone, binned := add(t, v, "Same"), add(t, v, "Changed"), add(t, v, "Gone"), add(t, v, "Binned")
	gone.Notebooks = []string{book.ID}
	at = at.Add(time.Hour)
	gone.Doc, gone.Text = withFile(file), "with a photo"
	gone, err = v.Save(gone)
	must(t, err)
	binned.Trashed = at
	_, err = v.Save(binned)
	must(t, err)
	to := backup(t, v, path)

	at = at.Add(time.Hour)
	changed.Doc, changed.Text = `{"type":"doc","content":[]}`, "newer"
	changed, err = v.Save(changed)
	must(t, err)
	must(t, v.Delete(gone.ID))
	must(t, v.Delete(binned.ID))
	must(t, v.DeleteNotebook(book.ID))
	must(t, v.PinTag("work", false))
	late := add(t, v, "Late")
	at = time.Now()
	must(t, v.Tidy())
	if v.FileSize(file) >= 0 {
		t.Fatal("the photo should be gone")
	}

	if _, err := v.RestoreFrom(t.Context(), path, to, Secret{Password: "wrong password"}); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("a wrong password gives %v", err)
	}
	versions := func(id string) int {
		t.Helper()
		vs, err := v.Versions(id)
		must(t, err)
		return len(vs)
	}
	was := versions(changed.ID)
	r, err := v.RestoreFrom(t.Context(), path, to, Secret{Password: password})
	must(t, err)
	if r != (Restored{Notes: 2, Notebooks: 1, Files: 1, Changed: 1, Same: 1}) {
		t.Fatalf("it reports %+v", r)
	}
	onlyFile(t, path)
	check := func() {
		t.Helper()
		if got, ok := v.Get(gone.ID); !ok || got.Doc != gone.Doc || !got.Updated.Equal(gone.Updated) || len(got.Notebooks) != 1 {
			t.Fatalf("the deleted note is %+v, %v", got, ok)
		}
		if versions(gone.ID) != 1 {
			t.Fatal("the history of the deleted note is gone")
		}
		if data, err := v.File(file); err != nil || string(data) != "photo" {
			t.Fatalf("the photo is %q, %v", data, err)
		}
		if got, _ := v.Get(binned.ID); time.Since(got.Trashed) > time.Minute {
			t.Fatalf("the note in the trash went there %v", got.Trashed)
		}
		if got, _ := v.Get(changed.ID); got.Text != "newer" {
			t.Fatalf("the changed note says %q", got.Text)
		}
		if _, ok := v.Get(late.ID); !ok {
			t.Fatal("a note from after the backup is gone")
		}
		if got, _ := v.Get(same.ID); got.Title != "Same" || len(v.Notes("")) != 5 || len(v.Notebooks()) != 1 || len(v.PinnedTags()) != 2 {
			t.Fatalf("the vault has %v", titles(v))
		}
		vs, err := v.Versions(changed.ID)
		must(t, err)
		if len(vs) != max(was, 1) || vs[0].Text != "body of Changed" {
			t.Fatalf("the versions are %+v", vs)
		}
	}
	check()
	if r, err = v.RestoreFrom(t.Context(), path, to, Secret{Password: password}); err != nil || r != (Restored{Changed: 1, Same: 3}) {
		t.Fatalf("a second time gives %+v, %v", r, err)
	}
	check()
	must(t, v.Close())
	v, err = Unlock(path, password)
	must(t, err)
	defer v.Close()
	check()

	// Another vault takes them too, under its own key.
	o, opath, _ := newVault(t)
	if r, err = o.RestoreFrom(t.Context(), opath, to, Secret{Password: password}); err != nil || r.Notes != 4 || r.Files != 1 {
		t.Fatalf("another vault gets %+v, %v", r, err)
	}
	if data, err := o.File(file); err != nil || string(data) != "photo" {
		t.Fatalf("its photo is %q, %v", data, err)
	}
	// What a note said in the backup joins its versions when they lack it.
	n, _ := o.Get(changed.ID)
	n.Doc, n.Text = `{"type":"doc","content":[{"type":"paragraph"}]}`, "other"
	_, err = o.Save(n)
	must(t, err)
	_, err = o.db.Exec(`DELETE FROM versions`)
	must(t, err)
	if r, err = o.RestoreFrom(t.Context(), opath, to, Secret{Password: password}); err != nil || r != (Restored{Changed: 1, Same: 3}) {
		t.Fatalf("a changed note gives %+v, %v", r, err)
	}
	if vs, err := o.Versions(changed.ID); err != nil || len(vs) != 1 || vs[0].Text != "body of Changed" {
		t.Fatalf("its versions are %+v, %v", vs, err)
	}
}

// TestRestoreAndSync brings a note back that was deleted on every device, and checks what a new vault from a backup does with the account.
func TestRestoreAndSync(t *testing.T) {
	t.Parallel()
	server := servertest.Start(t)
	a, path, recovery := newVault(t)
	n := add(t, a, "Dear")
	must(t, a.Register(t.Context(), server, "backup@example.com", password, recovery))
	syncNow(t, a)
	b, err := SignIn(t.Context(), filepath.Join(t.TempDir(), "b.db"), server, "backup@example.com", password)
	must(t, err)
	defer b.Close()
	syncNow(t, b)
	to := backup(t, a, path)
	inside, err := Unlock(backup(t, a, path), password)
	must(t, err)
	if inside.account == nil || inside.account.Token != "" || inside.account.Email != "backup@example.com" || a.account.Token == "" {
		t.Fatalf("the backup's account is %+v", inside.account)
	}
	must(t, inside.Close())
	must(t, a.Delete(n.ID))
	syncNow(t, a)
	syncNow(t, b)
	if len(b.Notes("")) != 0 {
		t.Fatal("the note should be gone")
	}
	_, err = a.RestoreFrom(t.Context(), path, to, Secret{Password: password})
	must(t, err)
	syncNow(t, a)
	syncNow(t, b)
	if titles(a)["Dear"] != 1 || titles(b)["Dear"] != 1 || len(b.Notes("")) != 1 {
		t.Fatalf("after the restore there are %v and %v", titles(a), titles(b))
	}

	c, err := NewFromBackup(filepath.Join(t.TempDir(), "c.db"), to, Secret{Password: password})
	must(t, err)
	defer c.Close()
	if _, _, ok := c.Account(); ok || titles(c)["Dear"] != 1 {
		t.Fatal("the new vault should have the note and no account")
	}
	must(t, c.Register(t.Context(), servertest.Start(t), "backup@example.com", password, recovery))
	syncNow(t, c)
}
