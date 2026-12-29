package notedoc

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

func found(t *testing.T, s *richeditor.Session, at, of int) {
	t.Helper()
	if a, o, _ := Found(s.State()); a != at || o != of {
		t.Errorf("at %d of %d, want %d of %d", a, o, at, of)
	}
}

func TestFindSteps(t *testing.T) {
	s := open(t, `<p>Tea and <b>te</b>a</p><ul><li><p>steam</p></li></ul><pre><code>tea := 1</code></pre>`)
	doc := s.State().Doc
	pick(t, s, "Tea", "Tea")
	want(t, "the selected text", Selected(s.State()), "Tea")
	Find(s, Query{Text: "t"})
	found(t, s, 1, 4)
	Find(s, Query{Text: "tea"})
	found(t, s, 1, 4)
	s.Run(richeditor.FindPrev)
	found(t, s, 4, 4)
	s.Run(richeditor.FindNext)
	s.Run(richeditor.FindNext)
	found(t, s, 2, 4) // half of it is bold
	Find(s, Query{Text: "tea", Word: true})
	found(t, s, 2, 3)
	Find(s, Query{Text: "Tea", Case: true})
	found(t, s, 1, 1)
	Find(s, Query{Text: "nothing"})
	found(t, s, 0, 0)
	Mark(s, Query{})
	found(t, s, 0, 0)
	if s.State().Doc != doc || richeditor.UndoDepth(s.State()) != 0 {
		t.Error("finding changed the note")
	}
}

func TestFindRegexp(t *testing.T) {
	s := open(t, `<p>a.b axb</p>`)
	Find(s, Query{Text: "a.b"})
	found(t, s, 1, 1)
	Find(s, Query{Text: "a.b", Regexp: true})
	found(t, s, 1, 2)
	Find(s, Query{Text: "(", Regexp: true})
	if _, of, valid := Found(s.State()); of != 0 || valid {
		t.Error("a broken expression counts as good")
	}
	Mark(s, Query{Text: `(a)\.(b)`, Regexp: true, Replace: "$2$1"})
	s.Run(richeditor.ReplaceAll)
	want(t, "groups", s.Text(), "ba axb")
}

// TestReplaceAsWritten puts in exactly what was typed: no Markdown, no escapes, no dollar signs lost.
func TestReplaceAsWritten(t *testing.T) {
	for _, text := range []string{"$$5", "$&", "$1", `\n`, "**x**", "# x", "🦊", ""} {
		s := open(t, `<p>one two</p>`)
		Mark(s, Query{Text: "two", Replace: text})
		s.Run(richeditor.ReplaceAll)
		want(t, "replaced with "+text, s.State().Doc.TextContent(), "one "+text)
	}
}

func TestReplaceKeepsTheRest(t *testing.T) {
	html := `<h2>old plan</h2><p><b>old</b> and <a href="https://example.com/old">old site</a></p><ul data-type="taskList"><li data-type="taskItem" data-checked="true"><p>old</p></li></ul><table><tbody><tr><td><p>old</p></td></tr></tbody></table><pre><code>old()</code></pre>`
	s := open(t, html)
	before := s.HTML()
	Mark(s, Query{Text: "old", Replace: "new"})
	s.Run(richeditor.ReplaceAll)
	want(t, "all replaced", s.HTML(), strings.ReplaceAll(strings.ReplaceAll(before, "old", "new"), "example.com/new", "example.com/old"))
	found(t, s, 0, 0)
	s.Run(richeditor.Undo)
	want(t, "one undo", s.HTML(), before)

	// One at a time: the first press goes to a place, the next replaces it.
	s.Dispatch(s.State().Tr().SetSelection(richeditor.SelectionAtStart(s.State().Doc)))
	s.Run(richeditor.ReplaceNext)
	want(t, "the first press", s.HTML(), before)
	s.Run(richeditor.ReplaceNext)
	want(t, "the second press", s.HTML(), strings.Replace(before, "old", "new", 1))
	found(t, s, 1, 5)
}

// TestReplaceMany guards against a long note that freezes the window.
func TestReplaceMany(t *testing.T) {
	s := open(t, strings.Repeat("<p>a word and a word</p>", 1500))
	start := time.Now()
	Mark(s, Query{Text: "word", Replace: "term"})
	s.Run(richeditor.ReplaceAll)
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("3000 places took %v", took)
	} else {
		t.Logf("3000 places took %v", took)
	}
	if strings.Contains(s.Text(), "word") || strings.Count(s.Text(), "term") != 3000 {
		t.Error("not all were replaced")
	}
}
