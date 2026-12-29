package notesnook

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/richeditor"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const picture = "0a1b2c3d4e5f6071-beach photo.png"

const page1 = `<!DOCTYPE html>
<html lang="en-US"><head>
<meta charset="utf-8" /><title>Trip &amp; plans</title>
<meta name="created-at" content="03-02-2025 09:15 AM" />
<meta name="updated-at" content="04-02-2025 11:30 PM" />
<meta name="pinned" content="true" /><meta name="favorite" content="true" />
<meta name="color" content="Purple" /><meta name="tags" content="Travel, to do" />
<link rel="stylesheet" href="https://app.notesnook.com/assets/editor-styles.css"><style>p { color: red }</style>
</head><body>
<h1>Trip &amp; plans</h1>
<p>Some <strong>bold</strong> <em>words</em> and a <a href="https://example.com/x">link</a>.</p>
<ul class="checklist"><li class="checked"><p>Tickets</p></li><li><p>Tent</p></li></ul>
<p>Before <span class="image-container" data-align="center"><img src="./attachments/` + picture + `" alt="beach photo.png" width="10" height="10" /></span> after</p>
<p><a href="./attachments/ffffffffffffffff-list.pdf" title="list.pdf">list.pdf</a></p>
<pre class="codeblock language-go"><code><span class="token">a</span> := 1<br>b := 2</code></pre>
<p><br/></p>
<table><tbody><tr><th><p>Day</p></th><th><p>Place</p></th></tr><tr><td><p>1</p></td><td><p>Lombok</p></td></tr></tbody></table>
<p>Area <span class="math-inline math-node"><span class="katex"><span class="katex-mathml"><math><semantics><mrow><mi>x</mi></mrow><annotation encoding="application/x-tex">x^2</annotation></semantics></math></span><span class="katex-html">xx</span></span></span>, see <a href="./Other.html">Other</a>.</p>
<div class="math-block math-node"><span class="katex-display"><span class="katex"><span class="katex-mathml"><math display="block"><semantics><mrow><mi>y</mi></mrow><annotation encoding="application/x-tex">\frac{a}{b} &lt; c</annotation></semantics></math></span><span class="katex-html">yy</span></span></span></div>
<iframe src="https://www.youtube.com/embed/abc" title="How to tie knots" width="500" height="300"></iframe>
<div class="math-block math-node"><span class="katex-error" title="error">\nonesuch{</span></div>
<p><img src="./attachments/eeeeeeeeeeeeeeee-gone.png" alt="gone.png" /></p>
</body></html>`

const page2 = `---
title: "Soup \"red\""
created_at: 05-03-2025 08:00 PM
updated_at: 05-03-2025 08:05 PM
favorite: true
color: "teal"
tags: "food"
---

# Soup "red"

- [x] beets
- [ ] dill

<img class="" src="../attachments/` + picture + `" alt="beach photo.png" width="1" height="1" />

<a href="./attachments/ffffffffffffffff-list.pdf" title="list.pdf">list.pdf</a>
`

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func export(t *testing.T, files ...string) *zip.Reader {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		f, err := w.CreateHeader(&zip.FileHeader{Name: files[i], Method: zip.Deflate, Modified: time.Date(2024, 5, 6, 7, 8, 0, 0, time.UTC)})
		must(t, err)
		_, err = f.Write([]byte(files[i+1]))
		must(t, err)
	}
	must(t, w.Close())
	r, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	must(t, err)
	return r
}

