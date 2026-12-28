package notedoc

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

const item, tasked = `<ul><li><p>`, `<ul data-type="taskList"><li data-type="taskItem" data-checked="`

// shortcuts are what is typed up to the change, and the note after an x is typed too.
var shortcuts = []struct{ typed, html string }{
	{"# ", `<h1>x</h1><p></p>`},
	{"## ", `<h2>x</h2><p></p>`},
	{"### ", `<h3>x</h3><p></p>`},
	{"#### ", `<h4>x</h4><p></p>`},
	{"##### ", `<h5>x</h5><p></p>`},
	{"###### ", `<h6>x</h6><p></p>`},
	{"- ", item + `x</p></li></ul><p></p>`},
	{"+ ", item + `x</p></li></ul><p></p>`},
	{"* ", item + `x</p></li></ul><p></p>`},
	{"1. ", `<ol><li><p>x</p></li></ol><p></p>`},
	{"1) ", `<ol><li><p>x</p></li></ol><p></p>`},
	{"[] ", tasked + `false"><p>x</p></li></ul><p></p>`},
	{"[ ] ", tasked + `false"><p>x</p></li></ul><p></p>`},
	{"[x] ", tasked + `true"><p>x</p></li></ul><p></p>`},
	{"[X] ", tasked + `true"><p>x</p></li></ul><p></p>`},
	{"> ", `<blockquote><p>x</p></blockquote><p></p>`},
	{"``` ", `<pre><code>x</code></pre><p></p>`},
	{"```go ", `<pre><code>x</code></pre><p></p>`},
	{"```\n", `<pre><code>x</code></pre><p></p>`},
	{"```c++\n", `<pre><code>x</code></pre><p></p>`},
	{"~~~\n", `<pre><code>x</code></pre><p></p>`},
	{"---", `<hr><p>x</p>`},
	{"*** ", `<hr><p>x</p>`},
	{"___\n", `<hr><p>x</p>`},
	{"**b**", `<p><strong>b</strong>x</p>`},
	{"__b__", `<p><strong>b</strong>x</p>`},
	{"*i*", `<p><em>i</em>x</p>`},
	{"_i_", `<p><em>i</em>x</p>`},
	{"***bi***", `<p><strong><em>bi</em></strong>x</p>`},
	{"~~s~~", `<p><s>s</s>x</p>`},
	{"==h==", `<p><mark>h</mark>x</p>`},
	{"`c`", `<p><code>c</code>x</p>`},
	{"``a`b``", "<p><code>a`b</code>x</p>"},
	{"`a *b* c`", `<p><code>a *b* c</code>x</p>`},
	{"[t](https://a.b)", `<p><a href="https://a.b">t</a>x</p>`},
	{"[t](a.b/c_(d))", `<p><a href="https://a.b/c_(d)">t</a>x</p>`},
	{"[t [u]](<me@a.b>)", `<p><a href="mailto:me@a.b">t [u]</a>x</p>`},
	{"say (**b c**", `<p>say (<strong>b c</strong>x</p>`},
	{"\U0001F6B2 *i*", "<p>\U0001F6B2 <em>i</em>x</p>"},
}

func TestShortcuts(t *testing.T) {
	for _, c := range shortcuts {
		t.Run(c.typed, func(t *testing.T) {
			s := open(t, "")
			typeIn(s, c.typed+"x")
			want(t, "typed", s.HTML(), c.html)

			typed := strings.TrimSuffix(c.typed, "\n")
			s.Run(richeditor.Undo) // the x
			s.Run(richeditor.Undo)
			want(t, "undone", strings.TrimRight(s.State().Doc.TextContent(), "\n"), typed)
			if n := s.State().Doc.Child(0); n.Type.Name != "paragraph" || plain(n) != true {
				t.Error("undo left", s.HTML())
			}
			s.Run(richeditor.Redo)
			s.Run(richeditor.Redo)
			want(t, "redone", s.HTML(), c.html)

			s = open(t, "")
			typeIn(s, c.typed)
			s.HandleKey("Backspace")
			want(t, "after Backspace", s.State().Doc.TextContent(), typed)
			typeIn(s, "x")
			want(t, "typed on", s.State().Doc.TextContent(), typed+"x")
		})
	}
}

func plain(n *richeditor.Node) bool {
	for _, c := range n.Content.Content {
		for _, m := range c.Marks {
			if m.Type.Name != "link" { // an address typed out is a link by itself
				return false
			}
		}
	}
	return true
}

