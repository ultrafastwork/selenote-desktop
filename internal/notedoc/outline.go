package notedoc

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// Heading is a line of a note's table of contents.
type Heading struct {
	// Level is from 1 to 6.
	Level int
	Text  string
	// Pos is where its text starts.
	Pos int
}

// Outline is the headings of a note from top to bottom, also those in folded sections. Empty ones are left out.
func Outline(doc *richeditor.Node) []Heading {
	var out []Heading
	doc.Descendants(func(n *richeditor.Node, pos int, _ *richeditor.Node, _ int) bool {
		if n.Type.Name == "heading" {
			if text := strings.Join(strings.Fields(n.TextBetween(0, n.Content.Size, " ", " ")), " "); text != "" {
				out = append(out, Heading{min(max(int(n.AttrNum("level")), 1), 6), text, pos + 1})
			}
		}
		return !n.IsTextblock()
	})
	return out
}
