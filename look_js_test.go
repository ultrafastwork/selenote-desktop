package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"sealnote.local/desktop/internal/vault"
)

const sampleDoc = `{"type":"doc","content":[
{"type":"paragraph","content":[{"type":"text","text":"Ship the first private release to "},{"type":"text","marks":[{"type":"bold"}],"text":"two devices"},{"type":"text","text":" and use it daily before inviting anyone else."}]},
{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"This week"}]},
{"type":"taskList","content":[
{"type":"taskItem","attrs":{"checked":true},"content":[{"type":"paragraph","content":[{"type":"text","text":"Encrypt every note on the device"}]}]},
{"type":"taskItem","attrs":{"checked":false},"content":[{"type":"paragraph","content":[{"type":"text","text":"Import old notes"}]}]}]},
{"type":"blockquote","content":[{"type":"paragraph","content":[{"type":"text","text":"The server stores what it cannot read."}]}]},
{"type":"paragraph","content":[{"type":"text","text":"Start it with "},{"type":"text","marks":[{"type":"code"}],"text":"sealnote-server"},{"type":"text","text":" behind a proxy."}]}]}`

// These draw the main screens in a headless browser, with sample notes: nsgo test -target web -run TestLook .
func TestLookDark(t *testing.T)  { drawLook(t, "dark", core.AppearanceDark, 1240) }
func TestLookLight(t *testing.T) { drawLook(t, "light", core.AppearanceLight, 940) }

func init() {
	decodeImage = func(_ context.Context, data []byte, _ core.DecodeImageOptions) (core.DecodedImage, error) {
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return core.DecodedImage{}, err
		}
		return core.DecodedImage{Image: img.(*image.RGBA), Width: img.Bounds().Dx(), Height: img.Bounds().Dy()}, nil
	}
}

func sunset() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 640, 300))
	for y := range 300 {
		for x := range 640 {
			c := color.RGBA{uint8(250 - y/4), uint8(170 - y/3), uint8(90 + y/4), 255}
			if dx, dy := x-320, y-190; dx*dx+dy*dy < 2500 {
				c = color.RGBA{255, 226, 150, 255}
			}
			if y > 200 {
				c = color.RGBA{40, uint8(70 + y/8), 110, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func drawLook(t *testing.T, name string, appearance core.Appearance, width core.Points) {
	now := time.Now()
	note := func(title, text string, days int, tags ...string) vault.Note {
		at := now.AddDate(0, 0, -days)
		return vault.Note{Title: title, Text: text, Created: at, Updated: at, Tags: tags,
			Doc: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + text + `"}]}]}`}
	}
	plan := note("Release plan", "Ship the first private release to two devices and use it daily before inviting anyone else. This week", 0, "projects", "sealnote")
	plan.Doc, plan.Pinned, plan.Starred = sampleDoc, true, true
	recipe := note("Rendang", "Coconut milk, galangal, lemongrass, and three hours of patience on a low flame.", 1, "recipes")
	recipe.Starred = true
	old := note("Old draft", "Nothing worth keeping.", 9)
	old.Trashed = now
	plan.Color, recipe.Color = "blue", "orange"
	work, clients, home := vault.Notebook{ID: vault.NewID(), Name: "Work"}, vault.Notebook{ID: vault.NewID(), Name: "Clients"}, vault.Notebook{ID: vault.NewID(), Name: "Home"}
	clients.Parent = work.ID
	plan.Notebooks, recipe.Notebooks = []string{clients.ID, home.ID}, []string{home.ID}
	plan.ID = vault.NewID()
	notes := []vault.Note{plan, recipe, old,
		note("Meeting notes", "Agree on the sync protocol. Decide who runs the backups and how often.", 0, "projects"),
		note("Books to read", "The Code Book. A Philosophy of Software Design.", 4),
		note("Router settings", "Channel 36, WPA3, guest network off.", 5, "home"),
		note("Trip to Lombok", "Ferry in the morning, Senggigi before sunset. Bring the small tent.", 40, "travel")}

	var s *state
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		s = start(app, "none")
		app.SetAppearance(appearance)
	}, nsgotest.Size(width, 780))
	app.Screenshot(name + "/welcome")
	app.Post(func() {
		v, err := vault.NewPreview(notes...)
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := v.Import([]vault.Notebook{work, clients, home}, nil); err != nil {
			t.Error(err)
		}
		photo, err := v.AddFile(sunset())
		if err != nil {
			t.Error(err)
		}
		bill, err := v.AddFile(make([]byte, 48_000))
		if err != nil {
			t.Error(err)
		}
		trip, _ := v.Get(v.Notes("Lombok")[0].ID)
		trip.Doc = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Ferry in the morning, Senggigi before sunset."}]},{"type":"image","attrs":{"src":"` + vault.ImagePrefix + photo + `","alt":"sunset.png"}},{"type":"image","attrs":{"src":"` + vault.FilePrefix + bill + `","alt":"ferry tickets.pdf"}},{"type":"paragraph"}]}`
		if _, err := v.Save(trip); err != nil {
			t.Error(err)
		}
		s.enter(v, screenNotes)
	})
	app.WaitFor("id:new", patience)
	app.Screenshot(name + "/empty")
	app.Press("text:Meeting notes")
	app.Press("id:new")
	app.Press("text:Release plan")
	app.WaitFor("id:editor", patience)
	app.Screenshot(name + "/note")
	app.RightClick("text:Rendang")
	app.Advance(time.Second)
	app.Screenshot(name + "/menu")
	app.Key("escape")
	app.Advance(time.Second)
	app.Press("id:note-menu")
	app.Press("id:menu-color")
	app.Advance(time.Second)
	app.Screenshot(name + "/colors")
	app.Key("escape")
	app.Key("escape")
	app.Press("text:Trip to Lombok")
	app.WaitFor("id:picture", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/attachments")
	app.Post(func() {
		s.history.Set(history{plan.ID, []vault.Version{{Title: "Release plan", Text: "x", Doc: sampleDoc, Saved: now.Add(-time.Hour)}, {Title: "Release", Doc: recipe.Doc, Saved: now.Add(-30 * time.Hour)}}})
		s.openPanel(panelHistory)
	})
	app.WaitFor("id:version-text", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/history")
	app.Post(func() { s.openImport() })
	app.WaitFor("id:choose-export", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/import")
	app.Post(func() { s.openPanel(panelNone) })
	app.WaitForGone("id:choose-export", patience)
	app.Press("id:go-trash")
	app.Press("text:Old draft")
	app.Screenshot(name + "/trash")
}