func TestNoShortcut(t *testing.T) {
	for _, typed := range []string{"2*3*4 x", "a_b_c x", "snake_case_name x", "a ** b ** x", "** x**y", "**** x", "==== x", "#x", "####### x", "a # x", "[y] x", "`` x",
		"[t](javascript:x) x", "[t]() x", "[](a.b) x", "a -- b != c -> d ... (c)", `\*i* x`, "`a **b** x", "`a [t](b.c) x", "a - x", "1.x", "12:30) x", "``` go\u200bx"[:3]} {
		s := open(t, "")
		typeIn(s, typed)
		want(t, typed, s.State().Doc.TextContent(), typed)
		if s.State().Doc.Child(0).Type.Name != "paragraph" || !plain(s.State().Doc.Child(0)) {
			t.Errorf("%q became %s", typed, s.HTML())
		}
	}
	// An image would be loaded from the web, and is not made.
	s := open(t, "")
	typeIn(s, "![t](https://a.b/c.png) x")
	want(t, "image", s.State().Doc.TextContent(), "![t](https://a.b/c.png) x")
}

func TestNothingChangesInCode(t *testing.T) {
	for _, c := range shortcuts {
		s := open(t, "<pre><code></code></pre>")
		typeIn(s, c.typed)
		want(t, "in a block", s.State().Doc.Child(0).Type.Name+":"+s.State().Doc.Child(0).TextContent(), "codeBlock:"+c.typed)

		if strings.Contains(c.typed, "\n") {
			continue
		}
		s = open(t, "<p><code>a </code></p>")
		typeIn(s, c.typed)
		want(t, "in a line", s.HTML(), "<p><code>a "+strings.NewReplacer("<", "&lt;", ">", "&gt;").Replace(c.typed)+"</code></p>")
	}
}

func TestShortcutsInPlace(t *testing.T) {
	for _, c := range []struct{ name, html, typed, want string }{
		{"box in a new item", item + `a</p></li></ul>`, "\n[ ] b", item + `a</p></li></ul>` + tasked + `false"><p>b</p></li></ul>`},
		{"box after a dash", "", "- [x] b", tasked + `true"><p>b</p></li></ul><p></p>`},
		{"next number joins", `<ol><li><p>a</p></li></ol><p></p>`, "2. b", `<ol><li><p>a</p></li><li><p>b</p></li></ol><p></p>`},
		{"heading keeps its text", "", "# a **b**", `<h1>a <strong>b</strong></h1><p></p>`},
		{"marks nest", "", "**a *b* c** d", `<p><strong>a </strong><strong><em>b</em></strong><strong> c</strong> d</p>`},
		{"in a cell", `<table><tbody><tr><td><p></p></td></tr></tbody></table>`, "", `<table><tbody><tr><td><p></p></td></tr></tbody></table>`},
	} {
		s := open(t, c.html)
		typeIn(s, c.typed)
		got := s.HTML()
		if c.name == "box in a new item" || c.name == "in a cell" {
			got = strings.TrimSuffix(got, "<p></p>")
		}
		want(t, c.name, got, c.want)
	}

	s := open(t, "")
	typeIn(s, "7. x")
	if n := s.State().Doc.Child(0).AttrNum("start"); n != 7 {
		t.Error("the list starts at", n)
	}
	for typed, id := range map[string]string{"```js ": "javascript", "```C# ": "csharp", "```c++\n": "cpp", "```brainfuck ": "brainfuck", "```nonesuch\n": "nonesuch", "``` ": ""} {
		s := open(t, "")
		typeIn(s, typed)
		want(t, typed, s.State().Doc.Child(0).AttrStr("language"), id)
	}
}

// Typing before text that is there already keeps it.
func TestShortcutBeforeText(t *testing.T) {
	for typed, html := range map[string]string{
		"# ":     `<h1>rest</h1>`,
		"- ":     item + `rest</p></li></ul>`,
		"[x] ":   tasked + `true"><p>rest</p></li></ul>`,
		"```go ": `<pre><code>rest</code></pre>`,
		"---":    `<hr><p>rest</p>`,
	} {
		s := open(t, "<p>rest</p>")
		s.Dispatch(s.State().Tr().SetSelection(richeditor.SelectionAtStart(s.State().Doc)))
		typeIn(s, typed)
		want(t, typed, strings.TrimSuffix(s.HTML(), "<p></p>"), html)
	}
}
