package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

func said(text string) string {
	return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + text + `"}]}]}`
}

// TestExportOneNote saves a note as each kind of file, with what was typed just before.
func TestExportOneNote(t *testing.T) {
	headless(t)
	app, s, _ := openWith(t, prefs{}, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc, n.Tags = "Bill: May", "Pay it", said("Pay it"), []string{"tax"}
		save(t, v, n)
		n = v.NewNote()
		n.Title, n.Text, n.Doc = "Other", "hush", said("hush")
		save(t, v, n)
	})
	dir := t.TempDir()
	app.Press("text:Bill: May")
	app.WaitFor("id:editor", patience)
	app.Advance(time.Second)
	app.Type("id:title", "Bill: June")
	for id, name := range map[string]string{"page": "Bill June.html", "markdown": "Bill June.md", "selenote": "Bill June.zip"} {
		app.Press("id:note-menu")
		app.WaitFor("id:export-note", patience)
		app.Press("id:export-note")
		app.WaitFor("id:save-note", patience)
		app.Advance(time.Second)
		if !hasText(app, notEncrypted) {
			t.Fatalf("no warning in %q", app.Texts())
		}
		out := filepath.Join(dir, name)
		suggested := ""
		app.SaveFile = func(f nsgotest.FileSave) string { suggested = f.Name; return out }
		app.Press("id:form-" + id)
		app.Press("id:save-note")
		app.WaitFor("id:note-exported", patience)
		app.Advance(time.Second)
		if filepath.Ext(suggested) != filepath.Ext(name) || !strings.HasPrefix(suggested, "Bill") || strings.Contains(suggested, ":") {
			t.Errorf("the file is named %q", suggested)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		if id == "selenote" {
			z, err := zip.OpenReader(out)
			if err != nil {
				t.Fatal(err)
			}
			z.Close()
		} else if !strings.Contains(text, "Bill: June") || !strings.Contains(text, "Pay it") || strings.Contains(text, "tax") {
			t.Errorf("%s is %s", name, text)
		}
		if strings.Contains(text, "hush") {
			t.Errorf("%s has another note", name)
		}
		app.Press("id:note-exported")
		app.WaitForGone("id:note-exported", patience)
		app.Advance(time.Second)
	}
	app.Post(func() { s.shareOpen(panelExportNote)() })
	app.WaitFor("id:save-note", patience)
	app.SaveFile = func(nsgotest.FileSave) string { return "" }
	app.Press("id:save-note")
	app.Advance(time.Second)
	if app.Exists("id:note-exported") {
		t.Error("a canceled export says that it was saved")
	}
	app.Post(s.lock)
	app.WaitFor("id:unlock", patience)
	if app.Exists("id:save-note") || s.sharing.ID != "" {
		t.Error("the lock leaves the note to export")
	}
}

// TestPrint shows the page to print in a web view that can load nothing, and takes it away with the lock.
func TestPrint(t *testing.T) {
	headless(t)
	path := t.TempDir() + "/vault.db"
	v, _, err := vault.Create(path, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	n := v.NewNote()
	n.Title, n.Text, n.Doc = "Recipe", "Coconut", said("Coconut")
	n = save(t, v, n)
	v.Close()
	var s *state
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		s = start(app, path)
		app.Cleanup(func() {
			if s.vault != nil {
				s.end()
				s.vault.Close()
			}
		})
	}, nsgotest.Size(1240, 780), nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Locale: "en-US", HasWebView: true, HasIsolatedWebDataStore: true,
		WebViewCapabilities: core.WebViewCapabilities{IsolatedDataStore: true, FilterNavigation: true, RestrictSubresources: true, HandleSchemes: true, Proxy: true}}))
	app.Type("id:password", testPassword)
	app.Press("id:unlock")
	app.WaitFor("id:search", patience)
	app.Post(func() { s.printNote(n.ID) })
	app.WaitFor("id:print-page", patience)
	if app.Enabled("id:print") {
		t.Error("it can print before the page is there")
	}
	web := app.Find("id:print-page").Web
	if !strings.Contains(web.Source.HTML, "Coconut") || strings.Contains(web.Source.HTML, "<script") {
		t.Errorf("the page is %s", web.Source.HTML)
	}
	if !web.Incognito || web.Proxy.URL != noNetwork || web.Subresources == nil || web.Subresources.Allows("https://example.com/a.png") || web.Navigable("https://example.com/") || !web.SourceNavigable(printAddress) {
		t.Errorf("the page is held by %+v", web)
	}
	app.Navigate("id:print-page", core.WebNavigation{URL: printAddress})
	app.Advance(time.Second)
	app.AnswerScript("id:print-page", "true", "") // printing starts by itself
	app.Press("id:print")
	app.AnswerScript("id:print-page", "true", "")
	app.Advance(time.Second)
	if !app.Exists("id:print-page") {
		t.Fatal("the page is gone while it prints")
	}
	app.Post(s.lock)
	app.WaitFor("id:unlock", patience)
	if app.Exists("id:print-page") || s.sharing.ID != "" {
		t.Error("the lock leaves the page to print")
	}
}

// TestPrintWithoutEngine says what is missing.
func TestPrintWithoutEngine(t *testing.T) {
	headless(t)
	var n vault.Note
	app, s, _ := openWith(t, prefs{}, func(v *vault.Vault) {
		n = v.NewNote()
		n.Title, n.Text, n.Doc = "Recipe", "Coconut", said("Coconut")
		n = save(t, v, n)
	})
	app.Post(func() { s.printNote(n.ID) })
	app.WaitFor("id:print", patience)
	app.Advance(time.Second)
	if app.Enabled("id:print") || app.Exists("id:print-page") || !strings.Contains(strings.Join(app.Texts(), "\n"), "WebView2") {
		t.Errorf("without a web view it says %q", app.Texts())
	}
	app.Post(func() { s.openPanel(panelNone) })
	app.Advance(time.Second)
	lockApp(app)
}
