package main

import (
	"maps"
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
)

// theme is what the app draws with, in the colors chosen.
func theme(of colorTheme) *core.Theme {
	t := core.DefaultTheme()
	t.Radius = 6
	for _, side := range []struct {
		to            *core.Palette
		from          shades
		select_, ring float32
	}{{&t.Light, of.light, 0.2, 0.55}, {&t.Dark, of.dark, 0.25, 0.8}} {
		p, c := side.to, side.from
		p.Background, p.Surface = core.RGB(c.back), core.RGB(c.surface)
		p.Text, p.TextMuted = core.RGB(c.text), core.RGB(c.muted)
		p.Accent, p.AccentHover, p.AccentPressed, p.AccentText = core.RGB(c.accent), core.RGB(c.hover), core.RGB(c.pressed), core.RGB(c.onAccent)
		p.Selection, p.Focus = core.RGBA(c.accent, side.select_), core.RGBA(c.accent, side.ring)
		p.SetColor("accentFill", core.RGB(c.accent))
		p.SetColor("info", core.RGB(c.accent)) // the keyboard's cursor
		p.SetColor("inset", core.RGB(c.inset))
		if of.name == "" {
			continue
		}
		// The rest of the usual ones are gray, which a page of another color makes look brown or green.
		p.SetColor("field", core.RGB(c.back))
		p.SetColor("raised", core.RGB(c.inset))
		p.SetColor("line", core.RGB(blend(c.back, c.text, 0.12)))
		p.SetColor("fieldBorder", core.RGB(blend(c.back, c.text, 0.22)))
	}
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

// blend is a with some of b in it.
func blend(a, b uint32, of float64) (out uint32) {
	for shift := 0; shift < 24; shift += 8 {
		x, y := float64(a>>shift&0xff), float64(b>>shift&0xff)
		out |= uint32(math.Round(x+(y-x)*of)) << shift
	}
	return out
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

const appearanceKey = "appearance"

// looks are the appearances to choose from.
var looks = []struct {
	name, label string
	mode        core.Appearance
	icon        func() *core.SVG
}{
	{"system", later("Same as Windows"), core.AppearanceSystem, lucide.SunMoon},
	{"light", later("Light"), core.AppearanceLight, lucide.Sun},
	{"dark", later("Dark"), core.AppearanceDark, lucide.Moon},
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
