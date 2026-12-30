package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
	"github.com/ultrafastwork/selenote-desktop/internal/spell"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

func TestMain(m *testing.M) {
	newSpeller = func() spell.Checker { return speller{} }
	nsgotest.Main(m)
}

// speller is a spell checker that knows a few mistakes, by language.
type speller struct{}

var mistakes = map[string]struct {
	fine string // the language that knows it
	to   []string
}{"recieve": {"", []string{"receive", "relieve"}}, "sistim": {"", nil}, "wekk": {"", []string{"week", "weak"}}, "catatan": {"id-ID", []string{"catalan"}}}

func (speller) Languages() ([]spell.Language, error) {
	return []spell.Language{{Tag: "de-DE", Name: "Deutsch (Deutschland)"}, {Tag: "en-GB", Name: "English (United Kingdom)"}, {Tag: "en-US", Name: "English (United States)", Usual: true}, {Tag: "id-ID", Name: "Indonesia (Indonesia)"}}, nil
}

func (speller) Wrong(languages, words []string) (out []string, err error) {
	for _, w := range words {
		if m, bad := mistakes[w]; bad && len(languages) > 0 && !slices.Contains(languages, m.fine) {
			out = append(out, w)
		}
	}
	return out, nil
}

func (speller) Suggest(_ []string, word string) ([]string, error) { return mistakes[word].to, nil }

const (
	testPassword = "correct horse"
	patience     = 10 * time.Second
)

func startApp(t *testing.T, path string) *nsgotest.App {
	t.Helper()
	return startState(t, path, nil)
}

