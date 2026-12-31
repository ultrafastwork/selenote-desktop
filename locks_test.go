package main

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const lockPassword = "a second horse"

func note(t *testing.T, v *vault.Vault, title, text string) vault.Note {
	t.Helper()
	n := v.NewNote()
	n.Title, n.Doc, n.Text = title, paragraph(text), text
	return save(t, v, n)
}

// withLocked fills a vault with a locked note and one that is not.
func withLocked(t *testing.T, v *vault.Vault) {
	t.Helper()
	n := note(t, v, "Bank", "the secret number")
	note(t, v, "Groceries", "milk")
	if _, err := v.CreateLock(lockPassword); err != nil {
		t.Fatal(err)
	}
	if err := v.LockNote(n.ID, v.Locks()[0].ID); err != nil {
		t.Fatal(err)
	}
}

// noSecret fails if the window or the app's state still has the words of the locked note.
func noSecret(t *testing.T, app *nsgotest.App, s *state, when string) {
	t.Helper()
	for _, text := range app.Texts() {
		if strings.Contains(text, "secret") {
			t.Errorf("%s the window says %q", when, text)
		}
	}
	if app.Exists("id:editor") {
		t.Errorf("%s the editor is open", when)
	}
	if kept := ask(app, func() string {
		out := s.sharing.Text + s.sharing.Doc
		if s.draft != nil {
			out += s.draft.note.Text + s.draft.note.Doc
		}
		for _, v := range s.history.GetUntracked().versions {
			out += v.Text + v.Doc
		}
		return out
	}); strings.Contains(kept, "secret") {
		t.Errorf("%s the app keeps %q", when, kept)
	}
}

func openLocked(app *nsgotest.App) {
	app.Type("id:lock-password", lockPassword)
	app.Press("id:open-lock")
	app.WaitFor("id:editor", patience)
	app.Advance(time.Second)
}

// TestLockFirstNote locks a note from its menu, writes in it, closes it, opens it again and takes the lock away.
func TestLockFirstNote(t *testing.T) {
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) { note(t, v, "Bank", "the secret number") })
	app.Press(inList("Bank"))
	app.WaitFor("id:editor", patience)
	choose(app, "note-menu", "lock-note")
	app.WaitFor("id:confirm-lock", patience)
	app.Type("id:lock-password", testPassword)
	app.Type("id:lock-repeat", testPassword)
	app.Press("id:confirm-lock")
	app.WaitFor("id:problem", patience)
	app.WaitUntil(patience, func() bool { return app.Enabled("id:lock-password") })
	if got := app.Find("id:problem").Text; !strings.Contains(got, "cannot have the same password") {
		t.Errorf("the vault's password gives %q", got)
	}
	app.Clear("id:lock-password")
	app.Clear("id:lock-repeat")
	app.Type("id:lock-password", lockPassword)
	app.Type("id:lock-repeat", lockPassword)
	app.Press("id:confirm-lock")
	app.WaitFor("id:recovery-key", patience)
	recovery := app.Find("id:recovery-key").Text
	app.Press("id:noted")
	app.Press("id:continue")
	app.WaitFor("id:editor", patience) // the lock is still open

	app.Post(func() {
		d := s.draft.session
		d.Dispatch(d.State().Tr().InsertText("More: ", 1, 1))
		s.changed()
	})
	app.Advance(time.Second)
	app.Press("id:close-locked")
	app.WaitFor("id:is-locked", patience)
	noSecret(t, app, s, "closed")
	if got := app.Find("id:locked-title").Text; got != "Bank" {
		t.Errorf("the title is %q", got)
	}
	app.Type("id:search", "secret")
	app.Advance(time.Second)
	if app.Exists(inList("Bank")) {
		t.Error("the search finds what a locked note says")
	}
	app.Clear("id:search")
	app.Advance(time.Second)

	app.Type("id:lock-password", "not this one")
	app.Press("id:open-lock")
	app.WaitFor("id:lock-problem", patience)
	app.WaitUntil(patience, func() bool { return app.Enabled("id:lock-password") })
	app.Clear("id:lock-password")
	openLocked(app)
	if got := ask(app, func() string { return s.draft.session.Text() }); got != "More: the secret number" {
		t.Fatalf("it says %q", got)
	}

	app.Press("id:close-locked")
	app.WaitFor("id:forgot-lock", patience)
	app.Press("id:forgot-lock")
	app.WaitFor("id:recover-lock", patience)
	app.Type("id:lock-recovery", recovery)
	app.Type("id:dialog >> id:lock-password", "a third horse")
	app.Type("id:lock-repeat", "a third horse")
	app.Press("id:recover-lock")
	app.WaitFor("id:editor", patience)
	app.Advance(time.Second)

	app.Press("id:close-locked")
	app.WaitFor("id:is-locked", patience)
	choose(app, "note-menu", "unlock-note")
	app.WaitFor("id:confirm-lock", patience)
	app.Type("id:dialog >> id:lock-password", "a third horse")
	app.Press("id:confirm-lock")
	app.WaitFor("id:editor", patience)
	v := reopen(t, app, path)
	if n := v.Notes("secret"); len(n) != 1 || n[0].Locked != "" || n[0].Text != "More: the secret number" {
		t.Fatalf("without its lock it is %+v", n)
	}
}

