package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"sealnote.local/desktop/internal/servertest"
	"sealnote.local/desktop/internal/vault"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const (
	testPassword = "correct horse"
	patience     = 10 * time.Second
)

func startApp(t *testing.T, path string) *nsgotest.App {
	t.Helper()
	return nsgotest.StartApp(t, func(app *core.Scope) { start(app, path) }, nsgotest.Size(1240, 780),
		nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Locale: "en-US"}))
}

// lockApp locks the vault, which closes its file.
func lockApp(app *nsgotest.App) {
	app.Press("id:lock")
	app.WaitFor("id:unlock", patience)
	app.WaitUntil(patience, func() bool { return app.Enabled("id:password") })
}

func hasText(app *nsgotest.App, text string) bool {
	for _, s := range app.Texts() {
		if s == text {
			return true
		}
	}
	return false
}

// TestFirstRun goes from an empty device to a note that is there after locking.
func TestFirstRun(t *testing.T) {
	app := startApp(t, filepath.Join(t.TempDir(), "vault.db"))
	app.Screenshot("welcome")
	app.Press("id:go-create")
	app.Type("id:password", "short")
	app.Type("id:repeat", "short")
	app.Press("id:create")
	app.WaitFor("id:problem", patience)
	app.Clear("id:password")
	app.Clear("id:repeat")
	app.Type("id:password", testPassword)
	app.Type("id:repeat", testPassword)
	app.Press("id:create")
	app.WaitFor("id:recovery-key", patience)
	recovery := app.Find("id:recovery-key").Text
	if app.Enabled("id:continue") {
		t.Fatal("the recovery key can be skipped")
	}
	app.Screenshot("recovery-key")
	app.Press("id:noted")
	app.Press("id:continue")

	app.WaitFor("id:new", patience)
	app.Press("id:new")
	app.Type("id:title", "Shopping")
	app.Advance(time.Second)
	if !hasText(app, "Shopping") {
		t.Fatalf("the list does not show the new note: %q", app.Texts())
	}
	app.Screenshot("notes")

	lockApp(app)
	if hasText(app, "Shopping") {
		t.Fatal("a note shows while locked")
	}
	app.Type("id:password", "wrong password")
	app.Press("id:unlock")
	app.WaitFor("id:problem", patience)

	app.Press("id:forgot")
	app.Type("id:recovery", recovery)
	app.Type("id:password", "another password")
	app.Type("id:repeat", "another password")
	app.Press("id:recover")
	app.WaitFor("id:new", patience)
	if !hasText(app, "Shopping") {
		t.Fatal("the note is gone after a recovery")
	}
	lockApp(app)
}