// startState is startApp for a test that looks inside: it puts the app's state in to.
func startState(t *testing.T, path string, to **state) *nsgotest.App {
	t.Helper()
	return nsgotest.StartApp(t, func(app *core.Scope) {
		s := start(app, path)
		if to != nil {
			*to = s
		}
		// A test that stops halfway, or is skipped in a real window, leaves the vault open.
		app.Cleanup(func() {
			if s.vault != nil {
				s.end()
				s.vault.Close()
			}
		})
	}, nsgotest.Size(1240, 780),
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

	app.Press("id:tab-tags")
	app.Press("id:go-tag:fruit")
	if !hasText(app, "#fruit") || hasText(app, "Apples") {
		t.Fatalf("the tag shows %q", app.Texts())
	}
	app.Press("id:tab-home")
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

// openVault starts the app on a vault that prepare has filled and unlocks it.
func openVault(t *testing.T, prepare func(v *vault.Vault)) (*nsgotest.App, string) {
	t.Helper()
	return openVaultState(t, nil, prepare)
}

func openVaultState(t *testing.T, to **state, prepare func(v *vault.Vault)) (*nsgotest.App, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.db")
	v, _, err := vault.Create(path, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	prepare(v)
	v.Close()
	app := startState(t, path, to)
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("id:search", patience)
	return app, path
}

// ask reads the app's state on the goroutine it belongs to, which in a real window is not the test's.
func ask[T any](app *nsgotest.App, read func() T) (out T) {
	app.Post(func() { out = read() })
	app.Advance(time.Millisecond)
	return out
}

func save(t *testing.T, v *vault.Vault, n vault.Note) vault.Note {
	t.Helper()
	n, err := v.Save(n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// reopen locks the app and returns the vault it leaves.
func reopen(t *testing.T, app *nsgotest.App, path string) *vault.Vault {
	t.Helper()
	lockApp(app)
	v, err := vault.Unlock(path, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { v.Close() })
	return v
}

func TestNotebooksAndColors(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		for _, title := range []string{"Apples", "Pears"} {
			n := v.NewNote()
			n.Title = title
			save(t, v, n)
		}
	})
	app.Press("id:tab-notebooks")
	app.Press("id:new-notebook")
	app.WaitFor("id:notebook-name", patience)
	app.Type("id:notebook-name", "Fruit")
	app.Press("id:save-notebook")
	app.WaitForGone("id:notebook-name", patience)
	app.Press("text:Apples")
	app.WaitFor("id:editor", patience)
	app.Press("id:note-menu")
	app.Press("id:menu-notebooks")
	app.WaitFor("id:in-notebook", patience)
	app.Press("id:in-notebook")
	app.Key("escape")
	app.Key("escape")
	app.Advance(time.Second)
	if got := app.Find("id:notebooks-of").Text; got != "Fruit" {
		t.Fatalf("the note says it is in %q", got)
	}
	app.Press("id:note-menu")
	app.Press("id:menu-color")
	app.WaitFor("id:color-green", patience)
	app.Press("id:color-green")
	app.Advance(time.Second)
	app.Press("id:tab-home")
	app.Press("id:go-color:green")
	if app.Find("id:section").Text != "Green" || !app.Exists("id:notes >> text:Apples") || app.Exists("id:notes >> text:Pears") {
		t.Fatalf("the color shows %q", app.Texts())
	}
	app.Press("id:tab-notebooks")
	app.Press("id:notebook")
	if app.Find("id:section").Text != "Fruit" || app.Exists("id:notes >> text:Pears") {
		t.Fatalf("the notebook shows %q", app.Texts())
	}
	app.Press("id:new")
	app.Type("id:title", "Plums")
	app.Advance(time.Second)
	app.Screenshot("notebook")

	app.RightClick("id:notebook")
	app.Press("text:Delete…")
	app.WaitFor("id:confirm-remove", patience)
	app.Advance(time.Second)
	app.Press("id:confirm-remove")
	app.WaitForGone("id:confirm-remove", patience)
	if app.Exists("id:notebook") || !app.Exists("id:notes >> text:Plums") || app.Find("id:section").Text != "Notes" {
		t.Fatalf("after deleting the notebook, the app shows %q", app.Texts())
	}
	v := reopen(t, app, path)
	for _, n := range v.Notes("apples") {
		if n.Color != "green" {
			t.Errorf("the color is saved as %q", n.Color)
		}
	}
}

func testPicture(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 320, 200))
	for i := range img.Pix {
		img.Pix[i] = uint8(255 - i/1280/2)
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestAttachments(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text = "Receipts", "Keep these"
		n.Doc = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Keep these"}]}]}`
		save(t, v, n)
	})
	dir := t.TempDir()
	var files []core.File
	for name, data := range map[string][]byte{"photo.png": testPicture(t), "bill.pdf": []byte("%PDF-1.7 bill")} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, core.File{Name: name, Path: p, Size: int64(len(data))})
	}
	app.PickFiles = func(nsgotest.FilePick) []core.File { return files }
	app.Press("text:Receipts")
	app.WaitFor("id:insert-menu", patience)
	app.Press("id:insert-menu")
	app.Press("id:attach")
	app.WaitFor("id:file", patience)
	app.WaitFor("id:picture", patience)
	app.Advance(time.Second)
	if !app.Find(textbox).Focused {
		t.Error("the keyboard is not back in the note after choosing files")
	}
	app.Screenshot("attachments")

	out := filepath.Join(dir, "copy.pdf")
	app.SaveFile = func(f nsgotest.FileSave) string {
		if f.Name != "bill.pdf" {
			t.Errorf("the copy is named %q", f.Name)
		}
		return out
	}
	app.Press("id:save-copy")
	app.WaitUntil(patience, func() bool { b, _ := os.ReadFile(out); return string(b) == "%PDF-1.7 bill" })

	dropped := filepath.Join(dir, "list.txt")
	if err := os.WriteFile(dropped, []byte("a list"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.DropFiles("id:editor", (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(dropped), "/")}).String())
	app.WaitUntil(patience, func() bool { return hasText(app, "list.txt") })
	app.Advance(time.Second)

	v := reopen(t, app, path)
	n := v.Notes("")[0]
	if strings.Count(n.Doc, vault.ImagePrefix) != 1 || strings.Count(n.Doc, vault.FilePrefix) != 2 || !strings.Contains(n.Doc, "Keep these") {
		t.Fatalf("the note is saved as %s", n.Doc)
	}
}

