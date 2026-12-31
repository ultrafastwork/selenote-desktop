package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const (
	textbox   = "id:editor >> role:textbox"
	linkField = "id:link-address >> role:textbox"
)

func paragraph(text string) string {
	return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + text + `"}]}]}`
}

// choose opens a menu of the toolbar and presses an item.
func choose(app *nsgotest.App, menu, item string) {
	app.Press("id:" + menu)
	app.WaitFor("id:"+item, patience)
	app.Press("id:" + item)
	app.Advance(time.Second)
}

func blockType(app *nsgotest.App) string { return app.Find("id:block-type").Text }

// everything is a note with all that the editor can write. Older notes have a part of it, so it must open for good.
const everything = `{"type":"doc","content":[
{"type":"heading","attrs":{"level":1,"textAlign":"center"},"content":[{"type":"text","text":"Everything"}]},
{"type":"paragraph","content":[{"type":"text","marks":[{"type":"bold"}],"text":"bold"},{"type":"text","marks":[{"type":"italic"}],"text":"italic"},{"type":"text","marks":[{"type":"underline"}],"text":"under"},{"type":"text","marks":[{"type":"strike"}],"text":"strike"},{"type":"text","marks":[{"type":"code"}],"text":"code"},{"type":"text","marks":[{"type":"highlight"}],"text":"bright"},{"type":"text","marks":[{"type":"superscript"}],"text":"up"},{"type":"text","marks":[{"type":"subscript"}],"text":"down"},{"type":"text","marks":[{"type":"size-large"},{"type":"font-serif"},{"type":"color-red"}],"text":"loud"},{"type":"text","marks":[{"type":"link","attrs":{"href":"https://example.com"}}],"text":"site"},{"type":"hardBreak"},{"type":"text","text":"second line "},{"type":"formula","attrs":{"tex":"x^2"}}]},
{"type":"formulaBlock","attrs":{"tex":"\\frac{a}{b} < c"}},
{"type":"embed","attrs":{"href":"https://example.com/film","title":"Film"}},
{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"dot"}]}]}]},
{"type":"orderedList","attrs":{"start":4},"content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"four"}]}]}]},
{"type":"taskList","content":[{"type":"taskItem","attrs":{"checked":true},"content":[{"type":"paragraph","content":[{"type":"text","text":"done"}]}]}]},
{"type":"blockquote","content":[{"type":"paragraph","content":[{"type":"text","text":"quote"}]}]},
{"type":"codeBlock","attrs":{"language":"go"},"content":[{"type":"text","text":"x := 1"}]},
{"type":"codeBlock","attrs":{"language":"nonesuch"},"content":[{"type":"text","text":"y"}]},
{"type":"horizontalRule"},
{"type":"table","content":[{"type":"tableRow","content":[{"type":"tableHeader","content":[{"type":"paragraph","content":[{"type":"text","text":"head"}]}]}]},{"type":"tableRow","content":[{"type":"tableCell","content":[{"type":"paragraph","content":[{"type":"text","text":"cell"}]}]}]}]},
{"type":"details","attrs":{"open":true},"content":[{"type":"detailsSummary","content":[{"type":"text","text":"fold"}]},{"type":"detailsContent","content":[{"type":"paragraph","content":[{"type":"text","text":"folded"}]}]}]},
{"type":"image","attrs":{"src":"https://example.com/spy.png","alt":"spy"}},
{"type":"paragraph","content":[{"type":"text","text":"end"}]}]}`

// same compares two documents, leaving out attributes at null, which the editor adds.
func same(t *testing.T, a, b string) bool {
	t.Helper()
	var clean func(any) any
	clean = func(v any) any {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				if n, _ := x.(float64); n == 1 && strings.HasSuffix(k, "span") {
					x = nil // a cell of its own size
				}
				if x = clean(x); x == nil {
					delete(v, k)
				} else {
					v[k] = x
				}
			}
			if len(v) == 0 {
				return nil
			}
		case []any:
			for i := range v {
				v[i] = clean(v[i])
			}
		}
		return v
	}
	out := make([]string, 2)
	for i, doc := range []string{a, b} {
		var v any
		if err := json.Unmarshal([]byte(doc), &v); err != nil {
			t.Fatal(err)
		}
		text, _ := json.Marshal(clean(v))
		out[i] = string(text)
	}
	if out[0] != out[1] {
		t.Logf("one is\n%s\nthe other\n%s", out[0], out[1])
	}
	return out[0] == out[1]
}

