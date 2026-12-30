package archive

import (
	"cmp"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-rich/formula"
	"github.com/nsgo-dev/nsgo/base/richeditor"
	"golang.org/x/net/html"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// paper is how a page looks in the light, and look adds the dark.
var paper = `body { font: 16px/1.6 "Segoe UI", system-ui, sans-serif; max-width: 46rem; margin: 2.5rem auto; padding: 0 1.25rem }
h1 { line-height: 1.25; margin: 0 0 .25rem }
.about { opacity: .7; font-size: .85rem; margin: 0 0 2rem }
p:empty::before { content: "\00a0" }
img { max-width: 100%; height: auto }
pre { overflow-x: auto; padding: .8rem 1rem; border-radius: 6px; background: rgba(128,128,128,.15) }
code { font-family: Consolas, "Cascadia Mono", monospace; font-size: .92em }
blockquote { margin-left: 0; padding-left: 1rem; border-left: 3px solid rgba(128,128,128,.5) }
math[display="block"] { margin: 1rem 0; overflow-x: auto }
table { border-collapse: collapse }
td, th { border: 1px solid rgba(128,128,128,.5); padding: .3rem .6rem; vertical-align: top }
td p, th p, li p { margin: 0 }
ul[data-type="taskList"] { list-style: none; padding-left: 1.6rem }
li[data-checked]::before { content: "\2610"; float: left; margin-left: -1.6rem }
li[data-checked="true"]::before { content: "\2611" }
.font-sans { font-family: "Segoe UI", system-ui, sans-serif }
.font-serif { font-family: Georgia, serif }
.font-mono { font-family: Consolas, "Cascadia Mono", monospace }
` + looks(false)

var look = ":root { color-scheme: light dark }\n" + paper + looks(true)

// looks are the classes for the colors and sizes of text, or for its colors in the dark.
func looks(dim bool) string {
	var light, dark strings.Builder
	for _, name := range notedoc.Styles[notedoc.Ink] {
		c := notedoc.Inks[name]
		fmt.Fprintf(&light, ".%s { color: #%06x }\n", notedoc.MarkName(notedoc.Ink, name), c.Light)
		fmt.Fprintf(&dark, ".%s { color: #%06x }\n", notedoc.MarkName(notedoc.Ink, name), c.Dark)
	}
	for _, name := range notedoc.Styles[notedoc.Size] {
		fmt.Fprintf(&light, ".%s { font-size: %gem; line-height: 1.3 }\n", notedoc.MarkName(notedoc.Size, name), notedoc.Scales[name])
	}
	if dim {
		return "@media (prefers-color-scheme: dark) {\n" + dark.String() + "}\n"
	}
	return light.String()
}

// The pages allow no scripts and load nothing from the web: opening one must not tell anybody.
var pages = template.Must(template.New("").Parse(`{{define "head"}}<!DOCTYPE html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><meta http-equiv="Content-Security-Policy" content="script-src 'none'; connect-src 'none'; frame-src 'none'; object-src 'none'"><meta name="referrer" content="no-referrer">
<title>{{.Title}}</title><style>{{.Look}}</style></head>
<body>
{{end}}{{define "note"}}{{template "head" .}}<h1>{{.Title}}</h1>
<p class="about">{{range $i, $l := .About}}{{if $i}}<br>{{end}}{{$l}}{{end}}</p>
{{.Body}}
</body></html>
{{end}}{{define "index"}}{{template "head" .}}<h1>{{.Title}}</h1>
<p class="about">{{range $i, $l := .About}}{{if $i}}<br>{{end}}{{$l}}{{end}}</p>
<ul>{{range .Notes}}
<li><a href="{{.Link}}">{{.Name}}</a></li>{{end}}
</ul>
</body></html>
{{end}}`))

// errLeftOut says that a page names an attachment without having it.
var errLeftOut = errors.New("archive: left out")

type entry struct {
	Link template.URL
	Name string
}

type view struct {
	Title string
	Look  template.CSS
	About []string
	Body  template.HTML
	Notes []entry
}

const when = "2 Jan 2006 15:04"

func writePage(w io.Writer, n vault.Note, notebooks []string, color, body string) error {
	about := []string{Say("Created %s, edited %s", Dated(n.Created.Local(), when), Dated(n.Updated.Local(), when))}
	add := func(label string, values []string) {
		if len(values) > 0 {
			about = append(about, label+": "+strings.Join(values, ", "))
		}
	}
	add(Say("Notebooks"), notebooks)
	add(Say("Tags"), n.Tags)
	if color != "" {
		add(Say("Color"), []string{color})
	}
	if n.Starred {
		about = append(about, Say("Favorite"))
	}
	if n.Pinned {
		about = append(about, Say("Pinned"))
	}
	if n.Archived {
		about = append(about, Say("Archived"))
	}
	if n.Locked != "" && !n.Open {
		about = append(about, Say("Locked"))
	}
	if n.ReadOnly {
		about = append(about, Say("Read-only"))
	}
	return pages.ExecuteTemplate(w, "note", view{Title: cmp.Or(n.Title, Say("Untitled")), Look: template.CSS(look), About: about, Body: template.HTML(body)})
}

func writeIndex(w io.Writer, notes []note, now time.Time) error {
	v := view{Title: Say("Notes from Selenote"), Look: template.CSS(look), About: []string{Say("Exported %s", Dated(now, when)), Say("These files are not encrypted: anyone who has them can read them.")}}
	for _, n := range notes {
		v.Notes = append(v.Notes, entry{template.URL(link("index.html", n.Page)), strings.TrimSuffix(n.Page, ".html")})
	}
	return pages.ExecuteTemplate(w, "index", v)
}

// link is the address of one of the zip's files as another refers to it.
func link(from, to string) string {
	var parts []string
	for p := range strings.SplitSeq(to, "/") {
		parts = append(parts, url.PathEscape(p))
	}
	return "./" + strings.Repeat("../", strings.Count(from, "/")) + strings.Join(parts, "/")
}

// render is what a note says as HTML, and if it holds what earlier versions cannot read. file returns the address of an attachment, "" for one that is missing, or errLeftOut. pageOf has the names of the notes there, by ID.
func render(schema *richeditor.Schema, n vault.Note, page string, file func(id, name string) (string, error), pageOf map[string]string) (string, bool, error) {
	if _, _, sealed := vault.Sealed(n.Doc); sealed {
		return "<p>" + html.EscapeString(Say("This note is locked. Import the file into Selenote to open it there with the password of its lock.")) + "</p>\n", false, nil
	}
	doc, err := richeditor.DocFromJSONString(schema, n.Doc)
	if err != nil || doc == nil {
		var b strings.Builder
		for line := range strings.SplitSeq(n.Text, "\n") {
			b.WriteString("<p>" + html.EscapeString(line) + "</p>\n")
		}
		return b.String(), true, nil // it may be from a later version
	}
	wrapped := notedoc.WrapLooks(doc) // with a text in place of what the writer does not know
	root, err := html.Parse(strings.NewReader(richeditor.WriteHTML(wrapped)))
	if err != nil {
		return "", false, err
	}
	body := body(root)
	dress(wrapped, body)
	for _, img := range slices.Collect(body.Descendants()) {
		if id, ok := vault.LinkedNote(attr(img, "href")); ok && img.Data == "a" {
			img.Attr = nil // a link to a note that is gone is only its text
			if to := pageOf[id]; to != "" {
				img.Attr = []html.Attribute{{Key: "href", Val: link(page, to)}}
			}
			continue
		}
		if img.Type != html.ElementNode || img.Data != "img" {
			continue
		}
		src, name := attr(img, "src"), attr(img, "alt")
		picture := strings.HasPrefix(src, vault.ImagePrefix)
		id, ok := strings.CutPrefix(src, vault.ImagePrefix)
		if !ok {
			id, ok = strings.CutPrefix(src, vault.FilePrefix)
		}
		if !ok {
			// A picture on the web would load by itself, so it becomes a link.
			replace(img, anchor(src, cmp.Or(name, src)))
			continue
		}
		p, err := file(id, cmp.Or(name, "attachment"))
		switch {
		case errors.Is(err, errLeftOut):
			replace(img, &html.Node{Type: html.TextNode, Data: "[Attachment: " + name + "]"})
		case err != nil:
			return "", false, err
		case p == "":
			replace(img, &html.Node{Type: html.TextNode, Data: "[Missing attachment: " + name + "]"})
		case picture:
			img.Attr = []html.Attribute{{Key: "src", Val: p}, {Key: "alt", Val: name}}
		default:
			replace(img, anchor(p, cmp.Or(name, "attachment")))
		}
	}
	var b strings.Builder
	for c := body.FirstChild; c != nil; c = c.NextSibling {
		if err := html.Render(&b, c); err != nil {
			return "", false, err
		}
		b.WriteByte('\n')
	}
	return b.String(), notedoc.Later(doc), nil
}

// dress adds what the editor's writer leaves out: formulas, the looks of text, the languages of code blocks, and alignment.
func dress(doc *richeditor.Node, body *html.Node) {
	var code, lines []*richeditor.Node
	doc.Descendants(func(n *richeditor.Node, _ int, _ *richeditor.Node, _ int) bool {
		switch n.Type.Name {
		case string(notedoc.CodeBlock):
			code = append(code, n)
		case "paragraph", "heading":
			lines = append(lines, n)
		}
		return true
	})
	var pres, blocks []*html.Node
	for _, n := range slices.Collect(body.Descendants()) {
		if n.Type == html.TextNode {
			for _, p := range notedoc.Unwrap(n.Data) {
				piece := &html.Node{Type: html.TextNode, Data: p.Text}
				if kind, attrs, ok := p.Node(); ok {
					piece = drawn(kind, attrs)
					p.Looks = slices.DeleteFunc(p.Looks, func(l string) bool { return l == kind })
				}
				if len(p.Looks) > 0 {
					span := &html.Node{Type: html.ElementNode, Data: "span", Attr: []html.Attribute{{Key: "class", Val: strings.Join(p.Looks, " ")}}}
					span.AppendChild(piece)
					piece = span
				}
				n.Parent.InsertBefore(piece, n)
			}
			n.Parent.RemoveChild(n)
			continue
		}
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "pre":
			pres = append(pres, n)
		case "p", "h1", "h2", "h3", "h4", "h5", "h6":
			blocks = append(blocks, n)
		}
	}
	if len(pres) == len(code) {
		for i, n := range code {
			if l := n.AttrStr("language"); l != "" {
				pres[i].Attr = append(pres[i].Attr, html.Attribute{Key: "class", Val: "language-" + l})
			}
		}
	}
	if len(blocks) == len(lines) {
		for i, n := range lines {
			switch at := n.AttrStr("textAlign"); at {
			case "center", "right", "justify":
				blocks[i].Attr = append(blocks[i].Attr, html.Attribute{Key: "style", Val: "text-align: " + at})
			}
		}
	}
}

