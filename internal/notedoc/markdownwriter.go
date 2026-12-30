package notedoc

import (
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// These stand around the number of a text that the Markdown writer must not touch. They are for private use, so no text has a meaning for them.
const rawOpen, rawEnd = '\ue110', '\ue111'

// Markdown writes a document for programs that do not know Selenote: formulas as TeX between dollars, cards as links, and only the name of an attachment. A link to another note becomes its text, as it leads nowhere outside.
func Markdown(doc *richeditor.Node) string {
	schema := doc.Type.Schema
	var raw []string
	keep := func(text string, marks []*richeditor.Mark) *richeditor.Node {
		raw = append(raw, text)
		return schema.Text(string(rawOpen)+strconv.Itoa(len(raw)-1)+string(rawEnd), marks...)
	}
	block := func(n, text *richeditor.Node) []*richeditor.Node {
		if n.IsBlock() {
			text = schema.Nodes["paragraph"].Create(nil, richeditor.FragmentFrom(text), nil)
		}
		return []*richeditor.Node{text}
	}
	plain := mapNodes(doc, func(n *richeditor.Node) ([]*richeditor.Node, bool) {
		switch name := n.Type.Name; {
		case n.IsText():
			var marks []*richeditor.Mark
			for _, m := range n.Marks {
				if href, _ := m.Attrs["href"].(string); !strings.HasPrefix(href, noteScheme+":") {
					marks = append(marks, m)
				}
			}
			text := strings.NewReplacer(string(rawOpen), "", string(rawEnd), "").Replace(n.Text)
			if text == "" {
				return nil, true
			}
			return []*richeditor.Node{schema.Text(text, marks...)}, true
		case name == Formula:
			return block(n, keep("$"+n.AttrStr("tex")+"$", n.Marks)), true
		case name == FormulaBlock:
			return block(n, keep("$$"+n.AttrStr("tex")+"$$", nil)), true
		case name == Embed:
			title := n.AttrStr("title")
			if title == "" {
				title = n.AttrStr("href")
			}
			return block(n, schema.Text(title, schema.Marks["link"].Create(richeditor.Attrs{"href": n.AttrStr("href")}))), true
		case name == "image" || name == "inlineImage":
			src, alt := n.AttrStr("src"), n.AttrStr("alt")
			if low := strings.ToLower(src); strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://") {
				if alt == "" {
					alt = src
				}
				return block(n, schema.Text(alt, schema.Marks["link"].Create(richeditor.Attrs{"href": src}))), true // as a picture it would load by itself
			}
			return block(n, schema.Text("[Attachment: "+alt+"]")), true
		}
		return nil, false
	})
	out := richeditor.WriteMarkdown(plain)
	for i, text := range raw {
		out = strings.Replace(out, string(rawOpen)+strconv.Itoa(i)+string(rawEnd), text, 1)
	}
	return out
}