func TestImport(t *testing.T) {
	v, _, err := vault.Create(filepath.Join(t.TempDir(), "vault.db"), "correct horse")
	must(t, err)
	defer v.Close()
	home, err := v.AddNotebook("Home", "", "")
	must(t, err)

	files := []string{
		"Travel/Asia/Trip & plans.html", page1,
		"Home/Trip & plans.html", page1,
		"Home/Soup -red-.md", page2,
		"_archive/Old.txt", "Old\n\nfirst line\nsecond line",
		"attachments/" + picture, "PNG",
		"attachments/ffffffffffffffff-list.pdf", "PDF",
		"attachments/dddddddddddddddd-page.html", "<p>an attachment, not a note</p>",
	}
	calls := 0
	rep, err := Import(t.Context(), v, export(t, files...), func(int, int) { calls++ })
	must(t, err)
	if rep.Notes != 3 || rep.Notebooks != 2 || rep.Files != 2 || calls != 4 {
		t.Fatalf("report %+v after %d calls", rep, calls)
	}
	if len(rep.Problems) == 0 || !strings.Contains(rep.Problems[0], "gone.png") {
		t.Errorf("problems %q do not name the missing attachment", rep.Problems)
	}
	notes := map[string]vault.Note{}
	for _, n := range v.Notes("") {
		notes[n.Title] = n
	}

	trip := notes["Trip & plans"]
	if !trip.Pinned || !trip.Starred || trip.Color != "purple" || !slices.Equal(trip.Tags, []string{"travel", "to do"}) || len(trip.Notebooks) != 2 || !slices.Contains(trip.Notebooks, home.ID) {
		t.Errorf("the trip's marks are %+v", trip)
	}
	if want := time.Date(2025, 2, 4, 23, 30, 0, 0, time.Local); !trip.Updated.Equal(want) {
		t.Errorf("the trip is from %v, want %v", trip.Updated, want)
	}
	for _, want := range []string{`"checked":true`, `"checked":false`, vault.ImagePrefix, vault.FilePrefix, `beach photo.png`, `list.pdf`, `a := 1\nb := 2`, `"tableHeader"`, `{"attrs":{"tex":"x^2"},"type":"formula"}`, `{"attrs":{"tex":"\\frac{a}{b} \u003c c"},"type":"formulaBlock"}`, `{"attrs":{"tex":"\\nonesuch{"},"type":"formulaBlock"}`, `{"attrs":{"href":"https://www.youtube.com/watch?v=abc","title":"How to tie knots"},"type":"embed"}`, `https://example.com/x`} {
		if !strings.Contains(trip.Doc, want) {
			t.Errorf("the trip lacks %s: %s", want, trip.Doc)
		}
	}
	for _, want := range []string{"Some bold words and a link.", "Before", "after", "see Other."} {
		if !strings.Contains(trip.Text, want) {
			t.Errorf("the trip's text lacks %q: %q", want, trip.Text)
		}
	}
	for _, not := range []string{"color: red", "Trip & plans", "xx", "Other.html"} {
		if strings.Contains(trip.Doc, not) {
			t.Errorf("the trip holds %q", not)
		}
	}

	soup := notes[`Soup "red"`]
	if !soup.Starred || soup.Color != "" || !slices.Equal(soup.Tags, []string{"food", "teal"}) || !slices.Equal(soup.Notebooks, []string{home.ID}) {
		t.Errorf("the soup's marks are %+v", soup)
	}
	for _, want := range []string{`"taskList"`, vault.ImagePrefix, vault.FilePrefix} {
		if !strings.Contains(soup.Doc, want) {
			t.Errorf("the soup lacks %s: %s", want, soup.Doc)
		}
	}
	i := strings.Index(soup.Doc, vault.ImagePrefix) + len(vault.ImagePrefix)
	if data, err := v.File(soup.Doc[i : i+32]); err != nil || string(data) != "PNG" {
		t.Errorf("the soup's picture is %q, %v", data, err)
	}
	if old := notes["Old"]; old.Text != "first line\n\nsecond line" || !old.Archived || len(old.Tags) != 0 || old.Updated.Year() != 2024 {
		t.Errorf("the old note is %+v", old)
	}

	// The same export again adds nothing.
	rep, err = Import(t.Context(), v, export(t, files...), nil)
	must(t, err)
	if rep.Notes != 0 || rep.Known != 4 || rep.Notebooks != 0 || len(v.Notes("")) != 3 {
		t.Errorf("a second import gives %+v", rep)
	}
	if _, err := Import(t.Context(), v, export(t, "a.png", "x"), nil); !errors.Is(err, ErrNotExport) {
		t.Errorf("a zip without notes gives %v", err)
	}
}

// TestLinks imports notes that link to each other, from the same folder, from another as if from the top, and to a note that is not there.
func TestLinks(t *testing.T) {
	v, _, err := vault.Create(filepath.Join(t.TempDir(), "vault.db"), "correct horse")
	must(t, err)
	defer v.Close()
	page := func(title, body string) string {
		return `<html><head><title>` + title + `</title></head><body><p>` + body + `</p></body></html>`
	}
	files := []string{
		"Work/A.html", page("A", `<a href="./B%20b.html">one</a> <a href="./C.md">two</a> <a href="./None.html">none</a> <a href="nn://note/1">app</a>`),
		"Work/B b.html", page("B b", `<a href="A.html#part">back</a>`),
		"Home/B b.html", page("B b", `<a href="A.html#part">back</a>`),
		"C.md", "[to a](./Work/A.html)",
	}
	_, err = Import(t.Context(), v, export(t, files...), nil)
	must(t, err)
	notes := map[string]vault.Note{}
	for _, n := range v.Notes("") {
		notes[n.Title] = n
	}
	links := func(title string) (out []string) {
		vault.MapNotes(notes[title].Doc, func(id string) string {
			n, _ := v.Get(id)
			out = append(out, n.Title)
			return id
		})
		return out
	}
	if a, b, c := links("A"), links("B b"), links("C"); len(notes) != 3 || !slices.Equal(a, []string{"B b", "C"}) || !slices.Equal(b, []string{"A"}) || !slices.Equal(c, []string{"A"}) {
		t.Errorf("%d notes, with links to %q, %q and %q", len(notes), a, b, c)
	}
	if strings.Count(notes["A"].Doc, "href") != 2 || !strings.Contains(notes["A"].Text, "none") {
		t.Errorf("the links that lead nowhere left %s", notes["A"].Doc)
	}
}

