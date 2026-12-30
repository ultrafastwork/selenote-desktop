package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

func TestBackupDue(t *testing.T) {
	at := func(text string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", text, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		every, last, now string
		due              bool
	}{
		{"day", "2026-12-29 23:50", "2026-12-29 23:59", false},
		{"day", "2026-12-29 09:30", "2026-12-30 08:00", true}, // earlier in the day than yesterday
		{"week", "2026-12-29 09:30", "2027-01-04 23:00", false},
		{"week", "2026-12-29 09:30", "2027-01-05 00:00", true},
		{"month", "2026-12-29 09:30", "2027-01-28 23:00", false},
		{"month", "2026-12-29 09:30", "2027-01-29 08:00", true},
		{"day", "2027-06-01 09:30", "2026-12-29 09:30", true}, // the clock was set back
		{"", "2020-01-01 00:00", "2026-12-29 09:30", false},
	} {
		b := vault.Backups{Every: c.every, Dir: "x", Last: at(c.last).UTC()}
		if got := backupDue(b, at(c.now)); got != c.due {
			t.Errorf("%q after %s is due at %s: %v", c.every, c.last, c.now, got)
		}
	}
	if !backupDue(vault.Backups{Every: "month", Dir: "x"}, time.Now()) || backupDue(vault.Backups{Every: "day"}, time.Now()) {
		t.Error("the first backup is due once there is a folder")
	}
}

func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range files {
		out = append(out, f.Name())
	}
	return out
}

func TestWriteBackup(t *testing.T) {
	path, dir := filepath.Join(t.TempDir(), "vault.db"), t.TempDir()
	v, _, err := vault.Create(path, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	others := []string{"Selenote backup 2020-01-01 10.00.00 ffffff.selenote", "Selenote backup 2020-01-01 10.00.00 aaaaaa (copy).selenote", "holiday.jpg"}
	for _, n := range append(others, "Selenote backup 2020-01-01 10.00.00 aaaaaa.selenote.part") {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b := vault.Backups{Every: "day", Dir: dir, Keep: 3, Tag: "aaaaaa"}
	now := time.Date(2026, 12, 29, 9, 30, 0, 0, time.Local)
	write := func(asked bool, want int) {
		t.Helper()
		if b, err = writeBackup(t.Context(), v, path, b, asked, now); err != nil {
			t.Fatal(err)
		}
		if own, _ := ownBackups(dir, b.Tag, backupSuffix); len(own) != want {
			t.Fatalf("there are %q, not %d", own, want)
		}
	}
	write(false, 1)
	now = now.Add(24 * time.Hour)
	write(false, 1) // nothing changed
	if b.Last.Equal(now) {
		t.Fatal("a backup left out counts as made")
	}
	write(true, 2)
	write(true, 3) // within the same second
	for i := range 3 {
		now = now.Add(24 * time.Hour)
		n := v.NewNote()
		n.Title = strings.Repeat("x", i+1)
		save(t, v, n)
		write(false, 3)
	}
	own, _ := ownBackups(dir, b.Tag, backupSuffix)
	if !strings.Contains(own[0], "2026-12-31") || !strings.Contains(own[2], "2027-01-02") {
		t.Fatalf("the backups left are %q", own)
	}
	left := strings.Join(filesIn(t, dir), "\n")
	for _, n := range others {
		if !strings.Contains(left, n) {
			t.Fatalf("%s is gone", n)
		}
	}
	if strings.Contains(left, ".part") {
		t.Fatal("a backup that was cut short is still there")
	}
	for _, n := range own {
		if err := os.Remove(filepath.Join(dir, n)); err != nil {
			t.Fatal(err)
		}
	}
	write(false, 1) // the last one is gone, so it is made again
	b.Dir = filepath.Join(dir, "unplugged")
	if _, err := writeBackup(t.Context(), v, path, b, true, now); !errors.Is(err, errBackupFolder) {
		t.Fatalf("a missing folder gives %v", err)
	}
}

func TestBackupSettings(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title = "Bread"
		save(t, v, n)
	})
	dir := filepath.Join(t.TempDir(), "copies")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return nil }
	openPage(app, pageBackup)
	choosePref(app, "backup-every", "1")
	if app.Exists("text:" + dir) {
		t.Fatal("a folder nobody chose")
	}
	app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return []core.Directory{{Path: dir}} }
	choosePref(app, "backup-every", "1")
	made := func(n int) {
		t.Helper()
		app.WaitUntil(patience, func() bool {
			own := filesIn(t, dir)
			return len(own) == n && !strings.HasSuffix(own[n-1], ".part")
		})
		app.WaitUntil(patience, func() bool {
			app.Advance(100 * time.Millisecond)
			for _, s := range app.Texts() {
				if strings.HasPrefix(s, "The last one was made on ") {
					return true
				}
			}
			return false
		})
	}
	made(1)
	if !hasText(app, dir) {
		t.Fatal("the folder does not show")
	}
	app.Press("id:backup-now")
	made(2)

	// A lock keeps the choices, and with nothing new there is no backup at the next unlock.
	closeSettings(app)
	lockApp(app)
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("id:search", patience)
	openPage(app, pageBackup)
	made(2)

	// A folder that is gone is told in the sidebar too.
	away := dir + " away"
	if err := os.Rename(dir, away); err != nil {
		t.Fatal(err)
	}
	app.Press("id:backup-now")
	app.WaitFor("id:backup-failed", patience)
	closeSettings(app)
	if err := os.Rename(away, dir); err != nil {
		t.Fatal(err)
	}
	app.Press("id:backup-failed")
	app.WaitFor("id:backup-now", patience)
	app.Advance(time.Second)
	if !hasText(app, "The backup folder cannot be found. Is its drive connected?") {
		t.Fatal("the settings do not say what went wrong")
	}
	app.Press("id:backup-now")
	made(3)
	app.WaitForGone("id:backup-failed", patience)
	closeSettings(app)
	v := reopen(t, app, path)
	if b, err := v.Backups(); err != nil || b.Every != "day" || b.Dir != dir || b.Tag == "" || b.State == "" {
		t.Fatalf("the vault keeps %+v, %v", b, err)
	}
}

