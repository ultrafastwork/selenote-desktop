package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/updater"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// TestUpdates looks for a version, fails, finds one, and restarts into it with an edit still unsaved.
func TestUpdates(t *testing.T) {
	headless(t)
	app, s, path := openWith(t, prefs{}, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title = "Draft"
		save(t, v, n)
	})
	answer := core.UpdateCheck{App: "Selenote", Current: "0.1.0", Err: errors.New("offline")}
	app.Update = func(bool) core.UpdateCheck { return answer }

	app.Press("text:Draft")
	app.WaitFor("id:editor", patience)
	app.Advance(time.Second)
	openPage(app, pageUpdates)
	press := func(id string, then string) {
		t.Helper()
		app.Press("id:" + id)
		app.WaitFor(then, patience)
		app.Advance(time.Second)
	}
	press("check-update", "text:Selenote could not look for a newer version. Check your connection and try again.")
	answer.Err = nil
	press("check-update", "text:This is the newest version.")
	answer.Version, answer.Download, answer.Size = "0.2.0", "https://example.com/setup.exe", 1000
	press("check-update", "text:Version 0.2.0 is available.")

	app.DownloadUpdate = func(context.Context, core.UpdateCheck, func(loaded, total int64)) error { return errors.New("cut") }
	press("get-update", "text:The download failed. Try again.")
	app.DownloadUpdate = nil
	press("get-update", "id:restart-update")

	closeSettings(app)
	app.Press("id:rich-editor-content")
	app.Type("id:editor >> role:textbox", "last words")
	if !s.unsaved.GetUntracked() {
		t.Fatal("the edit was saved too early to test anything")
	}
	openPage(app, pageUpdates)
	app.Press("id:restart-update")
	app.WaitUntil(patience, func() bool { return app.Restarts == 1 })
	app.Advance(time.Second)
	closeSettings(app)
	if n := reopen(t, app, path).Notes(""); len(n) != 1 || n[0].Text != "last words" {
		t.Fatalf("the vault holds %+v", n)
	}
}

// TestUpdateChoices switches off what the updater does alone.
func TestUpdateChoices(t *testing.T) {
	headless(t)
	app, s, _ := openWith(t, prefs{}, func(*vault.Vault) {})
	openPage(app, pageUpdates)
	if !updater.Status(s.app).AutomaticChecks || !app.Enabled("id:auto-update") {
		t.Fatal("does not check by itself")
	}
	app.Press("id:auto-check")
	app.Advance(time.Second)
	if updater.Status(s.app).AutomaticChecks || app.Enabled("id:auto-update") {
		t.Fatal("still updates by itself")
	}
	closeSettings(app)
	lockApp(app)
}

// TestSettingsStayWhileDownloading has a download report its progress many times: the settings must not be built anew each time, which made them flicker.
func TestSettingsStayWhileDownloading(t *testing.T) {
	headless(t)
	app, _, _ := openWith(t, prefs{}, func(*vault.Vault) {})
	app.Update = func(bool) core.UpdateCheck {
		return core.UpdateCheck{App: "Selenote", Current: "0.1.0", Version: "0.2.0", Download: "https://example.com/setup.exe", Size: 1000}
	}
	step, stepped := make(chan int64), make(chan bool)
	app.DownloadUpdate = func(ctx context.Context, _ core.UpdateCheck, progress func(loaded, total int64)) error {
		for loaded := range step {
			progress(loaded, 1000)
			stepped <- true
		}
		return nil
	}
	openPage(app, pageUpdates)
	app.Press("id:check-update")
	app.WaitFor("id:get-update", patience)
	app.Press("id:get-update")
	app.WaitFor("id:updating", patience)
	app.Advance(time.Second)
	window, button := app.Find("id:auto-check").ID, app.Find("id:updating").ID
	for loaded := int64(100); loaded <= 1000; loaded += 100 {
		step <- loaded
		<-stepped
		app.Advance(100 * time.Millisecond)
		if app.Find("id:auto-check").ID != window {
			t.Fatalf("the settings were built anew at %d of 1000", loaded)
		}
		if app.Find("id:updating").ID != button {
			t.Fatalf("the button was built anew at %d of 1000", loaded)
		}
	}
	close(step)
	app.WaitFor("id:restart-update", patience)
	closeSettings(app)
	lockApp(app)
}
