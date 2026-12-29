package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// openPage opens the settings at a page.
func openPage(app *nsgotest.App, page string) {
	app.Press("id:open-settings")
	app.WaitFor("id:page-"+page, patience)
	app.Advance(time.Second)
	app.Press("id:page-" + page)
	app.Advance(time.Second)
}

func closeSettings(app *nsgotest.App) {
	app.Press("id:close-settings")
	app.WaitForGone("id:close-settings", patience)
	app.Advance(time.Second)
}

// choosePref picks the i-th choice of a list in the settings.
func choosePref(app *nsgotest.App, id string, i string) {
	app.Press("id:" + id)
	app.WaitFor("id:"+id+"-"+i, patience)
	app.Advance(time.Second)
	app.Press("id:" + id + "-" + i)
	app.Advance(time.Second)
}

// openWith is openVault with preferences from an earlier start.
func openWith(t *testing.T, p prefs, prepare func(v *vault.Vault)) (*nsgotest.App, *state, string) {
	t.Helper()
	path := t.TempDir() + "/vault.db"
	v, _, err := vault.Create(path, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	prepare(v)
	v.Close()
	var s *state
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		s = start(app, path)
		s.prefer(func(now *prefs) { *now = p })
		app.Cleanup(func() {
			if s.vault != nil {
				s.end()
				s.vault.Close()
			}
		})
	}, nsgotest.Size(1240, 780), nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Locale: "en-US"}))
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("id:search", patience)
	return app, s, path
}

func headless(t *testing.T) {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("needs a pretended system")
	}
}

func TestPrefs(t *testing.T) {
	usual := prefs{}.checked()
	if usual.LockAfter != 10 || usual.FontSize != 15 || usual.TrashDays != 0 || usual.text().LineHeight != 25 {
		t.Fatalf("the usual preferences are %+v", usual)
	}
	odd := prefs{LockAfter: 100000, FontSize: 900, Font: "x", LineHeight: "x", NewTitle: "x", FirstTab: "x", Clock: "x", TrashDays: 1}
	if got := odd.checked(); got != usual {
		t.Fatalf("odd preferences become %+v", got)
	}
	now := time.Date(2026, 12, 29, 15, 4, 0, 0, time.UTC)
	for _, c := range []struct {
		p                          prefs
		today, year, before, title string
	}{
		{prefs{}, "15:04", "3 Feb", "3 Feb 2025", ""},
		{prefs{Date: "month", Clock: "12", NewTitle: "date"}, "3:04 PM", "Feb 3", "Feb 3, 2025", "Dec 29, 2026"},
		{prefs{Date: "iso", NewTitle: "datetime"}, "15:04", "2026-02-03", "2025-02-03", "2026-12-29 15:04"},
		{prefs{Date: "gone"}, "15:04", "3 Feb", "3 Feb 2025", ""},
	} {
		got := []string{c.p.when(now, now), c.p.when(time.Date(2026, 2, 3, 1, 0, 0, 0, time.UTC), now), c.p.when(time.Date(2025, 2, 3, 1, 0, 0, 0, time.UTC), now), c.p.title(now)}
		if !slices.Equal(got, []string{c.today, c.year, c.before, c.title}) {
			t.Errorf("%+v writes %q", c.p, got)
		}
	}
}

// TestSettingsDialog goes around the pages, searches, and comes back from another dialog.
func TestSettingsDialog(t *testing.T) {
	app, _ := openVault(t, func(*vault.Vault) {})
	for _, page := range []string{pageSync, pageKeys, pageAppearance, pageBehaviour, pageEditor, pageDesktop, pagePrivacy, pageFiles, pageUpdates} {
		openPage(app, page)
		if len(app.Query("id:settings-title")) != 1 || strings.Contains(app.Find("id:settings-title").Text, "results") {
			t.Fatalf("the page %s has no title", page)
		}
		closeSettings(app)
	}
	openPage(app, pageFiles)
	app.Type("id:search-settings", "screenshots")
	app.Advance(time.Second)
	if !app.Exists("id:setting-hide") || app.Exists("id:setting-font") || app.Exists("id:setting-import") {
		t.Fatalf("the search shows %q", app.Texts())
	}
	app.Clear("id:search-settings")
	app.Type("id:search-settings", "zebra")
	app.WaitFor("id:no-settings", patience)
	app.Press("id:page-" + pageKeys)
	app.WaitFor("id:setting-password", patience)
	app.Press("id:change-password")
	app.WaitFor("id:current", patience)
	app.Advance(time.Second)
	app.Press("text:Cancel")
	app.WaitFor("id:setting-password", patience)
	app.Advance(time.Second)
	closeSettings(app)
	app.Press("id:open-settings")
	app.WaitFor("id:setting-password", patience) // the page it was left at
	app.Advance(time.Second)
	closeSettings(app)
	lockApp(app)
}