func TestRestoreScreens(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.db")
	v, recovery, err := vault.Create(old, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	n := v.NewNote()
	n.Title, n.Text = "Bread", "Flour"
	save(t, v, n)
	if err := v.SetBackups(vault.Backups{Every: "week", Dir: dir, Keep: 10, Tag: "aaaaaa", Last: time.Now()}); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(dir, "copy.selenote")
	if err := errors.Join(v.Backup(t.Context(), old, copied), v.Close()); err != nil {
		t.Fatal(err)
	}
	const fresh = "another horse"

	path := filepath.Join(t.TempDir(), "vault.db")
	app := startApp(t, path)
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Name: "copy.selenote", Path: copied}} }
	app.Press("id:go-restore")
	app.WaitFor("id:choose-backup", patience)
	app.Press("id:restore")
	app.WaitFor("id:problem", patience)
	app.Press("id:choose-backup")
	app.WaitFor("id:backup-file", patience)
	app.Type("id:password", "wrong password")
	app.Press("id:restore")
	app.WaitFor("id:problem", patience)
	if vault.Exists(path) {
		t.Fatal("a wrong password makes a vault")
	}
	app.Press("id:backup-by-key")
	app.WaitFor("id:recovery", patience)
	app.Clear("id:password")
	app.Type("id:recovery", recovery)
	app.Type("id:password", fresh)
	app.Type("id:repeat", fresh)
	app.Press("id:restore")
	app.WaitFor("id:search", patience)
	if !app.Exists("text:Bread") {
		t.Fatal("the note is not there")
	}
	// The restored vault goes on making backups, under a tag of its own.
	app.WaitUntil(patience, func() bool { return strings.Contains(strings.Join(filesIn(t, dir), "\n"), "Selenote backup ") })
	if strings.Contains(strings.Join(filesIn(t, dir), "\n"), "aaaaaa") {
		t.Fatal("it takes the backups of the old device for its own")
	}

	// A note deleted for good comes back into the open vault.
	app.Press("text:Bread")
	app.Press("id:delete")
	app.Press("id:go-trash")
	app.Press("text:Bread")
	app.Press("id:delete-forever")
	app.Advance(time.Second)
	app.Press("id:confirm-delete")
	app.WaitForGone("id:confirm-delete", patience)
	app.Press("id:go-notes")
	openPage(app, pageBackup)
	restore := func(want string) {
		t.Helper()
		app.Press("id:backup-restore")
		app.WaitFor("id:choose-backup", patience)
		app.Advance(time.Second)
		app.Press("id:choose-backup")
		app.WaitFor("id:backup-file", patience)
		app.Type("id:password", testPassword)
		app.Press("id:restore")
		app.WaitFor("id:restore-report", patience)
		if got := app.Find("id:restore-report").Text; !strings.HasPrefix(got, want) {
			t.Fatalf("the report is %q", got)
		}
		app.Advance(time.Second)
		app.Press("id:restore-done")
		app.WaitForGone("id:restore-done", patience)
		app.Advance(time.Second)
		if app.Exists("id:close-settings") {
			t.Fatal("the settings are in the way of the notes")
		}
	}
	restore("Brought back 1 note, 0 notebooks and 0 attachments.")
	if !app.Exists("text:Bread") {
		t.Fatal("the note is not back")
	}
	openPage(app, pageBackup)
	restore("Nothing was missing")
	app.Press("id:lock")
	app.WaitFor("id:unlock", patience)
	app.WaitUntil(patience, func() bool { return app.Enabled("id:password") })
	v, err = vault.Unlock(path, fresh)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if got, ok := v.Get(n.ID); !ok || got.Text != "Flour" {
		t.Fatalf("the vault has %+v, %v", got, ok)
	}
}
