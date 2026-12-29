package notedoc

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// span is the text that is selected, also when all of a note is.
func span(s *state) (*richeditor.TextSelection, bool) {
	sel := s.Selection
	if _, all := sel.(*richeditor.AllSelection); all {
		sel = richeditor.TextSelectionBetween(richeditor.SelectionAtStart(s.Doc).FromPos(), richeditor.SelectionAtEnd(s.Doc).ToPos(), 0)
	}
	text, ok := sel.(*richeditor.TextSelection)
	return text, ok
}

// CanLink says that a link can go where the selection is: not in code, nor across blocks.
func CanLink(s *state) bool {
	sel, ok := span(s)
	if !ok || !sel.FromPos().SameParent(sel.ToPos()) || !sel.FromPos().Parent().IsTextblock() || sel.FromPos().Parent().Type.Spec.Code {
		return false
	}
	if sel.Empty() {
		return !marksHere(s)["code"]
	}
	return !s.Doc.RangeHasMark(sel.From(), sel.To(), s.Schema.Marks["code"])
}

// Linked is a link in the text, or the text that could become one.
type Linked struct {
	From, To   int
	Text, Href string
}

// LinkAt is the link the caret is in or the selection starts in, else the selection.
func LinkAt(s *state) Linked {
	t := s.Schema.Marks["link"]
	sel, ok := span(s)
	if !ok {
		return Linked{}
	}
	out := Linked{From: sel.From(), To: sel.To()}
	r := sel.FromPos()
	if from, to, ok := richeditor.MarkRange(r, t); ok && from <= out.From && to >= out.To {
		out.From, out.To = from, to
		if m := t.IsInSet(s.Doc.Resolve(from).NodeAfter().Marks); m != nil {
			out.Href, _ = m.Attrs["href"].(string)
		}
	}
	out.Text = s.Doc.TextBetween(out.From, out.To, " ", "")
	return out
}

// SetLink writes a link in place of l. An empty text keeps the text there, or shows the address where there is none.
func SetLink(l Linked, text, href string) command { return setLink(l, text, Address(href)) }

// SetNoteLink is SetLink for the address of a note. An empty text keeps the text there, which must be some.
func SetNoteLink(l Linked, text, href string) command {
	if !strings.HasPrefix(href, noteScheme+":") || text == "" && l.Text == "" {
		href = ""
	}
	return setLink(l, text, href)
}

func setLink(l Linked, text, href string) command {
	return func(s *state, dispatch func(*transaction)) bool {
		if href == "" || l.To > s.Doc.Content.Size {
			return false
		}
		if dispatch == nil {
			return true
		}
		t := s.Schema.Marks["link"]
		if text == "" {
			if text = l.Text; text == "" {
				text = href
			}
		}
		tr := s.Tr()
		to := l.To
		if text != l.Text {
			r := s.Doc.Resolve(l.From)
			marks := r.MarksHere()
			if after := r.NodeAfter(); after != nil && l.To > l.From {
				marks = after.Marks
			}
			node := s.Schema.Text(text, marks...)
			tr.ReplaceWith(l.From, l.To, node)
			to = l.From + node.NodeSize()
		}
		tr.RemoveMark(l.From, to, nil, t).AddMark(l.From, to, t.Create(richeditor.Attrs{"href": href}))
		tr.SetSelection(richeditor.TextSelectionAt(tr.Doc, to, to))
		dispatch(tr.RemoveStoredMark(t).ScrollIntoView())
		return true
	}
}

// RemoveLink makes a link plain text.
func RemoveLink(l Linked) command {
	return func(s *state, dispatch func(*transaction)) bool {
		if l.Href == "" || l.To > s.Doc.Content.Size {
			return false
		}
		if dispatch != nil {
			tr := s.Tr()
			tr.RemoveMark(l.From, l.To, nil, s.Schema.Marks["link"])
			dispatch(tr)
		}
		return true
	}
}

// ClearFormatting makes the selected text plain and its blocks start at the left. Links stay: they are content.
func ClearFormatting(s *state, dispatch func(*transaction)) bool {
	tr := s.Tr()
	if s.Selection.Empty() {
		for name, t := range s.Schema.Marks {
			if name != "link" {
				tr.RemoveStoredMark(t)
			}
		}
	}
	for _, rng := range s.Selection.Ranges() {
		for name, t := range s.Schema.Marks {
			if name != "link" && rng.From.Pos < rng.To.Pos {
				tr.RemoveMark(rng.From.Pos, rng.To.Pos, nil, t)
			}
		}
		s.Doc.NodesBetween(rng.From.Pos, rng.To.Pos, func(n *richeditor.Node, pos int, _ *richeditor.Node, _ int) bool {
			if n.Attrs["textAlign"] != nil {
				tr.SetNodeAttribute(pos, "textAlign", nil)
			}
			return true
		}, 0)
	}
	if dispatch != nil {
		dispatch(tr)
	}
	return true
}
