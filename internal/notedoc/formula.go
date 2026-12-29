package notedoc

import (
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// The document's names for a formula in the text and for one on a line of its own. Both keep their TeX in the attribute "tex".
const (
	Formula      = "formula"
	FormulaBlock = "formulaBlock"
)

// own are the types of node that only Selenote has, all of them from after version 0.2.1.
var own = []string{Formula, FormulaBlock, Embed}

// formulas are the types for formulas. As text, a formula is its TeX between dollar signs.
func formulas() richeditor.Extension {
	tex := []richeditor.AttrSpec{{Name: "tex", HasDefault: true, Default: ""}}
	return richeditor.Extension{Name: "selenoteFormulas", Nodes: []richeditor.NodeSpec{
		{Name: Formula, Inline: true, Group: "inline", Atom: true, Attrs: tex, LeafText: func(n *richeditor.Node) string { return "$" + n.AttrStr("tex") + "$" }},
		{Name: FormulaBlock, Group: "block", Atom: true, Attrs: tex, LeafText: func(n *richeditor.Node) string { return "$$" + n.AttrStr("tex") + "$$" }},
	}}
}

// Placed is a formula in a note, or the place for a new one.
type Placed struct {
	From, To int
	TeX      string
	// Block says that it has a line of its own.
	Block bool
	// Exists says that it is in the note already.
	Exists bool
	// text is what the note has there, to see that it did not change meanwhile.
	text string
}

func isFormula(n *richeditor.Node) bool {
	return n != nil && (n.Type.Name == Formula || n.Type.Name == FormulaBlock)
}

// CanFormula says that a formula can go where the selection is, or is selected.
func CanFormula(s *state) bool {
	if sel, ok := s.Selection.(*richeditor.NodeSelection); ok {
		return isFormula(sel.Node)
	}
	return CanLink(s)
}

// FormulaAt is the selected formula, else the place for a new one, which starts as the selected text.
func FormulaAt(s *state) Placed {
	if sel, ok := s.Selection.(*richeditor.NodeSelection); ok {
		if !isFormula(sel.Node) {
			return Placed{}
		}
		return FormulaOn(s, sel.From())
	}
	sel, ok := span(s)
	if !ok {
		return Placed{}
	}
	out := Placed{From: sel.From(), To: sel.To()}
	plain := true
	s.Doc.NodesBetween(out.From, out.To, func(n *richeditor.Node, _ int, _ *richeditor.Node, _ int) bool {
		plain = plain && (n.IsText() || !n.IsLeaf())
		return true
	}, 0)
	if !plain { // a picture or another formula stays
		out.From = out.To
	}
	out.text = s.Doc.TextBetween(out.From, out.To, " ", "")
	out.TeX = strings.TrimSpace(out.text)
	parent := sel.FromPos().Parent()
	out.Block = parent.Type.Name == "paragraph" && out.To-out.From == parent.Content.Size
	return out
}

// FormulaOn is the formula at a position.
func FormulaOn(s *state, pos int) Placed {
	n := s.Doc.NodeAt(pos)
	if !isFormula(n) {
		return Placed{}
	}
	tex := n.AttrStr("tex")
	return Placed{From: pos, To: pos + n.NodeSize(), TeX: tex, Block: n.Type.Name == FormulaBlock, Exists: true, text: tex}
}

// still says that what p was made from is where it was.
func (p Placed) still(s *state) bool {
	if p.To > s.Doc.Content.Size || p.From > p.To {
		return false
	}
	if p.Exists {
		n := s.Doc.NodeAt(p.From)
		return isFormula(n) && n.AttrStr("tex") == p.text && (n.Type.Name == FormulaBlock) == p.Block
	}
	from := s.Doc.Resolve(p.From)
	return from.Parent().IsTextblock() && from.SameParent(s.Doc.Resolve(p.To)) && s.Doc.TextBetween(p.From, p.To, " ", "") == p.text
}

// SetFormula writes a formula in place of p, on a line of its own with block. The caret goes after it.
func SetFormula(p Placed, tex string, block bool) command {
	return func(s *state, dispatch func(*transaction)) bool {
		if tex = strings.TrimSpace(tex); tex == "" || !p.still(s) {
			return false
		}
		attrs := richeditor.Attrs{"tex": tex}
		inline := func() *richeditor.Node { return s.Schema.Nodes[Formula].Create(attrs, nil, lookAt(s, p)) }
		switch {
		case p.Exists && block == p.Block:
			if dispatch != nil {
				tr := s.Tr()
				tr.SetNodeAttribute(p.From, "tex", tex)
				dispatch(tr.SetSelection(richeditor.SelectionNear(tr.Doc.Resolve(p.To), 1)).ScrollIntoView())
			}
			return true
		case block:
			return richeditorChain(clearPlace(p), insertAlone(s.Schema.Nodes[FormulaBlock].Create(attrs, nil, nil)))(s, dispatch)
		case p.Exists: // from a line of its own into the text
			if dispatch != nil {
				tr := s.Tr().ReplaceWith(p.From, p.To, s.Schema.Nodes["paragraph"].Create(nil, richeditor.FragmentFrom(inline()), nil))
				dispatch(tr.SetSelection(richeditor.TextSelectionAt(tr.Doc, p.From+2, p.From+2)).ScrollIntoView())
			}
			return true
		}
		if dispatch != nil {
			tr := s.Tr().ReplaceWith(p.From, p.To, inline())
			if tr.Err != nil {
				return false
			}
			dispatch(tr.SetSelection(richeditor.TextSelectionAt(tr.Doc, p.From+1, p.From+1)).ScrollIntoView())
		}
		return true
	}
}

// lookAt is the look of the text that a formula at p is in. The formula gets it, and so does what is typed after it.
func lookAt(s *state, p Placed) []*richeditor.Mark {
	if n := s.Doc.NodeAt(p.From); p.To > p.From && n != nil {
		return n.Marks
	}
	if s.StoredMarks != nil {
		return s.StoredMarks
	}
	return s.Doc.Resolve(p.From).MarksHere()
}

// clearPlace takes away what p has in the text and leaves the caret at the end of what came before, with what followed in a block of its own.
func clearPlace(p Placed) command {
	return func(s *state, dispatch func(*transaction)) bool {
		if dispatch == nil {
			return true
		}
		tr := s.Tr()
		tr.Delete(p.From, p.To)
		at := tr.Doc.Resolve(p.From)
		if at.ParentOffset > 0 && at.ParentOffset < at.Parent().Content.Size && at.Parent().Type.Name == "paragraph" {
			tr.Split(p.From, 1, nil)
		}
		dispatch(tr.SetSelection(richeditor.TextSelectionAt(tr.Doc, p.From, p.From)))
		return true
	}
}

// insertAlone puts a block that holds no text where the caret is, and an empty line after it when nothing follows.
func insertAlone(n *richeditor.Node) command {
	return func(s *state, dispatch func(*transaction)) bool {
		nodes := []*richeditor.Node{n}
		if r := s.Selection.ToPos(); r.Depth == 0 || r.IndexAfter(r.Depth-1) >= r.Node(r.Depth-1).ChildCount() {
			nodes = append(nodes, s.Schema.Nodes["paragraph"].Create(nil, nil, nil))
		}
		return insertBlocks(s, dispatch, 1, nodes...)
	}
}

// RemoveFormula takes a formula out of the note.
func RemoveFormula(p Placed) command {
	return func(s *state, dispatch func(*transaction)) bool {
		if !p.Exists || !p.still(s) {
			return false
		}
		if dispatch != nil {
			tr := s.Tr()
			if p.Block {
				tr.ReplaceWith(p.From, p.To, s.Schema.Nodes["paragraph"].Create(nil, nil, nil))
				tr.SetSelection(richeditor.TextSelectionAt(tr.Doc, p.From+1, p.From+1))
			} else {
				tr.Delete(p.From, p.To)
				tr.SetSelection(richeditor.TextSelectionAt(tr.Doc, p.From, p.From))
			}
			dispatch(tr.ScrollIntoView())
		}
		return true
	}
}

// formulaRule makes $x^2$ a formula, and $$x^2$$ one on a line of its own when it is all of a paragraph. Prices and the like stay text.
func formulaRule(before string) command {
	inner := strings.TrimRight(before, "$")
	delimiter := before[len(inner):]
	if delimiter != "$" && delimiter != "$$" || inner == "" {
		return nil
	}
	open := opening(inner, delimiter)
	if open < 0 {
		return nil
	}
	tex := inner[open+len(delimiter):]
	last, _ := utf8.DecodeLastRuneInString(tex)
	if tex == "" || unicode.IsSpace(last) || strings.ContainsRune(tex, hidden) || inCode(before[:open]) || inAddress(before[:open]) {
		return nil
	}
	if delimiter == "$$" {
		if open > 0 {
			return nil
		}
		return func(s *state, dispatch func(*transaction)) bool {
			at := s.Selection.FromPos()
			if at.Parent().Type.Name != "paragraph" || at.ParentOffset != at.Parent().Content.Size {
				return false
			}
			start := at.Start(at.Depth)
			return richeditorChain(clearPlace(Placed{From: start, To: at.Pos}), insertAlone(s.Schema.Nodes[FormulaBlock].Create(richeditor.Attrs{"tex": strings.TrimSpace(tex)}, nil, nil)))(s, dispatch)
		}
	}
	if !unicode.IsLetter(last) && !unicode.IsNumber(last) && !strings.ContainsRune(")]}|!'*", last) {
		return nil // as in $5-$10 and $HOME/$USER
	}
	if tex[0] >= '0' && tex[0] <= '9' && strings.Contains(tex, " ") && !strings.ContainsAny(tex, `\^_=+-*/<>`) {
		return nil // $5 or 10$
	}
	return func(s *state, dispatch func(*transaction)) bool {
		at := s.Selection.FromPos()
		start := at.Start(at.Depth) + width(before[:open])
		if dispatch != nil {
			tr := s.Tr().ReplaceWith(start, at.Pos, s.Schema.Nodes[Formula].Create(richeditor.Attrs{"tex": tex}, nil, lookAt(s, Placed{From: start, To: at.Pos})))
			if tr.Err != nil {
				return false
			}
			dispatch(tr.SetSelection(richeditor.TextSelectionAt(tr.Doc, start+1, start+1)))
		}
		return true
	}
}

// WrapNode writes a node of Selenote's own into text, for the way through an HTML reader or writer that does not know it, after the looks it has.
func WrapNode(kind string, attrs map[string]string, looks ...string) string {
	values := url.Values{}
	for k, v := range attrs {
		values.Set(k, v)
	}
	return Wrap(values.Encode(), append(slices.Clone(looks), kind))
}

// Node is what WrapNode wrote, if the piece is that.
func (p Piece) Node() (kind string, attrs map[string]string, ok bool) {
	for _, name := range p.Looks {
		if slices.Contains(own, name) {
			kind = name
		}
	}
	if kind == "" {
		return "", nil, false
	}
	values, err := url.ParseQuery(p.Text)
	if err != nil {
		return "", nil, false
	}
	attrs = map[string]string{}
	for k := range values {
		attrs[k] = values.Get(k)
	}
	return kind, attrs, true
}
