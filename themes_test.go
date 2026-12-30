package main

import (
	"math"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// contrast is how far apart two colors are for the eye, from 1 to 21, as WCAG counts it.
func contrast(a, b uint32) float64 {
	light := func(c uint32) float64 {
		part := func(v uint32) float64 {
			f := float64(v&0xff) / 255
			if f <= 0.04045 {
				return f / 12.92
			}
			return math.Pow((f+0.055)/1.055, 2.4)
		}
		return 0.2126*part(c>>16) + 0.7152*part(c>>8) + 0.0722*part(c)
	}
	x, y := light(a), light(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// TestThemesCanBeRead holds every theme to the contrast that WCAG asks for text.
func TestThemesCanBeRead(t *testing.T) {
	for _, th := range colorThemes {
		for side, c := range map[string]shades{"light": th.light, "dark": th.dark} {
			for _, on := range []uint32{c.back, c.surface} {
				for what, ink := range map[string]uint32{"text": c.text, "muted text": c.muted, "accent": c.accent} {
					if got := contrast(ink, on); got < 4.5 {
						t.Errorf("%s, %s: %s has only %.1f on %06x", th.label, side, what, got, on)
					}
				}
			}
			if got := contrast(c.onAccent, c.accent); got < 4.5 {
				t.Errorf("%s, %s: a button's text has only %.1f", th.label, side, got)
			}
			for name, ink := range notedoc.Inks {
				of := ink.Light
				if side == "dark" {
					of = ink.Dark
				}
				if got := contrast(of, c.back); got < 3.9 {
					t.Errorf("%s, %s: %s text has only %.1f", th.label, side, name, got)
				}
			}
		}
	}
}

// TestLooks changes the theme and the size of text in the settings and with the keys, also from inside a note.
func TestLooks(t *testing.T) {
	var s *state
	app, _ := openVaultState(t, &s, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Looks", "text", paragraph("text")
		save(t, v, n)
	})
	scale := func(want float32) {
		t.Helper()
		app.Advance(time.Second)
		if got := s.app.Env().FontScale(); got != want {
			t.Errorf("text is shown at %v, not %v", got, want)
		}
	}
	app.Press("text:Looks")
	app.WaitFor("id:editor", patience)
	app.Press("id:rich-editor-content")
	app.Key(keyLarger)
	scale(1.1)
	for range 6 {
		app.Key(keyLarger)
	}
	scale(1.35)
	app.Key(keyUsual)
	scale(1)
	app.Key(keySmaller)
	scale(0.9)
	app.Post(func() { s.prefer(func(p *prefs) { p.Theme, p.Zoom = "ocean", 120 }) })
	scale(1.2)
	if s.prefs.GetUntracked().Theme != "ocean" {
		t.Error("the theme was not kept")
	}
	app.Post(func() { s.prefer(func(p *prefs) { p.Theme, p.Zoom = "nonesuch", 7000 }) })
	scale(1)
	if p := s.prefs.GetUntracked(); p.Theme != "" || p.Zoom != 0 {
		t.Errorf("a theme that there is not is kept as %+v", p)
	}
	lockApp(app)
}
