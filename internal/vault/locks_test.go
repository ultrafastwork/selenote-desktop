package vault

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

const lockPassword = "a second horse"

func textDoc(text string) string {
	return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + text + `"}]}]}`
}

func newLock(t *testing.T, v *Vault) (id, recovery string) {
	t.Helper()
	recovery, err := v.CreateLock(lockPassword)
	must(t, err)
	return v.Locks()[0].ID, recovery
}

func revealed(t *testing.T, v *Vault, id string) Note {
	t.Helper()
	n, ok := v.Get(id)
	if !ok {
		t.Fatal("the note is gone")
	}
	n, err := v.Reveal(n)
	must(t, err)
	return n
}

// noTrace fails if the vault, unlocked but with its locks closed, has the words anywhere.
func noTrace(t *testing.T, v *Vault, words string) {
	t.Helper()
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, e := range v.notes {
		if strings.Contains(e.note.Doc+e.note.Text+e.note.Title+e.low, words) {
			t.Errorf("the item %q (%s) has the words", e.note.Title, e.note.Kind)
		}
		all, err := v.rawVersions(v.db, e.note.ID)
		must(t, err)
		for _, ver := range all {
			if strings.Contains(ver.Doc+ver.Text, words) {
				t.Errorf("a version of %q has the words", e.note.Title)
			}
		}
	}
	files, err := v.localFiles("")
	must(t, err)
	for id := range files {
		data, err := v.RawFile(id)
		must(t, err)
		if bytes.Contains(data, []byte(words)) {
			t.Error("an attachment has the words")
		}
	}
}

