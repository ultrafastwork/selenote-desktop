package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/updater"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const sampleDoc = `{"type":"doc","content":[
{"type":"paragraph","content":[{"type":"text","text":"Ship the first private release to "},{"type":"text","marks":[{"type":"bold"}],"text":"two devices"},{"type":"text","text":" and use it daily before inviting anyone else."}]},
{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"This week"}]},
{"type":"taskList","content":[
{"type":"taskItem","attrs":{"checked":true},"content":[{"type":"paragraph","content":[{"type":"text","text":"Encrypt every note on the device"}]}]},
{"type":"taskItem","attrs":{"checked":false},"content":[{"type":"paragraph","content":[{"type":"text","text":"Import old notes"}]}]}]},
{"type":"blockquote","content":[{"type":"paragraph","content":[{"type":"text","text":"The server stores what it cannot read."}]}]},
{"type":"paragraph","content":[{"type":"text","text":"Start it with "},{"type":"text","marks":[{"type":"code"}],"text":"selenote-server"},{"type":"text","text":" behind a proxy."}]}]}`

// formatsDoc has what the editor can write, first what the toolbar shows.
const formatsDoc = `{"type":"doc","content":[
{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Backups"}]},
{"type":"paragraph","content":[{"type":"text","text":"Copy the database "},{"type":"text","marks":[{"type":"highlight"}],"text":"every night"},{"type":"text","text":", never while the "},{"type":"text","marks":[{"type":"underline"}],"text":"server"},{"type":"text","text":" writes. Run "},{"type":"text","marks":[{"type":"code"}],"text":"backup.go"},{"type":"text","text":" or read "},{"type":"text","marks":[{"type":"link","attrs":{"href":"https://example.com"}}],"text":"the guide"},{"type":"text","text":" (10"},{"type":"text","marks":[{"type":"superscript"}],"text":"6"},{"type":"text","text":" rows, H"},{"type":"text","marks":[{"type":"subscript"}],"text":"2"},{"type":"text","text":"O, "},{"type":"text","marks":[{"type":"strike"}],"text":"slow"},{"type":"text","text":")."}]},
{"type":"codeBlock","attrs":{"language":"go"},"content":[{"type":"text","text":"// Backup copies the vault.\nfunc Backup(ctx context.Context, to string) error {\n  if to == \"\" || retries > 12 {\n    return errors.New(\"no place to copy to\")\n  }\n  return db.CopyTo(ctx, to)\n}"}]},
{"type":"table","content":[{"type":"tableRow","content":[{"type":"tableHeader","content":[{"type":"paragraph","content":[{"type":"text","text":"Copy"}]}]},{"type":"tableHeader","content":[{"type":"paragraph","content":[{"type":"text","text":"Kept"}]}]}]},{"type":"tableRow","content":[{"type":"tableCell","content":[{"type":"paragraph","content":[{"type":"text","text":"Nightly"}]}]},{"type":"tableCell","content":[{"type":"paragraph","content":[{"type":"text","text":"14 days"}]}]}]}]},
{"type":"details","attrs":{"open":true},"content":[{"type":"detailsSummary","content":[{"type":"text","text":"Restoring"}]},{"type":"detailsContent","content":[{"type":"paragraph","content":[{"type":"text","text":"Stop the server first."}]}]}]},
{"type":"heading","attrs":{"level":3},"content":[{"type":"text","text":"Trying a copy now and then"}]},
{"type":"horizontalRule"},
{"type":"paragraph","attrs":{"textAlign":"center"},"content":[{"type":"text","text":"Checked in December"}]}]}`

// stylesDoc has every color, font and size, also where they meet other formatting.
const stylesDoc = `{"type":"doc","content":[
{"type":"paragraph","content":[{"type":"text","marks":[{"type":"color-red"}],"text":"Red "},{"type":"text","marks":[{"type":"color-orange"}],"text":"orange "},{"type":"text","marks":[{"type":"color-yellow"}],"text":"yellow "},{"type":"text","marks":[{"type":"color-green"}],"text":"green "},{"type":"text","marks":[{"type":"color-blue"}],"text":"blue "},{"type":"text","marks":[{"type":"color-purple"}],"text":"purple "},{"type":"text","marks":[{"type":"color-gray"}],"text":"gray "},{"type":"text","text":"and plain text. "},{"type":"text","marks":[{"type":"highlight"},{"type":"color-red"}],"text":"Red "},{"type":"text","marks":[{"type":"highlight"},{"type":"color-green"}],"text":"green "},{"type":"text","marks":[{"type":"highlight"},{"type":"color-blue"}],"text":"blue "},{"type":"text","marks":[{"type":"highlight"},{"type":"color-purple"}],"text":"purple "},{"type":"text","marks":[{"type":"highlight"},{"type":"color-gray"}],"text":"gray"},{"type":"text","text":" on a highlight."}]},
{"type":"paragraph","content":[{"type":"text","marks":[{"type":"size-small"}],"text":"Small, "},{"type":"text","text":"plain, "},{"type":"text","marks":[{"type":"size-large"}],"text":"large, "},{"type":"text","marks":[{"type":"size-larger"}],"text":"larger, "},{"type":"text","marks":[{"type":"size-huge"}],"text":"huge"},{"type":"text","text":" and plain text again, long enough to go on in a second line under the huge word and a third one after it."}]},
{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"A heading "},{"type":"text","marks":[{"type":"color-blue"}],"text":"in blue"}]},
{"type":"paragraph","content":[{"type":"text","marks":[{"type":"font-serif"}],"text":"The Code Book"},{"type":"text","text":" in a serif font, "},{"type":"text","marks":[{"type":"font-mono"}],"text":"monospace"},{"type":"text","text":" and "},{"type":"text","marks":[{"type":"link","attrs":{"href":"https://example.com"}},{"type":"color-purple"}],"text":"a purple link"},{"type":"text","text":"."}]},
{"type":"blockquote","content":[{"type":"paragraph","content":[{"type":"text","text":"Quoted, "},{"type":"text","marks":[{"type":"color-orange"}],"text":"with a warning"}]}]}]}`

// cards are one for a video, one without a title and one too long for its card.
const cards = `{"type":"paragraph","content":[{"type":"text","text":"Watch this before Friday:"}]},
{"type":"embed","attrs":{"href":"https://www.youtube.com/watch?v=abc","title":"How to tie a bowline"}},
{"type":"embed","attrs":{"href":"https://example.com/ferries"}},
{"type":"embed","attrs":{"href":"https://example.com/a/very/long/address/that/goes/on/and/on/until/it/no/longer/fits","title":"A title that is far too long for one line of a card and so is cut off at its end"}},
`

// mathDoc has formulas in and between text, one too wide for the page and one with a mistake.
const mathDoc = `{"type":"doc","content":[
{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"How far "},{"type":"formula","attrs":{"tex":"d = vt"}},{"type":"text","text":" takes us"}]},
{"type":"paragraph","content":[{"type":"text","text":"The ferry needs "},{"type":"formula","attrs":{"tex":"t = \\frac{d}{v}"}},{"type":"text","text":" hours, so with "},{"type":"formula","attrs":{"tex":"v \\approx 20"}},{"type":"text","text":" we arrive before sunset. A line is this high without "},{"type":"formula","attrs":{"tex":"x_1^2"}},{"type":"text","text":" one, and "},{"type":"text","marks":[{"type":"color-red"}],"text":"red text has "},{"type":"formula","marks":[{"type":"color-red"}],"attrs":{"tex":"\\sqrt{2}"}},{"type":"text","text":"."}]},
{"type":"formulaBlock","attrs":{"tex":"x = \\frac{-b \\pm \\sqrt{b^2 - 4ac}}{2a}"}},
{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"In a list "},{"type":"formula","attrs":{"tex":"\\sum_{i=1}^{n} i"}}]},{"type":"formulaBlock","attrs":{"tex":"\\int_0^1 x^2\\,dx = \\frac{1}{3}"}}]}]},
{"type":"formulaBlock","attrs":{"tex":"\\begin{pmatrix} a_{1} & a_{2} & a_{3} & a_{4} & a_{5} & a_{6} & a_{7} & a_{8} & a_{9} & a_{10} & a_{11} & a_{12} & a_{13} & a_{14} & a_{15} & a_{16} & a_{17} & a_{18} & a_{19} & a_{20} & a_{21} & a_{22} & a_{23} & a_{24} & a_{25} \\end{pmatrix}"}},
{"type":"formulaBlock","attrs":{"tex":"y = \\nonesuch{x} + 1"}},
{"type":"paragraph","content":[{"type":"text","text":"The end."}]}]}`

// These draw the main screens in a headless browser, with sample notes: nsgo test -target web -run TestLook .
func TestLookDark(t *testing.T)         { drawLook(t, "dark", core.AppearanceDark, 1240, nil) }
func TestLookDarkNotes(t *testing.T)    { drawLook(t, "dark", core.AppearanceDark, 1240, drawNotes) }
func TestLookDarkMenus(t *testing.T)    { drawLook(t, "dark", core.AppearanceDark, 1240, drawMenus) }
func TestLookDarkSidebar(t *testing.T)  { drawLook(t, "dark", core.AppearanceDark, 1240, drawSidebar) }
func TestLookDarkShare(t *testing.T)    { drawLook(t, "dark", core.AppearanceDark, 1240, drawShare) }
func TestLookLightShare(t *testing.T)   { drawLook(t, "light", core.AppearanceLight, 940, drawShare) }
func TestLookDarkExtras(t *testing.T)   { drawLook(t, "dark", core.AppearanceDark, 1240, drawExtras) }
func TestLookLightExtras(t *testing.T)  { drawLook(t, "light", core.AppearanceLight, 940, drawExtras) }
func TestLookLightSidebar(t *testing.T) { drawLook(t, "light", core.AppearanceLight, 940, drawSidebar) }
func TestLookDarkDates(t *testing.T)    { drawLook(t, "dark", core.AppearanceDark, 1240, drawDates) }
func TestLookLightDates(t *testing.T)   { drawLook(t, "light", core.AppearanceLight, 940, drawDates) }
func TestLookIndonesianDates(t *testing.T) {
	drawLook(t, "dark-id", core.AppearanceDark, 1240, drawDates)
}
func TestLookDarkIndonesian(t *testing.T) {
	drawLook(t, "dark-id", core.AppearanceDark, 1240, drawMenus)
}
func TestLookLightIndonesian(t *testing.T) { drawLook(t, "light-id", core.AppearanceLight, 940, nil) }
func TestLookLight(t *testing.T)           { drawLook(t, "light", core.AppearanceLight, 940, nil) }
func TestLookLightNotes(t *testing.T)      { drawLook(t, "light", core.AppearanceLight, 940, drawNotes) }
func TestLookLightMenus(t *testing.T)      { drawLook(t, "light", core.AppearanceLight, 940, drawMenus) }

func TestLookDarkLocks(t *testing.T)  { drawLook(t, "dark", core.AppearanceDark, 1240, drawLocks) }
func TestLookLightLocks(t *testing.T) { drawLook(t, "light", core.AppearanceLight, 940, drawLocks) }
func TestLookIndonesianLocks(t *testing.T) {
	drawLook(t, "dark-id", core.AppearanceDark, 1240, drawLocks)
}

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

// drawing draws one part of the app, starting from an open note.
type drawing func(app *nsgotest.App, s *state, name string, now time.Time, plan, recipe vault.Note)

// drawLook draws the app around the notes, or another part of it: parts that can run side by side.
func drawLook(t *testing.T, name string, appearance core.Appearance, width core.Points, part drawing) {
	now := time.Now()
	note := func(title, text string, days int, tags ...string) vault.Note {
		at := now.AddDate(0, 0, -days)
		return vault.Note{Title: title, Text: text, Created: at, Updated: at, Tags: tags,
			Doc: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + text + `"}]}]}`}
	}
	plan := note("Release plan", "Ship the first private release to two devices and use it daily before inviting anyone else. This week", 0, "projects", "selenote")
	plan.Doc, plan.Pinned, plan.Starred = sampleDoc, true, true
	recipe := note("Rendang", "Coconut milk, galangal, lemongrass, and three hours of patience on a low flame.", 1, "recipes")
	recipe.Starred = true
	old := note("Old draft", "Nothing worth keeping.", 9)
	old.Trashed = now
	plan.Color, recipe.Color = "blue", "orange"
	work, clients, home := vault.Notebook{ID: vault.NewID(), Name: "Work"}, vault.Notebook{ID: vault.NewID(), Name: "Clients"}, vault.Notebook{ID: vault.NewID(), Name: "Home"}
	clients.Parent, clients.Description = work.ID, "Agreements, invoices and who to call"
	plan.Notebooks, recipe.Notebooks = []string{clients.ID, home.ID}, []string{home.ID}
	plan.ID = vault.NewID()
	formats := note("Backups", "Copy the database every night", 4)
	formats.Doc = formatsDoc
	meeting := note("Meeting notes", "Agree on the sync protocol. Decide who runs the backups and how often.", 0, "projects")
	meeting.Doc = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Agree on the sync protocol. Decide who runs the backups and how often. See the "},{"type":"text","marks":[{"type":"link","attrs":{"href":"` + vault.NotePrefix + plan.ID + `"}}],"text":"release plan"},{"type":"text","text":"."}]}]}`
	router, budget := note("Router settings", "Channel 36, WPA3, guest network off.", 5, "home"), note("Budget 2025", "What was planned and what it came to.", 300, "home")
	books := note("Books to read", "The Code Book. A Philosophy of Software Design.", 4)
	books.Doc = stylesDoc
	recipe.Doc = mathDoc
	router.Doc = `{"type":"doc","content":[` + cards + `{"type":"paragraph"}]}`
	plan.Reminder, recipe.Expires = vault.Reminder{At: time.Date(now.Year()+1, 3, 5, 9, 0, 0, 0, time.Local), Every: "weekly"}, time.Date(now.Year()+1, 4, 1, 0, 0, 0, 0, time.Local)
	router.ReadOnly, budget.Archived, budget.ReadOnly = true, true, true
	notes := []vault.Note{plan, recipe, old, meeting, router, budget,
		books,
		formats,
		note("Trip to Lombok", "Ferry in the morning, Senggigi before sunset. Bring the small tent.", 40, "travel")}

	var s *state
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		s = start(app, "none")
		app.SetAppearance(appearance)
		if strings.HasSuffix(name, "-id") {
			s.prefer(func(p *prefs) { p.Language = "id" })
		}
	}, nsgotest.Size(width, 780))
	opening := func(picture string) {
		if part == nil { // the other parts start the same way
			app.Screenshot(name + "/" + picture)
		}
	}
	opening("welcome")
	app.Press("id:go-restore")
	app.WaitFor("id:choose-backup", patience)
	opening("restore")
	app.Press("id:back")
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
		if err := errors.Join(v.PinNotebook(clients.ID, true), v.PinTag("recipes", true), v.SetDefaultNotebook(home.ID)); err != nil {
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
	opening("empty")
	app.Press("text:Meeting notes")
	app.Press("id:new")
	app.Press("text:Release plan")
	app.WaitFor("id:editor", patience)
	opening("note")
	if part != nil {
		part(app, s, name, now, plan, recipe)
		return
	}
	if app.Exists("id:open-sidebar") {
		app.Press("id:open-sidebar")
	}
	for _, tab := range []string{"home", "tags", "notebooks"} {
		app.Press("id:tab-" + tab)
		app.Advance(time.Second)
		app.Screenshot(name + "/tab-" + tab)
	}
	app.Post(func() {
		s.backups.Set(vault.Backups{Every: "day", Dir: `E:\Backups\Selenote`, Keep: 5, Last: time.Date(2026, 12, 29, 9, 30, 0, 0, time.Local)})
	})
	app.Press("id:open-settings")
	app.WaitFor("id:page-sync", patience)
	for _, page := range []string{pageSync, pageKeys, pageAppearance, pageBehaviour, pageEditor, pageDesktop, pagePrivacy, pageBackup, pageFiles, pageUpdates} {
		app.Press("id:page-" + page)
		app.Advance(time.Second)
		app.Screenshot(name + "/settings-" + page)
	}
	app.Type("id:search-settings", "date")
	app.Advance(time.Second)
	app.Screenshot(name + "/settings-search")
	app.Post(func() { s.prefer(func(p *prefs) { p.Font, p.FontSize, p.LineHeight = "serif", 18, "wide" }) })
	app.Press("id:close-settings")
	app.WaitForGone("id:close-settings", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/note-serif")
	app.Post(func() {
		s.prefer(func(p *prefs) { *p = prefs{} })
		s.rewrite()
	})
	app.Advance(time.Second)
	app.Press("id:notebook >> nth=2")
	app.Advance(time.Second)
	app.Screenshot(name + "/notebook")
	app.Press("id:edit-notebook")
	app.WaitFor("id:notebook-name", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/edit-notebook")
	app.Post(func() { s.openPanel(panelNone) })
	app.WaitForGone("id:notebook-name", patience)
	if app.Exists("id:open-sidebar") {
		app.Press("id:open-sidebar")
		app.Advance(time.Second)
	}
	app.RightClick("id:notebook >> nth=2")
	app.WaitFor("id:move-notebook", patience)
	app.Advance(time.Second)
	app.Press("id:move-notebook")
	app.WaitFor("id:move-to-top", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/move-notebook")
	for range 2 { // the submenu, then the menu
		if app.Exists("id:move-notebook") {
			app.Key("Escape")
			app.Advance(time.Second)
		}
	}
	app.WaitForGone("id:move-notebook", patience)
	app.Press("id:tab-home")
	app.Press("id:go-notes")
	app.Advance(time.Second)
}

// drawNotes draws the editor with its menus and bars.
func drawNotes(app *nsgotest.App, s *state, name string, _ time.Time, _, _ vault.Note) {
	app.Press("id:block-menu")
	app.Advance(time.Second)
	app.Screenshot(name + "/block-menu")
	app.Key("escape")
	app.Press("text:Books to read")
	app.WaitFor("text:a purple link", patience)
	app.Press("text:Quoted, ")
	app.Advance(time.Second)
	app.Screenshot(name + "/styles")
	if app.Exists("id:text-color") {
		app.Press("id:text-color")
		app.WaitFor("id:text-color-red", patience)
		app.Advance(time.Second)
		app.Screenshot(name + "/text-color")
		app.Key("escape")
		app.Advance(time.Second)
	}
	app.Press("id:more-menu")
	app.WaitFor("id:text-size", patience)
	app.Press("id:text-size")
	app.WaitFor("id:text-size-huge", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/text-size")
	for range 2 {
		if app.Exists("id:text-size") {
			app.Key("escape")
			app.Advance(time.Second)
		}
	}
	app.Post(func() { s.openNote(s.vault.Notes("galangal")[0].ID, false) })
	app.WaitFor("id:formula >> nth=0", patience)
	app.Advance(2 * time.Second)
	app.Screenshot(name + "/formulas")
	app.Press("id:formula >> nth=1")
	app.WaitFor("id:formula-tex", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/formula")
	app.Post(func() { s.openPanel(panelNone) })
	app.WaitForGone("id:formula-tex", patience)
	app.Press("text:Router settings")
	app.WaitFor("id:card >> nth=0", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/cards-read-only")
	app.Post(func() { s.protect(false, s.draft.note.ID) })
	app.WaitFor("id:edit-card >> nth=0", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/cards")
	app.Press("id:edit-card >> nth=0")
	app.WaitFor("id:card-href", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/card")
	app.Post(func() {
		s.openPanel(panelNone)
		s.protect(true, s.draft.note.ID)
	})
	app.WaitForGone("id:card-href", patience)
	app.Press("text:Backups")
	app.WaitFor("id:copy-code", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/formats")
	app.Press("id:outline-button")
	app.WaitFor("id:outline", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/outline")
	app.Press("id:outline-button")
	app.WaitForGone("id:outline", patience)
	app.Post(func() {
		s.find.Set(finding{query: notedoc.Query{Text: "copy", Replace: "duplicate"}})
		s.openFind(true)
	})
	app.WaitFor("id:find-bar", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/find")
	app.Post(func() { s.closeFind() })
	app.WaitForGone("id:find-bar", patience)
	for _, menu := range []string{"insert-menu", "more-menu", "code-language"} {
		app.Press("id:" + menu)
		app.Advance(time.Second)
		app.Screenshot(name + "/" + menu)
		app.Key("escape")
		app.Advance(time.Second)
	}
	app.Press("text:Nightly")
	app.Press("id:table-menu")
	app.Advance(time.Second)
	app.Screenshot(name + "/table-menu")
	app.Key("escape")
	app.Advance(time.Second)
	app.Post(func() {
		s.linking = linking{session: s.draft.session, link: notedoc.Linked{Text: "the guide", Href: "https://example.com"}}
		s.openPanel(panelLink)
	})
	app.WaitFor("id:link-address", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/link")
	app.Post(func() { s.openPanel(panelNone) })
	app.WaitForGone("id:link-address", patience)
	app.Post(func() {
		s.linking = linking{session: s.draft.session, typed: true}
		s.openPanel(panelLink)
	})
	app.WaitFor("id:link-address", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/link-note")
	app.Post(func() { s.openPanel(panelNone) })
	app.WaitForGone("id:link-address", patience)
	app.Press("id:notes >> text:Release plan")
	app.WaitFor("id:linked-from", patience)
	app.Press("id:linked-from")
	app.Advance(time.Second)
	app.Screenshot(name + "/linked-from")
	app.Key("escape")
	app.Advance(time.Second)
	app.Post(s.openQuick)
	app.WaitFor("id:quick-search", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/quick")
	app.Type("id:quick-search >> role:textbox", "re")
	app.Advance(time.Second)
	app.Screenshot(name + "/quick-typed")
	app.Post(func() { s.openPanel(panelNone) })
	app.WaitForGone("id:quick-search", patience)
	app.Advance(time.Second)
	app.Press("id:go-archive")
	app.Press("id:notes >> text:Budget 2025")
	app.WaitFor("id:is-read-only", patience)
	app.Press("id:note-menu")
	app.Advance(time.Second)
	app.Screenshot(name + "/archive")
	app.Key("escape")
	app.Press("id:go-notes")
	app.Advance(time.Second)
}

// drawDates draws what is about reminders and expiring.
func drawDates(app *nsgotest.App, s *state, name string, _ time.Time, plan, recipe vault.Note) {
	dialog := func(p panel, note, wait, picture string) {
		app.Post(func() { s.planFor(p, note) })
		app.WaitFor("id:"+wait, patience)
		app.Advance(time.Second)
		app.Screenshot(name + "/" + picture)
	}
	dialog(panelRemind, plan.ID, "save-reminder", "reminder")
	app.Press("id:remind-at")
	app.Advance(time.Second)
	app.Screenshot(name + "/reminder-day")
	app.Key("escape")
	app.Advance(time.Second)
	app.Post(func() { s.openPanel(panelNone) })
	app.WaitForGone("id:save-reminder", patience)
	expires := s.vault.Notes("galangal")[0].ID
	dialog(panelExpire, expires, "save-expiry", "expires")
	app.Post(func() { s.openPanel(panelNone) })
	app.WaitForGone("id:save-expiry", patience)
	app.Post(func() {
		s.remind(vault.Reminder{At: s.clock().Add(-20 * time.Minute)}, expires)
		s.remind(vault.Reminder{At: s.clock().Add(-26 * time.Hour), Every: "daily"}, s.vault.Notes("sync protocol")[0].ID)
		s.openNote(expires, false)
		s.goTo(sectionReminders)
		s.tellDue()
	})
	app.WaitFor("id:all-done", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/due")
	app.Post(func() { s.openPanel(panelNone) })
	app.WaitForGone("id:all-done", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/reminders")
}

// drawMenus draws the menus of notes and the dialogs over them.
func drawMenus(app *nsgotest.App, s *state, name string, now time.Time, plan, recipe vault.Note) {
	for _, title := range []string{"Rendang", "Meeting notes"} {
		app.PressWith("id:notes >> text:"+title, core.Modifiers{Control: true})
	}
	app.Advance(time.Second)
	app.Screenshot(name + "/selected")
	app.Press("id:selection-menu")
	app.Advance(time.Second)
	app.Screenshot(name + "/selected-menu")
	app.Key("escape")
	app.Advance(time.Second)
	app.Press("id:deselect")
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
	app.Post(func() { s.openPanel(panelExport) })
	app.WaitFor("id:choose-folder", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/export")
	app.Post(func() { s.openPanel(panelRecovery) })
	app.WaitFor("id:replace-recovery", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/new-recovery")
	app.Post(func() { s.openPanel(panelRestore) })
	app.WaitFor("id:restore", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/restore-into")
	app.Post(func() { s.backupIssue.Set("x"); s.openPanel(panelNone) })
	app.WaitForGone("id:restore", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/backup-failed")
	app.Post(func() { s.backupIssue.Set("") })
	app.Press("id:go-trash")
	app.Press("text:Old draft")
	app.Screenshot(name + "/trash")
}

// drawSidebar draws what the sidebar's rows can do.
func drawSidebar(app *nsgotest.App, s *state, name string, _ time.Time, plan, recipe vault.Note) {
	sidebar := func() {
		app.Advance(time.Second)
		if app.Exists("id:open-sidebar") {
			app.Press("id:open-sidebar")
			app.Advance(time.Second)
		}
	}
	sidebar()
	app.Press("id:tab-tags")
	app.RightClick("id:go-tag:projects")
	app.WaitFor("id:rename-tag", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/tag-menu")
	app.Press("id:rename-tag")
	app.WaitFor("id:tag-new-name", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/rename-tag")
	app.Post(func() { s.openPanel(panelNone); s.askTag("projects", "home") })
	app.WaitFor("id:confirm-question", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/combine-tags")
	app.Key("escape")
	app.WaitForGone("id:confirm-question", patience)
	sidebar()
	app.Post(func() {
		for name, value := range map[string]string{"Teal": "#00897b", "Paper white": "#fdfdf8", "Ink": "#141418"} {
			c, err := s.vault.AddColor(name, value)
			if err != nil {
				panic(err)
			}
			if name != "Ink" {
				s.mark(s.vault.Notes(map[string]string{"Teal": "Lombok", "Paper white": "wpa3"}[name])[0].ID, func(n *vault.Note) { n.Color = c.ID })
			}
		}
		s.refresh()
	})
	app.Press("id:tab-home")
	app.RightClick("id:own-color >> nth=2")
	app.WaitFor("id:edit-color", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/color-menu")
	app.Press("id:edit-color")
	app.WaitFor("id:color-name", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/edit-color")
	app.Post(func() { s.openPanel(panelNone) })
	app.WaitForGone("id:color-name", patience)
	app.Post(func() { s.peek.Set(false) })
	app.Advance(time.Second)
	app.Press("id:note-menu")
	app.WaitFor("id:menu-color", patience)
	app.Press("id:menu-color")
	app.WaitFor("id:new-color", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/own-colors")
	for range 2 { // the submenu, then the menu
		app.Key("Escape")
		app.Advance(time.Second)
	}
	app.Post(func() {
		image := func(src, name string) string {
			return `{"type":"image","attrs":{"src":"` + src + `","alt":"` + name + `"}}`
		}
		scan, err := s.vault.AddFile(make([]byte, 3_400_000))
		if err != nil {
			panic(err)
		}
		for title, content := range map[string]string{
			"Budget 2025": image(vault.FilePrefix+scan, "A very long name of a scanned agreement with the landlord, signed by both sides.pdf"),
			"Old draft":   image(vault.FilePrefix+scan, "agreement.pdf") + "," + image(vault.ImagePrefix+vault.NewID(), "whiteboard.jpg"),
		} {
			n := s.vault.Notes(title)[0]
			n.Doc = `{"type":"doc","content":[` + content + `]}`
			if _, err := s.vault.Save(n); err != nil {
				panic(err)
			}
		}
		s.openAttached()
	})
	app.WaitFor("id:attachment >> nth=0", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/attachment-list")
	app.Press("id:attachment-notes")
	app.WaitFor("id:attachment-in >> nth=0", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/attachment-notes")
}

// drawShare draws what new versions say of themselves, and the dialogs that take one note out.
func drawShare(app *nsgotest.App, s *state, name string, _ time.Time, plan, _ vault.Note) {
	found := updater.State{Available: updater.Release{Version: "0.9.0", Notes: updater.Notes{Markdown: "- **Print a note.** Or save it as a PDF.\n- See `what` is new before you download it."}}}
	was, ran := updateStatus, runningVersion
	updateStatus, runningVersion = func(*core.Scope) updater.State { return found }, func() string { return "0.4.0" }
	defer func() { updateStatus, runningVersion = was, ran }()
	app.Post(func() {
		s.openPanel(panelNone)
		s.update.Set(update{found: updater.Update{Release: found.Available, Size: 1000}})
		s.openUpdate()
	})
	app.WaitFor("id:update-state", patience)
	app.Advance(2 * time.Second)
	app.Screenshot(name + "/update")
	app.Post(func() { s.openPanel(panelNone) })
	app.WaitForGone("id:update-state", patience)
	for range 2 { // the sidebar is built again, as the pretended status is no signal
		app.Post(func() { s.narrow.Set(!s.narrow.GetUntracked()) })
		app.Advance(time.Second)
	}
	app.Advance(time.Second)
	app.Screenshot(name + "/update-notice")
	app.Post(func() { s.unread = releases(newsFiles); s.tellNews() })
	app.WaitFor("id:close-news", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/news")
	app.Wheel("id:news", core.Point{Y: -100000}, core.Modifiers{})
	app.Advance(time.Second)
	app.Screenshot(name + "/news-end")
	app.Post(func() { s.openPanel(panelNone); s.exportNote(plan.ID) })
	app.WaitFor("id:save-note", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/export-note")
	app.Post(func() { s.openPanel(panelNone); s.printNote(plan.ID) })
	app.WaitFor("id:print", patience)
	app.Advance(2 * time.Second)
	app.Screenshot(name + "/print")
}

// drawExtras draws the choice of toolbar buttons, the themes, and larger text.
func drawExtras(app *nsgotest.App, s *state, name string, _ time.Time, _, _ vault.Note) {
	app.Post(func() { s.openPanel(panelTools) })
	app.WaitFor("id:close-tools", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/tools")
	app.Post(func() {
		s.openPanel(panelNone)
		v := s.draft.session
		v.Dispatch(v.State().Tr().InsertText("Please recieve the notes about the sistim this wekk. ", 1, 1))
		s.keepWord("Selenote")
		s.keepWord("ngoding")
	})
	app.WaitUntil(patience, func() bool { app.Advance(200 * time.Millisecond); return s.misspelled("wekk") })
	app.Advance(time.Second)
	app.Screenshot(name + "/spelling")
	app.Post(s.openSpelling)
	app.WaitFor("id:close-spelling", patience)
	app.Advance(time.Second)
	app.Screenshot(name + "/spelling-choices")
	app.Post(func() { s.draft.session.HandleKey("Mod-z") })
	app.Advance(time.Second)
	set := func(change func(*prefs)) {
		app.Post(func() { s.openPanel(panelNone); s.prefer(change) })
		app.Advance(2 * time.Second)
	}
	var all []string
	for _, t := range toolChoices {
		all = append(all, t.id)
	}
	set(func(p *prefs) { p.Tools = strings.Join(all, ",") })
	app.Screenshot(name + "/toolbar-all")
	set(func(p *prefs) { p.Tools = "" })
	for _, t := range colorThemes[1:] {
		set(func(p *prefs) { p.Theme = t.name })
		app.Screenshot(name + "/theme-" + t.name)
	}
	set(func(p *prefs) { p.Theme, p.Zoom = "", 135 })
	app.Screenshot(name + "/zoom-large")
	app.Press("id:open-settings")
	app.WaitFor("id:page-"+pageEditor, patience)
	app.Press("id:page-" + pageEditor)
	app.Advance(time.Second)
	app.Screenshot(name + "/zoom-large-settings")
	set(func(p *prefs) { p.Zoom = 80 })
	app.Screenshot(name + "/zoom-80")
	set(func(p *prefs) { p.Zoom = 0 })
}

// drawLocks draws the dialogs about locked notes, and such a note closed and open.
func drawLocks(app *nsgotest.App, s *state, name string, now time.Time, plan, _ vault.Note) {
	picture := func(as string) {
		app.Advance(time.Second)
		app.Screenshot(name + "/" + as)
	}
	at := func(id string, do func()) {
		app.Post(do)
		app.WaitFor(id, patience)
	}
	at("id:lock-repeat", func() { s.lockNotes(true, plan.ID) })
	picture("lock-first")
	at("id:recovery-key", func() {
		s.openPanel(panelNone)
		s.showLockKey("ABCD-EFGH-JKLM-NPQR-STUV-WXYZ-2345-6789", "", nil)
	})
	picture("lock-key")
	app.Post(func() {
		s.recovery.Set("")
		s.show(screenNotes)
		s.refresh()
		recipe := s.vault.Notes("rendang")[0]
		if err := s.vault.PreviewLock("", "a second horse", plan.ID, recipe.ID); err != nil {
			s.saveErr.Set(err.Error()) // which the picture shows
		}
		s.relocked(locking{ids: []string{plan.ID, recipe.ID}})
	})
	app.WaitFor("id:close-locked", patience)
	picture("lock-open")
	at("id:confirm-lock", func() { s.lockNotes(false, plan.ID) })
	picture("lock-remove-open")
	app.Post(func() { s.openPanel(panelNone) })
	app.WaitForGone("id:confirm-lock", patience)
	app.Press("id:close-locked")
	app.WaitFor("id:is-locked", patience)
	picture("lock-closed")
	app.Press("id:note-menu")
	picture("lock-menu")
	app.Key("Escape")
	app.Advance(time.Second)
	at("id:confirm-lock", func() { s.lockNotes(false, plan.ID) })
	app.Post(func() { s.problem.Set(explain(vault.ErrLockPassword)) })
	picture("lock-remove")
	at("id:recover-lock", func() { s.locking = locking{lock: s.vault.Locks()[0].ID}; s.openPanel(panelRecoverLock) })
	picture("lock-recover")
	at("id:dialog >> id:open-lock", func() { s.openPanel(panelNone); s.exportNote(plan.ID) })
	picture("lock-before-export")
	at("id:choose-folder", func() { s.openPanel(panelNone); s.openExport() })
	picture("lock-export")
	at("id:page-"+pagePrivacy, func() { s.openPanel(panelNone); s.page.Set(pagePrivacy); s.openSettings() })
	picture("lock-settings")

	// The same with a second lock.
	at("id:make-lock", func() {
		s.openPanel(panelNone)
		s.lockNotes(true, s.vault.Notes("books")[0].ID)
		s.openPanel(panelNewLock)
	})
	picture("locks-new")
	app.Post(func() {
		s.openPanel(panelNone)
		if err := s.vault.PreviewLock(either(speaking() == "", "Finance", "Keuangan"), "a horse of gold", s.vault.Notes("router")[0].ID); err != nil {
			s.saveErr.Set(err.Error())
		}
		s.refresh()
		s.openNote(plan.ID, false)
	})
	app.Advance(time.Second)
	app.Post(func() {
		if err := s.vault.CloseLocks(); err != nil {
			s.saveErr.Set(err.Error())
		}
		s.refresh()
		s.openNote(s.vault.Notes("router")[0].ID, false)
	})
	app.WaitFor("id:is-locked", patience)
	picture("locks-closed")
	at("id:choose-lock", func() { s.lockNotes(true, s.vault.Notes("books")[0].ID) })
	picture("locks-choose")
	app.Press("id:choose-lock")
	picture("locks-choices")
	app.Key("Escape")
	app.Advance(time.Second)
	at("id:choose-lock", func() { s.openPanel(panelNone); s.moveLocked(plan.ID) })
	picture("locks-move")
	at("id:rename", func() { s.locking = locking{lock: s.vault.Locks()[1].ID}; s.openPanel(panelLockName) })
	picture("locks-rename")
	at("id:replace-lock-recovery", func() { s.openPanel(panelLockRecovery) })
	picture("locks-new-key")
	at("id:choose-folder", func() { s.openPanel(panelNone); s.openExport() })
	picture("locks-export")
	at("id:lost-lock-done", func() { s.lostLocks = []string{s.vault.Locks()[1].ID}; s.openPanel(panelLostLock) })
	picture("locks-lost")
	at("id:page-"+pagePrivacy, func() { s.openPanel(panelNone); s.page.Set(pagePrivacy); s.openSettings() })
	picture("locks-settings")

	// A server that was put back to a backup.
	at("id:reconnect", func() {
		s.openPanel(panelNone)
		s.openPanel(panelReconnect)
		s.problem.Set(explain(errOldPassword))
	})
	picture("restored-sign-in")
	at("id:restored-go-on", func() { s.openPanel(panelNone); s.askRestored() })
	picture("restored-question")
	at("id:compared-done", func() {
		s.compared = vault.Compared{Copies: 2, Locks: []string{s.vault.Locks()[1].ID}, Recovery: true}
		s.openPanel(panelCompared)
	})
	picture("restored-result")

	// The account and its devices.
	account := func() {
		s.openPanel(panelNone)
		s.server.Set("https://notes.example.com")
		s.email.Set("ada@example.com")
		s.status.Set(sayf("Synced %s", "14:05"))
		s.gone.Set(false)
		s.restored.Set(false)
	}
	devices := listing{devices: []vault.Device{
		{ID: "1", Name: "LAPTOP-ADA", SignedIn: now.AddDate(0, 0, -40), LastUsed: now, Current: true},
		{ID: "2", Name: "DESKTOP-7Q2M", SignedIn: now.AddDate(0, 0, -3), LastUsed: now.Add(-2 * time.Minute)},
		{ID: "3", LastUsed: now.AddDate(0, 0, -20)},
	}}
	at("id:page-"+pageSync, func() { account(); s.page.Set(pageSync); s.openSettings() })
	picture("account-settings")
	at("id:this-device", func() { s.openPanel(panelNone); s.openPanel(panelDevices); s.listing.Set(devices) })
	picture("account-devices")
	at("id:sign-out", func() { s.askSignOut(devices.devices[1]) })
	picture("account-sign-out")
	at("id:no-devices", func() {
		s.backTo = panelNone
		s.openPanel(panelNone)
		s.openPanel(panelDevices)
		s.listing.Set(listing{problem: explain(vault.ErrOldServer)})
	})
	picture("account-old-server")
	at("id:delete-account-now", func() { s.openPanel(panelNone); s.openPanel(panelDeleteAccount) })
	picture("account-delete")
	at("id:gone-later", func() { s.openPanel(panelNone); s.askGone() })
	picture("account-gone")
	at("id:reconnect", func() { account(); s.evicted = true; s.openPanel(panelReconnect) })
	picture("account-signed-out")
}
