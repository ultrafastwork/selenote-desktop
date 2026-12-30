package vault

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

func day(y int, m time.Month, d, hour int) time.Time {
	return time.Date(y, m, d, hour, 0, 0, 0, time.UTC)
}

func TestReminderTimes(t *testing.T) {
	t.Parallel()
	start := day(2027, time.January, 31, 9)
	for _, c := range []struct {
		every     string
		now       time.Time
		due, next time.Time
	}{
		{"", start.Add(-time.Second), time.Time{}, start},
		{"", start, start, time.Time{}},
		{"", start.AddDate(3, 0, 0), start, time.Time{}},
		{"daily", start.Add(time.Hour), start, day(2027, time.February, 1, 9)},
		{"daily", day(2037, time.March, 1, 8), day(2037, time.February, 28, 9), day(2037, time.March, 1, 9)},
		{"weekly", day(2027, time.February, 7, 9), day(2027, time.February, 7, 9), day(2027, time.February, 14, 9)},
		{"monthly", day(2027, time.February, 28, 8), start, day(2027, time.February, 28, 9)},
		{"monthly", day(2027, time.March, 1, 0), day(2027, time.February, 28, 9), day(2027, time.March, 31, 9)},
		{"monthly", day(2028, time.March, 1, 0), day(2028, time.February, 29, 9), day(2028, time.March, 31, 9)},
		{"yearly", day(2030, time.January, 1, 0), day(2029, time.January, 31, 9), day(2030, time.January, 31, 9)},
	} {
		r := Reminder{At: start, Every: c.every}
		if due, next := r.Due(c.now), r.Next(c.now); !due.Equal(c.due) || !next.Equal(c.next) {
			t.Errorf("%q at %v: due %v and next %v", c.every, c.now, due, next)
		}
		if got := r.Dealt(c.now); !got.Due(c.now).IsZero() || got.IsZero() != (c.every == "") || !got.IsZero() && !got.Next(c.now).Equal(c.next) {
			t.Errorf("%q at %v: dealt with it is %+v", c.every, c.now, got)
		}
	}
	leap := Reminder{At: day(2028, time.February, 29, 9), Every: "yearly"}
	if got := leap.Next(day(2028, time.March, 1, 0)); !got.Equal(day(2029, time.February, 28, 9)) {
		t.Errorf("a year after a leap day is %v", got)
	}
	// The clock on the wall counts, also over a change to summer time.
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Skip(err)
	}
	r := Reminder{At: time.Date(2027, time.March, 27, 9, 0, 0, 0, paris), Every: "daily"}
	if got := r.Next(r.At); got.Hour() != 9 || got.Sub(r.At) != 23*time.Hour {
		t.Errorf("the day after is %v", got)
	}
}

func TestReadReminder(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"", "x", "{}", `{"at":"2027-01-31T09:00:00Z","every":"hourly"}`, `{"at":"nothing"}`} {
		if r := readReminder(text); !r.IsZero() {
			t.Errorf("%q is %+v", text, r)
		}
	}
	r := Reminder{At: day(2027, time.January, 31, 9), Every: "weekly", Done: day(2027, time.February, 1, 9)}
	if got := readReminder(r.write()); got != r {
		t.Errorf("%+v comes back as %+v", r, got)
	}
}

// TestDatesTravel takes a reminder and an expiry through an unlock, the server, backups and a copy.
func TestDatesTravel(t *testing.T) {
	t.Parallel()
	base := servertest.Start(t)
	ctx := t.Context()
	a, aPath, recovery := newVault(t)
	defer a.Close()
	must(t, a.Register(ctx, base, email, password, recovery))
	n := a.NewNote()
	n.Title, n.Doc = "Plan", "doc"
	n, err := a.Save(n)
	must(t, err)
	syncNow(t, a)
	b, err := SignIn(ctx, filepath.Join(t.TempDir(), "b.db"), base, email, password)
	must(t, err)
	defer b.Close()
	syncNow(t, b)

	first, second := Reminder{At: day(2090, time.May, 1, 9)}, Reminder{At: day(2090, time.May, 2, 9), Every: "daily"}
	expires := day(2091, time.May, 1, 0)
	is := func(name string, v *Vault, r Reminder, at time.Time) {
		t.Helper()
		got, ok := v.Get(n.ID)
		if !ok || got.Reminder != r || !got.Expires.Equal(at) || len(v.Notes("")) != 1 {
			t.Errorf("%s: %d notes, a reminder %+v, and it expires %v", name, len(v.Notes("")), got.Reminder, got.Expires)
		}
	}
	both := func() {
		for _, v := range []*Vault{a, b, a, b} {
			syncNow(t, v)
		}
	}
	must(t, a.Remind(first, n.ID))
	must(t, b.Remind(first, n.ID)) // each makes an item
	must(t, b.Expire(expires, n.ID))
	n.Doc = "new"
	n, err = a.Save(n)
	must(t, err)
	is("saved", a, first, time.Time{})
	both()
	is("here", a, first, expires)
	is("there", b, first, expires)
	must(t, a.Remind(second, n.ID))
	both()
	is("changed here", a, second, expires)
	is("changed there", b, second, expires)
	items := len(a.notes)
	must(t, a.Remind(Reminder{}, n.ID))
	must(t, a.Remind(second, n.ID))
	if len(a.notes) != items {
		t.Errorf("changing back and forth makes %d items of %d", len(a.notes), items)
	}
	c, err := a.Duplicate(n.ID)
	must(t, err)
	if !c.Reminder.IsZero() || !c.Expires.IsZero() {
		t.Errorf("a copy has %+v and %v", c.Reminder, c.Expires)
	}
	must(t, a.Delete(c.ID))

	to := backup(t, a, aPath)
	must(t, a.Remind(Reminder{}, n.ID))
	_, err = a.RestoreFrom(ctx, aPath, to, Secret{Password: password})
	must(t, err)
	is("restored over", a, Reminder{}, expires)
	must(t, a.Delete(n.ID))
	_, err = a.RestoreFrom(ctx, aPath, to, Secret{Password: password})
	must(t, err)
	is("restored", a, second, expires)
	must(t, a.Delete(n.ID))
	a.now = func() time.Time { return expires.AddDate(1, 0, 0) }
	_, err = a.RestoreFrom(ctx, aPath, to, Secret{Password: password})
	must(t, err)
	is("restored after it expired", a, second, time.Time{})
}

// TestExpiredTwice puts a note in the trash on two devices, each at a time of its own.
func TestExpiredTwice(t *testing.T) {
	t.Parallel()
	base := servertest.Start(t)
	ctx := t.Context()
	a, _, recovery := newVault(t)
	defer a.Close()
	must(t, a.Register(ctx, base, email, password, recovery))
	n := a.NewNote()
	n.Title, n.Doc = "Plan", "doc"
	n, err := a.Save(n)
	must(t, err)
	syncNow(t, a)
	b, err := SignIn(ctx, filepath.Join(t.TempDir(), "b.db"), base, email, password)
	must(t, err)
	defer b.Close()
	syncNow(t, b)
	for i, v := range []*Vault{a, b} {
		m, _ := v.Get(n.ID)
		m.Trashed = day(2027, time.May, 1+i, 0)
		_, err := v.Save(m)
		must(t, err)
	}
	for _, v := range []*Vault{a, b, a} {
		syncNow(t, v)
	}
	for _, v := range []*Vault{a, b} {
		if all := v.Notes(""); len(all) != 1 || all[0].Trashed.IsZero() || all[0].Doc != "doc" {
			t.Errorf("the notes are %+v", all)
		}
	}
}
