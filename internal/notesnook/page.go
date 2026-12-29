package notesnook

import (
	"cmp"
	"encoding/base64"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
	"golang.org/x/net/html"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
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
	// The writer leaves out the languages.
	var languages []string
	doc.Descendants(func(n *richeditor.Node, _ int, _ *richeditor.Node, _ int) bool {
		if n.Type.Name == string(notedoc.CodeBlock) {
			languages = append(languages, n.AttrStr("language"))
		}
		return true
	})
	for n := range root.Descendants() {
		if n.Type == html.ElementNode && n.Data == "pre" && len(languages) > 0 {
			if languages[0] != "" {
				setAttr(n, "class", "language-"+languages[0])
			}
			languages = languages[1:]
		}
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
	mark(body)
	var kept attributes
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
			kept.align(n)
		case "h1", "h2", "h3", "h4", "h5", "h6":
			kept.align(n)
		case "span":
			// The only way Notesnook highlights. The color is not kept. mark has seen to the rest of the style.
			if c := style(n, "background-color"); c != "" && c != "transparent" && c != "inherit" && !inside(n, "pre") {
				n.Data, n.DataAtom, n.Attr = "mark", 0, nil
			}
		case "pre":
			if l := language(n); l != "" {
				kept.keep(n, "language", notedoc.LanguageID(l))
			}
		case "br":
			if inside(n, "pre") {
				replace(n, &html.Node{Type: html.TextNode, Data: "\n"})
			}
		case "math":
			formula(n)
		case "div", "section":
			if hasClass(n, "math-block") { // one that could not be drawn has only its text
				formula(n)
			}
		case "iframe":
			p.embed(n)
		case "img", "audio", "video":
			p.media(n, attr(n, "src"), attr(n, "alt"))
		case "a":
			p.link(n)
		}
	}
	var b strings.Builder
	if err := html.Render(&b, body); err != nil {
		return nil, err
	}
	doc, err := richeditor.ParseHTML(p.im.schema, b.String())
	if err != nil {
		return nil, err
	}
	if doc, err = kept.restore(doc); err != nil {
		return nil, err
	}
	return notedoc.UnwrapLooks(doc), nil
}

// mark writes the color, font and size of text into the text, as the editor's reader drops them. The spaces around it stay outside, where the reader looks for them.
func mark(body *html.Node) {
	for n := range body.Descendants() {
		if n.Type != html.TextNode || inside(n, "pre") || inside(n, "code") || inside(n, "math") {
			continue
		}
		inner := strings.TrimSpace(n.Data)
		if inner == "" {
			continue
		}
		var ink, font, size string
		for a := n.Parent; a != nil && a != body; a = a.Parent { // the innermost has its way
			if a.Data != "span" {
				continue
			}
			ink, font, size = cmp.Or(ink, style(a, "color")), cmp.Or(font, style(a, "font-family")), cmp.Or(size, style(a, "font-size"))
		}
		var looks []string
		add := func(f notedoc.Family, name string) {
			if name != "" {
				looks = append(looks, notedoc.MarkName(f, name))
			}
		}
		if r, g, b, ok := color(ink); ok {
			add(notedoc.Ink, notedoc.NearestInk(r, g, b))
		}
		switch {
		case strings.Contains(font, "mono"), strings.Contains(font, "courier"), strings.Contains(font, "consolas"):
			add(notedoc.Font, "mono")
		case strings.Contains(strings.ReplaceAll(font, "sans-serif", ""), "serif"), strings.Contains(font, "georgia"), strings.Contains(font, "times"):
			add(notedoc.Font, "serif")
		}
		if px, ok := strings.CutSuffix(size, "px"); ok {
			if to, err := strconv.ParseFloat(strings.TrimSpace(px), 64); err == nil && to > 0 {
				add(notedoc.Size, notedoc.NearestSize(to/usualSize))
			}
		}
		before, after, _ := strings.Cut(n.Data, inner)
		n.Data = before + notedoc.Wrap(inner, looks) + after
	}
}

// usualSize is that of text in Notesnook, in pixels.
const usualSize = 16

var (
	hexColor = regexp.MustCompile(`^#([0-9a-f]{3}|[0-9a-f]{6})(?:[0-9a-f]{2})?$`)
	rgbColor = regexp.MustCompile(`^rgba?\(\s*(\d{1,3})\s*[, ]\s*(\d{1,3})\s*[, ]\s*(\d{1,3})\b`)
	named    = map[string]uint64{"red": 0xff0000, "orange": 0xffa500, "yellow": 0xffff00, "green": 0x008000, "blue": 0x0000ff, "purple": 0x800080, "gray": 0x808080, "grey": 0x808080}
)

// color reads a color of a style sheet, in the ways an editor writes them.
func color(css string) (r, g, b uint8, ok bool) {
	v, ok := named[css]
	if m := hexColor.FindStringSubmatch(css); m != nil {
		digits := m[1]
		if len(digits) == 3 {
			digits = string([]byte{digits[0], digits[0], digits[1], digits[1], digits[2], digits[2]})
		}
		v, _ = strconv.ParseUint(digits, 16, 32)
		ok = true
	}
	if m := rgbColor.FindStringSubmatch(css); m != nil {
		ok = true
		for _, part := range m[1:] {
			n, _ := strconv.ParseUint(part, 10, 16)
			v = v<<8 | min(n, 255)
		}
	}
	return uint8(v >> 16), uint8(v >> 8), uint8(v), ok
}

