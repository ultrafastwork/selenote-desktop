package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// started is what the clock of a test says as the app starts.
func started() time.Time { return time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC) }

// noted keeps a note with a reminder and an expiry, each unless zero.
func noted(t *testing.T, v *vault.Vault, title string, r vault.Reminder, expires time.Time) vault.Note {
	t.Helper()
	n := v.NewNote()
	n.Title, n.Text, n.Doc = title, "about "+title, paragraph("about "+title)
	n = save(t, v, n)
	if !r.IsZero() {
		if err := v.Remind(r, n.ID); err != nil {
			t.Fatal(err)
		}
	}
	if !expires.IsZero() {
		if err := v.Expire(expires, n.ID); err != nil {
			t.Fatal(err)
		}
	}
	return n
}

// told are the words of the notifications that show.
func told(app *nsgotest.App) (out []string) {
	for _, n := range app.Notifications {
		out = append(out, n.Title+"|"+n.Body)
	}
	return out
}

const quietWords = "You have a reminder|Open Selenote to see it."

// TestReminder sets a reminder, sees it ring without a word of the note, and deals with it.
func TestReminder(t *testing.T) {
	headless(t)
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) { noted(t, v, "Secret plan", vault.Reminder{}, time.Time{}) })
	app.RightClick("id:notes >> text:Secret plan")
	app.WaitFor("id:remind", patience)
	app.Press("id:remind")
	app.WaitFor("id:save-reminder", patience)
	if app.Exists("id:remove-reminder") {
		t.Error("there is no reminder to remove")
	}
	app.Press("id:remind-at")
	app.Advance(time.Second)
	app.Press("text:In an hour")
	app.Advance(time.Second)
	if !app.Exists("id:save-reminder") {
		t.Fatal("the dialog is gone")
	}
	app.Press("id:save-reminder")
	app.WaitForGone("id:save-reminder", patience)
	if r := s.vault.Notes("")[0].Reminder; r.At.Sub(s.clock()) > time.Hour || r.At.Sub(s.clock()) < 55*time.Minute || r.Every != "" {
		t.Fatalf("the reminder is %+v at %v", r, s.clock())
	}
	if len(told(app)) != 0 || app.Exists("id:due-notice") {
		t.Fatal("it rings at once")
	}
	app.FastForward(61 * time.Minute)
	app.Advance(time.Second)
	if got := told(app); !slices.Equal(got, []string{quietWords}) {
		t.Fatalf("the notifications say %q", got)
	}
	if !app.Exists("id:due-notice") {
		t.Fatal("the window does not say so")
	}
	app.PressNotification(quietNotice)
	app.WaitFor("id:done-due", patience)
	app.Press("id:open-due")
	app.WaitFor("id:reminder-of", patience)
	app.Advance(time.Second)
	app.Press("id:reminder-of")
	app.WaitFor("id:done-due", patience)
	app.Advance(time.Second)
	app.Press("id:done-due")
	app.WaitForGone("id:done-due", patience)
	app.Advance(time.Second)
	if app.Exists("id:due-notice") || app.Exists("id:reminder-of") {
		t.Error("the reminder is still there")
	}
	if v := reopen(t, app, path); !v.Notes("")[0].Reminder.IsZero() || v.Notes("")[0].Text != "about Secret plan" {
		t.Errorf("the note is saved as %+v", v.Notes("")[0])
	}
}

