package notedoc

import (
	"testing"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// open is an editor with a document in HTML, the caret at its end.
func open(t *testing.T, html string) *richeditor.Session {
	t.Helper()
	s, err := richeditor.NewSession(richeditor.SessionConfig{Extensions: Extensions(Options{}), HTML: html})
	if err != nil {
		t.Fatal(err)
	}
	s.Dispatch(s.State().Tr().SetSelection(richeditor.SelectionAtEnd(s.State().Doc)))
	return s
}

// typeIn types as a user does: a character at a time, a line break as Enter.
func typeIn(s *richeditor.Session, text string) {
	for _, r := range text {
		switch r {
		case '\n':
			s.HandleKey("Enter")
		case '\t':
			s.HandleKey("Tab")
		default:
			s.TypeText(string(r), nil)
		}
	}
}

// pick selects from the first place of one text to the end of another.
func pick(t *testing.T, s *richeditor.Session, from, to string) {
	t.Helper()
	find := func(text string) int {
		at := -1
		s.State().Doc.Descendants(func(n *richeditor.Node, pos int, _ *richeditor.Node, _ int) bool {
			if n.IsTextblock() && at < 0 {
				content := n.TextContent()
				for i := range content {
					if len(content)-i >= len(text) && content[i:i+len(text)] == text {
						at = pos + 1 + width(content[:i])
						break
					}
				}
			}
			return true
		})
		if at < 0 {
			t.Fatalf("no %q in %s", text, s.HTML())
		}
		return at
	}
	a, b := find(from), find(to)+width(to)
	s.Dispatch(s.State().Tr().SetSelection(richeditor.TextSelectionAt(s.State().Doc, a, b)))
}

func want(t *testing.T, what, got, expected string) {
	t.Helper()
	if got != expected {
		t.Errorf("%s:\n got %s\nwant %s", what, got, expected)
	}
}