// TestLocksCloseByThemselves leaves the app alone, with words typed and dialogs open.
func TestLocksCloseByThemselves(t *testing.T) {
	headless(t)
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) { withLocked(t, v) })
	app.SetIdleTime(0)
	app.Press(inList("Bank"))
	app.WaitFor("id:is-locked", patience)
	noSecret(t, app, s, "at first")
	openLocked(app)
	for range 8 { // somebody reads and moves the pointer now and then
		app.Advance(time.Minute)
		app.SetIdleTime(0)
	}
	if !app.Exists("id:editor") {
		t.Fatal("the lock closed while the app was in use")
	}
	app.Post(func() {
		d := s.draft.session
		d.Dispatch(d.State().Tr().InsertText("Last: ", 1, 1))
		s.changed()
	})
	app.Advance(6 * time.Minute)
	noSecret(t, app, s, "left alone")

	for _, panel := range []func(){func() { s.openHistory(s.draft.note.ID) }, func() { s.exportNote(s.draft.note.ID) }} {
		app.SetIdleTime(0)
		app.Post(panel)
		app.WaitFor("id:dialog >> id:open-lock", patience) // it asks for the password first
		app.Type("id:dialog >> id:lock-password", lockPassword)
		app.Press("id:dialog >> id:open-lock")
		app.WaitFor("id:editor", patience)
		app.Advance(time.Second)
		if !app.Exists("id:dialog") {
			t.Fatal("what waited for the lock did not go on")
		}
		app.Advance(6 * time.Minute)
		if app.Exists("id:dialog") {
			t.Error("the dialog about the locked note stays")
		}
		noSecret(t, app, s, "with a dialog")
	}

	// Another program is in use meanwhile.
	app.SetIdleTime(0)
	openLocked(app)
	app.BlurWindow()
	for range 6 {
		app.Advance(time.Minute)
		app.SetIdleTime(0)
	}
	noSecret(t, app, s, "behind another program")
	app.FocusWindow()

	app.SetIdleTime(0)
	v := reopen(t, app, path)
	if err := v.OpenLock(v.Locks()[0].ID, lockPassword); err != nil {
		t.Fatal(err)
	}
	n, err := v.Reveal(v.Notes("bank")[0])
	if err != nil || n.Text != "Last: the secret number" {
		t.Fatalf("it says %q, %v", n.Text, err)
	}
}

// TestLockSeveral locks two notes at once and changes them from the list while their lock is closed and open.
func TestLockSeveral(t *testing.T) {
	var s *state
	app, _ := openVaultState(t, &s, func(v *vault.Vault) { withLocked(t, v); note(t, v, "Diary", "a secret day") })
	id := func(title string) string { return ask(app, func() string { return s.vault.Notes(title)[0].ID }) }
	bank, groceries, diary := id("bank"), id("groceries"), id("diary")
	app.Press(inList("Diary"))
	app.WaitFor("id:editor", patience)
	app.Post(func() { s.lockNotes(true, bank, groceries, diary) })
	app.WaitFor("id:confirm-lock", patience)
	app.Type("id:lock-password", lockPassword)
	app.Press("id:confirm-lock")
	app.WaitForGone("id:confirm-lock", patience)
	app.Advance(time.Second)
	if n := ask(app, func() int { return s.counts.GetUntracked().locked }); n != 3 {
		t.Fatalf("%d notes are locked", n)
	}
	for _, open := range []bool{true, false} {
		app.Post(func() { s.markAll([]string{bank, diary}, togglePin) })
		app.Advance(time.Second)
		if ask(app, func() bool { return shut(s.draft.note) }) == open || app.Exists("id:editor") != open {
			t.Errorf("after a pin the open note is shut: %v", open)
		}
		if n := ask(app, func() vault.Note { n, _ := s.vault.Get(diary); return n }); n.Pinned != open || n.Locked == "" {
			t.Errorf("the note is %+v", n)
		}
		if open {
			app.Post(func() { s.duplicate(diary) })
			app.WaitUntil(patience, func() bool {
				return ask(app, func() bool { return s.draft.note.Title == "Diary (copy)" && s.draft.note.Text == "a secret day" })
			})
			app.Post(func() { s.openNote(diary, false) })
			app.Advance(time.Second)
			app.Post(func() { s.draft.session.Focus() })
			app.Advance(time.Second)
			app.Key(keyCloseLocks)
			app.WaitFor("id:is-locked", patience)
			noSecret(t, app, s, "after the shortcut")
		}
	}
}