// TestEditorSettings changes how the editor looks and works while a note is being written, which must keep all of it.
func TestEditorSettings(t *testing.T) {
	app, path := openVault(t, func(*vault.Vault) {})
	app.Press("id:new")
	app.Type("id:title", "Plan")
	app.Press("id:rich-editor-content")
	app.Type("id:editor >> role:textbox", "Buy a boat")
	app.Press("id:open-settings") // at once, before it is saved
	app.WaitFor("id:page-editor", patience)
	app.Advance(time.Second)
	app.Press("id:page-editor")
	app.Advance(time.Second)
	choosePref(app, "font", "1")
	app.Press("id:markdown")
	app.Advance(time.Second)
	closeSettings(app)
	app.WaitFor("id:editor", patience)
	if !hasText(app, "Buy a boat") {
		t.Fatalf("the note shows %q", app.Texts())
	}
	app.Press("id:rich-editor-content")
	app.Key("mod+a")
	app.Type("id:editor >> role:textbox", "# Sail")
	app.Advance(time.Second)
	v := reopen(t, app, path)
	n := v.Notes("")
	if len(n) != 1 || n[0].Title != "Plan" || n[0].Text != "# Sail" {
		t.Fatalf("the vault has %+v", n)
	}
}

func TestNewTitleAndFirstTab(t *testing.T) {
	app, s, path := openWith(t, prefs{NewTitle: "date", Date: "iso", FirstTab: tabNotebooks}, func(*vault.Vault) {})
	if !app.Exists("id:new-notebook") {
		t.Fatal("the notebooks do not show first")
	}
	today := time.Now().Format("2006-01-02")
	app.Press("id:new")
	app.WaitFor("id:title", patience)
	app.Advance(time.Second)
	if s.draft.note.Title != today || s.draft.dirty {
		t.Fatalf("the new note is %+v", s.draft.note)
	}
	v := reopen(t, app, path)
	if n := v.Notes(""); len(n) != 0 {
		t.Fatalf("an untouched note was saved: %+v", n)
	}
}

// trashed puts a note in the trash some days ago.
func trashed(t *testing.T, v *vault.Vault, title string, days int) {
	n := v.NewNote()
	n.Title = title
	if days >= 0 {
		n.Trashed = time.Now().AddDate(0, 0, -days)
	}
	save(t, v, n)
}

func titles(v *vault.Vault) []string {
	var out []string
	for _, n := range v.Notes("") {
		out = append(out, n.Title)
	}
	slices.Sort(out)
	return out
}

func TestTrashDays(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		trashed(t, v, "Old", 40)
		trashed(t, v, "Recent", 3)
		trashed(t, v, "Kept", -1)
	})
	openPage(app, pageBehaviour)
	choosePref(app, "trash-days", "2")
	app.WaitFor("id:confirm-shorten", patience)
	app.Advance(time.Second)
	app.Screenshot("empty-trash-by-age")
	app.Press("text:Cancel")
	app.WaitForGone("id:confirm-shorten", patience)
	app.Advance(time.Second)
	closeSettings(app)
	v := reopen(t, app, path)
	if got := titles(v); !slices.Equal(got, []string{"Kept", "Old", "Recent"}) {
		t.Fatalf("after Cancel the vault has %q", got)
	}
	v.Close()
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("id:search", patience)
	openPage(app, pageBehaviour)
	choosePref(app, "trash-days", "2")
	app.WaitFor("id:confirm-shorten", patience)
	app.Advance(time.Second)
	app.Press("id:confirm-shorten")
	app.WaitForGone("id:confirm-shorten", patience)
	app.Advance(time.Second)
	closeSettings(app)
	v = reopen(t, app, path)
	if got := titles(v); !slices.Equal(got, []string{"Kept", "Recent"}) {
		t.Fatalf("the vault has %q", got)
	}
}