// TestReminderLocked has reminders ring behind the lock, with and without titles, and shows them after it.
func TestReminderLocked(t *testing.T) {
	headless(t)
	at := started().Add(time.Hour)
	var s *state
	app, _ := openVaultState(t, &s, func(v *vault.Vault) {
		noted(t, v, "Secret plan", vault.Reminder{At: at, Every: "daily"}, time.Time{})
		n := noted(t, v, "In the trash", vault.Reminder{At: at.Add(-30 * time.Minute)}, time.Time{})
		n.Trashed = time.Now()
		save(t, v, n)
	})
	app.Post(func() { s.prefer(func(p *prefs) { p.ReminderTitles = true }) })
	app.Advance(time.Second)
	app.FastForward(45 * time.Minute)
	if got := told(app); len(got) != 0 {
		t.Fatalf("a note in the trash rings: %q", got)
	}
	lockApp(app)
	app.FastForward(20 * time.Minute)
	app.Advance(time.Second)
	if got := told(app); !slices.Equal(got, []string{quietWords}) {
		t.Fatalf("locked, the notifications say %q", got)
	}
	if len(s.reminders.due.GetUntracked()) != 0 || s.reminders.shown != nil {
		t.Error("something of the notes is left while the vault is locked")
	}
	app.PressNotification(quietNotice)
	app.Advance(time.Second)
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("id:all-done", patience)
	app.Advance(time.Second)
	app.Press("id:all-done")
	app.WaitForGone("id:all-done", patience)
	r := s.vault.Notes("secret")[0].Reminder
	if r.IsZero() || !r.Due(s.clock()).IsZero() || !r.Next(s.clock()).Equal(at.AddDate(0, 0, 1)) {
		t.Fatalf("the daily reminder is %+v", r)
	}
	app.FastForward(24 * time.Hour)
	app.Advance(time.Second)
	if s.vault == nil {
		t.Fatal("the vault locked by itself")
	}
	if got := told(app); !slices.Contains(got, "Secret plan|Reminder") {
		t.Fatalf("open, with titles, the notifications say %q", got)
	}
	lockApp(app)
	app.Advance(time.Second)
	for _, words := range told(app) {
		if strings.Contains(words, "Secret") {
			t.Errorf("%q stays on the screen after the lock", words)
		}
	}
}

// TestReminderMissed opens a vault whose reminder came while Selenote was closed.
func TestReminderMissed(t *testing.T) {
	headless(t)
	var s *state
	app, _ := openVaultState(t, &s, func(v *vault.Vault) {
		noted(t, v, "Missed", vault.Reminder{At: started().Add(-48 * time.Hour)}, time.Time{})
		noted(t, v, "To come", vault.Reminder{At: started().Add(48 * time.Hour)}, time.Time{})
	})
	app.WaitFor("id:done-due", patience)
	if got := s.reminders.due.GetUntracked(); len(got) != 1 || got[0].title != "Missed" {
		t.Fatalf("due are %+v", got)
	}
	app.Press("id:close-due")
	app.WaitForGone("id:close-due", patience)
	app.Press("id:go-" + sectionReminders)
	app.Advance(time.Second)
	var got []string
	for _, r := range s.rows.GetUntracked() {
		got = append(got, r.group+"/"+r.note.Title)
	}
	if !slices.Equal(got, []string{"Due/Missed", "Upcoming/To come"}) {
		t.Errorf("the list is %q", got)
	}
}

// TestExpire puts an expired note in the trash, but not the open one, and brings it back for good.
func TestExpire(t *testing.T) {
	headless(t)
	soon := started().Add(90 * time.Minute)
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) {
		noted(t, v, "Past", vault.Reminder{}, started().AddDate(-1, 0, 0))
		noted(t, v, "Open", vault.Reminder{}, soon)
		noted(t, v, "Closed", vault.Reminder{}, soon)
		noted(t, v, "Later", vault.Reminder{}, soon.AddDate(0, 1, 0))
	})
	trashed := func() (out []string) {
		for _, n := range s.vault.Notes("") {
			if !n.Trashed.IsZero() {
				if time.Since(n.Trashed) > time.Hour || !n.Expires.IsZero() {
					t.Errorf("%s went at %v and still expires %v", n.Title, n.Trashed, n.Expires)
				}
				out = append(out, n.Title)
			}
		}
		slices.Sort(out)
		return out
	}
	app.Post(func() { s.prefer(func(p *prefs) { p.TrashDays = 7 }) }) // counts from today, not from the day it expired
	app.Advance(time.Second)
	if got := trashed(); !slices.Equal(got, []string{"Past"}) {
		t.Fatalf("after unlocking the trash has %q", got)
	}
	app.Press("id:notes >> text:Open")
	app.WaitFor("id:expiry-of", patience)
	app.FastForward(3 * time.Hour)
	app.Advance(time.Second)
	if got := trashed(); !slices.Equal(got, []string{"Closed", "Past"}) {
		t.Fatalf("with one open the trash has %q", got)
	}
	app.Press("id:close-tab")
	app.FastForward(time.Hour)
	app.Advance(time.Second)
	if got := trashed(); !slices.Equal(got, []string{"Closed", "Open", "Past"}) {
		t.Fatalf("after closing it the trash has %q", got)
	}
	app.Press("id:go-trash")
	app.RightClick("id:notes >> text:Past")
	app.WaitFor("id:menu-restore", patience)
	app.Press("id:menu-restore")
	app.FastForward(2 * time.Hour)
	app.Advance(time.Second)
	if got := trashed(); !slices.Equal(got, []string{"Closed", "Open"}) {
		t.Fatalf("a restored note goes again: %q", got)
	}
	v := reopen(t, app, path)
	for _, n := range v.Notes("") {
		if n.Text != "about "+n.Title || n.Doc != paragraph("about "+n.Title) {
			t.Errorf("the note is saved as %+v", n)
		}
	}
}

