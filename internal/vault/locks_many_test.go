package vault

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

const moneyPassword = "a horse of gold"

// twoLocks makes the main lock and one named Finance, both open.
func twoLocks(t *testing.T, v *Vault) (first, money, recovery string) {
	t.Helper()
	first, recovery = newLock(t, v)
	money, err := v.AddLock("  Finance ", moneyPassword, first)
	must(t, err)
	return first, money, recovery
}

func lockedNote(t *testing.T, v *Vault, lock, title, text string) Note {
	t.Helper()
	n := v.NewNote()
	n.Title, n.Doc, n.Text = title, textDoc(text), text
	n, err := v.Save(n)
	must(t, err)
	must(t, v.LockNote(n.ID, lock))
	return n
}

func TestFurtherLock(t *testing.T) {
	t.Parallel()
	v, path, _ := newVault(t)
	v.now = func() time.Time { return time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC) }
	first, recovery := newLock(t, v)
	if _, err := v.CreateLock(moneyPassword); !errors.Is(err, ErrLockExists) {
		t.Errorf("a second lock with a recovery key of its own gives %v", err)
	}
	must(t, v.CloseLocks())
	if _, err := v.AddLock("Finance", moneyPassword, first); !errors.Is(err, ErrLockClosed) {
		t.Errorf("a further lock with none open gives %v", err)
	}
	must(t, v.OpenLock(first, lockPassword))
	v.now = func() time.Time { return time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC) } // the clock is wrong
	money, err := v.AddLock(" Finance\n", moneyPassword, first)
	must(t, err)
	v.now = time.Now
	for _, c := range []struct {
		name, password string
		want           error
	}{{"", "another horse", ErrLockName}, {strings.Repeat("n", MaxLockName+1), "another horse", ErrLockName}, {"finance", "another horse", ErrLockNamed}, {"Other", lockPassword, ErrLockTaken}, {"Other", moneyPassword, ErrLockTaken}, {"Other", password, ErrSamePassword}, {"Other", "short", ErrShortPassword}} {
		if _, err := v.AddLock(c.name, c.password, first); !errors.Is(err, c.want) {
			t.Errorf("a lock %q gives %v, not %v", c.name, err, c.want)
		}
	}
	all := v.Locks()
	if len(all) != 2 || all[0].ID != first || all[0].Name != "" || all[1].ID != money || all[1].Name != "Finance" || !all[1].Open || all[0].Recovery == "" || all[0].Recovery != all[1].Recovery {
		t.Fatalf("the locks are %+v", all)
	}
	diary, bank := lockedNote(t, v, first, "Diary", "the secret day"), lockedNote(t, v, money, "Bank", "the secret number")
	must(t, v.CloseLocks())
	noTrace(t, v, "secret")

	// One opens no other.
	must(t, v.OpenLock(money, moneyPassword))
	if revealed(t, v, bank.ID).Text != "the secret number" {
		t.Error("it does not open its note")
	}
	n, _ := v.Get(diary.ID)
	if _, err := v.Reveal(n); !errors.Is(err, ErrLockClosed) || v.LockOpen(first) {
		t.Errorf("it opens the other lock's note: %v", err)
	}
	must(t, v.CloseLocks())
	var about *LockError
	if err := v.OpenLocks(map[string]string{first: lockPassword, money: lockPassword}); !errors.As(err, &about) || about.Lock != money || !errors.Is(err, ErrLockPassword) || v.AnyLockOpen() {
		t.Errorf("one wrong password of two gives %v, open: %v", err, v.AnyLockOpen())
	}

	// A password is of one lock alone, but a lock may keep its own.
	if err := v.ChangeLockPassword(money, moneyPassword, lockPassword); !errors.Is(err, ErrLockTaken) {
		t.Errorf("a lock takes the password of another: %v", err)
	}
	must(t, v.ChangeLockPassword(money, moneyPassword, moneyPassword))
	if err := v.RecoverLock(money, recovery, lockPassword); !errors.Is(err, ErrLockTaken) {
		t.Errorf("a recovered lock takes the password of another: %v", err)
	}
	// The one recovery key opens both.
	const fresh = "a third horse"
	must(t, v.RecoverLock(money, recovery, fresh))
	if v.LockOpen(first) {
		t.Error("recovering a lock opened another")
	}

	must(t, v.RenameLock(money, "Money"))
	must(t, v.RenameLock(first, "Private"))
	if err := v.RenameLock(money, "PRIVATE"); !errors.Is(err, ErrLockNamed) {
		t.Errorf("two locks get one name: %v", err)
	}
	must(t, v.Close())
	v, err = Unlock(path, password)
	must(t, err)
	defer func() { v.Close() }()
	all = v.Locks()
	if len(all) != 2 || all[0].Name != "Private" || all[1].Name != "Money" || all[1].Open || all[1].Recovery != "" {
		t.Fatalf("later the locks are %+v", all)
	}

	// A new recovery key is for all that it is asked for, or for none.
	if _, err := v.ReplaceLockRecovery(map[string]string{first: lockPassword, money: "not this one"}); !errors.As(err, &about) || about.Lock != money {
		t.Errorf("a wrong password among two gives %v", err)
	}
	must(t, v.RecoverLock(first, recovery, lockPassword))
	next, err := v.ReplaceLockRecovery(map[string]string{first: lockPassword, money: fresh})
	must(t, err)
	for lock, own := range map[string]string{first: lockPassword, money: fresh} {
		if err := v.RecoverLock(lock, recovery, own); !errors.Is(err, ErrLockRecovery) {
			t.Errorf("the old recovery key gives %v", err)
		}
		must(t, v.RecoverLock(lock, next, own))
	}
	// Left out, a lock keeps the key it had, and that shows once both are open.
	alone, err := v.ReplaceLockRecovery(map[string]string{first: lockPassword})
	must(t, err)
	must(t, v.RecoverLock(first, alone, lockPassword))
	must(t, v.RecoverLock(money, next, fresh))
	if all = v.Locks(); all[0].Recovery == all[1].Recovery {
		t.Error("two recovery keys look like one")
	}
	if revealed(t, v, diary.ID).Text != "the secret day" || revealed(t, v, bank.ID).Text != "the secret number" {
		t.Error("the notes changed")
	}
}