// TestLockedReminder wants no title of a locked note outside the app.
func TestLockedReminder(t *testing.T) {
	headless(t)
	app, s, _ := openWith(t, prefs{ReminderTitles: true}, func(v *vault.Vault) {
		withLocked(t, v)
		if err := v.Remind(vault.Reminder{At: started().Add(time.Hour)}, v.Notes("bank")[0].ID); err != nil {
			t.Fatal(err)
		}
	})
	_ = s
	app.SetIdleTime(0)
	app.Advance(9 * time.Minute)
	for range 7 {
		app.SetIdleTime(0)
		app.Advance(8 * time.Minute)
	}
	for _, says := range told(app) {
		if strings.Contains(says, "Bank") {
			t.Errorf("a notification says %q", says)
		}
	}
	if len(told(app)) == 0 {
		t.Error("the reminder did not come")
	}
}

// TestLockSettings changes the password of the locked notes and their recovery key.
func TestLockSettings(t *testing.T) {
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) { withLocked(t, v) })
	openPage(app, pagePrivacy)
	choosePref(app, "close-locks", "0")
	app.Press("id:change-lock-password")
	app.WaitFor("id:change-lock", patience)
	app.Type("id:lock-current", "not this one")
	app.Type("id:lock-password", "a third horse")
	app.Type("id:lock-repeat", "a third horse")
	app.Press("id:change-lock")
	app.WaitFor("id:problem", patience)
	app.WaitUntil(patience, func() bool { return app.Enabled("id:lock-current") })
	app.Clear("id:lock-current")
	app.Type("id:lock-current", lockPassword)
	app.Press("id:change-lock")
	app.WaitFor("id:new-lock-recovery", patience)
	app.Advance(time.Second)
	app.Press("id:new-lock-recovery")
	app.WaitFor("id:replace-lock-recovery", patience)
	app.Type("id:lock-password", "a third horse")
	app.Press("id:replace-lock-recovery")
	app.WaitFor("id:recovery-key", patience)
	recovery := app.Find("id:recovery-key").Text
	app.Press("id:noted")
	app.Press("id:continue")
	app.WaitFor("id:search", patience)
	if got := ask(app, func() int { return s.prefs.GetUntracked().CloseLocks }); got != 1 {
		t.Errorf("the locks close after %d minutes", got)
	}
	v := reopen(t, app, path)
	if err := v.RecoverLock(v.Locks()[0].ID, recovery, "a fourth horse"); err != nil {
		t.Fatal(err)
	}
}

// TestLockHushes takes back a notification with the title of a note that is then locked.
func TestLockHushes(t *testing.T) {
	headless(t)
	app, s, _ := openWith(t, prefs{ReminderTitles: true}, func(v *vault.Vault) {
		withLocked(t, v)
		if err := v.Remind(vault.Reminder{At: started().Add(time.Minute)}, v.Notes("groceries")[0].ID); err != nil {
			t.Fatal(err)
		}
	})
	app.SetIdleTime(0)
	app.Advance(2 * time.Minute)
	shown := func() int { return ask(app, func() int { return len(s.reminders.shown) }) }
	if shown() != 1 {
		t.Fatalf("%d notifications have a title", shown())
	}
	app.Post(func() {
		if s.panel.GetUntracked() != panelNone {
			s.openPanel(panelNone)
		}
		s.lockNotes(true, s.vault.Notes("groceries")[0].ID)
	})
	app.WaitFor("id:confirm-lock", patience)
	app.Type("id:dialog >> id:lock-password", lockPassword)
	app.Press("id:confirm-lock")
	app.WaitForGone("id:confirm-lock", patience)
	if shown() != 0 {
		t.Error("the title is still in a notification")
	}
}

