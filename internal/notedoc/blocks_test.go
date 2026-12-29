package notedoc

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

func TestTurn(t *testing.T) {
	const text = "one two"
	forms := map[Block]string{
		Paragraph: `<p>one two</p>`, Heading1: `<h1>one two</h1>`, Heading3: `<h3>one two</h3>`,
		BulletList: `<ul><li><p>one two</p></li></ul>`, OrderedList: `<ol><li><p>one two</p></li></ol>`,
		TaskList:  `<ul data-type="taskList"><li data-type="taskItem" data-checked="false"><p>one two</p></li></ul>`,
		CodeBlock: `<pre><code>one two</code></pre>`,
	}
	for from, html := range forms {
		for to, expected := range forms {
			s := open(t, html)
			pick(t, s, "one", "one")
			want(t, "current", string(Current(s.State())), string(from))
			if ok := s.Run(Turn(to)); !ok && from != to {
				t.Errorf("%s to %s did nothing", from, to)
			}
			want(t, string(from)+" to "+string(to), strings.TrimSuffix(s.HTML(), "<p></p>"), expected)
			want(t, "selection", s.State().Doc.TextBetween(s.State().Selection.From(), s.State().Selection.To(), "", ""), "one")
			want(t, "current after", string(Current(s.State())), string(to))
			if from != to {
				s.Run(richeditor.Undo)
				want(t, "undone", strings.TrimSuffix(s.HTML(), "<p></p>"), html)
			}
			// The second toggle is a paragraph again.
			if to != Paragraph {
				s = open(t, `<p>one two</p>`)
				s.Run(Toggle(to))
				s.Run(Toggle(to))
				want(t, "toggled twice", strings.TrimSuffix(s.HTML(), "<p></p>"), `<p>one two</p>`)
			}
		}
	}
}

func TestTurnMany(t *testing.T) {
	const three = `<p>one</p><p><strong>two</strong><br>half</p><p>three</p>`
	for _, c := range []struct {
		name, html, from, to string
		block                Block
		want                 string
	}{
		{"list", three, "one", "three", BulletList, `<ul><li><p>one</p></li><li><p><strong>two</strong><br>half</p></li><li><p>three</p></li></ul>`},
		{"code", three, "one", "three", CodeBlock, "<pre><code>one\ntwo\nhalf\nthree</code></pre>"},
		{"code back", "<pre><code>one\n\ntwo</code></pre>", "one", "one", Paragraph, `<p>one</p><p></p><p>two</p>`},
		{"code to list", "<pre><code>one\ntwo</code></pre>", "one", "one", BulletList, `<ul><li><p>one</p></li><li><p>two</p></li></ul>`},
		{"quote", three, "one", "three", Quote, `<blockquote>` + three + `</blockquote>`},
		{"whole list", `<ul><li><p>one</p></li><li><p>two</p></li></ul>`, "one", "one", OrderedList, `<ol><li><p>one</p></li><li><p>two</p></li></ol>`},
		{"heading keeps marks", `<ul><li><p>a <strong>b</strong></p></li></ul>`, "a", "a", Heading2, `<h2>a <strong>b</strong></h2>`},
		{"quoted list", `<ul><li><p>one</p></li></ul>`, "one", "one", Quote, `<blockquote><ul><li><p>one</p></li></ul></blockquote>`},
	} {
		s := open(t, c.html)
		pick(t, s, c.from, c.to)
		if !s.Run(Turn(c.block)) {
			t.Error(c.name, "did nothing")
		}
		want(t, c.name, strings.TrimSuffix(s.HTML(), "<p></p>"), c.want)
	}
	// Nothing is lost where code cannot hold it.
	s := open(t, `<p>one</p><img src="selenote-image:1"><p>two</p>`)
	pick(t, s, "one", "two")
	before := s.JSON()
	s.Run(Turn(CodeBlock))
	want(t, "picture", s.JSON(), before)
}

