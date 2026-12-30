package main

import (
	"bytes"
	"image"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

func TestCheckedTools(t *testing.T) {
	usual := strings.Join(usualTools(), ",")
	for from, want := range map[string]string{"": "", noTools: noTools, usual: "", "nonesuch": "", "table,bold,nonesuch": "bold,table"} {
		if got := checkedTools(from); got != want {
			t.Errorf("%q is read as %q, not %q", from, got, want)
		}
	}
	var p prefs
	for _, tool := range toolChoices {
		p.setTool(tool.id, false)
		p = p.checked()
	}
	if p.Tools != noTools || p.hasTool("bold") {
		t.Errorf("without any button it is %q", p.Tools)
	}
	for _, id := range usualTools() {
		p.setTool(id, true)
		p = p.checked()
	}
	if p.Tools != "" {
		t.Errorf("with the usual ones again it is %q", p.Tools)
	}
}

// TestChooseTools takes buttons from the toolbar and gives it others. What has none is in the menu.
func TestChooseTools(t *testing.T) {
	var s *state
	app, _ := openVaultState(t, &s, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Bar", "text", paragraph("text")
		save(t, v, n)
	})
	app.Resize(1600, 780)
	app.Press("text:Bar")
	app.WaitFor("id:editor", patience)
	openPage(app, pageEditor)
	app.Press("id:choose-tools")
	app.WaitFor("id:close-tools", patience)
	app.Advance(time.Second)
	for _, id := range []string{"bold", "undo", "redo", "taskList", "clear"} {
		app.Press("id:tool-on-" + id)
	}
	app.Press("id:close-tools")
	app.WaitFor("id:close-settings", patience)
	app.Advance(time.Second)
	closeSettings(app)
	app.Advance(time.Second)
	if app.Exists("id:cmd-toggleBold") || app.Exists("id:cmd-undo") || !app.Exists("id:cmd-toggleItalic") || !app.Exists("id:tool-taskList") {
		t.Fatal("the toolbar does not have the buttons chosen")
	}
	app.Press("id:rich-editor-content")
	app.Press("id:tool-taskList")
	app.Advance(time.Second)
	if got := blockType(app); got != "Checklist" {
		t.Errorf("the button for a checklist makes a %s", got)
	}
	choose(app, "more-menu", "cmd-toggleBold")
	app.Post(func() { s.prefer(func(p *prefs) { p.Tools = noTools }) })
	app.Advance(time.Second)
	if app.Exists("id:tool-taskList") || app.Exists("id:cmd-link") || !app.Exists("id:insert-menu") {
		t.Error("an empty toolbar has buttons, or no menus")
	}
	all := make([]string, len(toolChoices))
	for i, tool := range toolChoices {
		all[i] = tool.id
	}
	app.Post(func() { s.prefer(func(p *prefs) { p.Tools = strings.Join(all, ",") }) })
	for _, width := range []core.Points{1600, 1240, 1080, 940, 800} {
		app.Resize(width, 780)
		app.Advance(time.Second)
		bar, first := app.Find("id:toolbar").Bounds(), app.Find("id:open-find").Bounds()
		if bar.Size.Height > 40 || bar.Origin.X+bar.Size.Width > first.Origin.X {
			t.Errorf("at %v every button takes %v and the note's start at %v", width, bar, first.Origin)
		}
	}
	lockApp(app)
}

// TestSmallPictures attaches a photo with and without the setting to make it smaller.
func TestSmallPictures(t *testing.T) {
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Trip", "text", paragraph("text")
		save(t, v, n)
	})
	noisy := image.NewNRGBA(image.Rect(0, 0, 900, 600))
	random := rand.New(rand.NewPCG(1, 2))
	for i := range noisy.Pix {
		noisy.Pix[i] = uint8(90 + random.IntN(60))
	}
	for i := 3; i < len(noisy.Pix); i += 4 {
		noisy.Pix[i] = 255
	}
	var b bytes.Buffer
	if err := png.Encode(&b, noisy); err != nil {
		t.Fatal(err)
	}
	photo := b.Bytes()
	file := filepath.Join(t.TempDir(), "beach.PNG")
	if err := os.WriteFile(file, photo, 0o600); err != nil {
		t.Fatal(err)
	}
	app.PickFiles = func(nsgotest.FilePick) []core.File {
		return []core.File{{Name: "beach.PNG", Path: file, Size: int64(len(photo))}}
	}
	app.Press("text:Trip")
	app.WaitFor("id:editor", patience)
	attach := func(count int) {
		t.Helper()
		choose(app, "insert-menu", "attach")
		app.WaitUntil(patience, func() bool { return len(app.Query("id:picture")) == count })
	}
	attach(1)
	app.Post(func() { s.prefer(func(p *prefs) { p.SmallPictures = true }) })
	attach(2)
	app.Advance(time.Second)
	v := reopen(t, app, path)
	doc := v.Notes("")[0].Doc
	if !strings.Contains(doc, `"beach.PNG"`) || !strings.Contains(doc, `"beach.jpg"`) {
		t.Fatalf("the note is %s", doc)
	}
	sizes := map[string]int{}
	kept, err := v.Attachments()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range kept {
		sizes[a.Name] = a.Size
	}
	if sizes["beach.jpg"] == 0 || sizes["beach.jpg"] >= sizes["beach.PNG"] || sizes["beach.PNG"] < len(photo)*9/10 {
		t.Errorf("the sizes are %v, and the photo has %d", sizes, len(photo))
	}
}