// drawn is a node of Selenote's own as HTML. Browsers draw formulas themselves, from MathML.
func drawn(kind string, attrs map[string]string) *html.Node {
	if kind == notedoc.Embed {
		return anchor(attrs["href"], cmp.Or(attrs["title"], attrs["href"]))
	}
	tex, block := attrs["tex"], kind == notedoc.FormulaBlock
	if source, err := formula.MathML(tex, formula.TeX, block); err == nil {
		if root, err := html.Parse(strings.NewReader(source)); err == nil {
			for n := range root.Descendants() {
				if n.Data != "math" || n.Type != html.ElementNode {
					continue
				}
				clean := func(d *html.Node) { // a formula leads nowhere
					d.Attr = slices.DeleteFunc(d.Attr, func(a html.Attribute) bool {
						return a.Key == "href" || a.Key == "src" || strings.HasPrefix(a.Key, "data-")
					})
				}
				clean(n)
				for d := range n.Descendants() {
					clean(d)
				}
				n.Attr = append(n.Attr, html.Attribute{Key: "title", Val: tex})
				n.Parent.RemoveChild(n)
				return n
			}
		}
	}
	code := &html.Node{Type: html.ElementNode, Data: "code"}
	code.AppendChild(&html.Node{Type: html.TextNode, Data: tex})
	return code
}

func anchor(href, label string) *html.Node {
	a := &html.Node{Type: html.ElementNode, Data: "a"}
	if low := strings.ToLower(href); strings.HasPrefix(low, "./") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://") {
		a.Attr = []html.Attribute{{Key: "href", Val: href}}
	}
	a.AppendChild(&html.Node{Type: html.TextNode, Data: label})
	return a
}

func body(root *html.Node) *html.Node {
	for n := range root.Descendants() {
		if n.Type == html.ElementNode && n.Data == "body" {
			return n
		}
	}
	return root
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func replace(n, with *html.Node) {
	n.Parent.InsertBefore(with, n)
	n.Parent.RemoveChild(n)
}
