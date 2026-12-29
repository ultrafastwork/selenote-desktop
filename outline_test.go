package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// TestOutline goes about a long note by its table of contents, beside the text and over it.
func TestOutline(t *testing.T) {
	var blocks []string
	for i, title := range []string{"First", "Second", "Third"} {
		blocks = append(blocks, fmt.Sprintf(`{"type":"heading","attrs":{"level":%d},"content":[{"type":"text","text":"%s"}]}`, 2+i%2, title))
		for range 30 {
			blocks = append(blocks, `{"type":"paragraph","content":[{"type":"text","text":"line"}]}`)
		}
	}
	doc := `{"type":"doc","content":[` + strings.Join(blocks, ",") + `]}`
	app, path := openVault(t, func(v *vault.Vault) {
		for title, d := range map[string]string{"Long": doc, "Plain": paragraph("text")} {
			n := v.NewNote()
			n.Title, n.Text, n.Doc = title, "text", d
			save(t, v, n)
		}
	})
	app.Resize(1400, 780)
	app.Press("text:Plain")
	app.WaitFor("id:editor", patience)
	app.Advance(time.Second)
	if app.Exists("id:outline-button") {
		t.Error("a note without headings has a table of contents")
	}
	app.Press("text:Long")
	app.WaitFor("id:outline-button", patience)
	app.Press("id:outline-button")
	app.WaitFor("id:outline", patience)
	app.Advance(time.Second)
	if got := names(app, "outline-heading"); !slices.Equal(got, []string{"First", "Second", "Third"}) {
		t.Fatalf("the contents are %q", got)
	}
	// top is how far under the editor's top a heading shows.
	top := func(text string) core.Points {
		app.Advance(2 * time.Second)
		return app.Find("id:rich-editor-content >> text:"+text).Bounds().Origin.Y - app.Find("id:editor").Bounds().Origin.Y
	}
	app.Press("id:outline-heading >> nth=1")
	if y := top("Second"); y < 0 || y > 40 {
		t.Errorf("the second heading is at %v", y)
	}
	app.Screenshot("outline")
	// chosen are the headings that stand out.
	chosen := func() (out []string) {
		app.Advance(time.Second)
		usual := map[string]int{}
		color := func(title string) string {
			return fmt.Sprint(app.Find("id:outline >> text:" + title).TextStyle.Color)
		}
		titles := []string{"First", "Second", "Third"}
		for _, title := range titles {
			usual[color(title)]++
		}
		for _, title := range titles {
			if usual[color(title)] == 1 {
				out = append(out, title)
			}
		}
		return out
	}
	if got := chosen(); !slices.Equal(got, []string{"Second"}) {
		t.Errorf("under the second heading, %q stands out", got)
	}
	app.Wheel("id:editor", core.Point{Y: -100000}, core.Modifiers{})
	if got := chosen(); !slices.Equal(got, []string{"Third"}) {
		t.Errorf("at the end, %q stands out", got)
	}
	app.Press("id:open-find")
	app.WaitFor("id:find-bar", patience)
	app.Advance(time.Second)
	if bar, o := app.Find("id:find-bar").Bounds(), app.Find("id:outline").Bounds(); bar.Origin.X+bar.Size.Width > o.Origin.X {
		t.Errorf("the find bar at %v is over the contents at %v", bar, o)
	}
	app.Press("id:find-close")
	app.Press("id:close-outline")
	app.WaitForGone("id:outline", patience)

	app.Resize(900, 780)
	app.Advance(time.Second)
	app.Press("id:outline-button")
	app.WaitFor("id:outline", patience)
	app.Press("id:open-find")
	app.WaitForGone("id:outline", patience)
	app.Press("id:find-close")
	app.Press("id:outline-button")
	app.WaitFor("id:outline", patience)
	app.Advance(time.Second)
	if o, e := app.Find("id:outline").Bounds(), app.Find("id:editor").Bounds(); o.Origin.X >= e.Origin.X+e.Size.Width {
		t.Errorf("in a narrow window the contents are at %v beside the text at %v", o, e)
	}
	app.Press("id:outline-heading >> nth=0")
	app.WaitForGone("id:outline", patience)
	if y := top("First"); y < 0 || y > 40 {
		t.Errorf("the first heading is at %v", y)
	}
	v := reopen(t, app, path)
	if n := v.Notes("Long"); len(n) != 1 || !same(t, n[0].Doc, doc) {
		t.Error("reading changed the note")
	}
}