// TestWriteWithToolbar formats a note by its menus and by typing Markdown, and finds all of it after locking.
func TestWriteWithToolbar(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {})
	app.Press("id:new")
	app.Type("id:title", "Formats")
	app.Press("id:rich-editor-content")
	app.Type(textbox, "Plan")
	if got := blockType(app); got != "Paragraph" {
		t.Errorf("a new note starts as %q", got)
	}
	choose(app, "block-menu", "turn-heading2")
	if got := blockType(app); got != "Heading 2" {
		t.Errorf("the heading shows as %q", got)
	}
	// The keyboard is back in the note after a menu.
	app.Key("end")
	app.Key("enter")
	app.Type(textbox, "- one **two**")
	if got := blockType(app); got != "Bulleted list" {
		t.Errorf("the list shows as %q", got)
	}
	app.Key("enter")
	app.Key("enter")
	choose(app, "insert-menu", "cmd-divider")
	app.Type(textbox, "```go ")
	app.Type(textbox, "x := **1**")
	if got := blockType(app); got != "Code block" {
		t.Errorf("the code shows as %q", got)
	}
	app.WaitFor("id:code-language", patience)
	if app.Enabled("id:cmd-toggleBold") {
		t.Error("code can be bold")
	}
	choose(app, "code-language", "language-python")
	app.Advance(time.Second)

	v := reopen(t, app, path)
	n := v.Notes("")[0]
	want := `{"type":"doc","content":[{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Plan"}]},
{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"one "},{"type":"text","marks":[{"type":"bold"}],"text":"two"}]}]}]},
{"type":"horizontalRule"},{"type":"codeBlock","attrs":{"language":"python"},"content":[{"type":"text","text":"x := **1**"}]},{"type":"paragraph"}]}`
	if !same(t, n.Doc, want) {
		t.Error("the note was not saved as written")
	}
}

// TestLinkDialog makes, changes and removes a link, and refuses an address that could start a program.
func TestLinkDialog(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Links", "see", paragraph("see")
		save(t, v, n)
	})
	app.Press("text:Links")
	app.WaitFor("id:editor", patience)
	app.Press("id:rich-editor-content")
	app.Key("mod+a")
	app.Key("mod+k")
	app.WaitFor("id:link-address", patience)
	app.Advance(time.Second)
	app.Type(linkField, "javascript:alert(1)")
	app.Press("id:save-link")
	app.WaitFor("id:problem", patience)
	app.Clear(linkField)
	app.Type(linkField, "example.com/a")
	app.Press("id:save-link")
	app.WaitForGone("id:link-address", patience)
	app.Advance(time.Second)
	doc := func() string {
		v := reopen(t, app, path)
		d := v.Notes("")[0].Doc
		v.Close()
		app.Type("id:password", testPassword)
		app.Press("id:unlock")
		app.WaitFor("id:search", patience)
		app.Press("text:Links")
		app.WaitFor("id:editor", patience)
		app.Press("id:rich-editor-content")
		app.Key("mod+a")
		return d
	}
	if d := doc(); !strings.Contains(d, `"href":"https://example.com/a"`) || !strings.Contains(d, `"see"`) {
		t.Error("no link:", d)
	}
	app.Press("id:cmd-link")
	app.WaitFor("id:remove-link", patience)
	app.Advance(time.Second)
	app.Press("id:remove-link")
	app.WaitForGone("id:remove-link", patience)
	app.Advance(time.Second)
	if d := doc(); strings.Contains(d, "href") || !strings.Contains(d, `"see"`) {
		t.Error("the link stays:", d)
	}
	lockApp(app)
}

