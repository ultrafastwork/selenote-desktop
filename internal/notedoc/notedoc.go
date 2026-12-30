// Package notedoc is what a note can hold: the editor's document types, its commands, and what typing Markdown does.
//
// The app, the version history and the Notesnook import all read documents with the types given here. A type or an attribute that is taken away makes notes that use it impossible to open.
package notedoc

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// Options are what the app does for the editor.
type Options struct {
	// OpenLink opens a link the user follows.
	OpenLink func(href string)
	// EditLink lets the user write a link, for its key.
	EditLink func()
	// LinkNote lets the user choose a note to link to in place of the [[ just typed, which l is.
	LinkNote func(l Linked)
	// EditFormula lets the user write a formula: a new one, or the one there.
	EditFormula func(p Placed)
	// EditCard lets the user change the selected card.
	EditCard func(c Card)
	// NoMarkdown leaves typed Markdown as it is.
	NoMarkdown bool
	// Misspelled says which words to underline. Without it none are.
	Misspelled func(word string) bool
}

// noteScheme starts the address of a link to a note.
const noteScheme = "selenote-note"

// Extensions are the editor's parts.
func Extensions(o Options) []richeditor.Extension {
	// Typography rules would change what is typed about code, such as != and --.
	kit := richeditor.StarterKit(richeditor.StarterOptions{NoTypography: true, Link: richeditor.LinkOptions{Open: o.OpenLink, Protocols: []string{noteScheme}}})
	for i := range kit {
		kit[i].Rules = nil // markdown has its own
	}
	kit = append(kit,
		richeditor.TableKit(richeditor.TableOptions{}),
		richeditor.Details(),
		keys(o),
		codeKeys(),
		highlighting(),
		finding(),
		formulas(),
		embeds(),
	)
	kit = append(kit, looks()...)
	if o.Misspelled != nil {
		kit = append(kit, spelling(o.Misspelled))
	}
	if !o.NoMarkdown {
		kit = append(kit, markdown(o))
	}
	return kit
}

// Schema is the types alone, to read and write documents without an editor.
func Schema() (*richeditor.Schema, error) {
	built, err := richeditor.Build(Extensions(Options{})...)
	if err != nil {
		return nil, err
	}
	return built.Schema, nil
}

// keys bind what the editor's own parts do not, and go before them.
func keys(o Options) richeditor.Extension {
	return richeditor.Extension{Name: "selenoteKeys", Keys: func(*richeditor.Schema) map[string]richeditor.Command {
		out := map[string]richeditor.Command{
			"Mod-Shift-7": Toggle(OrderedList),
			"Mod-Shift-8": Toggle(BulletList),
			"Mod-Shift-9": Toggle(TaskList),
			"Mod-Shift-b": Toggle(Quote),
			"Mod-Alt-c":   Toggle(CodeBlock),
			"Mod-Alt-0":   Turn(Paragraph),
			"Mod-\\":      ClearFormatting,
		}
		for i, b := range Headings {
			out["Mod-Alt-"+string(rune('1'+i))] = Toggle(b)
		}
		if o.EditLink != nil {
			out["Mod-k"] = func(s *richeditor.State, dispatch func(*richeditor.Transaction)) bool {
				if !CanLink(s) {
					return false
				}
				if dispatch != nil {
					o.EditLink()
				}
				return true
			}
		}
		if o.EditFormula != nil {
			edit := func(only bool) command {
				return func(s *state, dispatch func(*transaction)) bool {
					if p := FormulaAt(s); !CanFormula(s) || only && !p.Exists {
						return false
					} else if dispatch != nil {
						o.EditFormula(p)
					}
					return true
				}
			}
			out["Mod-Shift-m"], out["Enter"] = edit(false), edit(true)
		}
		if o.EditCard != nil {
			next := out["Enter"]
			out["Enter"] = func(s *state, dispatch func(*transaction)) bool {
				if _, ok := s.Selection.(*richeditor.NodeSelection); ok {
					if c := CardAt(s); c.Exists {
						if dispatch != nil {
							o.EditCard(c)
						}
						return true
					}
				}
				return next != nil && next(s, dispatch)
			}
		}
		return out
	}}
}

// Address makes what a user wrote the address of a link, or "" when it is none that Selenote opens.
func Address(text string) string {
	text = strings.TrimSpace(text)
	low := strings.ToLower(text)
	for _, scheme := range []string{"https://", "http://", "mailto:"} {
		if strings.HasPrefix(low, scheme) {
			if len(text) == len(scheme) || strings.ContainsAny(text, " \t\n") {
				return ""
			}
			return text
		}
	}
	if strings.ContainsAny(text, " \t\n") || strings.Contains(text, "://") {
		return ""
	}
	name, _, _ := strings.Cut(text, "/")
	switch at := strings.IndexByte(name, '@'); {
	case at > 0 && strings.Contains(name[at:], ".") && name == text:
		return "mailto:" + text
	case at < 0 && !strings.HasPrefix(name, ".") && strings.Contains(strings.TrimRight(name, "."), "."), at < 0 && strings.HasPrefix(low, "localhost"):
		if host, port, ok := strings.Cut(name, ":"); ok && (host == "" || strings.Trim(port, "0123456789") != "") {
			return "" // another scheme
		}
		return "https://" + text
	}
	return ""
}
