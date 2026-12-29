package notedoc

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// Language is a language of code blocks: ID is what the document keeps.
type Language struct{ ID, Name string }

// Languages are the ones to choose from. Others can be typed after three backticks.
var Languages = []Language{
	{"bash", "Bash"}, {"c", "C"}, {"csharp", "C#"}, {"cpp", "C++"}, {"css", "CSS"}, {"diff", "Diff"}, {"docker", "Dockerfile"}, {"go", "Go"},
	{"html", "HTML"}, {"ini", "INI"}, {"java", "Java"}, {"javascript", "JavaScript"}, {"json", "JSON"}, {"kotlin", "Kotlin"}, {"lua", "Lua"}, {"markdown", "Markdown"},
	{"php", "PHP"}, {"powershell", "PowerShell"}, {"python", "Python"}, {"ruby", "Ruby"}, {"rust", "Rust"}, {"sql", "SQL"}, {"swift", "Swift"}, {"toml", "TOML"},
	{"typescript", "TypeScript"}, {"xml", "XML"}, {"yaml", "YAML"},
}

func lexer(name string) chroma.Lexer {
	if name == "" {
		return nil
	}
	return lexers.Get(name)
}

// LanguageID is the ID for a language's name or alias, such as "js". One that Selenote does not know stays as it is.
func LanguageID(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, l := range Languages {
		if l.ID == name {
			return name
		}
	}
	if known := lexer(name); known != nil {
		for _, l := range Languages {
			if lexer(l.ID) == known {
				return l.ID
			}
		}
	}
	return name
}

// LanguageName is what to call a code block's language.
func LanguageName(id string) string {
	if id == "" {
		return "Plain text"
	}
	for _, l := range Languages {
		if l.ID == LanguageID(id) {
			return l.Name
		}
	}
	if known := lexer(id); known != nil {
		return known.Config().Name
	}
	return id
}

// SetLanguage sets the language of the code block the selection is in.
func SetLanguage(name string) command {
	return func(s *state, dispatch func(*transaction)) bool {
		r := s.Selection.FromPos()
		if r.Parent().Type.Name != string(CodeBlock) {
			return false
		}
		if dispatch != nil {
			var id any
			if name != "" {
				id = LanguageID(name)
			}
			tr := s.Tr()
			tr.SetNodeAttribute(r.Before(r.Depth), "language", id)
			dispatch(tr)
		}
		return true
	}
}

const indent = "  "

// codeKeys are the keys that work differently in a code block.
func codeKeys() richeditor.Extension {
	return richeditor.Extension{Name: "selenoteCode", Keys: func(*richeditor.Schema) map[string]richeditor.Command {
		return map[string]richeditor.Command{"Tab": shift(true), "Shift-Tab": shift(false), "Enter": newLine, "Mod-a": selectCode}
	}}
}

// inBlock is the code block that holds the whole selection, and where its text starts.
func inBlock(s *state) (code string, start int, ok bool) {
	from, to := s.Selection.FromPos(), s.Selection.ToPos()
	if from.Parent().Type.Name != string(CodeBlock) || !from.SameParent(to) {
		return "", 0, false
	}
	return from.Parent().TextContent(), from.Start(from.Depth), true
}

// shift indents the selected lines or takes an indent away. Without a selection, indenting is typing one.
func shift(in bool) command {
	return func(s *state, dispatch func(*transaction)) bool {
		_, start, ok := inBlock(s)
		if !ok {
			return false
		}
		if dispatch == nil {
			return true
		}
		tr := s.Tr()
		if in && s.Selection.Empty() {
			dispatch(tr.InsertText(indent, s.Selection.From(), s.Selection.From()).ScrollIntoView())
			return true
		}
		n := s.Selection.FromPos().Parent()
		from, to := s.Selection.From()-start, s.Selection.To()-start
		at := start
		type line struct {
			at   int
			text string
		}
		var lines []line
		for text := range strings.SplitSeq(n.TextContent(), "\n") {
			end := at - start + width(text)
			if end >= from && at-start <= to && (at-start < to || from == to || at-start == from) {
				lines = append(lines, line{at, text})
			}
			at += width(text) + 1
		}
		for i := len(lines) - 1; i >= 0; i-- {
			l := lines[i]
			if in {
				if l.text != "" {
					tr.Insert(l.at, s.Schema.Text(indent))
				}
				continue
			}
			cut := 0
			if strings.HasPrefix(l.text, "\t") {
				cut = 1
			} else {
				for cut < len(indent) && cut < len(l.text) && l.text[cut] == ' ' {
					cut++
				}
			}
			if cut > 0 {
				tr.Delete(l.at, l.at+cut)
			}
		}
		if tr.DocChanged() {
			dispatch(tr.ScrollIntoView())
		}
		return true
	}
}