// TestToolbarOnOneLine keeps the toolbar beside the note's buttons as the window narrows, in and out of a table, with every tool in a menu at least.
func TestToolbarOnOneLine(t *testing.T) {
	app, _ := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Bar", "text", paragraph("text")
		save(t, v, n)
	})
	app.Press("text:Bar")
	app.WaitFor("id:editor", patience)
	app.Press("id:rich-editor-content")
	check := func(what string) {
		t.Helper()
		bar, first := app.Find("id:toolbar").Bounds(), app.Find("id:open-find").Bounds()
		if bar.Size.Height > 40 || bar.Origin.X+bar.Size.Width > first.Origin.X {
			t.Errorf("%s: the toolbar is %v and the note's buttons start at %v", what, bar, first.Origin)
		}
	}
	tools := []string{"cmd-undo", "cmd-redo", "cmd-toggleBold", "cmd-toggleItalic", "cmd-toggleUnderline", "cmd-toggleStrike", "cmd-toggleCode", "cmd-toggleHighlight", "text-color", "cmd-link"}
	reachable := func(what string) {
		t.Helper()
		app.Press("id:more-menu")
		app.Advance(time.Second)
		for _, id := range tools {
			if n := len(app.Query("id:" + id)); n != 1 {
				t.Errorf("%s: %s is there %d times", what, id, n)
			}
		}
		app.Key("escape")
		app.Advance(time.Second)
	}
	for _, width := range []core.Points{1600, 1240, 1080, 940, 800} {
		app.Resize(width, 780)
		app.Advance(time.Second)
		check("text")
		reachable("text")
	}
	if app.Exists("id:table-menu") || app.Exists("id:cmd-undo") {
		t.Error("a narrow toolbar shows too much")
	}
	choose(app, "insert-menu", "cmd-table")
	app.WaitFor("id:table-menu", patience)
	check("table")
	reachable("table")
	choose(app, "table-menu", "cmd-addRowAfter")
	choose(app, "table-menu", "cmd-deleteTable")
	if app.Exists("id:table-menu") {
		t.Error("the table is still there")
	}
	lockApp(app)
}