// TestMoveNote takes a note with an attachment and a version from one lock to another and back.
func TestMoveNote(t *testing.T) {
	t.Parallel()
	v, _, _ := newVault(t)
	defer func() { v.Close() }()
	now := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	v.now = func() time.Time { return now }
	first, money, _ := twoLocks(t, v)
	file, err := v.AddFile([]byte("the secret scan"))
	must(t, err)
	n := v.NewNote()
	n.Title, n.Doc, n.Text, n.Tags = "Bank", withFile(file), "the secret one", []string{"home"}
	n, err = v.Save(n)
	must(t, err)
	now = now.Add(time.Hour)
	n.Text, n.Doc = "the secret two", strings.Replace(withFile(file), `"content":[`, `"content":[{"type":"paragraph"},`, 1)
	n, err = v.Save(n)
	must(t, err)
	twin, err := v.Duplicate(n.ID)
	must(t, err)
	must(t, v.LockNote(n.ID, first))
	must(t, v.LockNote(twin.ID, first))
	was, _ := v.Get(n.ID)

	must(t, v.CloseLocks())
	must(t, v.OpenLock(money, moneyPassword))
	if err := v.LockNote(n.ID, money); !errors.Is(err, ErrLockClosed) {
		t.Fatalf("it leaves a closed lock: %v", err)
	}
	if now, _ := v.Get(n.ID); now.Doc != was.Doc {
		t.Fatal("what failed changed it")
	}
	must(t, v.OpenLock(first, lockPassword))
	stale := revealed(t, v, n.ID)
	for i, to := range []string{money, first, money} {
		must(t, v.LockNote(n.ID, to))
		got, _ := v.Get(n.ID)
		if got.Locked != to || !got.Updated.Equal(was.Updated) || len(got.Tags) != 1 {
			t.Fatalf("moved %d times it is %+v", i+1, got)
		}
		must(t, v.CloseLocks())
		noTrace(t, v, "secret")
		must(t, v.OpenLock(to, map[string]string{first: lockPassword, money: moneyPassword}[to]))
		open := revealed(t, v, n.ID) // with its own lock alone
		if data, err := v.File(fileRefs(open.Doc)[0]); err != nil || string(data) != "the secret scan" || open.Text != "the secret two" {
			t.Fatalf("moved %d times it says %q with %q, %v", i+1, open.Text, data, err)
		}
		all, err := v.Versions(n.ID)
		must(t, err)
		if len(all) != 1 || all[0].Hidden || all[0].Text != "the secret one" {
			t.Fatalf("moved %d times its versions are %+v", i+1, all)
		}
		if data, err := v.File(fileRefs(all[0].Doc)[0]); err != nil || string(data) != "the secret scan" {
			t.Fatalf("moved %d times its version has %q, %v", i+1, data, err)
		}
		must(t, v.OpenLocks(map[string]string{first: lockPassword, money: moneyPassword}))
	}
	other := revealed(t, v, twin.ID)
	if data, err := v.File(fileRefs(other.Doc)[0]); err != nil || string(data) != "the secret scan" || other.Locked != first {
		t.Errorf("the copy that stayed has %q, %v", data, err)
	}

	// An editor from before the move cannot take it back.
	stale.Doc, stale.Text = textDoc("typed meanwhile"), "typed meanwhile"
	c, err := v.Save(stale)
	must(t, err)
	if got, _ := v.Get(n.ID); c.ID == n.ID || got.Locked != money || c.Locked != first {
		t.Errorf("a change from before the move gives %+v", c)
	}
	// A version from under one lock comes back into a note under the other.
	all, err := v.Versions(twin.ID)
	must(t, err)
	if len(all) != 0 {
		t.Fatalf("the copy has the versions %+v", all)
	}
	must(t, v.UnlockNote(n.ID))
	if got, _ := v.Get(n.ID); got.Text != "the secret two" || got.Locked != "" {
		t.Errorf("without its lock it is %+v", got)
	}
}