func TestLockNote(t *testing.T) {
	t.Parallel()
	v, path, _ := newVault(t)
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	v.now = func() time.Time { return now }
	file, err := v.AddFile([]byte("the secret scan"))
	must(t, err)
	n := v.NewNote()
	n.Title, n.Doc, n.Text, n.Tags = "Bank", withFile(file), "the secret one", []string{"home"}
	n, err = v.Save(n)
	must(t, err)
	now = now.Add(time.Hour)
	n.Doc, n.Text = strings.Replace(withFile(file), `"content":[`, `"content":[{"type":"paragraph","content":[{"type":"text","text":"the secret two"}]},`, 1), "the secret two"
	plain, err := v.Save(n)
	must(t, err)
	if _, err := v.CreateLock("short"); !errors.Is(err, ErrShortPassword) {
		t.Errorf("a short password gives %v", err)
	}
	if _, err := v.CreateLock(password); !errors.Is(err, ErrSamePassword) {
		t.Errorf("the vault's password gives %v", err)
	}
	lock, recovery := newLock(t, v)
	now = now.Add(time.Hour)
	must(t, v.LockNote(n.ID, lock))
	must(t, v.LockNote(n.ID, lock))

	got, _ := v.Get(n.ID)
	if got.Locked != lock || got.Open || got.Text != "" || got.Title != "Bank" || !got.Updated.Equal(plain.Updated) || len(got.Tags) != 1 {
		t.Fatalf("locked it is %+v", got)
	}
	open := revealed(t, v, n.ID)
	if open.Text != "the secret two" || !strings.Contains(open.Doc, "the secret two") || !open.Open {
		t.Fatalf("it reads %+v", open)
	}
	copied := fileRefs(open.Doc)
	if len(copied) != 1 || copied[0] == file {
		t.Fatalf("its attachments are %q", copied)
	}
	if data, err := v.File(copied[0]); err != nil || string(data) != "the secret scan" {
		t.Fatalf("its attachment is %q, %v", data, err)
	}
	if _, err := v.RawFile(file); !errors.Is(err, ErrNoFile) {
		t.Errorf("the attachment without a lock is still here: %v", err)
	}
	if all, err := v.Versions(n.ID); err != nil || len(all) != 1 || all[0].Text != "the secret one" || all[0].Hidden {
		t.Fatalf("its versions are %+v, %v", all, err)
	}

	must(t, v.CloseLocks())
	noTrace(t, v, "secret")
	if len(v.Notes("secret")) != 0 || len(v.Notes("bank")) != 1 {
		t.Error("the search does not go by the title alone")
	}
	got, _ = v.Get(n.ID)
	if _, err := v.Reveal(got); !errors.Is(err, ErrLockClosed) {
		t.Errorf("a closed lock gives %v", err)
	}
	if _, err := v.File(copied[0]); !errors.Is(err, ErrLockClosed) {
		t.Errorf("an attachment under a closed lock gives %v", err)
	}
	if _, err := v.Save(open); !errors.Is(err, ErrLockClosed) {
		t.Errorf("a change under a closed lock gives %v", err)
	}
	all, err := v.Versions(n.ID)
	if err != nil || len(all) != 1 || !all[0].Hidden || all[0].Doc+all[0].Text != "" {
		t.Fatalf("under a closed lock the versions are %+v, %v", all, err)
	}
	if _, err := v.Restore(n.ID, all[0]); !errors.Is(err, ErrLockClosed) {
		t.Errorf("a hidden version is restored: %v", err)
	}
	got.Pinned, got.Title = true, "Bank account"
	got, err = v.Save(got)
	must(t, err)

	must(t, v.Close())
	v, err = Unlock(path, password)
	must(t, err)
	defer func() { v.Close() }()
	if err := v.OpenLock(lock, password); !errors.Is(err, ErrLockPassword) {
		t.Errorf("the vault's password gives %v", err)
	}
	must(t, v.OpenLock(lock, lockPassword))
	if again := revealed(t, v, n.ID); again.Doc != open.Doc || again.Text != open.Text || !again.Pinned || again.Title != "Bank account" {
		t.Fatalf("opened again it is %+v", again)
	}

	const fresh = "a third horse"
	if err := v.ChangeLockPassword(lock, "wrong horse", fresh); !errors.Is(err, ErrLockPassword) {
		t.Errorf("a wrong password changes it: %v", err)
	}
	must(t, v.ChangeLockPassword(lock, lockPassword, fresh))
	if err := v.ChangePassword(t.Context(), password, fresh); !errors.Is(err, ErrSamePassword) {
		t.Errorf("the vault takes the lock's password: %v", err)
	}
	must(t, v.CloseLocks())
	if err := v.OpenLock(lock, lockPassword); !errors.Is(err, ErrLockPassword) {
		t.Errorf("the old password gives %v", err)
	}
	must(t, v.OpenLock(lock, fresh))
	must(t, v.CloseLocks())
	if err := v.RecoverLock(lock, strings.Repeat("A", 32), lockPassword); !errors.Is(err, ErrLockRecovery) {
		t.Errorf("another recovery key gives %v", err)
	}
	must(t, v.RecoverLock(lock, recovery, lockPassword))
	next, err := v.ReplaceLockRecovery(map[string]string{lock: lockPassword})
	must(t, err)
	must(t, v.CloseLocks())
	if err := v.RecoverLock(lock, recovery, fresh); !errors.Is(err, ErrLockRecovery) {
		t.Errorf("the replaced recovery key gives %v", err)
	}
	must(t, v.RecoverLock(lock, next, fresh))
	if again := revealed(t, v, n.ID); again.Doc != open.Doc {
		t.Fatal("the text changed")
	}

	// Without the lock it is as before, for good.
	must(t, v.UnlockNote(n.ID))
	must(t, v.CloseLocks())
	got, _ = v.Get(n.ID)
	if got.Locked != "" || got.Text != "the secret two" {
		t.Fatalf("without its lock it is %+v", got)
	}
	if data, err := v.File(fileRefs(got.Doc)[0]); err != nil || string(data) != "the secret scan" {
		t.Fatalf("without its lock the attachment is %q, %v", data, err)
	}
	if all, err := v.Versions(n.ID); err != nil || len(all) != 2 || all[1].Text != "the secret one" { // the new title made one
		t.Fatalf("without its lock the versions are %+v, %v", all, err)
	}
}