// TestInsertFiles types after each picture, which must stay.
func TestInsertFiles(t *testing.T) {
	a, b := richeditor.Attrs{"src": "selenote-image:a"}, richeditor.Attrs{"src": "selenote-file:b"}
	shape := func(s *richeditor.Session) string {
		var parts []string
		for i := range s.State().Doc.ChildCount() {
			n := s.State().Doc.Child(i)
			parts = append(parts, n.Type.Name+" "+n.AttrStr("src")+n.TextContent())
		}
		return strings.Join(parts, ", ")
	}
	for _, c := range []struct {
		name, html string
		before     func(s *richeditor.Session)
		want       string
	}{
		{"empty note", ``, func(*richeditor.Session) {}, "image selenote-image:a, image selenote-file:b, paragraph x, image selenote-image:a, paragraph y"},
		{"after text", `<p>one</p>`, func(*richeditor.Session) {}, "paragraph one, image selenote-image:a, image selenote-file:b, paragraph x, image selenote-image:a, paragraph y"},
		{"code", `<pre><code>one</code></pre>`, func(*richeditor.Session) {}, "codeBlock one, image selenote-image:a, image selenote-file:b, paragraph x, image selenote-image:a, paragraph y, paragraph "},
		{"all selected", `<p>one</p><p>two</p>`, func(s *richeditor.Session) { s.HandleKey("Mod-a") }, "paragraph one, paragraph two, image selenote-image:a, image selenote-file:b, paragraph x, image selenote-image:a, paragraph y"},
	} {
		s := open(t, c.html)
		c.before(s)
		s.Run(InsertFiles(a, b))
		typeIn(s, "x")
		s.Run(InsertFiles(a))
		typeIn(s, "y")
		want(t, c.name, shape(s), c.want)
	}
}

func TestInsert(t *testing.T) {
	s := open(t, `<p>one</p>`)
	s.Run(InsertDivider)
	typeIn(s, "x")
	want(t, "divider", s.HTML(), `<p>one</p><hr><p>x</p>`)

	s = open(t, ``)
	s.Run(InsertTable)
	typeIn(s, "a")
	if n := s.State().Doc.Child(0); n.Type.Name != "table" || n.ChildCount() != 3 || n.Child(0).Child(0).TextContent() != "a" || s.Run(InsertTable) {
		t.Error("table:", s.JSON())
	}

	s = open(t, ``)
	s.Run(InsertDetails)
	want(t, "current", string(Current(s.State())), string(Summary))
	typeIn(s, "title")
	if d := s.State().Doc.Child(0); d.Type.Name != "details" || d.Child(0).TextContent() != "title" {
		t.Error("section:", s.JSON())
	}
	if !InDetails(s.State()) {
		t.Error("not in a section")
	}
	s.Run(RemoveDetails)
	want(t, "section removed", s.HTML(), `<p>title</p><p></p><p></p>`)

	s = open(t, `<p>one</p><ul><li><p>two</p></li></ul><p>three</p>`)
	pick(t, s, "one", "two")
	s.Run(InsertDetails)
	d := s.State().Doc.Child(0)
	if d.Type.Name != "details" || d.Child(1).ChildCount() != 2 || s.State().Doc.ChildCount() != 2 {
		t.Error("wrapped:", s.JSON())
	}
	s.Run(RemoveDetails)
	want(t, "unwrapped", s.HTML(), `<p>one</p><ul><li><p>two</p></li></ul><p>three</p>`)
}

func TestNoteLinks(t *testing.T) {
	const href = noteScheme + ":0123456789abcdef0123456789abcdef"
	var asked []Linked
	s, err := richeditor.NewSession(richeditor.SessionConfig{Extensions: Extensions(Options{LinkNote: func(l Linked) { asked = append(asked, l) }})})
	if err != nil {
		t.Fatal(err)
	}
	typeIn(s, "see [[")
	want(t, "typed", s.HTML(), "<p>see [[</p>")
	if len(asked) != 1 {
		t.Fatalf("asked for a note %d times", len(asked))
	}
	if s.Run(SetNoteLink(asked[0], "Plan", "https://a.b")) {
		t.Error("a web address was taken for a note's")
	}
	s.Run(SetNoteLink(asked[0], "Plan", href))
	typeIn(s, " now")
	want(t, "linked", s.HTML(), `<p>see <a href="`+href+`">Plan</a> now</p>`)
	if SetLink(Linked{}, "x", href)(s.State(), nil) {
		t.Error("a note's address can be typed")
	}
	for _, text := range []string{" a[[", " `x [[", `\[[`} {
		typeIn(s, text)
	}
	if len(asked) != 1 {
		t.Errorf("code asks for a note: %+v", asked)
	}
}