// TestExpireWaitsForSync has a device with an account look at the server first.
func TestExpireWaitsForSync(t *testing.T) {
	headless(t)
	var s *state
	app, _ := openVaultState(t, &s, func(v *vault.Vault) { noted(t, v, "Past", vault.Reminder{}, time.Time{}) })
	app.Post(func() {
		id := s.vault.Notes("")[0].ID
		if err := s.vault.Expire(started().AddDate(-1, 0, 0), id); err != nil {
			t.Error(err)
		}
		s.server.Set("https://notes.example")
		s.clean()
		if !s.vault.Notes("")[0].Trashed.IsZero() {
			t.Error("the note went before the sync")
		}
		s.synced(s.vault, false, vault.ErrNoAccount)
		if s.vault.Notes("")[0].Trashed.IsZero() {
			t.Error("the note stays after the sync")
		}
		s.server.Set("")
	})
	app.Advance(time.Second)
}

// TestExpireDialog gives two notes a day to go, and takes it back from one.
func TestExpireDialog(t *testing.T) {
	headless(t)
	var s *state
	app, _ := openVaultState(t, &s, func(v *vault.Vault) {
		noted(t, v, "One", vault.Reminder{}, time.Time{})
		noted(t, v, "Two", vault.Reminder{}, time.Time{})
	})
	ids := []string{s.vault.Notes("one")[0].ID, s.vault.Notes("two")[0].ID}
	app.Post(func() { s.planFor(panelExpire, ids...) })
	app.WaitFor("id:save-expiry", patience)
	app.Press("id:save-expiry")
	app.WaitForGone("id:save-expiry", patience)
	for _, n := range s.vault.Notes("") {
		if at := n.Expires.Local(); at.Hour() != 0 || at.Sub(s.clock()) < 27*24*time.Hour {
			t.Errorf("%s expires %v", n.Title, at)
		}
	}
	app.Post(func() { s.planFor(panelExpire, ids[0]) })
	app.WaitFor("id:never-expire", patience)
	app.Press("id:never-expire")
	app.WaitForGone("id:never-expire", patience)
	if one, two := s.vault.Notes("one")[0], s.vault.Notes("two")[0]; !one.Expires.IsZero() || two.Expires.IsZero() {
		t.Errorf("they expire %v and %v", one.Expires, two.Expires)
	}
}

func TestPickerTimes(t *testing.T) {
	at := time.Date(2027, time.March, 5, 14, 30, 0, 0, time.Local)
	if v := toPicker(at); v.Start.Hour() != 14 || !fromPicker(v).Equal(at) || !fromPicker(base.DateValue{}).IsZero() {
		t.Errorf("%v becomes %v and %v", at, v, fromPicker(v))
	}
	p := prefs{}
	if got := toPicker(at).Format(p.dateFormat(true)); got != "05 Mar 2027 14:30" {
		t.Errorf("it is written %q", got)
	}
	p.Date, p.Clock = "mdy", "12"
	if got := toPicker(at).Format(p.dateFormat(true)); got != "03/05/2027 02:30 PM" {
		t.Errorf("it is written %q", got)
	}
	if got := p.moment(at, at.Add(time.Hour)); got != "2:30 PM" {
		t.Errorf("today it is %q", got)
	}
}