func TestHistoryRestore(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Draft", "First words", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"First words"}]}]}`
		n = save(t, v, n)
		_, err := v.Restore(n.ID, vault.Version{Title: "Draft", Text: "Other words", Doc: strings.ReplaceAll(n.Doc, "First", "Other")})
		if err != nil {
			t.Fatal(err)
		}
	})
	app.Press("text:Draft")
	app.WaitFor("id:editor", patience)
	app.Press("id:note-menu")
	app.Press("id:history")
	app.WaitFor("id:version-text", patience)
	app.Advance(time.Second)
	app.Screenshot("history")
	if !hasText(app, "First words") {
		t.Fatalf("the history shows %q", app.Texts())
	}
	app.Press("id:restore-version")
	app.WaitForGone("id:version-text", patience)
	if !hasText(app, "First words") || hasText(app, "Other words") {
		t.Fatalf("after restoring, the note shows %q", app.Texts())
	}
	v := reopen(t, app, path)
	n := v.Notes("")[0]
	if vs, err := v.Versions(n.ID); err != nil || len(vs) != 2 || n.Text != "First words" {
		t.Fatalf("the note says %q and has %d versions, %v", n.Text, len(vs), err)
	}
}

func TestImportScreen(t *testing.T) {
	app, _ := openVault(t, func(*vault.Vault) {})
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "export.zip"), filepath.Join(dir, "backup.nnbackupz")
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	f, err := w.Create("Kitchen/Bread.html")
	if err == nil {
		_, err = f.Write([]byte(`<html><head><title>Bread</title></head><body><h1>Bread</h1><p>Flour and water</p></body></html>`))
	}
	if err := errors.Join(err, w.Close(), os.WriteFile(good, b.Bytes(), 0o600), os.WriteFile(bad, []byte("sealed"), 0o600)); err != nil {
		t.Fatal(err)
	}
	pick := bad
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Name: filepath.Base(pick), Path: pick}} }
	openPage(app, pageFiles)
	app.Press("id:import")
	app.WaitFor("id:choose-export", patience)
	app.Advance(time.Second)
	app.Screenshot("import")
	app.Press("id:choose-export")
	app.WaitFor("id:problem", patience)
	pick = good
	app.Press("id:choose-export")
	app.WaitFor("id:import-report", patience)
	if got := app.Find("id:import-report").Text; got != "Imported 1 note, 1 new notebook and 0 attachments." {
		t.Fatalf("the report is %q", got)
	}
	app.Press("id:import-done")
	app.WaitForGone("id:import-done", patience)
	app.Advance(time.Second)
	if app.Exists("id:close-settings") {
		t.Fatal("the settings are in the way of the imported notes")
	}
	app.Press("id:tab-notebooks")
	app.Press("id:notebook")
	app.Press("text:Bread")
	app.WaitFor("id:editor", patience)
	if !hasText(app, "Flour and water") {
		t.Fatalf("the imported note shows %q", app.Texts())
	}
	lockApp(app)
}

// TestSidebarCounts adds notes one after another: the numbers in the sidebar follow, from none on.
func TestSidebarCounts(t *testing.T) {
	app, _ := openVault(t, func(v *vault.Vault) {})
	shows := func(section, want string) func() bool {
		return func() bool { return app.Exists("id:go-" + section + " >> text:" + want) }
	}
	for _, want := range []string{"1", "2", "3"} {
		app.Press("id:new")
		app.Type("id:title", "Note")
		app.WaitUntil(patience, shows(sectionNotes, want))
	}
	app.Press("id:star")
	app.WaitUntil(patience, shows(sectionStarred, "1"))
	lockApp(app)
}