func TestLinks(t *testing.T) {
	s := open(t, `<p>see <strong>this</strong> page</p>`)
	pick(t, s, "this", "this")
	l := LinkAt(s.State())
	want(t, "text", l.Text, "this")
	if s.Run(SetLink(l, l.Text, "javascript:alert(1)")) || s.Run(SetLink(l, l.Text, "file:///c:/x")) {
		t.Error("a link that Selenote does not open was made")
	}
	s.Run(SetLink(l, l.Text, "a.b/c"))
	want(t, "linked", s.HTML(), `<p>see <strong><a href="https://a.b/c">this</a></strong> page</p>`)
	pick(t, s, "hi", "hi")
	l = LinkAt(s.State())
	want(t, "found", l.Text+" "+l.Href, "this https://a.b/c")
	s.Run(SetLink(l, "that", "me@a.b"))
	want(t, "changed", s.HTML(), `<p>see <strong><a href="mailto:me@a.b">that</a></strong> page</p>`)
	pick(t, s, "ha", "ha")
	s.Run(RemoveLink(LinkAt(s.State())))
	want(t, "removed", s.HTML(), `<p>see <strong>that</strong> page</p>`)

	s = open(t, `<p>all</p>`)
	s.HandleKey("Mod-a")
	if l = LinkAt(s.State()); !CanLink(s.State()) || l.Text != "all" {
		t.Error("a note selected whole gives", l)
	}
	s = open(t, `<p>one</p><p>two</p>`)
	s.HandleKey("Mod-a")
	if CanLink(s.State()) {
		t.Error("a link across paragraphs")
	}

	for text, address := range map[string]string{"a.b": "https://a.b", "HTTP://a.b": "HTTP://a.b", "a.b:80/c": "https://a.b:80/c", "localhost:80": "https://localhost:80", "me@a.b": "mailto:me@a.b", "mailto:x@y": "mailto:x@y",
		"": "", "word": "", "two a.b": "", "https://": "", "ftp://a.b": "", "javascript:a.b": "", "data:text/html,a.b": "", "file:///a.b": ""} {
		want(t, text, Address(text), address)
	}
}

func TestClearFormatting(t *testing.T) {
	s := open(t, `<p>a <strong><u>b</u></strong> or <a href="https://a.b">c</a></p>`)
	want(t, "read", s.State().Doc.TextContent(), "a b or c")
	s.RunNamed("setTextAlign", richeditor.Attrs{"alignment": "center"})
	pick(t, s, "a", "c")
	s.Run(ClearFormatting)
	want(t, "plain", s.HTML(), `<p>a b or <a href="https://a.b">c</a></p>`)
}

func TestCodeKeys(t *testing.T) {
	s := open(t, `<pre><code></code></pre>`)
	typeIn(s, "a\n\tb\nc")
	want(t, "keeps the indent", s.State().Doc.Child(0).TextContent(), "a\n  b\n  c")
	s.HandleKey("Mod-a")
	s.HandleKey("Tab")
	want(t, "indented", s.State().Doc.Child(0).TextContent(), "  a\n    b\n    c")
	s.HandleKey("Shift-Tab")
	s.HandleKey("Shift-Tab")
	want(t, "taken back", s.State().Doc.Child(0).TextContent(), "a\nb\nc")

	s = open(t, `<pre><code></code></pre>`)
	typeIn(s, "a\n\tb\n\n\nout")
	if n := s.State().Doc.Child(1); n.Type.Name != "paragraph" || n.TextContent() != "out" {
		t.Error("Enter did not leave the block:", s.HTML())
	}
}

func TestCodeColors(t *testing.T) {
	const code = "// \U0001F6B2 é\nfunc main() { x := \"s\" + 12 }"
	runs := colorize("go", code)
	found := map[string]string{}
	units := []rune{}
	for _, r := range code { // positions count UTF-16
		units = append(units, r)
		if width(string(r)) == 2 {
			units = append(units, 0)
		}
	}
	for _, r := range runs {
		found[strings.ReplaceAll(string(units[r.from:r.to]), "\x00", "")] = r.color
	}
	for text, color := range map[string]string{"func": "keyword", `"s"`: "string", "12": "number", "main": "name"} {
		want(t, text, found[text], color)
	}
	if colorize("", code) != nil || colorize("nonesuch", code) != nil || colorize("go", strings.Repeat("x ", maxColored)) != nil {
		t.Error("colored without a language, or too long")
	}
	for _, l := range Languages {
		if lexer(l.ID) == nil {
			t.Error("no colors for", l.ID)
		}
		want(t, "id", LanguageID(l.ID), l.ID)
	}
}