// newLine keeps the indent of the line before. After a line of nothing but an indent it starts an empty one, so that Enter pressed again and again still leaves the block.
func newLine(s *state, dispatch func(*transaction)) bool {
	_, start, ok := inBlock(s)
	if !ok {
		return false
	}
	before := s.Selection.FromPos().Parent().TextBetween(0, s.Selection.From()-start, "", "")
	line := before[strings.LastIndexByte(before, '\n')+1:]
	space := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	if space == "" {
		return false
	}
	if dispatch != nil {
		from, text := s.Selection.From(), "\n"+space
		if line == space {
			from, text = from-len(space), "\n"
		}
		dispatch(s.Tr().InsertText(text, from, s.Selection.To()).ScrollIntoView())
	}
	return true
}

// selectCode selects all of the block's code, and lets the next press select the note.
func selectCode(s *state, dispatch func(*transaction)) bool {
	code, start, ok := inBlock(s)
	if !ok || code == "" || s.Selection.To()-s.Selection.From() == width(code) {
		return false
	}
	if dispatch != nil {
		tr := s.Tr()
		dispatch(tr.SetSelection(richeditor.TextSelectionAt(tr.Doc, start, start+width(code))))
	}
	return true
}

// maxColored is the longest code that gets colors, as they are found again at each change.
const maxColored = 40_000

// CodeColors are the names of the colors in code. The app's theme gives each a color as "code-" and its name.
var CodeColors = []string{"comment", "keyword", "string", "number", "name", "type", "removed"}

func colorOf(t chroma.TokenType) string {
	switch t {
	case chroma.KeywordType, chroma.NameBuiltin, chroma.NameClass, chroma.NameException, chroma.NameNamespace:
		return "type"
	case chroma.KeywordConstant, chroma.NameConstant:
		return "number"
	case chroma.NameFunction, chroma.NameDecorator, chroma.NameTag, chroma.NameAttribute, chroma.NameProperty, chroma.NameVariable, chroma.GenericHeading, chroma.GenericSubheading:
		return "name"
	case chroma.OperatorWord:
		return "keyword"
	case chroma.GenericDeleted:
		return "removed"
	case chroma.GenericInserted:
		return "string"
	}
	switch {
	case t.InCategory(chroma.Comment):
		return "comment"
	case t.InCategory(chroma.Keyword):
		return "keyword"
	case t.InSubCategory(chroma.LiteralNumber):
		return "number"
	case t.InSubCategory(chroma.LiteralString):
		return "string"
	}
	return ""
}

// colored is a run of code in one color.
type colored struct {
	from, to int
	color    string
}

func colorize(language, code string) []colored {
	l := lexer(language)
	if l == nil || len(code) > maxColored {
		return nil
	}
	tokens, err := l.Tokenise(&chroma.TokeniseOptions{State: "root"}, code)
	if err != nil {
		return nil
	}
	var out []colored
	at := 0
	for t := tokens(); t != chroma.EOF; t = tokens() {
		end := at + width(t.Value)
		if color := colorOf(t.Type); color != "" {
			if n := len(out); n > 0 && out[n-1].to == at && out[n-1].color == color {
				out[n-1].to = end
			} else {
				out = append(out, colored{at, end, color})
			}
		}
		at = end
	}
	return out
}

// highlighting colors code blocks. The colors are not in the document.
func highlighting() richeditor.Extension {
	return richeditor.Extension{Name: "selenoteHighlighting", Plugins: func(*richeditor.Schema) []*richeditor.Plugin {
		known := map[*richeditor.Node][]colored{} // nodes never change
		return []*richeditor.Plugin{{Key: "selenoteHighlighting", Decorations: func(s *state) []richeditor.Decoration {
			var out []richeditor.Decoration
			next := map[*richeditor.Node][]colored{}
			s.Doc.Descendants(func(n *richeditor.Node, pos int, _ *richeditor.Node, _ int) bool {
				if n.Type.Name != string(CodeBlock) {
					return !n.IsTextblock()
				}
				runs, ok := known[n]
				if !ok {
					runs = colorize(n.AttrStr("language"), n.TextContent())
				}
				next[n] = runs
				for _, c := range runs {
					if to := min(c.to, n.Content.Size); c.from < to {
						out = append(out, richeditor.Decoration{From: pos + 1 + c.from, To: pos + 1 + to, Class: "text-code-" + c.color})
					}
				}
				return false
			})
			known = next
			return out
		}}}
	}}
}
