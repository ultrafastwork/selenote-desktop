package notesnook

import (
	"encoding/base64"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
	"golang.org/x/net/html"

	"sealnote.local/desktop/internal/vault"
)

// page is one note on its way in.
type page struct {
	im   *importer
	name string
	// files are the attributes of the attachments met.
	files []richeditor.Attrs
}

var (
	mdImage = regexp.MustCompile(`(?i)<img\b[^>]*>`)
	mdLink  = regexp.MustCompile(`(?is)<a\b[^>]*>.*?</a>`)
)

// markdown reads a note by way of HTML, so that both kinds are cleaned the same way. Notesnook leaves images and attachments in it as tags.
func (p *page) markdown(source string) (meta, *richeditor.Node, error) {
	m, body := frontmatter(source)
	asMarkdown := func(prefix string) func(string) string {
		return func(tag string) string {
			n := firstElement(tag)
			if n == nil {
				return tag
			}
			label, target := attr(n, "alt"), attr(n, "src")
			if n.Data == "a" {
				label, target = text(n), attr(n, "href")
			}
			if !strings.Contains(target, "attachments") {
				return tag // perhaps an example in a code block
			}
			label = strings.NewReplacer("[", "(", "]", ")", "\n", " ").Replace(label)
			target = strings.NewReplacer("<", "%3C", ">", "%3E", "\n", "").Replace(target)
			return prefix + "[" + label + "](<" + target + ">)"
		}
	}
	body = mdLink.ReplaceAllStringFunc(mdImage.ReplaceAllStringFunc(body, asMarkdown("!")), asMarkdown(""))
	doc, err := richeditor.ParseMarkdown(p.im.schema, body)
	if err != nil {
		return m, nil, err
	}
	root, err := html.Parse(strings.NewReader(richeditor.WriteHTML(doc)))
	if err != nil {
		return m, nil, err
	}
	if m.title == "" {
		if h := find(root, "h1"); h != nil {
			m.title = text(h)
		}
	}
	doc, err = p.body(root, m.title)
	return m, doc, err
}

func (p *page) html(source string) (meta, *richeditor.Node, error) {
	root, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return meta{}, nil, err
	}
	var m meta
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch {
		case n.Data == "title" && m.title == "":
			m.title = text(n)
		case n.Data == "meta":
			m.set(attr(n, "name"), attr(n, "content"))
		}
	}
	doc, err := p.body(root, m.title)
	return m, doc, err
}

// body makes a document of a page's content, which it changes into what the editor's reader understands.
func (p *page) body(root *html.Node, title string) (*richeditor.Node, error) {
	body := find(root, "body")
	if h := firstChildElement(body); h != nil && h.Data == "h1" && strings.TrimSpace(text(h)) == strings.TrimSpace(title) {
		body.RemoveChild(h)
	}
	for n := range all(body) {
		if n.Parent == nil {
			continue // went with something around it
		}
		if n.Type == html.TextNode {
			spaceOut(n)
			continue
		}
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "script", "style", "noscript", "template", "button":
			n.Parent.RemoveChild(n)
		case "ul":
			if hasClass(n, "checklist") {
				setAttr(n, "data-type", "taskList")
				for li := n.FirstChild; li != nil; li = li.NextSibling {
					if hasClass(li, "checked") {
						setAttr(li, "data-checked", "true")
					}
				}
			}
		case "p":
			if c := n.FirstChild; c != nil && c == n.LastChild && c.Data == "br" {
				n.RemoveChild(c) // how an empty line is written
			}
		case "br":
			if inside(n, "pre") {
				replace(n, &html.Node{Type: html.TextNode, Data: "\n"})
			}
		case "math":
			formula(n)
		case "img", "audio", "video", "iframe":
			p.media(n, attr(n, "src"), attr(n, "alt"))
		case "a":
			p.link(n)
		}
	}
	var b strings.Builder
	if err := html.Render(&b, body); err != nil {
		return nil, err
	}
	return richeditor.ParseHTML(p.im.schema, b.String())
}

// media puts an image or another file where n is, as a block of its own.
func (p *page) media(n *html.Node, src, label string) {
	id, name, ok := "", "", false
	if data, isData := strings.CutPrefix(src, "data:"); isData {
		if _, coded, found := strings.Cut(data, ";base64,"); found {
			if raw, err := base64.StdEncoding.DecodeString(coded); err == nil {
				id, err = p.im.v.AddFile(raw)
				ok = err == nil
			}
		}
	} else {
		id, name, ok = p.im.file(p.name, src)
	}
	switch {
	case ok && n.Data == "img":
		src = vault.ImagePrefix + id
	case ok:
		src = vault.FilePrefix + id
	case n.Data == "img" && (strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "http://")):
	default:
		p.im.problem("%s: the attachment %q is not in the export", p.name, label)
		replace(n, &html.Node{Type: html.TextNode, Data: "[Missing attachment: " + label + "]"})
		return
	}
	if name == "" {
		name = label
	}
	if ok {
		p.files = append(p.files, richeditor.Attrs{"src": src, "alt": name})
	}
	img := &html.Node{Type: html.ElementNode, Data: "img", Attr: []html.Attribute{{Key: "src", Val: src}, {Key: "alt", Val: name}}}
	replace(n, img)
	lift(img)
}