// TestLockExport writes locked notes sealed, and readable only with their password.
func TestLockExport(t *testing.T) {
	app, _ := openVault(t, func(v *vault.Vault) { withLocked(t, v) })
	export := func(password string) (string, bool) {
		t.Helper()
		dir := t.TempDir()
		app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return []core.Directory{{Path: dir}} }
		openPage(app, pageFiles)
		app.Press("id:export")
		app.WaitFor("id:dialog >> id:lock-password", patience)
		app.Type("id:password", testPassword)
		if password != "" {
			app.Type("id:dialog >> id:lock-password", password)
		}
		app.Press("id:choose-folder")
		if password != "" && password != lockPassword {
			app.WaitFor("id:problem", patience)
			left, _ := os.ReadDir(dir)
			return "", len(left) > 0
		}
		app.WaitFor("id:export-report", patience)
		app.Press("id:export-done")
		app.WaitForGone("id:export-done", patience)
		app.Advance(time.Second)
		files, _ := filepath.Glob(filepath.Join(dir, "*.zip"))
		if len(files) != 1 {
			t.Fatalf("the folder has %q", files)
		}
		z, err := zip.OpenReader(files[0])
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		var all strings.Builder
		for _, f := range z.File {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			_, err = io.Copy(&all, r)
			if err = errors.Join(err, r.Close()); err != nil {
				t.Fatal(err)
			}
		}
		return all.String(), true
	}
	if text, _ := export(""); strings.Contains(text, "the secret number") || !strings.Contains(text, "milk") {
		t.Error("the export without their password has the text of locked notes, or lacks the others")
	}
	if text, _ := export(lockPassword); !strings.Contains(text, "the secret number") {
		t.Error("the export with their password lacks the text of locked notes")
	}
	if _, wrote := export("not this one"); wrote {
		t.Error("a wrong password exports")
	}
}

const moneyPassword = "a horse of gold"

// withTwoLocks is withLocked with a second lock, Finance, that has a note too.
func withTwoLocks(t *testing.T, v *vault.Vault) {
	t.Helper()
	withLocked(t, v)
	n := note(t, v, "Salary", "the secret sum")
	id, err := v.AddLock("Finance", moneyPassword, v.Locks()[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.LockNote(n.ID, id); err != nil {
		t.Fatal(err)
	}
}

// wants waits for a problem that has the words, and until the dialog can be used again.
func wants(t *testing.T, app *nsgotest.App, field, words string) {
	t.Helper()
	app.WaitFor("id:problem", patience)
	app.WaitUntil(patience, func() bool { return app.Enabled(field) })
	if got := app.Find("id:problem").Text; !strings.Contains(got, words) {
		t.Errorf("the problem is %q, not %q", got, words)
	}
}

// TestNewLock makes a second lock from the dialog of a note while the first one is closed.
func TestNewLock(t *testing.T) {
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) { withLocked(t, v) })
	app.Post(func() { s.lockNotes(true, s.vault.Notes("groceries")[0].ID) })
	app.WaitFor("id:new-lock", patience)
	if app.Exists("id:choose-lock") {
		t.Error("there is a choice between one lock")
	}
	app.Press("id:new-lock")
	app.WaitFor("id:make-lock", patience)
	fill := func(name, password, first string) {
		for id, text := range map[string]string{"lock-name": name, "new-lock-password": password, "lock-repeat": password, "lock-password": first} {
			app.Clear("id:dialog >> id:" + id)
			if text != "" {
				app.Type("id:dialog >> id:"+id, text)
			}
		}
		app.Press("id:make-lock")
	}
	for _, c := range []struct{ name, password, first, words string }{
		{"Finance", moneyPassword, "not this one", "not the password"},
		{"main LOCK", moneyPassword, lockPassword, "this name"},
		{"", moneyPassword, lockPassword, "a name of up to"},
		{"Finance", lockPassword, lockPassword, "Each lock needs its own"},
		{"Finance", testPassword, lockPassword, "cannot have the same password"},
	} {
		fill(c.name, c.password, c.first)
		wants(t, app, "id:lock-name", c.words)
	}
	if n := ask(app, func() int { return len(s.vault.Locks()) }); n != 1 {
		t.Fatalf("there are %d locks after the failures", n)
	}
	fill("Finance", moneyPassword, lockPassword)
	app.WaitForGone("id:make-lock", patience)
	v := reopen(t, app, path)
	locks := v.Locks()
	if len(locks) != 2 || locks[1].Name != "Finance" {
		t.Fatalf("the locks are %+v", locks)
	}
	if err := v.OpenLock(locks[1].ID, moneyPassword); err != nil {
		t.Fatal(err)
	}
	if n, err := v.Reveal(v.Notes("groceries")[0]); err != nil || n.Text != "milk" || n.Locked != locks[1].ID {
		t.Errorf("the note is %+v, %v", n, err)
	}
	if v.LockOpen(locks[0].ID) {
		t.Error("the password of one lock opened the other")
	}
}

