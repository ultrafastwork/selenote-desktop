package notedoc

import (
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// Word is a word of a note that a spell checker can say something about.
type Word struct {
	From, To int
	Text     string
}

const spellingKey = "selenoteSpelling"

// spelling underlines the words that wrong says are misspelled. The marks are not in the document. A word is left alone while the user is still at its end.
func spelling(wrong func(word string) bool) richeditor.Extension {
	return richeditor.Extension{Name: spellingKey, Plugins: func(*richeditor.Schema) []*richeditor.Plugin {
		known := map[*richeditor.Node][]Word{} // nodes never change
		return []*richeditor.Plugin{{Key: spellingKey, Decorations: func(s *state) []richeditor.Decoration {
			at := -1
			if s.Selection.Empty() {
				at = s.Selection.Head()
			}
			var out []richeditor.Decoration
			next := map[*richeditor.Node][]Word{}
			eachText(s.Doc, func(n *richeditor.Node, start int) {
				words, ok := known[n]
				if !ok {
					words = wordsOf(n)
				}
				next[n] = words
				for _, w := range words {
					if start+w.To != at && wrong(w.Text) {
						out = append(out, richeditor.Decoration{From: start + w.From, To: start + w.To, Class: "underline decoration-wavy decoration-danger"})
					}
				}
			})
			known = next
			return out
		}}}
	}}
}

// Respell draws the marks again, after what is known of the words has changed.
func Respell(e *richeditor.Session) {
	e.Dispatch(e.State().Tr().SetMeta(spellingKey, true))
}

// eachText goes through the blocks of text that is not code. start is the position of a block's first letter.
func eachText(doc *richeditor.Node, do func(n *richeditor.Node, start int)) {
	doc.Descendants(func(n *richeditor.Node, pos int, _ *richeditor.Node, _ int) bool {
		if !n.IsTextblock() {
			return true
		}
		if !n.Type.Spec.Code {
			do(n, pos+1)
		}
		return false
	})
}

// Words are the different words of a note.
func Words(doc *richeditor.Node) []string {
	var out []string
	seen := map[string]bool{}
	eachText(doc, func(n *richeditor.Node, _ int) {
		for _, w := range wordsOf(n) {
			if !seen[w.Text] {
				seen[w.Text] = true
				out = append(out, w.Text)
			}
		}
	})
	return out
}

// WordAt is the word at a position.
func WordAt(doc *richeditor.Node, pos int) (found Word, ok bool) {
	eachText(doc, func(n *richeditor.Node, start int) {
		if ok || pos < start || pos > start+n.Content.Size {
			return
		}
		for _, w := range wordsOf(n) {
			if start+w.From <= pos && pos <= start+w.To {
				found, ok = Word{start + w.From, start + w.To, w.Text}, true
				return
			}
		}
	})
	return found, ok
}

// ReplaceWord writes text in place of a word, in its looks, unless the note changed there since.
func ReplaceWord(e *richeditor.Session, w Word, text string) {
	s := e.State()
	if now, ok := WordAt(s.Doc, w.From); !ok || now != w || !e.Editable() {
		return
	}
	e.Dispatch(s.Tr().InsertText(text, w.From, w.To).ScrollIntoView())
}

// wordsOf finds the words in a block of text, by their places in it. It leaves out code, links, addresses, names of files, and what has digits or capitals inside.
func wordsOf(block *richeditor.Node) (out []Word) {
	var b strings.Builder
	for _, n := range block.Content.Content {
		if n.IsText() && !hasMark(n, "code") && !hasMark(n, "link") {
			b.WriteString(n.Text)
			continue
		}
		for range n.NodeSize() {
			b.WriteRune(hidden)
		}
	}
	text := []rune(b.String())
	at := 0 // in UTF-16, as positions are
	for i := 0; i < len(text); {
		if unicode.IsSpace(text[i]) || text[i] == hidden {
			at++
			i++
			continue
		}
		end := i
		for end < len(text) && !unicode.IsSpace(text[end]) && text[end] != hidden {
			end++
		}
		part := text[i:end]
		if prose(part) {
			out = append(out, split(part, at)...)
		}
		for _, r := range part {
			at += utf16.RuneLen(r)
		}
		i = end
	}
	return out
}

// prose reports whether what stands between two spaces is written for people: not an address, a path or a tag.
func prose(part []rune) bool {
	s := string(part)
	if strings.ContainsAny(s, `@\_=<>{}$`) || strings.Contains(s, "://") || strings.HasPrefix(s, "#") || strings.HasPrefix(s, "/") || strings.Count(s, "/") > 1 {
		return false
	}
	for i := 1; i+1 < len(part); i++ {
		if part[i] == '.' && inWord(part[i-1]) && inWord(part[i+1]) {
			return false
		}
	}
	return true
}

func inWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) }

func apostrophe(r rune) bool { return r == '\'' || r == '’' }

// split finds the words in a part without spaces that starts at a place.
func split(part []rune, at int) (out []Word) {
	for i := 0; i < len(part); {
		if !inWord(part[i]) {
			at += utf16.RuneLen(part[i])
			i++
			continue
		}
		end, size := i, 0
		for end < len(part) && (inWord(part[end]) || apostrophe(part[end]) && end+1 < len(part) && inWord(part[end+1])) {
			size += utf16.RuneLen(part[end])
			end++
		}
		if word := part[i:end]; checkable(word) {
			out = append(out, Word{at, at + size, strings.ReplaceAll(string(word), "’", "'")})
		}
		at += size
		i = end
	}
	return out
}

// checkable leaves out single letters, abbreviations, names such as JavaScript, and scripts that put no spaces between words.
func checkable(word []rune) bool {
	letters, capitals := 0, 0
	for i, r := range word {
		switch {
		case unicode.IsDigit(r), unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar):
			return false
		case unicode.IsLetter(r):
			letters++
			if i > 0 && unicode.IsUpper(r) {
				capitals++
			}
		}
	}
	return letters > 1 && capitals == 0
}
