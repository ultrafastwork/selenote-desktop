package main

import (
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
	app.Press("id:go-trash")
	app.Press("text:Old draft")
	app.Screenshot(name + "/trash")
}