// TestLocksTravel takes two locks through a server, moves a note between them, and changes a lock on two devices at once.
func TestLocksTravel(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	base := servertest.Start(t)
	a, _, recovery := newVault(t)
	defer func() { a.Close() }()
	must(t, a.Register(ctx, base, email, password, recovery))
	first, money, key := twoLocks(t, a)
	bank := lockedNote(t, a, first, "Bank", "the secret number, which is long enough to be kept as a version")
	syncNow(t, a)
	b, err := SignIn(ctx, filepath.Join(t.TempDir(), "b.db"), base, email, password)
	must(t, err)
	defer func() { b.Close() }()
	syncNow(t, b)
	if all := b.Locks(); len(all) != 2 || all[0].ID != first || all[1].Name != "Finance" {
		t.Fatalf("the other device has the locks %+v", all)
	}

	// The version that b keeps of the note is under the lock it came with, until both are open there.
	must(t, a.LockNote(bank.ID, money))
	open := revealed(t, a, bank.ID)
	open.Doc, open.Text = textDoc("short"), "short"
	_, err = a.Save(open)
	must(t, err)
	b.now = func() time.Time { return time.Now().Add(time.Hour) }
	syncNow(t, a)
	syncNow(t, b)
	b.now = time.Now
	must(t, b.OpenLock(money, moneyPassword))
	if got := revealed(t, b, bank.ID); got.Text != "short" || got.Locked != money {
		t.Fatalf("on the other device it is %+v", got)
	}
	all, err := b.Versions(bank.ID)
	must(t, err)
	if len(all) != 1 || !all[0].Hidden {
		t.Fatalf("there its versions are %+v", all)
	}
	must(t, b.OpenLock(first, lockPassword))
	must(t, b.CloseLocks())
	must(t, b.OpenLock(money, moneyPassword))
	if all, err = b.Versions(bank.ID); err != nil || len(all) != 1 || all[0].Hidden || !strings.HasPrefix(all[0].Text, "the secret number") {
		t.Fatalf("later its versions are %+v, %v", all, err)
	}

	// Both change the lock: the first to sync counts, and the other hears of it.
	must(t, b.ChangeLockPassword(money, moneyPassword, "a password of b"))
	must(t, a.RenameLock(money, "Money"))
	syncNow(t, a)
	if lost := a.LostLocks(); len(lost) != 0 {
		t.Errorf("the first to sync lost %q", lost)
	}
	syncNow(t, b)
	if lost := b.LostLocks(); len(lost) != 1 || lost[0] != money || len(b.LostLocks()) != 0 {
		t.Errorf("the second lost %q", lost)
	}
	must(t, b.CloseLocks())
	must(t, b.OpenLock(money, moneyPassword))
	must(t, b.RecoverLock(money, key, moneyPassword))
	if b.Locks()[1].Name != "Money" {
		t.Error("the new name did not come")
	}
	syncNow(t, b)
	if lost := b.LostLocks(); len(lost) != 0 {
		t.Errorf("without a conflict it lost %q", lost)
	}
}