// TestTextStyles colors text from the toolbar and the menu of more formatting, in a wide window and a narrow one.
func TestTextStyles(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Bar", "", ""
		save(t, v, n)
	})
	app.Press("text:Bar")
	app.WaitFor("id:editor", patience)
	app.Press("id:rich-editor-content")
	app.Type(textbox, "a")
	choose(app, "text-color", "text-color-red")
	app.Type(textbox, "b")
	app.Press("id:more-menu")
	app.WaitFor("id:text-size", patience)
	choose(app, "text-size", "text-size-large")
	app.Type(textbox, "c")
	app.Resize(800, 780)
	app.Advance(time.Second)
	app.Press("id:more-menu")
	app.WaitFor("id:text-color", patience)
	choose(app, "text-color", "text-color-")
	app.Type(textbox, "d")
	app.Advance(time.Second)
	v := reopen(t, app, path)
	defer v.Close()
	want := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"a"},{"type":"text","marks":[{"type":"color-red"}],"text":"b"},{"type":"text","marks":[{"type":"size-large"},{"type":"color-red"}],"text":"c"},{"type":"text","marks":[{"type":"size-large"}],"text":"d"}]}]}`
	if got := v.Notes("")[0].Doc; !same(t, got, want) {
		t.Errorf("the note is\n%s\nwant\n%s", got, want)
	}
}

// TestEverythingTravels opens a note with every format, changes it, and finds the same on another device and in the version history.
func TestEverythingTravels(t *testing.T) {
	server := servertest.Start(t)
	pathA, pathB := filepath.Join(t.TempDir(), "a.db"), filepath.Join(t.TempDir(), "b.db")
	v, recovery, err := vault.Create(pathA, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	n := v.NewNote()
	n.Title, n.Text, n.Doc = "All", "Everything", everything
	save(t, v, n)
	if err := v.Register(t.Context(), server, "ada@example.com", testPassword, recovery); err != nil {
		t.Fatal(err)
	}
	v.Close()

	synced := func(app *nsgotest.App) {
		t.Helper()
		app.WaitUntil(patience, func() bool { return app.Exists("id:status") && strings.HasPrefix(app.Find("id:status").Text, "Synced") })
	}
	first := startApp(t, pathA)
	first.Type("id:password", testPassword)
	first.Press("id:unlock")
	first.WaitFor("id:search", patience)
	first.Press("text:All")
	first.WaitFor("id:editor", patience)
	if !hasText(first, "[Image not loaded: spy]") {
		t.Errorf("the image on the web is not held back: %q", first.Texts())
	}
	first.Type(textbox, "!")
	first.Advance(5 * time.Second)
	synced(first)
	after := reopen(t, first, pathA)
	want := strings.Replace(everything, `"Everything"`, `"!Everything"`, 1)
	if !same(t, after.Notes("")[0].Doc, want) {
		t.Error("a change of the note lost something")
	}
	if _, err := after.Restore(after.Notes("")[0].ID, vault.Version{Title: "All", Text: "x", Doc: paragraph("x")}); err != nil {
		t.Fatal(err)
	}
	after.Close()

	second := startApp(t, pathB)
	second.Press("id:go-signin")
	second.Type("id:server", server)
	second.Type("id:email", "ada@example.com")
	second.Type("id:password", testPassword)
	second.Press("id:signin")
	second.WaitFor("id:search", patience)
	synced(second)
	second.Press("text:All")
	second.WaitFor("id:editor", patience)
	other := reopen(t, second, pathB)
	if !same(t, other.Notes("")[0].Doc, want) {
		t.Error("the second device has something else")
	}
	other.Close()

	first.Type("id:password", testPassword)
	first.Press("id:unlock")
	first.WaitFor("id:search", patience)
	first.Press("text:All")
	first.WaitFor("id:editor", patience)
	if hasText(first, "folded") {
		t.Fatal("the note was not replaced")
	}
	first.Press("id:note-menu")
	first.Press("id:history")
	first.WaitFor("id:version-text", patience)
	first.Advance(time.Second)
	for _, text := range []string{"This version cannot be shown.", "This note cannot be shown. A newer version of Selenote may have written it."} {
		if hasText(first, text) {
			t.Error(text)
		}
	}
	if !hasText(first, "dot") {
		t.Errorf("the history shows %q", first.Texts())
	}
	first.Press("id:restore-version")
	first.WaitForGone("id:version-text", patience)
	restored := reopen(t, first, pathA)
	if !same(t, restored.Notes("")[0].Doc, want) {
		t.Error("the restored version differs")
	}
}

// TestKeyboardStays follows the keyboard focus where only a real window showed that it went astray.
func TestKeyboardStays(t *testing.T) {
	app, _ := openVault(t, func(v *vault.Vault) {})
	focused := func(when, selector string) {
		t.Helper()
		app.WaitUntil(patience, func() bool { return app.Find(selector).Focused })
		app.Advance(time.Second)
		if !app.Find(selector).Focused {
			t.Fatalf("%s: the keyboard left %s", when, selector)
		}
	}
	app.Press("id:new")
	focused("the first new note", "id:title")
	app.Type("id:title", "One")
	app.Press("id:rich-editor-content")
	app.Type(textbox, "```go ")
	app.Type(textbox, "x")

	app.Press("id:block-menu")
	app.WaitFor("id:turn-heading2", patience)
	app.Key("escape")
	focused("a menu closed by Escape", textbox)

	app.Key("ctrl+n")
	focused("a new note by its key from the text", "id:title")
	if got := app.Find("id:title").Text; got != "" {
		t.Fatalf("Ctrl+N in the text left the note %q open", got)
	}
	app.Press("id:rich-editor-content")
	app.Type(textbox, "two")
	app.Press("id:new")
	focused("a new note by its button", "id:title")

	app.Press("id:rich-editor-content")
	app.Type(textbox, "three")
	app.Key("ctrl+l")
	app.WaitFor("id:password", patience)
}

// TestAlignKeys presses the keys the menu shows for a line's place. The one for the left also closed locked notes, which took it.
func TestAlignKeys(t *testing.T) {
	app, s, _, _, _ := signedIn(t)
	app.Press("text:Plans")
	app.WaitFor("id:editor", patience)
	app.Post(func() { s.draft.session.Focus() })
	app.Advance(time.Second)
	for _, c := range []struct{ key, want string }{{"mod+shift+r", "right"}, {"mod+shift+l", "left"}, {"mod+shift+e", "center"}} {
		app.Key(c.key)
		app.Advance(time.Second)
		if at := ask(app, func() string { return s.draft.session.State().Selection.FromPos().Parent().AttrStr("textAlign") }); at != c.want {
			t.Errorf("after %s the text is at %q", c.key, at)
		}
	}
}