// attributes are what the editor's reader would drop. The text of a block that has one starts with a mark, until it is read.
type attributes []struct {
	name  string
	value any
}

var kept = regexp.MustCompile("^\uE000([0-9]{1,9})\uE001")

func (a *attributes) keep(n *html.Node, name string, value any) {
	mark := &html.Node{Type: html.TextNode, Data: "\uE000" + strconv.Itoa(len(*a)) + "\uE001"}
	into := n
	for c := into.FirstChild; c != nil && c.Data == "code"; c = into.FirstChild {
		into = c
	}
	into.InsertBefore(mark, into.FirstChild)
	*a = append(*a, struct {
		name  string
		value any
	}{name, value})
}

func (a *attributes) align(n *html.Node) {
	at := style(n, "text-align")
	if at == "" {
		at = strings.ToLower(attr(n, "align"))
	}
	switch at {
	case "center", "right", "justify":
		a.keep(n, "textAlign", at)
	}
}

// style is a property that n's own style sets.
func style(n *html.Node, property string) string {
	out := ""
	for rule := range strings.SplitSeq(attr(n, "style"), ";") {
		if name, value, _ := strings.Cut(rule, ":"); strings.EqualFold(strings.TrimSpace(name), property) {
			out = strings.ToLower(strings.TrimSpace(value))
		}
	}
	return out
}

func (a attributes) restore(doc *richeditor.Node) (*richeditor.Node, error) {
	if len(a) == 0 {
		return doc, nil
	}
	tr := richeditor.NewTransform(doc)
	doc.Descendants(func(n *richeditor.Node, pos int, _ *richeditor.Node, _ int) bool {
		if !n.IsTextblock() {
			return true
		}
		m := kept.FindStringSubmatch(n.TextContent())
		if m == nil {
			return false
		}
		if i, _ := strconv.Atoi(m[1]); i < len(a) {
			at := tr.Mapping.Map(pos, 1)
			tr.SetNodeAttribute(at, a[i].name, a[i].value)
			tr.Delete(at+1, at+1+len([]rune(m[0])))
		}
		return false
	})
	return tr.Doc, tr.Err
}

// language is the one a code block's class names.
func language(pre *html.Node) string {
	for _, n := range []*html.Node{pre, firstChildElement(pre)} {
		if n == nil {
			continue
		}
		for _, c := range strings.Fields(attr(n, "class")) {
			if l, ok := strings.CutPrefix(c, "language-"); ok && l != "plaintext" && l != "plain" && l != "text" {
				return l
			}
		}
	}
	return ""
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

// embed makes a page or video shown in the note a card that leads there: showing it would load it from the web.
func (p *page) embed(n *html.Node) {
	src := attr(n, "src")
	low := strings.ToLower(strings.TrimSpace(src))
	href := ""
	if strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "//") {
		href = notedoc.WebAddress(src)
	}
	if href == "" {
		p.media(n, src, cmp.Or(attr(n, "alt"), attr(n, "title")))
		return
	}
	card := &html.Node{Type: html.ElementNode, Data: "p"}
	card.AppendChild(&html.Node{Type: html.TextNode, Data: notedoc.WrapNode(notedoc.Embed, map[string]string{"href": href, "title": strings.TrimSpace(attr(n, "title"))})})
	replace(n, card)
	lift(card)
}

// link makes a link to an attachment the attachment, and one to another note a link to it in the vault. Any other becomes its text.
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
	if to := p.im.linkedNote(p.name, href); to != "" {
		n.Attr = []html.Attribute{{Key: "href", Val: to}}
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

// formula puts a formula where the export drew it. The export has its source beside the drawing, or alone when it could not be drawn.
func formula(n *html.Node) {
	source, kind := "", notedoc.Formula
	for a := range n.Descendants() {
		if a.Data == "annotation" && attr(a, "encoding") == "application/x-tex" {
			source = strings.TrimSpace(text(a))
		}
	}
	drawn := n
	for a := n.Parent; a != nil; a = a.Parent {
		if hasClass(a, "katex") || hasClass(a, "math-node") {
			drawn = a // the outermost
		}
	}
	if source == "" && hasClass(drawn, "math-node") && find(drawn, "math") == nil {
		for _, p := range notedoc.Unwrap(text(drawn)) {
			source += p.Text
		}
		source = strings.TrimSpace(source)
	}
	if source == "" || drawn.Parent == nil {
		return
	}
	if hasClass(drawn, "math-block") {
		kind = notedoc.FormulaBlock
	}
	put := &html.Node{Type: html.TextNode, Data: notedoc.WrapNode(kind, map[string]string{"tex": source})}
	if kind == notedoc.FormulaBlock {
		p := &html.Node{Type: html.ElementNode, Data: "p"}
		p.AppendChild(put)
		put = p
	}
	replace(drawn, put)
	if put.Type == html.ElementNode {
		lift(put)
	}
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
