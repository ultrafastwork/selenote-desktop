package main

import (
	"maps"
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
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
	for name, colors := range pageColors {
		t.Light.SetColor(name, colors.light)
		t.Dark.SetColor(name, colors.dark)
	}
	for name, c := range notedoc.Inks {
		t.Light.SetColor(notedoc.MarkName(notedoc.Ink, name), core.RGB(c.Light))
		t.Dark.SetColor(notedoc.MarkName(notedoc.Ink, name), core.RGB(c.Dark))
	}
	return t
}

// pageColors are the colors only a note's text has. Those of code are named after notedoc.CodeColors.
var pageColors = map[string]struct{ light, dark core.Color }{
	"highlight":    {core.RGB(0xffe98a), core.RGB(0x5c4d12)},
	"found":        {core.RGB(0xffd3b0), core.RGB(0x6e3f1a)},
	"found-at":     {core.RGB(0xffa25c), core.RGB(0xa8591c)},
	"code-comment": {core.RGB(0x5f6368), core.RGB(0x9a9a9a)},
	"code-keyword": {core.RGB(0x8a2da5), core.RGB(0xd49bea)},
	"code-string":  {core.RGB(0x1c6b2f), core.RGB(0x8fce93)},
	"code-number":  {core.RGB(0x9a4600), core.RGB(0xf0b27a)},
	"code-name":    {core.RGB(0x1a56b0), core.RGB(0x8ab8f5)},
	"code-type":    {core.RGB(0x00636e), core.RGB(0x74cbd4)},
	"code-removed": {core.RGB(0xb3261e), core.RGB(0xf2938c)},
}

// plainMarks set highlighted text apart from selected text, which is green, and move raised and lowered text off the line.
var plainMarks = map[string]core.Style{
	"highlight":   {Background: core.ThemeColor("highlight")},
	"superscript": {VerticalAlign: core.VerticalAlignSuper},
	"subscript":   {VerticalAlign: core.VerticalAlignSub},
}

// families are the fonts to choose from, by their names in the preferences and in notes. The usual one, sans, is that of the app.
var families = map[string]string{"sans": "Segoe UI", "serif": "Georgia", "mono": core.FontMonospace}

// noteMarks are the looks of text in a note whose plain text looks like base.
func noteMarks(base core.Style) map[string]core.Style {
	marks := maps.Clone(plainMarks)
	for _, name := range notedoc.Styles[notedoc.Ink] {
		mark := notedoc.MarkName(notedoc.Ink, name)
		marks[mark] = core.Style{Color: core.ThemeColor(mark)}
	}
	for _, name := range notedoc.Styles[notedoc.Font] {
		marks[notedoc.MarkName(notedoc.Font, name)] = core.Style{FontFamily: families[name]}
	}
	for name, scale := range notedoc.Scales {
		size := core.Points(math.Round(float64(base.FontSize) * scale))
		st := core.Style{FontSize: size}
		if line := core.Points(math.Round(float64(size) * 1.3)); line > base.LineHeight {
			st.LineHeight = line
		}
		marks[notedoc.MarkName(notedoc.Size, name)] = st
	}
	return marks
}

// swatches are the note colors, by their names in vault.Colors.
var swatches = map[string]core.Color{
	"red": core.RGB(0xf44336), "orange": core.RGB(0xff9800), "yellow": core.RGB(0xf2c200), "green": core.RGB(0x4caf50),
	"blue": core.RGB(0x2196f3), "purple": core.RGB(0x9060d8), "gray": core.RGB(0x9e9e9e),
}

func dot(color func() string, size core.Points) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size / 2, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style {
		return core.Style{Background: swatches[color()]}
	}}
}

const appearanceKey = "appearance"

// looks are the appearances to choose from.
var looks = []struct {
	name, label string
	mode        core.Appearance
	icon        func() *core.SVG
}{
	{"system", "Same as Windows", core.AppearanceSystem, lucide.SunMoon},
	{"light", "Light", core.AppearanceLight, lucide.Sun},
	{"dark", "Dark", core.AppearanceDark, lucide.Moon},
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

func setLook(cx *core.Scope, i int) {
	next := looks[i]
	if cx.Storage().SetItem(appearanceKey, next.name) == nil {
		cx.SetAppearance(next.mode)
	}
}
