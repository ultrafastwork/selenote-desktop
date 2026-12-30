package main

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// shades are the colors of a theme, light or dark.
type shades struct {
	back, surface, inset   uint32
	text, muted            uint32
	accent, hover, pressed uint32
	onAccent               uint32
}

// colorTheme is a set of colors to choose, by its name in the preferences.
type colorTheme struct {
	name, label string
	light, dark shades
}

// colorThemes start with the usual one. TestThemesCanBeRead holds each to a contrast that everyone can read.
var colorThemes = []colorTheme{
	{"", "Selenote", green, greenDark},
	{"paper", later("Paper"),
		shades{0xfbf5e9, 0xf4ecdb, 0xebe0ca, 0x3b3226, 0x6b5d4a, 0x8a4b16, 0x774012, 0x63350f, 0xffffff},
		shades{0x211d18, 0x2a251f, 0x342e27, 0xe8dfd0, 0xada08d, 0xe0a060, 0xebb077, 0xc98b4d, 0x2a1a08}},
	{"ocean", later("Ocean"),
		shades{0xffffff, 0xf4f7fa, 0xe9eef4, 0x1d2733, 0x56636f, 0x0b66b8, 0x09589f, 0x074a86, 0xffffff},
		shades{0x161c24, 0x1d252f, 0x27313d, 0xe1e8ef, 0x9aa8b6, 0x5fb0f2, 0x7bbff5, 0x4a9bdc, 0x0a1c2c}},
	{"violet", later("Violet"),
		shades{0xffffff, 0xf8f6fb, 0xefebf5, 0x262030, 0x625a6e, 0x7440b5, 0x6536a0, 0x562d8a, 0xffffff},
		shades{0x1c1923, 0x25212e, 0x302b3b, 0xe6e2ec, 0xa79fb4, 0xb794f0, 0xc5a8f4, 0xa27edd, 0x1e1230}},
	{"rose", later("Rose"),
		shades{0xffffff, 0xfbf6f8, 0xf4ebef, 0x2b1f24, 0x6c5a61, 0xb3265c, 0x9c204f, 0x851a43, 0xffffff},
		shades{0x1f1a1c, 0x282124, 0x342b2f, 0xece3e6, 0xb3a1a8, 0xf08bb0, 0xf4a1bf, 0xdc769b, 0x2e0d1a}},
	{"black", later("Black"), green,
		shades{0x000000, 0x0d0d0d, 0x1c1c1c, 0xe8e8e8, 0xa3a3a3, 0x34b56a, 0x46c27a, 0x2a9c5a, 0x0d1f14}},
}

// The usual colors are neutral grays with a green accent. White is too faint on the green of the dark ones.
var (
	green     = shades{0xffffff, 0xf7f7f7, 0xefefef, 0x212121, 0x5f5f5f, 0x008037, 0x00702f, 0x005f28, 0xffffff}
	greenDark = shades{0x1c1c1c, 0x242424, 0x2c2c2c, 0xe4e4e4, 0xa0a0a0, 0x34b56a, 0x46c27a, 0x2a9c5a, 0x0d1f14}
)

func themeChoices() (out []choice[string]) {
	for _, t := range colorThemes {
		out = append(out, choice[string]{t.name, t.label})
	}
	return out
}

func themeNamed(name string) colorTheme {
	for _, t := range colorThemes {
		if t.name == name {
			return t
		}
	}
	return colorThemes[0]
}

// zooms are the sizes of all text, in percent of what Windows says.
var zooms = []choice[int]{{80, "80%"}, {90, "90%"}, {0, "100%"}, {110, "110%"}, {120, "120%"}, {135, "135%"}}

const (
	keyLarger  = "mod+="
	keySmaller = "mod+-"
	keyUsual   = "mod+0"
)

// zoomBy makes all text larger or smaller by a step.
func (s *state) zoomBy(step int) {
	at := s.prefs.GetUntracked().Zoom
	for i, z := range zooms {
		if z.value == at {
			to := min(max(i+step, 0), len(zooms)-1)
			s.prefer(func(p *prefs) { p.Zoom = zooms[to].value })
			return
		}
	}
}

func (s *state) zoomBack() { s.prefer(func(p *prefs) { p.Zoom = 0 }) }

// followLooks has the app show the theme and the size of text that the preferences say.
func (s *state) followLooks() {
	app := s.app
	name := core.NewMemo(app, func() string { return s.prefs.Get().Theme })
	app.Effect(func() {
		to := theme(themeNamed(name.Get()))
		app.Untrack(func() { app.SetTheme(to) })
	})
	zoom := core.NewMemo(app, func() float32 {
		z := s.prefs.Get().Zoom
		if z == 0 {
			return 0 // what Windows says
		}
		return float32(math.Round(float64(z)*float64(app.Env().SystemFontScale()))) / 100
	})
	app.Effect(func() {
		to := zoom.Get()
		app.Untrack(func() { app.SetFontScale(to) })
	})
}