// TestLocksApart opens one of two locks, moves a note between them and chooses one for a new note.
func TestLocksApart(t *testing.T) {
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) { withTwoLocks(t, v) })
	app.Press(inList("Salary"))
	app.WaitFor("id:is-locked", patience)
	if !app.Exists("text:Password of “Finance”") {
		t.Error("the page of the note does not name its lock")
	}
	app.Type("id:lock-password", lockPassword)
	app.Press("id:open-lock")
	app.WaitFor("id:lock-problem", patience)
	app.WaitUntil(patience, func() bool { return app.Enabled("id:lock-password") })
	if got := app.Find("id:lock-problem").Text; !strings.Contains(got, "“Finance”") {
		t.Errorf("the password of the other lock gives %q", got)
	}
	app.Clear("id:lock-password")
	app.Type("id:lock-password", moneyPassword)
	app.Press("id:open-lock")
	app.WaitFor("id:editor", patience)
	app.Press(inList("Bank"))
	app.WaitFor("id:is-locked", patience)
	noSecret(t, app, s, "with only the other lock open")

	// To the main lock, which is closed. A wrong password moves nothing.
	app.Post(func() { s.moveLocked(s.vault.Notes("salary")[0].ID) })
	app.WaitFor("id:confirm-lock", patience)
	app.Type("id:dialog >> id:lock-password", "not this one")
	app.Press("id:confirm-lock")
	wants(t, app, "id:dialog >> id:lock-password", "“Main lock”")
	if app.Exists("id:dialog >> id:lock-password-1") {
		t.Error("it asks for a lock that is open")
	}
	app.Clear("id:dialog >> id:lock-password")
	app.Type("id:dialog >> id:lock-password", lockPassword)
	app.Press("id:confirm-lock")
	app.WaitForGone("id:confirm-lock", patience)

	app.Post(s.closeLocks)
	app.Advance(time.Second)
	// A new note goes to the main lock unless another is chosen, and only the chosen one must open.
	app.Post(func() { s.lockNotes(true, s.vault.Notes("groceries")[0].ID) })
	app.WaitFor("id:choose-lock", patience)
	choosePref(app, "choose-lock", "1")
	app.Type("id:dialog >> id:lock-password", moneyPassword)
	app.Press("id:confirm-lock")
	app.WaitForGone("id:confirm-lock", patience)

	v := reopen(t, app, path)
	main, money := v.Locks()[0].ID, v.Locks()[1].ID
	if err := v.OpenLocks(map[string]string{main: lockPassword, money: moneyPassword}); err != nil {
		t.Fatal(err)
	}
	for title, want := range map[string][2]string{"bank": {main, "the secret number"}, "salary": {main, "the secret sum"}, "groceries": {money, "milk"}} {
		if n, err := v.Reveal(v.Notes(title)[0]); err != nil || n.Locked != want[0] || n.Text != want[1] {
			t.Errorf("%s is %+v, %v", title, n, err)
		}
	}
}

// TestLockLeftOpen closes a lock that opened in a dialog whose work then failed, though nothing shows it as open.
func TestLockLeftOpen(t *testing.T) {
	headless(t)
	var s *state
	app, _ := openVaultState(t, &s, func(v *vault.Vault) { withTwoLocks(t, v) })
	app.SetIdleTime(0)
	app.Post(func() {
		if err := s.vault.OpenLock(s.vault.Locks()[1].ID, moneyPassword); err != nil {
			t.Error(err)
		}
	})
	app.Advance(6 * time.Minute)
	if ask(app, func() bool { return s.vault.AnyLockOpen() }) {
		t.Error("the lock stays open")
	}
}