// TestRealExport imports the export SELENOTE_EXPORT names, for trying one by hand. It prints counts, never content.
func TestRealExport(t *testing.T) {
	name := os.Getenv("SELENOTE_EXPORT")
	if name == "" {
		t.Skip("SELENOTE_EXPORT is not set")
	}
	r, err := zip.OpenReader(name)
	must(t, err)
	defer r.Close()
	v, _, err := vault.Create(filepath.Join(t.TempDir(), "vault.db"), "correct horse")
	must(t, err)
	defer v.Close()
	rep, err := Import(t.Context(), v, &r.Reader, nil)
	must(t, err)
	t.Logf("%d notes, %d notebooks, %d files, %d problems", rep.Notes, rep.Notebooks, rep.Files, len(rep.Problems))
}

// What a page says about its blocks in styles and classes is kept.
func TestFormatting(t *testing.T) {
	v, _, err := vault.Create(filepath.Join(t.TempDir(), "vault.db"), "correct horse")
	must(t, err)
	defer v.Close()
	page := `<html><head><title>Look</title></head><body>
<h2 style="text-align: center">Mid</h2><p style="text-align:right;">a <strong>b</strong> <u>under</u></p><p style="text-align: left">left</p>
<p>say <span style="background-color: #ffff00">bright</span> <span style="color: red">red</span> <span style="font-size: 24px; font-family: monospace"><span style="color: rgb(0, 80, 200); font-size: 32px">both </span>one</span> <span style="color: #000000; font-size: 16px">plain</span> <s>gone</s> x<sup>2</sup></p>
<pre class="codeblock language-js"><code><span class="token">let</span> a<br>  b</code></pre><pre class="codeblock language-plaintext"><code>plain</code></pre><pre class="language-go"></pre>
<ul><li><p style="text-align:center">item</p></li></ul>
<details><summary>More</summary><p>inside</p></details></body></html>`
	md := "---\ntitle: Marked\ncreated_at: 05-03-2025 08:00 PM\n---\n\n```\nfirst\n```\n\n- a\n\n  ```py\n  x = 1\n  ```\n\n**hi** and `code`\n"
	_, err = Import(t.Context(), v, export(t, "Look.html", page, "Marked.md", md), nil)
	must(t, err)
	schema, err := notedoc.Schema()
	must(t, err)
	notes := map[string]string{}
	looks := strings.NewReplacer("\uFDD0", "{", "\uFDD1", ":", "\uFDD2", "}")
	for _, n := range v.Notes("") {
		doc, err := richeditor.DocFromJSONString(schema, n.Doc)
		must(t, err)
		var b strings.Builder
		doc.Descendants(func(c *richeditor.Node, _ int, _ *richeditor.Node, _ int) bool {
			if c.IsTextblock() {
				line := schema.TopNode.Create(nil, c.Content, nil)
				fmt.Fprintf(&b, "%s %s%s:%s\n", c.Type.Name, c.AttrStr("textAlign"), c.AttrStr("language"), looks.Replace(richeditor.WriteHTML(notedoc.WrapLooks(line))))
			}
			return true
		})
		notes[n.Title] = b.String()
	}
	if want := `heading center:Mid
paragraph right:a <strong>b </strong><u>under</u>
paragraph :left
paragraph :say <mark>bright </mark>{color-red:red} {size-huge font-mono color-blue:both} {size-larger font-mono:one} plain <s>gone</s> x<sup>2</sup>
codeBlock javascript:let a
  b
codeBlock :plain
codeBlock go:
paragraph center:item
detailsSummary :More
paragraph :inside
`; notes["Look"] != want {
		t.Errorf("the page became\n%swant\n%s", notes["Look"], want)
	}
	if want := "codeBlock :first\nparagraph :a\ncodeBlock python:x = 1\nparagraph :<strong>hi</strong> and <code>code</code>\n"; notes["Marked"] != want {
		t.Errorf("the Markdown became\n%swant\n%s", notes["Marked"], want)
	}
}
