package notedoc

import (
	"testing"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

const x2 = `<span data-type="formula" data-id="">$x^2$</span>`

// shape is a note as HTML, with its formulas on lines of their own as [tex].
func shape(s *richeditor.Session) string {
	out := ""
	for _, n := range s.State().Doc.Content.Content {
		if n.Type.Name == FormulaBlock {
			out += "[" + n.AttrStr("tex") + "]"
			continue
		}
		out += richeditor.WriteHTML(s.State().Schema.Nodes["doc"].Create(nil, richeditor.FragmentFrom(n), nil))
	}
	return out
}

func TestFormula(t *testing.T) {
	for _, c := range []struct {
		name, html, pick, tex string
		block                 bool
		want                  string
	}{
		{"typed in", `<p>a</p>`, "", "x^2", false, `<p>a` + x2 + `</p>`},
		{"from the text", `<p>a x b</p>`, "x", "x^2", false, `<p>a ` + x2 + ` b</p>`},
		{"empty line", `<p></p>`, "", "x^2", true, `[x^2]<p></p>`},
		{"after a line", `<p>a</p><p>b</p>`, "b", "y", true, `<p>a</p>[y]<p></p>`},
		{"out of a line", `<p>a x b</p>`, "x", "y", true, `<p>a </p>[y]<p> b</p>`},
		{"in a list", `<ul><li><p>a</p></li></ul><p></p>`, "a", "x^2", false, `<ul><li><p>` + x2 + `</p></li></ul><p></p>`},
	} {
		s := open(t, c.html)
		if c.pick != "" {
			pick(t, s, c.pick, c.pick)
		}
		p := FormulaAt(s.State())
		want(t, c.name+": starts as", p.TeX, c.pick)
		if !s.Run(SetFormula(p, c.tex, c.block)) {
			t.Errorf("%s did nothing", c.name)
		}
		want(t, c.name, shape(s), c.want)
		if s.Run(SetFormula(Placed{From: p.From, To: p.To, text: "other"}, "z", false)) {
			t.Error(c.name, "was written over something else")
		}
		s.Run(richeditor.Undo)
		want(t, c.name+": undone", shape(s), c.html)
	}
}

func TestEditFormula(t *testing.T) {
	s := open(t, `<p>a</p>`)
	s.Run(SetFormula(FormulaAt(s.State()), "x", false))
	selected := func() Placed {
		t.Helper()
		at := -1
		s.State().Doc.Descendants(func(n *richeditor.Node, pos int, _ *richeditor.Node, _ int) bool {
			if isFormula(n) {
				at = pos
			}
			return true
		})
		s.Dispatch(s.State().Tr().SetSelection(richeditor.NodeSelectionAt(s.State().Doc, at)))
		p := FormulaAt(s.State())
		if !p.Exists || !CanFormula(s.State()) {
			t.Fatal("a selected formula is not found")
		}
		return p
	}
	p := selected()
	s.Run(SetFormula(p, "x^2", false))
	want(t, "changed", shape(s), `<p>a`+x2+`</p>`)
	if s.Run(SetFormula(p, "y", false)) || s.Run(RemoveFormula(p)) || s.Run(SetFormula(selected(), " ", false)) {
		t.Error("a formula that is another by now was changed")
	}
	s.Run(SetFormula(selected(), "x^2", true))
	want(t, "on its own line", shape(s), `<p>a</p>[x^2]<p></p>`)
	want(t, "as text", richeditor.PlainText(s.State().Doc), "a\n\n$$x^2$$\n\n")
	if !Later(s.State().Doc) {
		t.Error("earlier versions are said to know formulas")
	}
	s.Run(SetFormula(selected(), "x^2", false))
	want(t, "in the text", shape(s), `<p>a</p><p>`+x2+`</p><p></p>`)
	s.Run(RemoveFormula(selected()))
	want(t, "removed", shape(s), `<p>a</p><p></p><p></p>`)
}

func TestTypeFormula(t *testing.T) {
	for typed, expected := range map[string]string{
		"a $x^2$ b":        `<p>a ` + x2 + ` b</p>`,
		"($x^2$)":          `<p>(` + x2 + `)</p>`,
		"$$x^2$$":          `[x^2]<p></p>`,
		"$$ x^2 $$y":       `<p>$$ x^2 $$y</p>`,
		"$5 or 10$ x":      `<p>$5 or 10$ x</p>`,
		"from $5-$10":      `<p>from $5-$10</p>`,
		"$HOME/$USER":      `<p>$HOME/$USER</p>`,
		"US$5, US$6":       `<p>US$5, US$6</p>`,
		"costs $5 and $ x": `<p>costs $5 and $ x</p>`,
		"see $$x$$":        `<p>see $$x$$</p>`,
		"$$ x":             `<p>$$ x</p>`,
	} {
		s := open(t, "")
		typeIn(s, typed)
		want(t, typed, shape(s), expected)
	}
	s := open(t, "")
	typeIn(s, "$x^2$")
	s.HandleKey("Backspace")
	want(t, "taken back", shape(s), `<p>$x^2$</p>`)

	var asked *Placed
	s, err := richeditor.NewSession(richeditor.SessionConfig{Extensions: Extensions(Options{EditFormula: func(p Placed) { asked = &p }})})
	if err != nil {
		t.Fatal(err)
	}
	typeIn(s, "$$\n")
	if asked == nil || !asked.Block || shape(s) != `<p>$$</p>` {
		t.Fatalf("Enter after $$ asked for %+v and left %s", asked, shape(s))
	}
	s.Run(SetFormula(*asked, "x^2", true))
	want(t, "asked for", shape(s), `[x^2]<p></p>`)
}

// TestFormulasTravel takes formulas through HTML that does not know them, with characters that mean something there.
func TestFormulasTravel(t *testing.T) {
	const tex = "a < b & c % note\n\\text{ü  +}"
	s := open(t, `<p><strong>so </strong></p>`)
	s.Run(SetFormula(FormulaAt(s.State()), tex, false))
	typeIn(s, " and")
	s.Run(SetFormula(FormulaAt(s.State()), tex, true))
	doc, err := richeditor.ParseHTML(s.State().Schema, richeditor.WriteHTML(WrapLooks(s.State().Doc)))
	if err != nil {
		t.Fatal(err)
	}
	back := UnwrapLooks(doc)
	if !back.Eq(s.State().Doc) {
		t.Errorf("came back as %s", richeditor.WriteHTML(back))
	}
	if err := back.Check(); err != nil {
		t.Error(err)
	}
}

// TestFormulaKeepsLook types on in the same look before, in and after a formula.
func TestFormulaKeepsLook(t *testing.T) {
	for _, dialog := range []bool{false, true} {
		s := open(t, `<p></p>`)
		s.Run(SetStyle(Ink, "red"))
		s.Run(SetStyle(Size, "large"))
		if dialog {
			s.Run(SetFormula(FormulaAt(s.State()), "x^2", false))
		} else {
			for _, r := range "a $x^2$" {
				s.TypeText(string(r), nil)
			}
		}
		s.TypeText(" more", nil)
		formulas := 0
		s.State().Doc.Descendants(func(n *richeditor.Node, _ int, _ *richeditor.Node, _ int) bool {
			if isFormula(n) {
				formulas++
			}
			if n.IsInline() && len(n.Marks) != 2 {
				t.Errorf("dialog %v: %s has %d looks", dialog, n.Type.Name, len(n.Marks))
			}
			return true
		})
		if formulas != 1 {
			t.Errorf("dialog %v: %d formulas", dialog, formulas)
		}
	}
}
