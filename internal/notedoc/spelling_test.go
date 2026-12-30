package notedoc

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

func TestWords(t *testing.T) {
	text := func(s string, mark string) string {
		marks := ""
		if mark != "" {
			marks = `,"marks":[{"type":"` + mark + `"` + map[string]string{"link": `,"attrs":{"href":"https://example.com"}`}[mark] + `}]`
		}
		return `{"type":"text","text":"` + s + `"` + marks + `}`
	}
	doc := `{"type":"doc","content":[
		{"type":"paragraph","content":[` + text(`Saya don’t suka 😀 kata-kata, b`, "") + `,` + text("ol", "bold") + `,` + text("d dan/atau ", "") + `,` + text("kode", "code") + `,` + text(" x ", "") + `,` + text("tautan", "link") + `]},
		{"type":"codeBlock","content":[` + text("func", "") + `]},
		{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[` + text(`me@example.com https://a.b/c contoh.txt #tag C:\\dir abc123 JavaScript HTML 日本 (akhir).`, "") + `]}]}]}]}`
	e, err := richeditor.NewSession(richeditor.SessionConfig{Extensions: Extensions(Options{Misspelled: func(w string) bool { return w == "akhir" || w == "suka" }}), JSON: doc})
	if err != nil {
		t.Fatal(err)
	}
	s := e.State()
	want := []string{"Saya", "don't", "suka", "kata", "bold", "dan", "atau", "akhir"}
	if got := Words(s.Doc); !slices.Equal(got, want) {
		t.Errorf("the words are %q, want %q", got, want)
	}
	for pos := range s.Doc.Content.Size {
		if w, ok := WordAt(s.Doc, pos); ok && w.Text != "don't" {
			if got := s.Doc.TextBetween(w.From, w.To, "", ""); got != w.Text {
				t.Errorf("at %d is %q, not %q", pos, got, w.Text)
			}
		}
	}

	marked := func() (out []string) {
		s := e.State()
		for _, p := range s.Plugins {
			if p.Key == spellingKey {
				for _, d := range p.Decorations(s) {
					out = append(out, s.Doc.TextBetween(d.From, d.To, "", ""))
				}
			}
		}
		return out
	}
	if got := marked(); !slices.Equal(got, []string{"suka", "akhir"}) {
		t.Errorf("underlined are %q", got)
	}
	var suka Word
	for pos := range s.Doc.Content.Size {
		if w, ok := WordAt(s.Doc, pos); ok && w.Text == "suka" {
			suka = w
		}
	}
	e.Dispatch(s.Tr().SetSelection(richeditor.TextSelectionAt(s.Doc, suka.To, suka.To)))
	if got := marked(); !slices.Equal(got, []string{"akhir"}) {
		t.Errorf("with the cursor behind the word, underlined are %q", got)
	}
	ReplaceWord(e, Word{suka.From, suka.To, "other"}, "wrong")
	ReplaceWord(e, suka, "senang")
	if got := Words(e.State().Doc); got[2] != "senang" {
		t.Errorf("the words are now %q", got)
	}
}
