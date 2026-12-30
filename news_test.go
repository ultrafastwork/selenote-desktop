package main

import (
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/updater"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

func TestReleases(t *testing.T) {
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	all := releases(fstest.MapFS{"news/0.4.0.md": file("a"), "news/0.10.0.md": file("c"), "news/0.5.0.md": file("b")})
	for _, c := range []struct{ seen, now, want string }{
		{"", "0.10.0", "c"}, {"0.4.0", "0.10.0", "cb"}, {"0.3.1", "0.5.0", "ba"}, {"0.5.0", "0.5.0", ""}, {"0.10.0", "0.5.0", ""}, {"0.10.0", "0.10.1", ""}, {"", "0.6.0", ""},
	} {
		got := ""
		for _, r := range newsSince(all, c.seen, c.now) {
			got += r.notes
		}
		if got != c.want {
			t.Errorf("from %q to %s the news are %q, not %q", c.seen, c.now, got, c.want)
		}
	}
	for _, r := range releases(newsFiles) {
		if r.notes == "" || len(versionParts(r.version)) != 3 {
			t.Errorf("the news of %q are %q", r.version, r.notes)
		}
	}
}

// TestNewsAfterUpdate starts a version that is new to the vault: it tells so once, after the vault is open.
func TestNewsAfterUpdate(t *testing.T) {
	headless(t)
	was := runningVersion
	runningVersion = func() string { return "0.4.0" }
	t.Cleanup(func() { runningVersion = was })
	app, s, _ := openWith(t, prefs{}, func(*vault.Vault) {})
	app.WaitFor("id:close-news", patience)
	if !hasText(app, "Selenote was updated") || !hasText(app, "You now have version 0.4.0.") || len(s.news) != 1 {
		t.Fatalf("the news say %q", app.Texts())
	}
	if seen, _ := s.app.Storage().GetItem(newsKey); seen != "0.4.0" {
		t.Errorf("the version seen is %q", seen)
	}
	app.Advance(time.Second)
	app.Press("id:close-news")
	app.WaitForGone("id:close-news", patience)
	lockApp(app)
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("id:search", patience)
	app.Advance(time.Second)
	if app.Exists("id:close-news") {
		t.Error("the news show again")
	}
	openPage(app, pageUpdates)
	app.Press("id:show-news")
	app.WaitFor("id:close-news", patience)
	app.Advance(time.Second)
	if hasText(app, "Selenote was updated") {
		t.Error("the settings say that there was an update")
	}
	app.Press("id:close-news")
	app.WaitFor("id:close-settings", patience)
	app.Advance(time.Second)
	closeSettings(app)
	lockApp(app)
}

// TestNoNewsAtFirst starts a new copy, which has nothing to compare with.
func TestNoNewsAtFirst(t *testing.T) {
	headless(t)
	was := runningVersion
	runningVersion = func() string { return "0.4.0" }
	t.Cleanup(func() { runningVersion = was })
	var s *state
	nsgotest.StartApp(t, func(app *core.Scope) { s = start(app, t.TempDir()+"/vault.db") })
	if seen, _ := s.app.Storage().GetItem(newsKey); seen != "0.4.0" || len(s.unread) != 0 {
		t.Errorf("a new copy has seen %q and tells %v", seen, s.unread)
	}
}

// TestUpdateNotice finds a version without the settings: the sidebar says so, and its dialog goes on from there.
func TestUpdateNotice(t *testing.T) {
	headless(t)
	app, s, _ := openWith(t, prefs{}, func(*vault.Vault) {})
	app.Update = func(bool) core.UpdateCheck { return core.UpdateCheck{App: "Selenote", Current: "0.1.0"} }
	app.Press("id:check-updates")
	app.WaitFor("text:This is the newest version.", patience)
	app.Advance(time.Second)
	app.Press("id:whats-new")
	app.WaitFor("id:close-news", patience)
	app.Advance(time.Second)
	app.Press("id:close-news")
	app.WaitForGone("id:close-news", patience)
	app.Advance(time.Second)
	app.Press("id:check-updates")
	app.WaitFor("id:close-update", patience)
	app.Advance(time.Second)
	app.Press("id:close-update")
	app.WaitForGone("id:close-update", patience)
	if app.Exists("id:update-notice") {
		t.Fatal("the sidebar speaks of an update there is not")
	}
	app.Update = func(bool) core.UpdateCheck {
		return core.UpdateCheck{App: "Selenote", Current: "0.1.0", Version: "0.2.0", Download: "https://example.com/setup.exe", Size: 1000}
	}
	app.Post(func() { updater.CheckInBackground(s.app) })
	app.Advance(time.Second)
	app.Post(s.openUpdate)
	app.WaitFor("text:Version 0.2.0 is available.", patience)
	app.Advance(time.Second)
	app.Press("id:close-update")
	app.WaitForGone("id:close-update", patience)
	app.WaitFor("id:update-notice", patience)
	if !hasText(app, "Update available") {
		t.Fatalf("the sidebar says %q", app.Texts())
	}
	app.Advance(time.Second)
	app.Press("id:update-notice")
	app.WaitFor("id:get-update", patience)
	app.Advance(time.Second)
	app.Press("id:get-update")
	app.WaitFor("id:restart-update", patience)
	if !hasText(app, "Update ready") {
		t.Errorf("once downloaded, the sidebar says %q", app.Texts())
	}
	app.Advance(time.Second)
	app.Press("id:close-update")
	app.WaitForGone("id:close-update", patience)
	app.Advance(time.Second)
	lockApp(app)
}