// link makes a link to an attachment the attachment, and one to another note its text.
func (p *page) link(n *html.Node) {
	href := strings.TrimSpace(attr(n, "href"))
	low := strings.ToLower(href)
	if strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "mailto:") {
		return
	}
	if id, name, ok := p.im.file(p.name, href); ok {
		src := vault.FilePrefix + id
		p.files = append(p.files, richeditor.Attrs{"src": src, "alt": name})
		img := &html.Node{Type: html.ElementNode, Data: "img", Attr: []html.Attribute{{Key: "src", Val: src}, {Key: "alt", Val: name}}}
		replace(n, img)
		lift(img)
		return
	}
	n.Data, n.DataAtom, n.Attr = "span", 0, nil
}

// lift moves n out of the text around it, which it splits: the editor's images are blocks.
func lift(n *html.Node) {
	for {
		around := n.Parent
		if around == nil || around.Parent == nil || !isText(around.Data) {
			return
		}
		after := &html.Node{Type: html.ElementNode, Data: around.Data, DataAtom: around.DataAtom, Attr: slices.Clone(around.Attr)}
		for n.NextSibling != nil {
			c := n.NextSibling
			around.RemoveChild(c)
			after.AppendChild(c)
		}
		around.RemoveChild(n)
		around.Parent.InsertBefore(n, around.NextSibling)
		if after.FirstChild != nil {
			n.Parent.InsertBefore(after, n.NextSibling)
		}
		if around.FirstChild == nil {
			around.Parent.RemoveChild(around)
		}
	}
}

func isText(tag string) bool {
	switch tag {
	case "p", "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	}
	return isInline(tag)
}

func isInline(tag string) bool {
	switch tag {
	case "a", "b", "strong", "i", "em", "u", "s", "del", "strike", "code", "mark", "sub", "sup", "span", "font", "abbr", "small", "label":
		return true
	}
	return false
}

// spaceOut moves a space that stands alone between two words onto the one before it: the editor's reader drops it there.
func spaceOut(n *html.Node) {
	if n.Data == "" || strings.TrimSpace(n.Data) != "" || n.PrevSibling == nil || inside(n, "pre") {
		return
	}
	last := n.PrevSibling
	if last.Type != html.ElementNode || !isInline(last.Data) {
		return
	}
	for last.LastChild != nil {
		last = last.LastChild
	}
	if last.Type == html.TextNode && !strings.HasSuffix(last.Data, " ") {
		last.Data += " "
		n.Parent.RemoveChild(n)
	}
}

// formula puts a formula's source where the export drew it.
func formula(n *html.Node) {
	source := ""
	for a := range n.Descendants() {
		if a.Data == "annotation" && attr(a, "encoding") == "application/x-tex" {
			source = strings.TrimSpace(text(a))
		}
	}
	drawn := n
	for a := n.Parent; a != nil; a = a.Parent {
		if hasClass(a, "katex") {
			drawn = a // the outermost
		}
	}
	if source == "" || drawn.Parent == nil {
		return
	}
	code := &html.Node{Type: html.ElementNode, Data: "code"}
	code.AppendChild(&html.Node{Type: html.TextNode, Data: source})
	replace(drawn, code)
}

func all(n *html.Node) func(func(*html.Node) bool) {
	// The tree changes on the way, so the nodes are listed first.
	list := slices.Collect(n.Descendants())
	return func(yield func(*html.Node) bool) {
		for _, d := range list {
			top := d
			for top.Parent != nil {
				top = top.Parent
			}
			if d == top || top.Type != html.DocumentNode {
				continue // no longer in the page
			}
			if !yield(d) {
				return
			}
		}
	}
}

func find(n *html.Node, tag string) *html.Node {
	for d := range n.Descendants() {
		if d.Type == html.ElementNode && d.Data == tag {
			return d
		}
	}
	return nil
}

func firstChildElement(n *html.Node) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			return c
		}
	}
	return nil
}

func firstElement(source string) *html.Node {
	root, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return nil
	}
	return firstChildElement(find(root, "body"))
}

func inside(n *html.Node, tag string) bool {
	for a := n.Parent; a != nil; a = a.Parent {
		if a.Data == tag {
			return true
		}
	}
	return false
}

func replace(n, with *html.Node) {
	n.Parent.InsertBefore(with, n)
	n.Parent.RemoveChild(n)
}

func text(n *html.Node) string {
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
		}
	}
	return b.String()
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func setAttr(n *html.Node, key, value string) {
	n.Attr = append(slices.DeleteFunc(n.Attr, func(a html.Attribute) bool { return a.Key == key }), html.Attribute{Key: key, Val: value})
}

// hasClass says that one of n's classes is name or, as in "simple-checklist", ends with it.
func hasClass(n *html.Node, name string) bool {
	return slices.ContainsFunc(strings.Fields(attr(n, "class")), func(c string) bool {
		return c == name || strings.HasSuffix(c, "-"+name)
	})
}