// TestLockNames renames a lock and makes one recovery key for both, at first without the second.
func TestLockNames(t *testing.T) {
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) { withTwoLocks(t, v) })
	openPage(app, pagePrivacy)
	app.Press("id:rename-lock-1")
	app.WaitFor("id:rename", patience)
	app.Clear("id:lock-name")
	app.Type("id:lock-name", "Main lock")
	app.Press("id:rename")
	wants(t, app, "id:lock-name", "this name")
	app.Clear("id:lock-name")
	app.Type("id:lock-name", "Money")
	app.Press("id:rename")
	app.WaitFor("id:new-lock-recovery", patience)
	app.Advance(time.Second)

	replace := func() { app.Press("id:replace-lock-recovery") }
	noted := func() string {
		app.WaitFor("id:recovery-key", patience)
		key := app.Find("id:recovery-key").Text
		app.Press("id:noted")
		app.Press("id:continue")
		app.WaitFor("id:search", patience)
		app.Advance(time.Second)
		return key
	}
	app.Press("id:new-lock-recovery")
	app.WaitFor("id:lock-password-1", patience)
	replace()
	wants(t, app, "id:lock-password", "Enter the passwords")
	app.Type("id:lock-password", lockPassword)
	replace()
	app.WaitUntil(patience, func() bool { return ask(app, func() bool { return s.asking.GetUntracked().open }) })
	if got := ask(app, func() string { return s.asking.GetUntracked().title }); !strings.Contains(got, "“Money”") {
		t.Errorf("it asks %q", got)
	}
	app.Post(func() { do := s.asking.GetUntracked().do; s.asking.Set(question{}); do() })
	app.WaitFor("id:recovery-key", patience)
	if got := strings.Join(app.Texts(), " "); !strings.Contains(got, "It does not open “Money”") {
		t.Error("the new key does not say what it leaves out")
	}
	noted()
	openPage(app, pagePrivacy)
	app.Press("id:new-lock-recovery")
	app.WaitFor("id:lock-password-1", patience)
	app.Type("id:lock-password", lockPassword)
	app.Type("id:lock-password-1", moneyPassword)
	replace()
	key := noted()
	v := reopen(t, app, path)
	if l := v.Locks(); l[1].Name != "Money" {
		t.Errorf("the locks are %+v", l)
	}
	for i, l := range v.Locks() {
		if err := v.RecoverLock(l.ID, key, []string{"a new horse 1", "a new horse 2"}[i]); err != nil {
			t.Errorf("the key does not open %q: %v", l.Name, err)
		}
	}
}

// TestLockExportApart exports with the password of one of two locks, and the other one open.
func TestLockExportApart(t *testing.T) {
	var s *state
	app, _ := openVaultState(t, &s, func(v *vault.Vault) { withTwoLocks(t, v) })
	dir := t.TempDir()
	app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return []core.Directory{{Path: dir}} }
	app.Post(func() {
		if err := s.vault.OpenLock(s.vault.Locks()[0].ID, lockPassword); err != nil {
			t.Error(err)
		}
		s.refresh()
	})
	openPage(app, pageFiles)
	app.Press("id:export")
	app.WaitFor("id:dialog >> id:lock-password-1", patience)
	app.Type("id:password", testPassword)
	app.Type("id:dialog >> id:lock-password-1", moneyPassword)
	app.Press("id:choose-folder")
	app.WaitFor("id:export-report", patience)
	files, _ := filepath.Glob(filepath.Join(dir, "*.zip"))
	if len(files) != 1 {
		t.Fatalf("the folder has %q", files)
	}
	z, err := zip.OpenReader(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var all strings.Builder
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(&all, r)
		if err = errors.Join(err, r.Close()); err != nil {
			t.Fatal(err)
		}
	}
	if text := all.String(); !strings.Contains(text, "the secret sum") || strings.Contains(text, "the secret number") {
		t.Error("the export has the wrong notes readable")
	}
}

// TestLostLock tells of a lock that two devices changed, once no other dialog is open.
func TestLostLock(t *testing.T) {
	var s *state
	app, _ := openVaultState(t, &s, func(v *vault.Vault) { withTwoLocks(t, v) })
	app.Post(func() {
		s.lostLocks = []string{s.vault.Locks()[1].ID}
		s.openPanel(panelTools)
		s.tellLost()
	})
	app.Advance(time.Second)
	if app.Exists("id:lost-lock-done") {
		t.Error("it takes the place of an open dialog")
	}
	app.Post(func() { s.openPanel(panelNone); s.tellLost() })
	app.WaitFor("id:lost-lock-done", patience)
	if got := strings.Join(app.Texts(), " "); !strings.Contains(got, "“Finance”: what the other device set counts") {
		t.Error("it does not name the lock")
	}
	app.Press("id:lost-lock-done")
	app.WaitForGone("id:lost-lock-done", patience)
}
