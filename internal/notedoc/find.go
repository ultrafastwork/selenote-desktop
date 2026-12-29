package notedoc

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// The colors of what is found, and of the one the user is at. The app's theme gives them.
const (
	FoundColor   = "found"
	FoundAtColor = "found-at"
)

// Query is what to find in a note, and what to put in its place.
type Query struct {
	Text, Replace string
	// Case tells capitals from small letters, Word finds whole words only, and Regexp reads Text as a regular expression, whose groups Replace names as $1.
	Case, Word, Regexp bool
}

func (q Query) search() richeditor.SearchQuery {
	replace := q.Replace
	if !q.Regexp {
		replace = strings.ReplaceAll(replace, "$", "$$") // a price stays a price
	}
	return richeditor.SearchQuery{Text: q.Text, Replace: replace, CaseSensitive: q.Case, WholeWord: q.Word, Regexp: q.Regexp, Literal: true}
}

// finding marks what is found. The marks are not in the document.
func finding() richeditor.Extension {
	return richeditor.Search(richeditor.SearchOptions{MatchClass: "bg-" + FoundColor, ActiveMatchClass: "bg-" + FoundAtColor})
}

// Mark shows where q is in the note and leaves the selection. An empty query shows nothing.
func Mark(e *richeditor.Session, q Query) {
	e.Dispatch(richeditor.SetSearchState(e.State().Tr(), q.search(), nil))
}

// Find marks q and selects the first place from the start of the selection on, so that the place stays while the user writes more of a word.
func Find(e *richeditor.Session, q Query) {
	Mark(e, q)
	s := e.State()
	found := richeditor.SearchStateOf(s).Matches
	if len(found) == 0 {
		return
	}
	at := max(slices.IndexFunc(found, func(m richeditor.SearchRange) bool { return m.From >= s.Selection.From() }), 0)
	e.Dispatch(s.Tr().SetSelection(richeditor.TextSelectionAt(s.Doc, found[at].From, found[at].To)).ScrollIntoView())
}

// Found is how many places the query is at, and which of them is selected, 0 for none. valid is false for a regular expression that cannot be read.
func Found(s *richeditor.State) (at, of int, valid bool) {
	st := richeditor.SearchStateOf(s)
	if st == nil {
		return 0, 0, true
	}
	at = slices.Index(st.Matches, richeditor.SearchRange{From: s.Selection.From(), To: s.Selection.To()}) + 1
	return at, len(st.Matches), st.Err == nil
}

// Selected is the selected text when it is worth finding: on one line, and not a whole page.
func Selected(s *richeditor.State) string {
	sel, ok := s.Selection.(*richeditor.TextSelection)
	if !ok || sel.Empty() || !sel.FromPos().SameParent(sel.ToPos()) {
		return ""
	}
	text := s.Doc.TextBetween(sel.From(), sel.To(), "\n", "\n")
	if len(text) > 200 || strings.ContainsAny(text, "\r\n") {
		return ""
	}
	return text
}