func TestWriteLocked(t *testing.T) {
	t.Parallel()
	v, _, _ := newVault(t)
	defer v.Close()
	lock, _ := newLock(t, v)
	n := v.NewNote()
	n.Title, n.Doc, n.Text = "Diary", textDoc("one"), "one"
	n, err := v.Save(n)
	must(t, err)
	stale := n
	must(t, v.LockNote(n.ID, lock))

	// An editor from before the lock cannot take it off.
	stale.Doc, stale.Text = textDoc("typed meanwhile"), "typed meanwhile"
	c, err := v.Save(stale)
	must(t, err)
	if got, _ := v.Get(n.ID); c.ID == n.ID || got.Locked != lock {
		t.Fatal("a change without the lock took it off")
	}
	must(t, v.Delete(c.ID))

	open := revealed(t, v, n.ID)
	before, _ := v.Get(n.ID)
	same, err := v.Save(open)
	must(t, err)
	if now, _ := v.Get(n.ID); now.Doc != before.Doc || same.Doc != open.Doc {
		t.Error("saving the same text sealed it anew")
	}
	scan, err := v.AddFile([]byte("scan"))
	must(t, err)
	long := strings.Repeat("private words ", 10)
	open.Doc = strings.Replace(textDoc(long), `"content":[`, `"content":[{"type":"image","attrs":{"src":"`+ImagePrefix+scan+`"}},`, 1)
	open.Text = long
	typed := open.Doc
	open, err = v.Save(open)
	must(t, err)
	if !open.Open || open.Text != long || fileRefs(open.Doc)[0] == scan {
		t.Fatalf("saved it is %+v", open)
	}
	// The editor goes on with the attachment it knows.
	sealed, _ := v.Get(n.ID)
	again := open
	again.Doc = typed
	again, err = v.Save(again)
	must(t, err)
	if now, _ := v.Get(n.ID); now.Doc != sealed.Doc || again.Doc != open.Doc {
		t.Error("the attachment is sealed twice")
	}
	// Deleting most of it keeps what it said.
	open.Doc, open.Text = textDoc("x"), "x"
	open, err = v.Save(open)
	must(t, err)
	all, err := v.Versions(n.ID)
	must(t, err)
	if len(all) == 0 || all[0].Text != long {
		t.Fatalf("the versions are %+v", all)
	}
	back, err := v.Restore(n.ID, all[0])
	must(t, err)
	if !back.Open || back.Text != long || back.Locked != lock {
		t.Fatalf("restored it is %+v", back)
	}

	// A picture copied into another note is there without the lock.
	other := v.NewNote()
	other.Title, other.Doc = "Other", withFile(fileRefs(back.Doc)[0])
	other, err = v.Save(other)
	must(t, err)
	d, err := v.Duplicate(n.ID)
	must(t, err)
	if d.Locked != lock || revealed(t, v, d.ID).Text != long {
		t.Error("a copy is not under the lock")
	}
	must(t, v.CloseLocks())
	if data, err := v.File(fileRefs(other.Doc)[0]); err != nil || string(data) != "scan" {
		t.Errorf("the copied picture is %q, %v", data, err)
	}
	noTrace(t, v, "private")
}

func TestLockTooLarge(t *testing.T) {
	t.Parallel()
	v, _, _ := newVault(t)
	defer v.Close()
	lock, _ := newLock(t, v)
	long := strings.Repeat("a", 3_300_000)
	n := v.NewNote()
	n.Title, n.Doc = "Long", textDoc(long)
	n, err := v.Save(n)
	must(t, err)
	if err := v.LockNote(n.ID, lock); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("a note too long for the lock gives %v", err)
	}
	if now, _ := v.Get(n.ID); now.Locked != "" || now.Doc != n.Doc {
		t.Fatal("the note changed")
	}
	away := v.NewNote()
	away.Title, away.Doc = "Away", withFile(NewID())
	away, err = v.Save(away)
	must(t, err)
	if err := v.LockNote(away.ID, lock); !errors.Is(err, ErrFileAway) {
		t.Fatalf("an attachment that is not here gives %v", err)
	}
}

