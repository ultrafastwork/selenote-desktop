package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"sealnote.local/desktop/internal/vault"
)

func htmlFormat(fragment string) []byte {
	const header = "Version:0.9\r\nStartHTML:%08d\r\nEndHTML:%08d\r\nStartFragment:%08d\r\nEndFragment:%08d\r\n"
	n := len(fmt.Sprintf(header, 0, 0, 0, 0))
	return []byte(fmt.Sprintf(header, n, n+len(fragment), n, n+len(fragment)) + fragment)
}

// TestPaste pastes what Windows offers after copying a picture, cells of a spreadsheet and a file.
func TestPaste(t *testing.T) {
	app, path := openVault(t, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Pasted", "Start", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Start"}]}]}`
		save(t, v, n)
	})
	const field = "id:editor >> role:textbox"
	app.Press("text:Pasted")
	app.WaitFor("id:editor", patience)
	app.Press("id:rich-editor-content")
	picture := core.PasteEvent{Files: []core.PastedFile{{MIME: "image/png", Data: testPicture(t)}}}

	// A picture that cannot be read says so, and changes nothing.
	app.Paste(field, picture)
	app.WaitFor("id:notice", patience)

	app.ClipboardImage = testPicture(t)
	app.Paste(field, picture)
	app.WaitFor("id:picture", patience)
	app.WaitForGone("id:notice", patience)

	html := "<p>Total <strong>twelve</strong></p>"
	app.Clipboard = "Total twelve"
	app.ClipboardItems = []core.ClipboardItem{{Representations: []core.ClipboardRepresentation{
		{Type: "CF_UNICODETEXT"}, {Type: "HTML Format", Data: htmlFormat(html)}}}}
	app.Paste(field, core.PasteEvent{Text: "Total twelve", HTML: html, Files: picture.Files})
	app.WaitUntil(patience, func() bool { return strings.Contains(strings.Join(app.Texts(), "\n"), "twelve") })

	copied := filepath.Join(t.TempDir(), "list.txt")
	if err := os.WriteFile(copied, []byte("a list"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.Paste(field, core.PasteEvent{URIs: []string{(&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(copied), "/")}).String()}})
	app.WaitUntil(patience, func() bool { return hasText(app, "list.txt") })
	app.Advance(time.Second)

	v := reopen(t, app, path)
	doc := v.Notes("")[0].Doc
	if strings.Count(doc, vault.ImagePrefix) != 1 || strings.Count(doc, vault.FilePrefix) != 1 || !strings.Contains(doc, "Start") || !strings.Contains(doc, `"bold"`) {
		t.Fatalf("the note is saved as %s", doc)
	}
	_, id, _ := strings.Cut(doc, vault.ImagePrefix)
	id, _, _ = strings.Cut(id, `"`)
	if data, err := v.File(id); err != nil || string(data) != string(testPicture(t)) {
		t.Fatalf("the picture is kept as %d bytes, %v", len(data), err)
	}
	// Nothing of the picture is left in the vault's folder in plain form.
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*"))
	for _, f := range files {
		if data, err := os.ReadFile(f); err == nil && strings.Contains(string(data), "\x89PNG") {
			t.Errorf("%s holds the picture unencrypted", filepath.Base(f))
		}
	}
}

func TestClipboardHTML(t *testing.T) {
	read := func(data string) string {
		return clipboardHTML([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "HTML Format", Data: []byte(data)}}}})
	}
	if got := read(string(htmlFormat("<b>é</b>"))); got != "<b>é</b>" {
		t.Errorf("got %q", got)
	}
	for _, bad := range []string{"", "<b>x</b>", "StartFragment:5\r\nEndFragment:999\r\n", "StartFragment:9\r\nEndFragment:2\r\n", "StartFragment:-4\r\nEndFragment:3\r\n", "StartFragment:x\r\nEndFragment:3\r\n"} {
		if got := read(bad); got != "" {
			t.Errorf("%q gave %q", bad, got)
		}
	}
}
