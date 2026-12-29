package notedoc

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

func TestOutline(t *testing.T) {
	s := open(t, `<h1>One <b>bold</b></h1><p>text</p><h3></h3><blockquote><h2>Quoted</h2></blockquote><details><summary>fold</summary><h4>Folded<br>twice</h4></details>`)
	var got []string
	for _, h := range Outline(s.State().Doc) {
		got = append(got, fmt.Sprint(h.Level, " ", h.Text))
		// The caret goes to the position.
		s.Dispatch(s.State().Tr().SetSelection(richeditor.TextSelectionAt(s.State().Doc, h.Pos, h.Pos)))
		if in := s.State().Selection.FromPos().Parent(); in.Type.Name != "heading" || int(in.AttrNum("level")) != h.Level {
			t.Errorf("%q starts in a %s", h.Text, in.Type.Name)
		}
	}
	want(t, "outline", strings.Join(got, "|"), "1 One bold|2 Quoted|4 Folded twice")
}
