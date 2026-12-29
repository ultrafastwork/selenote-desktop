package notedoc

import (
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// Family is a way text can look, of which a piece of text has one or none.
type Family string

const (
	Ink  Family = "color"
	Font Family = "font"
	Size Family = "size"
)

// Styles are the looks of each family. Each is a mark named after both, as "color-red": the editor styles marks by their names. A version that does not know one refuses to show the note and so never drops it.
var Styles = map[Family][]string{
	Ink:  {"red", "orange", "yellow", "green", "blue", "purple", "gray"},
	Font: {"sans", "serif", "mono"},
	Size: {"small", "large", "larger", "huge"},
}

// Inks are the colors of text by their names, as 0xRRGGBB. Each can be read on the page and on highlighted text.
var Inks = map[string]struct{ Light, Dark uint32 }{
	"red":    {0xb3261e, 0xfcaaa5},
	"orange": {0x964200, 0xf7b885},
	"yellow": {0x735c00, 0xecd06a},
	"green":  {0x1c6b2f, 0x8fd69a},
	"blue":   {0x1a56b0, 0xa6cbfb},
	"purple": {0x7a3fb8, 0xdabcf9},
	"gray":   {0x5f6368, 0xc2c2c2},
}

// Scales are the sizes as parts of the size of plain text, so that they follow it.
var Scales = map[string]float64{"small": 0.85, "large": 1.25, "larger": 1.6, "huge": 2.1}

// MarkName is the document's name for a look.
func MarkName(f Family, name string) string { return string(f) + "-" + name }

// marksOf are the types of a family's marks.
func marksOf(s *richeditor.Schema, f Family) (out []*richeditor.MarkType) {
	for _, name := range Styles[f] {
		out = append(out, s.Marks[MarkName(f, name)])
	}
	return out
}

// looks are the marks for color, font and size. Sizes and fonts rank before the kit's marks, which keep raised text small, and colors after them, which lets them color a link.
func looks() []richeditor.Extension {
	specs := func(families ...Family) (out []richeditor.MarkSpec) {
		for _, f := range families {
			var all []string
			for _, name := range Styles[f] {
				all = append(all, MarkName(f, name))
			}
			for _, name := range all {
				out = append(out, richeditor.MarkSpec{Name: name, Excludes: strings.Join(all, " ")})
			}
		}
		return out
	}
	return []richeditor.Extension{
		{Name: "selenoteSizes", Priority: richeditor.DefaultPriority + 1, Marks: specs(Size, Font)},
		{Name: "selenoteColors", Priority: richeditor.DefaultPriority - 1, Marks: specs(Ink)},
	}
}

// SetStyle gives the selected text, or what is typed next, a look, or the usual one for "". It cannot in code, which holds no marks.
func SetStyle(f Family, name string) command {
	return func(s *state, dispatch func(*transaction)) bool {
		if !canStyle(s) {
			return false
		}
		if dispatch == nil {
			return true
		}
		tr := s.Tr()
		for _, t := range marksOf(s.Schema, f) {
			if s.Selection.Empty() {
				tr.RemoveStoredMark(t)
				continue
			}
			for _, r := range s.Selection.Ranges() {
				tr.RemoveMark(r.From.Pos, r.To.Pos, nil, t)
			}
		}
		if t := s.Schema.Marks[MarkName(f, name)]; t != nil {
			if s.Selection.Empty() {
				tr.AddStoredMark(t.Create(nil))
			} else {
				for _, r := range s.Selection.Ranges() {
					tr.AddMark(r.From.Pos, r.To.Pos, t.Create(nil))
				}
			}
		}
		dispatch(tr)
		return true
	}
}

func canStyle(s *state) bool {
	if s.Selection.Empty() {
		n := s.Selection.FromPos().Parent()
		return n.IsTextblock() && !n.Type.Spec.Code && !marksHere(s)["code"]
	}
	can := false
	for _, r := range s.Selection.Ranges() {
		s.Doc.NodesBetween(r.From.Pos, r.To.Pos, func(n *richeditor.Node, _ int, parent *richeditor.Node, _ int) bool {
			if n.IsText() && !parent.Type.Spec.Code && !slices.ContainsFunc(n.Marks, func(m *richeditor.Mark) bool { return m.Type.Name == "code" }) {
				can = true
			}
			return !can
		}, 0)
	}
	return can
}

// StyleOf is the look all of the selected text has, "" for the usual one or several.
func StyleOf(s *state, f Family) string {
	for _, name := range Styles[f] {
		if richeditor.IsActive(s, MarkName(f, name), nil) {
			return name
		}
	}
	return ""
}

// ofStyle splits the name of a look's mark.
func ofStyle(mark string) (Family, string, bool) {
	f, name, _ := strings.Cut(mark, "-")
	return Family(f), name, slices.Contains(Styles[Family(f)], name)
}

// Later says that a document holds what versions up to 0.2.1 cannot read.
func Later(doc *richeditor.Node) bool {
	later := false
	doc.Descendants(func(n *richeditor.Node, _ int, _ *richeditor.Node, _ int) bool {
		later = later || slices.Contains(own, n.Type.Name) || slices.ContainsFunc(n.Marks, func(m *richeditor.Mark) bool { _, _, ok := ofStyle(m.Type.Name); return ok })
		return !later
	})
	return later
}

// The characters that stand around text while it passes through an HTML reader or writer that knows no looks. Unicode reserves them for uses like this one.
const (
	lookOpen, lookText, lookEnd = '\uFDD0', '\uFDD1', '\uFDD2'
)

func unwrapped(text string) string {
	return strings.Map(func(r rune) rune {
		if r >= lookOpen && r <= lookEnd {
			return -1
		}
		return r
	}, text)
}

// Wrap puts the names of looks around text. Unwrap finds them.
func Wrap(text string, looks []string) string {
	text = unwrapped(text)
	if len(looks) == 0 || text == "" {
		return text
	}
	return string(lookOpen) + strings.Join(looks, " ") + string(lookText) + text + string(lookEnd)
}

// Piece is text and its looks.
type Piece struct {
	Text  string
	Looks []string
}

// Unwrap splits text at what Wrap wrote.
func Unwrap(text string) (out []Piece) {
	add := func(text string, looks []string) {
		if text != "" {
			out = append(out, Piece{text, looks})
		}
	}
	for {
		before, rest, ok := strings.Cut(text, string(lookOpen))
		if !ok {
			add(unwrapped(text), nil)
			return out
		}
		add(unwrapped(before), nil)
		names, rest, _ := strings.Cut(rest, string(lookText))
		inner, after, _ := strings.Cut(rest, string(lookEnd))
		add(inner, strings.Fields(names))
		text = after
	}
}

// mapNodes is doc with others in place of the nodes that change answers for.
func mapNodes(doc *richeditor.Node, change func(*richeditor.Node) ([]*richeditor.Node, bool)) *richeditor.Node {
	var kids []*richeditor.Node
	for _, c := range doc.Content.Content {
		if others, ok := change(c); ok {
			kids = append(kids, others...)
		} else {
			kids = append(kids, mapNodes(c, change))
		}
	}
	return doc.Copy(richeditor.FragmentFrom(kids...))
}

// WrapLooks writes the looks of a document's text, and the nodes only Selenote has, into the text, for an HTML writer.
func WrapLooks(doc *richeditor.Node) *richeditor.Node {
	schema := doc.Type.Schema
	return mapNodes(doc, func(n *richeditor.Node) ([]*richeditor.Node, bool) {
		if !n.IsText() && !slices.Contains(own, n.Type.Name) {
			return nil, false
		}
		var looks []string
		for _, m := range n.Marks {
			if _, _, ok := ofStyle(m.Type.Name); ok {
				looks = append(looks, m.Type.Name)
			}
		}
		if !n.IsText() {
			attrs := map[string]string{}
			for name := range n.Attrs {
				attrs[name] = n.AttrStr(name)
			}
			text := schema.Text(WrapNode(n.Type.Name, attrs, looks...), n.Marks...)
			if n.IsBlock() {
				text = schema.Nodes["paragraph"].Create(nil, richeditor.FragmentFrom(text), nil)
			}
			return []*richeditor.Node{text}, true
		}
		text := Wrap(n.Text, looks)
		if text == "" {
			return nil, true
		}
		return []*richeditor.Node{schema.Text(text, n.Marks...)}, true
	})
}

// UnwrapLooks makes marks and nodes of what WrapLooks and WrapNode wrote and an HTML reader left in the text.
func UnwrapLooks(doc *richeditor.Node) *richeditor.Node {
	schema := doc.Type.Schema
	return mapNodes(doc, func(n *richeditor.Node) (out []*richeditor.Node, ok bool) {
		if n.Type.Name == "paragraph" && n.ChildCount() == 1 && n.Child(0).IsText() {
			if pieces := Unwrap(n.Child(0).Text); len(pieces) == 1 {
				if kind, attrs, ok := pieces[0].Node(); ok && schema.Nodes[kind].IsBlock() {
					return []*richeditor.Node{schema.Nodes[kind].Create(attrsOf(attrs), nil, nil)}, true
				}
			}
		}
		if !n.IsText() {
			return nil, false
		}
		for _, p := range Unwrap(n.Text) {
			marks := n.Marks
			for _, name := range p.Looks {
				if t := schema.Marks[name]; t != nil {
					marks = t.Create(nil).AddToSet(marks)
				}
			}
			if kind, attrs, ok := p.Node(); ok {
				switch kind { // blocks amid text
				case FormulaBlock:
					kind = Formula
				case Embed:
					title := attrs["title"]
					if title == "" {
						title = attrs["href"]
					}
					out = append(out, schema.Text(title, schema.Marks["link"].Create(richeditor.Attrs{"href": attrs["href"]}).AddToSet(marks)...))
					continue
				}
				out = append(out, schema.Nodes[kind].Create(attrsOf(attrs), nil, marks))
				continue
			}
			out = append(out, schema.Text(p.Text, marks...))
		}
		return out, true
	})
}

func attrsOf(attrs map[string]string) richeditor.Attrs {
	out := richeditor.Attrs{}
	for k, v := range attrs {
		out[k] = v
	}
	return out
}

// NearestInk is the name of the color closest to an RGB color, "" for one that is about black or white: such text is only the text of a light or dark page.
func NearestInk(r, g, b uint8) string {
	x, y, z := float64(r)/255, float64(g)/255, float64(b)/255
	high, low := max(x, y, z), min(x, y, z)
	light, spread := (high+low)/2, high-low
	if spread < 0.12 {
		if light < 0.3 || light > 0.8 {
			return ""
		}
		return "gray"
	}
	if light < 0.08 || light > 0.95 {
		return ""
	}
	var hue float64
	switch high {
	case x:
		hue = math.Mod((y-z)/spread+6, 6)
	case y:
		hue = (z-x)/spread + 2
	default:
		hue = (x-y)/spread + 4
	}
	hue *= 60
	switch {
	case hue < 14 || hue >= 330:
		return "red"
	case hue < 43:
		return "orange"
	case hue < 68:
		return "yellow"
	case hue < 170:
		return "green"
	case hue < 255:
		return "blue"
	}
	return "purple"
}

// NearestSize is the name of the size closest to a scale, "" for that of plain text.
func NearestSize(scale float64) string {
	best, off := "", math.Abs(math.Log(scale))
	for name, s := range Scales {
		if d := math.Abs(math.Log(scale / s)); d < off {
			best, off = name, d
		}
	}
	return best
}