// TestTrashEmptiesOnUnlock starts with the choice already made.
func TestTrashEmptiesOnUnlock(t *testing.T) {
	app, _, path := openWith(t, prefs{TrashDays: 7}, func(v *vault.Vault) {
		trashed(t, v, "Old", 8)
		trashed(t, v, "Recent", 6)
		trashed(t, v, "Kept", -1)
	})
	v := reopen(t, app, path)
	if got := titles(v); !slices.Equal(got, []string{"Kept", "Recent"}) {
		t.Fatalf("the vault has %q", got)
	}
}

func TestLockTime(t *testing.T) {
	headless(t)
	app, _ := openVault(t, func(*vault.Vault) {})
	app.SetIdleTime(0)
	openPage(app, pagePrivacy)
	choosePref(app, "lock-after", "5") // 30 minutes
	closeSettings(app)
	app.SetIdleTime(0)
	app.Advance(29 * time.Minute)
	if app.Exists("id:unlock") {
		t.Fatal("locked too early")
	}
	app.Advance(2 * time.Minute)
	app.WaitFor("id:unlock", patience)
	app.WaitUntil(patience, func() bool { return app.Enabled("id:password") })

	app.SetIdleTime(0)
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("id:search", patience)
	openPage(app, pagePrivacy)
	choosePref(app, "lock-after", "0") // 1 minute
	app.SetIdleTime(0)
	app.Advance(90 * time.Second)
	app.WaitFor("id:unlock", patience) // with the settings open
	app.WaitUntil(patience, func() bool { return app.Enabled("id:password") })
}

func TestTray(t *testing.T) {
	headless(t)
	app, _ := openVault(t, func(*vault.Vault) {})
	if len(app.Trays()) != 0 {
		t.Fatal("there is an icon nobody asked for")
	}
	openPage(app, pageDesktop)
	app.Press("id:close-tray")
	app.Advance(time.Second)
	if len(app.Trays()) != 1 {
		t.Fatalf("there are %d icons", len(app.Trays()))
	}
	closeSettings(app)
	if app.CloseWindow() {
		t.Fatal("the close button ends the app")
	}
	app.ClickTray("index:0", core.MouseButtonLeft)
	app.Advance(time.Second)
	openPage(app, pageDesktop)
	app.Press("id:close-tray")
	app.Advance(time.Second)
	if len(app.Trays()) != 0 {
		t.Fatal("the icon stays")
	}
	closeSettings(app)
	if !app.CloseWindow() {
		t.Fatal("the close button does nothing")
	}
}

func TestStartWithWindows(t *testing.T) {
	headless(t)
	app, _ := openVault(t, func(*vault.Vault) {})
	openPage(app, pageDesktop)
	app.Press("id:at-login")
	app.Advance(time.Second)
	if !app.LaunchAtLogin {
		t.Fatal("Windows was not asked")
	}
	app.RefuseLaunchAtLogin = true
	app.Press("id:at-login")
	app.Advance(time.Second)
	app.RefuseLaunchAtLogin = false
	app.Press("id:at-login") // still on, so this turns it off
	app.Advance(time.Second)
	if app.LaunchAtLogin {
		t.Fatal("the switch does not say what Windows does")
	}
	closeSettings(app)
	lockApp(app)
}

func TestHideFromScreenshots(t *testing.T) {
	headless(t)
	app, _ := openVault(t, func(*vault.Vault) {})
	app.SetEnvironment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Locale: "en-US", CanExcludeFromCapture: true})
	asked := func() []bool {
		var out []bool
		for _, r := range app.Window {
			if r.Action == nsgotest.WindowSetExcludedFromCapture {
				out = append(out, r.On)
			}
		}
		return out
	}
	if got := asked(); len(got) != 0 {
		t.Fatalf("Windows was asked %v before the user chose", got)
	}
	openPage(app, pagePrivacy)
	app.Press("id:hide")
	app.Advance(time.Second)
	if got := asked(); !slices.Equal(got, []bool{true}) {
		t.Fatalf("Windows was asked %v", got)
	}
	app.Press("id:hide")
	app.Advance(time.Second)
	if got := asked(); !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("Windows was asked %v", got)
	}
	closeSettings(app)
	lockApp(app)
}
