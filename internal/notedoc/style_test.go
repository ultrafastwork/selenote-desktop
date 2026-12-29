package notedoc

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// marked is a document's text, each piece with its marks before it.
func marked(doc *richeditor.Node) string {
	var b strings.Builder
	doc.Descendants(func(n *richeditor.Node, _ int, _ *richeditor.Node, _ int) bool {
		if n.IsText() {
			var names []string
			for _, m := range n.Marks {
				names = append(names, m.Type.Name)
			}
			slices.Sort(names)
			b.WriteString("[" + strings.Join(names, " ") + "]" + n.Text)
		}
		return true
	})
	return b.String()
}

func TestStyles(t *testing.T) {
	s := open(t, `<p>one <strong>two</strong> three</p><pre><code>code</code></pre><p>a <code>b</code></p>`)
	is := func(what, expected string) {
		t.Helper()
		want(t, what, marked(s.State().Doc), expected)
	}
	pick(t, s, "one", "two")
	s.Run(SetStyle(Ink, "red"))
	s.Run(SetStyle(Size, "large"))
	is("two looks", "[color-red size-large]one [bold color-red size-large]two[] three[]code[]a [code]b")
	want(t, "the color", StyleOf(s.State(), Ink), "red")
	want(t, "the font", StyleOf(s.State(), Font), "")
	s.Run(SetStyle(Ink, "blue"))
	is("another color", "[color-blue size-large]one [bold color-blue size-large]two[] three[]code[]a [code]b")
	pick(t, s, "two", "three")
	want(t, "the color of half", StyleOf(s.State(), Ink), "")
	s.Run(SetStyle(Ink, ""))
	is("none", "[color-blue size-large]one [bold size-large]two[] three[]code[]a [code]b")
	s.Run(richeditor.Undo)
	pick(t, s, "one", "two")
	s.Run(ClearFormatting)
	is("cleared", "[]one two three[]code[]a [code]b")

	pick(t, s, "code", "code")
	if s.Can(SetStyle(Ink, "red")) {
		t.Error("code can have a color")
	}
	pick(t, s, "one", "b")
	s.Run(SetStyle(Font, "serif"))
	is("over code", "[font-serif]one two three[]code[font-serif]a [code]b")

	// What is typed next, which stays until something else is chosen.
	s = open(t, `<p>a</p>`)
	s.Run(SetStyle(Ink, "green"))
	s.Run(SetStyle(Ink, "red"))
	typeIn(s, "bc")
	s.Run(SetStyle(Ink, ""))
	typeIn(s, "d")
	is("typed", "[]a[color-red]bc[]d")
	schema, err := Schema()
	if err != nil {
		t.Fatal(err)
	}
	if doc, err := richeditor.DocFromJSONString(schema, s.JSON()); err != nil || marked(doc) != marked(s.State().Doc) {
		t.Errorf("read again: %v", err)
	}
	if !Later(s.State().Doc) || Later(open(t, `<p><mark>a</mark></p>`).State().Doc) {
		t.Error("the documents older versions can read are taken for others")
	}
}

// TestWrapped takes looks through HTML that knows none, beside text that has the characters used for it.
func TestWrapped(t *testing.T) {
	s := open(t, "<p>plain \uFDD0<strong>bold</strong> end</p>")
	pick(t, s, "bold", "end")
	s.Run(SetStyle(Ink, "red"))
	s.Run(SetStyle(Font, "mono"))
	html := richeditor.WriteHTML(WrapLooks(s.State().Doc))
	doc, err := richeditor.ParseHTML(s.State().Schema, html)
	if err != nil {
		t.Fatal(err)
	}
	want(t, "through HTML", marked(UnwrapLooks(doc)), "[]plain [bold color-red font-mono]bold[color-red font-mono] end")
	for _, broken := range []string{"\uFDD0", "a\uFDD2b", "\uFDD0x\uFDD1", "\uFDD0color-red\uFDD1open"} {
		for _, p := range Unwrap(broken) {
			if p.Text == "" || strings.ContainsAny(p.Text, "\uFDD0\uFDD1\uFDD2") {
				t.Errorf("%q gives %q", broken, p.Text)
			}
		}
	}
}

func TestNearest(t *testing.T) {
	for _, c := range []struct {
		r, g, b uint8
		want    string
	}{{255, 0, 0, "red"}, {220, 20, 60, "red"}, {255, 165, 0, "orange"}, {255, 220, 0, "yellow"}, {0, 128, 0, "green"}, {0, 160, 200, "blue"}, {0, 0, 128, "blue"}, {128, 0, 128, "purple"}, {128, 128, 128, "gray"}, {0, 0, 0, ""}, {33, 33, 33, ""}, {255, 255, 255, ""}, {250, 250, 245, ""}} {
		want(t, "color", NearestInk(c.r, c.g, c.b), c.want)
	}
	for scale, name := range map[float64]string{1: "", 1.05: "", 0.5: "small", 0.75: "small", 1.25: "large", 1.5: "larger", 2: "huge", 8: "huge"} {
		want(t, "size", NearestSize(scale), name)
	}
}

// TestInksCanBeRead holds the colors to the contrast that WCAG asks of text, on the page, in a quote or table head, and on highlighted text.
func TestInksCanBeRead(t *testing.T) {
	light := func(c uint32) float64 {
		part := func(shift uint) float64 {
			x := float64(c>>shift&255) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*part(16) + 0.7152*part(8) + 0.0722*part(0)
	}
	contrast := func(a, b uint32) float64 {
		x, y := light(a), light(b)
		return (max(x, y) + 0.05) / (min(x, y) + 0.05)
	}
	for _, name := range Styles[Ink] {
		c, ok := Inks[name]
		if !ok {
			t.Fatalf("%s has no color", name)
		}
		// The theme's background, inset and highlight.
		for _, under := range []uint32{0xffffff, 0xefefef, 0xffe98a} {
			if r := contrast(c.Light, under); r < 4.5 {
				t.Errorf("light %s on %06x has a contrast of %.2f", name, under, r)
			}
		}
		for _, under := range []uint32{0x1c1c1c, 0x2c2c2c, 0x5c4d12} {
			if r := contrast(c.Dark, under); r < 4.5 {
				t.Errorf("dark %s on %06x has a contrast of %.2f", name, under, r)
			}
		}
	}
}