// TestLockTravels takes a locked note through the server, a backup and a second device that had it without a lock.
func TestLockTravels(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	base := servertest.Start(t)
	a, aPath, recovery := newVault(t)
	must(t, a.Register(ctx, base, email, password, recovery))
	file, err := a.AddFile([]byte("the secret scan"))
	must(t, err)
	n := a.NewNote()
	n.Title, n.Text = "Bank", "the secret text, long enough to be worth keeping as a version"
	n.Doc = strings.Replace(textDoc(n.Text), `"content":[`, `"content":[{"type":"image","attrs":{"src":"`+ImagePrefix+file+`"}},`, 1)
	n, err = a.Save(n)
	must(t, err)
	early := backup(t, a, aPath)
	syncNow(t, a)
	b, err := SignIn(ctx, filepath.Join(t.TempDir(), "b.db"), base, email, password)
	must(t, err)
	defer func() { b.Close() }()
	syncNow(t, b)

	lock, _ := newLock(t, a)
	must(t, a.LockNote(n.ID, lock))
	syncNow(t, a)
	syncNow(t, b)
	got, _ := b.Get(n.ID)
	if got.Locked != lock || len(b.Notes("")) != 1 {
		t.Fatalf("the other device has %+v", got)
	}
	all, err := b.Versions(n.ID)
	must(t, err)
	if len(all) != 1 || !all[0].Hidden {
		t.Fatalf("the other device shows the versions %+v", all)
	}
	must(t, b.OpenLock(lock, lockPassword))
	open := revealed(t, b, n.ID)
	if open.Text != n.Text {
		t.Fatalf("on the other device it reads %q", open.Text)
	}
	if data, err := b.File(fileRefs(open.Doc)[0]); err != nil || string(data) != "the secret scan" {
		t.Fatalf("on the other device the attachment is %q, %v", data, err)
	}
	b.now = func() time.Time { return time.Now().Add(2 * keepUnused) }
	must(t, b.Tidy())
	b.now = time.Now
	must(t, b.CloseLocks())
	noTrace(t, b, "secret")

	// Two devices change it at once: both texts stay, both under the lock.
	must(t, b.OpenLock(lock, lockPassword))
	x, y := revealed(t, a, n.ID), revealed(t, b, n.ID)
	x.Doc, x.Text = textDoc("from a"), "from a"
	_, err = a.Save(x)
	must(t, err)
	y.Doc, y.Text = textDoc("from b"), "from b"
	_, err = b.Save(y)
	must(t, err)
	syncNow(t, a)
	syncNow(t, b)
	syncNow(t, a)
	said := map[string]bool{}
	for _, n := range a.Notes("") {
		if n.Locked != lock {
			t.Errorf("%q lost its lock", n.Title)
		}
		said[revealed(t, a, n.ID).Text] = true
	}
	if !said["from a"] || !said["from b"] || len(said) != 2 {
		t.Fatalf("after two changes the notes say %v", said)
	}

	// Each makes a lock of its own: both stay.
	must(t, b.addLock(NewID(), "", lockParts{Version: lockVersion}, false))
	syncNow(t, b)
	syncNow(t, a)
	if all := a.Locks(); len(all) != 2 || all[0].ID != lock {
		t.Fatalf("the locks are %+v", all)
	}

	// Backups: one with the lock, and one from before it.
	late := backup(t, a, aPath)
	fresh, err := NewFromBackup(filepath.Join(t.TempDir(), "c.db"), late, Secret{Password: password})
	must(t, err)
	must(t, fresh.OpenLock(lock, lockPassword))
	if got := revealed(t, fresh, n.ID); !strings.HasPrefix(got.Text, "from ") {
		t.Fatalf("from a backup it reads %q", got.Text)
	}
	must(t, fresh.Close())
	must(t, a.CloseLocks())
	_, err = a.RestoreFrom(ctx, aPath, early, Secret{Password: password})
	must(t, err)
	if all, err := a.Versions(n.ID); err != nil || len(all) == 0 || !all[0].Hidden {
		t.Fatalf("an old backup shows %+v, %v", all, err)
	}
	must(t, a.OpenLock(lock, lockPassword))
	a.now = func() time.Time { return time.Now().Add(2 * keepUnused) }
	must(t, a.Tidy())
	must(t, a.CloseLocks())
	noTrace(t, a, "secret")
	must(t, a.Close())
}

// TestAttachLocked attaches a picture to an open locked note: the copy without a lock goes as the lock closes, but not one another note has.
func TestAttachLocked(t *testing.T) {
	t.Parallel()
	v, _, _ := newVault(t)
	lock, _ := newLock(t, v)
	n := v.NewNote()
	n.Title, n.Doc, n.Text = "Bank", textDoc("x"), "x"
	n, err := v.Save(n)
	must(t, err)
	must(t, v.LockNote(n.ID, lock))
	alone, err := v.AddFile([]byte("a secret scan"))
	must(t, err)
	shared, err := v.AddFile([]byte("a shared scan"))
	must(t, err)
	other := v.NewNote()
	other.Title, other.Doc = "Other", withFile(shared)
	_, err = v.Save(other)
	must(t, err)
	open := revealed(t, v, n.ID)
	for _, id := range []string{alone, shared} {
		open.Doc = withFile(id)
		open, err = v.Save(open)
		must(t, err)
		if _, err := v.RawFile(id); err != nil {
			t.Fatalf("gone while the editor may still show it: %v", err)
		}
	}
	must(t, v.CloseLocks())
	noTrace(t, v, "secret")
	if data, err := v.File(shared); err != nil || string(data) != "a shared scan" {
		t.Errorf("the other note's attachment is %q, %v", data, err)
	}
	if id, err := v.LockFor(lockPassword); err != nil || id != lock {
		t.Errorf("the password is of %q, %v", id, err)
	}
	if _, err := v.LockFor("another password"); !errors.Is(err, ErrLockPassword) {
		t.Errorf("a password of no lock gives %v", err)
	}
}