// TestNewRecoveryKey replaces the key with a note open, writes on, and gets back in with the new key.
func TestNewRecoveryKey(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title = "Plan"
		save(t, v, n)
	})
	app.Press("text:Plan")
	app.WaitFor("id:editor", patience)
	app.Type("id:title", "Plan B")
	openPage(app, pageKeys)
	app.Press("id:new-recovery")
	app.WaitFor("id:replace-recovery", patience)
	app.Advance(time.Second)
	app.Screenshot("new-recovery")
	app.Type("id:password", "wrong password")
	app.Press("id:replace-recovery")
	app.WaitFor("id:problem", patience)
	app.Clear("id:password")
	app.Type("id:password", testPassword)
	app.Press("id:replace-recovery")
	app.WaitFor("id:recovery-key", patience)
	recovery := app.Find("id:recovery-key").Text
	app.Advance(time.Second)
	app.Press("id:noted")
	app.Press("id:continue")
	app.WaitFor("id:title", patience)
	if app.Exists("id:close-settings") {
		t.Fatal("the settings are back after a new key")
	}
	app.Clear("id:title")
	app.Type("id:title", "Plan C")
	v := reopen(t, app, path)
	if n := v.Notes(""); len(n) != 1 || n[0].Title != "Plan C" {
		t.Fatalf("the vault has %+v", n)
	}
	v.Close()
	v, err := vault.Recover(t.Context(), path, recovery, "another password")
	if err != nil {
		t.Fatal(err)
	}
	v.Close()
}

func TestExportScreen(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Bread", "Flour", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Flour"}]}]}`
		save(t, v, n)
	})
	dir := t.TempDir()
	app.PickDirectories = func(nsgotest.DirectoryPick) []core.Directory { return []core.Directory{{Path: dir}} }
	run := func(files int) {
		t.Helper()
		openPage(app, pageFiles)
		app.Press("id:export")
		app.WaitFor("id:choose-folder", patience)
		app.Advance(time.Second)
		if files == 1 {
			app.Screenshot("export")
		}
		app.Type("id:password", "wrong password")
		app.Press("id:choose-folder")
		app.WaitFor("id:problem", patience)
		if left, _ := os.ReadDir(dir); len(left) != files-1 {
			t.Fatal("a wrong password exports")
		}
		app.Clear("id:password")
		app.Type("id:password", testPassword)
		app.Press("id:choose-folder")
		app.WaitFor("id:export-report", patience)
		if got := app.Find("id:export-report").Text; !strings.HasPrefix(got, "Exported 1 note, 0 notebooks and 0 attachments to "+dir) {
			t.Fatalf("the report is %q", got)
		}
		app.Advance(time.Second)
		app.Press("id:export-done")
		app.WaitForGone("id:export-done", patience)
		app.Advance(time.Second)
		if app.Exists("id:close-settings") {
			t.Fatal("the settings are back after an export")
		}
	}
	run(1)
	run(2) // beside the first, not over it
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(files) != 2 || filepath.Ext(files[0]) != ".zip" || filepath.Ext(files[1]) != ".zip" {
		t.Fatalf("the folder has %q", files)
	}

	// The same file comes in again, once the note is gone.
	app.Press("text:Bread")
	app.Press("id:delete")
	app.Press("id:go-trash")
	app.Press("text:Bread")
	app.Press("id:delete-forever")
	app.Advance(time.Second)
	app.Press("id:confirm-delete")
	app.WaitForGone("id:confirm-delete", patience)
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Name: "export.zip", Path: files[0]}} }
	openPage(app, pageFiles)
	app.Press("id:import")
	app.WaitFor("id:choose-export", patience)
	app.Advance(time.Second)
	app.Press("id:choose-export")
	app.WaitFor("id:import-report", patience)
	app.Press("id:import-done")
	app.WaitForGone("id:import-done", patience)
	app.Advance(time.Second)
	if app.Exists("id:close-settings") {
		t.Fatal("the settings are in the way of the imported notes")
	}
	v := reopen(t, app, path)
	if n := v.Notes(""); len(n) != 1 || n[0].Title != "Bread" || n[0].Text != "Flour" {
		t.Fatalf("the vault has %+v", n)
	}
}