// TestSearchOpenDelete works on a vault with notes in it.
func TestSearchOpenDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.db")
	v, _, err := vault.Create(path, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Apples", "Pears"} {
		n := v.NewNote()
		n.Title = title
		n.Doc = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"About ` + title + `"}]}]}`
		n.Text = "About " + title
		if _, err := v.Save(n); err != nil {
			t.Fatal(err)
		}
	}
	v.Close()

	app := startApp(t, path)
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("id:search", patience)
	app.Type("id:search", "apple")
	if !hasText(app, "Apples") || hasText(app, "Pears") {
		t.Fatalf("the search shows %q", app.Texts())
	}
	app.Press("text:Apples")
	app.WaitFor("id:editor", patience)
	if !hasText(app, "About Apples") {
		t.Fatalf("the editor does not show the note: %q", app.Texts())
	}
	app.Screenshot("open-note")
	app.Press("id:delete")
	app.Clear("id:search")
	if hasText(app, "Apples") || !hasText(app, "Pears") {
		t.Fatalf("after moving a note to the trash, the list shows %q", app.Texts())
	}

	app.Press("id:go-trash")
	app.Press("text:Apples")
	app.Press("id:restore")
	if hasText(app, "This note is in the trash.") {
		t.Fatal("a restored note is still shown as trashed")
	}
	app.Press("id:delete")
	app.Press("text:Apples")
	app.Press("id:delete-forever")
	app.Advance(time.Second) // the dialog moves as it opens, and a press then can miss
	app.Screenshot("confirm-delete")
	app.Press("id:confirm-delete")
	app.WaitForGone("id:confirm-delete", patience)
	if hasText(app, "Apples") {
		t.Fatalf("after deleting for good, the trash shows %q", app.Texts())
	}
	lockApp(app)
}

// TestTwoWindowsSync writes a note on one device and reads it on another, through the real server.
func TestTwoWindowsSync(t *testing.T) {
	server := servertest.Start(t)
	synced := func(app *nsgotest.App) {
		t.Helper()
		app.WaitUntil(patience, func() bool { return app.Exists("id:status") && strings.HasPrefix(app.Find("id:status").Text, "Synced") })
	}
	first := startApp(t, filepath.Join(t.TempDir(), "a.db"))
	first.Press("id:go-create")
	first.Type("id:password", testPassword)
	first.Type("id:repeat", testPassword)
	first.Press("id:create")
	first.WaitFor("id:recovery-key", patience)
	recovery := first.Find("id:recovery-key").Text
	first.Press("id:noted")
	first.Press("id:continue")
	first.WaitFor("id:new", patience)
	first.Press("id:new")
	first.Type("id:title", "Plans")
	first.Press("id:rich-editor-content")
	first.Type("id:editor >> role:textbox", "Buy a boat")
	first.Advance(time.Second)
	first.Screenshot("typed")

	first.Press("id:sync")
	first.WaitFor("id:connect", patience)
	first.Advance(time.Second) // the dialog takes the focus as it opens
	first.Type("id:server", server)
	first.Type("id:email", "ada@example.com")
	first.Type("id:password", testPassword)
	first.Type("id:recovery", recovery)
	first.Press("id:connect")
	first.WaitForGone("id:connect", patience)
	synced(first)
	lockApp(first)

	second := startApp(t, filepath.Join(t.TempDir(), "b.db"))
	second.Press("id:go-signin")
	second.Type("id:server", server)
	second.Type("id:email", "ada@example.com")
	second.Type("id:password", testPassword)
	second.Press("id:signin")
	second.WaitFor("id:search", patience)
	synced(second)
	second.Press("text:Plans")
	second.WaitFor("id:editor", patience)
	second.Screenshot("synced")
	if !hasText(second, "Buy a boat") {
		t.Fatalf("the second device shows %q", second.Texts())
	}
	lockApp(second)
}

// TestTabsAndMarks opens notes in tabs, tags and stars one, and finds it by both.
func TestTabsAndMarks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.db")
	v, _, err := vault.Create(path, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Apples", "Pears"} {
		n := v.NewNote()
		n.Title = title
		if _, err := v.Save(n); err != nil {
			t.Fatal(err)
		}
	}
	v.Close()

	app := startApp(t, path)
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("id:search", patience)
	tabs := func(want int) {
		t.Helper()
		if got := len(app.Query("id:tab")); got != want {
			t.Fatalf("%d tabs are open, want %d", got, want)
		}
	}
	app.Press("text:Apples")
	app.Press("text:Pears")
	tabs(1) // a press shows the note in the current tab
	app.Press("id:new")
	tabs(2)
	app.Type("id:title", "Plums")
	app.Type("id:tags >> role:textbox", "Fruit")
	app.Submit("id:tags >> role:textbox")
	app.Press("id:star")
	app.Advance(time.Second)

	app.Press("id:go-tag:fruit")
	if !hasText(app, "#fruit") || hasText(app, "Apples") {
		t.Fatalf("the tag shows %q", app.Texts())
	}
	app.Press("id:go-starred")
	if app.Find("id:section").Text != "Favorites" || !app.Exists("id:notes >> text:Plums") {
		t.Fatalf("the favorites show %q", app.Texts())
	}
	app.Press("id:close-tab >> nth=1")
	tabs(1)
	if got := app.Find("id:title").Text; got != "Pears" {
		t.Fatalf("closing a tab shows %q", got)
	}
	lockApp(app)
}
