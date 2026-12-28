package main

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

// theme is neutral grays with a green accent.
func theme() *core.Theme {
	t := core.DefaultTheme()
	t.Radius = 6
	t.Light.Background, t.Light.Surface = core.RGB(0xffffff), core.RGB(0xf7f7f7)
	t.Light.Text, t.Light.TextMuted = core.RGB(0x212121), core.RGB(0x5f5f5f)
	t.Light.Accent, t.Light.AccentHover, t.Light.AccentPressed = core.RGB(0x008037), core.RGB(0x00702f), core.RGB(0x005f28)
	t.Light.Selection, t.Light.Focus = core.RGBA(0x008037, 0.2), core.RGBA(0x008037, 0.55)
	t.Light.SetColor("accentFill", core.RGB(0x008037))
	t.Light.SetColor("info", core.RGB(0x008037)) // the keyboard's cursor
	t.Light.SetColor("inset", core.RGB(0xefefef))

	t.Dark.Background, t.Dark.Surface = core.RGB(0x1c1c1c), core.RGB(0x242424)
	t.Dark.Text, t.Dark.TextMuted = core.RGB(0xe4e4e4), core.RGB(0xa0a0a0)
	t.Dark.Accent, t.Dark.AccentHover, t.Dark.AccentPressed = core.RGB(0x34b56a), core.RGB(0x46c27a), core.RGB(0x2a9c5a)
	t.Dark.Selection, t.Dark.Focus = core.RGBA(0x34b56a, 0.25), core.RGBA(0x34b56a, 0.8)
	t.Dark.AccentText = core.RGB(0x0d1f14) // white is too faint on this green
	t.Dark.SetColor("accentFill", core.RGB(0x34b56a))
	t.Dark.SetColor("info", core.RGB(0x34b56a))
	t.Dark.SetColor("inset", core.RGB(0x2c2c2c))
	return t
}

const appearanceKey = "appearance"

// looks are the appearances the theme button goes through.
var looks = []struct {
	name, label string
	mode        core.Appearance
	icon        func() *core.SVG
}{
	{"system", "Theme: same as Windows", core.AppearanceSystem, lucide.SunMoon},
	{"light", "Theme: light", core.AppearanceLight, lucide.Sun},
	{"dark", "Theme: dark", core.AppearanceDark, lucide.Moon},
}

// look is the index of the appearance the user chose. It follows a change.
func look(cx *core.Scope) int {
	name, _ := cx.Storage().GetItem(appearanceKey)
	for i, l := range looks {
		if l.name == name {
			return i
		}
	}
	return 0
}

func nextLook(cx *core.Scope) {
	next := looks[(look(cx)+1)%len(looks)]
	if cx.Storage().SetItem(appearanceKey, next.name) == nil {
		cx.SetAppearance(next.mode)
	}
}
