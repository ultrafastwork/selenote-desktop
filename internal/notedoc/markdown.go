package notedoc

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

const markdownKey = "selenoteMarkdown"

// hidden stands for each position that is no text a rule may read: code, and what is not text.
const hidden = '\uFFFC'

// markdown turns Markdown into what it means as it is typed.
//
// The typed text goes in first and the change is an undo step of its own, so undo brings back exactly what was typed. Backspace right after a change does the same.
func markdown(o Options) richeditor.Extension {
	linkNote := o.LinkNote
	// Before the others: Backspace must bring back the text before it deletes anything.
	return richeditor.Extension{Name: markdownKey, Priority: 1000, Plugins: func(*richeditor.Schema) []*richeditor.Plugin {
		return []*richeditor.Plugin{{Key: markdownKey,
			Init: func(*state) any { return false },
			Apply: func(tr *transaction, was any, _, _ *state) any {
				if tr.Meta(markdownKey) != nil {
					return true
				}
				return was == true && !tr.DocChanged() && !tr.SelectionSet()
			},
			HandleTextInput: func(v *richeditor.Session, from, to int, text string) bool {
				r := v.State().Doc.Resolve(from)
				if !r.Parent().IsTextblock() || r.Parent().Type.Spec.Code || text == "" {
					return false
				}
				before := visible(r) + text
				if marksHere(v.State())["code"] {
					return false
				}
				if linkNote != nil && text == "[" && notesStart(before) {
					tr := v.State().Tr().InsertText(text, from, to)
					tr.Origin = richeditor.OriginInput
					v.Dispatch(tr.ScrollIntoView())
					end := v.State().Selection.From()
					linkNote(Linked{From: end - 2, To: end, Text: "[["})
					return true
				}
				change := blockRule(before)
				if change == nil {
					change = inlineRule(before)
				}
				if change == nil {
					return false
				}
				tr := v.State().Tr().InsertText(text, from, to)
				tr.Origin = richeditor.OriginInput
				v.Dispatch(tr.ScrollIntoView())
				convert(v, change)
				return true
			},
			HandleKeyDown: func(v *richeditor.Session, key string) bool {
				switch key {
				case "Backspace":
					return v.State().PluginState(markdownKey) == true && v.Run(richeditor.Undo)
				case "Enter":
					sel, ok := v.State().Selection.(*richeditor.TextSelection)
					if !ok || !sel.Empty() || sel.FromPos().Parent().Type.Name != "paragraph" || sel.FromPos().ParentOffset != sel.FromPos().Parent().Content.Size {
						return false
					}
					line := visible(sel.FromPos())
					if line == "$$" && o.EditFormula != nil {
						at := sel.FromPos()
						o.EditFormula(Placed{From: at.Start(at.Depth), To: at.Pos, Block: true, text: line})
						return true
					}
					change := enterRule(line)
					return change != nil && convert(v, change)
				}
				return false
			}}}
	}}
}

// convert runs a change as an undo step of its own.
func convert(v *richeditor.Session, change command) bool {
	done := change(v.State(), func(tr *transaction) {
		tr.Origin = richeditor.OriginInput
		v.Dispatch(richeditor.CloseHistory(tr).ScrollIntoView())
	})
	if done {
		// What is typed next is another step. This comes after what other parts add to the change.
		v.Dispatch(richeditor.CloseHistory(v.State().Tr()).SetMeta(markdownKey, true))
	}
	return done
}

// marksHere are the marks typed text takes.
func marksHere(s *state) map[string]bool {
	marks := s.StoredMarks
	if marks == nil {
		marks = s.Selection.FromPos().MarksHere()
	}
	out := map[string]bool{}
	for _, m := range marks {
		out[m.Type.Name] = true
	}
	return out
}

// visible is the text before r in its block, as long in UTF-16 as it is in positions.
func visible(r *richeditor.ResolvedPos) string {
	var b strings.Builder
	for _, n := range r.Parent().Content.Cut(0, r.ParentOffset).Content {
		if n.IsText() && !hasMark(n, "code") {
			b.WriteString(n.Text)
			continue
		}
		for range n.NodeSize() {
			b.WriteRune(hidden)
		}
	}
	return b.String()
}

func hasMark(n *richeditor.Node, name string) bool {
	for _, m := range n.Marks {
		if m.Type.Name == name {
			return true
		}
	}
	return false
}

func width(text string) int {
	n := 0
	for _, r := range text {
		n += utf16.RuneLen(r)
	}
	return n
}

var (
	headingStart = regexp.MustCompile(`^(#{1,6})\s$`)
	quoteStart   = regexp.MustCompile(`^>\s$`)
	bulletStart  = regexp.MustCompile(`^[-+*]\s$`)
	numberStart  = regexp.MustCompile(`^(\d{1,9})[.)]\s$`)
	taskStart    = regexp.MustCompile(`^\[([ xX]?)\]\s$`)
	fenceStart   = regexp.MustCompile("^(?:```|~~~)([\\w+#.-]*)\\s$")
	fenceLine    = regexp.MustCompile("^(?:```|~~~)([\\w+#.-]*)$")
	dividerStart = regexp.MustCompile(`^(?:---|(?:\*\*\*|___)\s)$`)
	dividerLine  = regexp.MustCompile(`^(?:\*\*\*|___)$`)
)

// blockRule is what the text at the start of a block, up to the caret, turns it into.
func blockRule(before string) command {
	if m := headingStart.FindStringSubmatch(before); m != nil {
		return without(before, func(s *state, dispatch func(*transaction)) bool {
			// A list's item starts with a paragraph, and the text stays there.
			return richeditor.SetBlockType(s.Schema.Nodes["heading"], richeditor.Attrs{"level": len(m[1])})(s, dispatch)
		})
	}
	if quoteStart.MatchString(before) {
		return wrap(before, Quote, nil, nil)
	}
	if bulletStart.MatchString(before) {
		return wrap(before, BulletList, nil, nil)
	}
	if m := numberStart.FindStringSubmatch(before); m != nil {
		start, _ := strconv.Atoi(m[1])
		return wrap(before, OrderedList, richeditor.Attrs{"start": start}, func(list *richeditor.Node) bool { return int(list.AttrNum("start"))+list.ChildCount() == start })
	}
	if m := taskStart.FindStringSubmatch(before); m != nil {
		return without(before, task(strings.EqualFold(m[1], "x")))
	}
	if m := fenceStart.FindStringSubmatch(before); m != nil {
		return without(before, fence(m[1]))
	}
	if dividerStart.MatchString(before) {
		return divider(before)
	}
	return nil
}

// enterRule is what Enter after a whole paragraph turns it into.
func enterRule(line string) command {
	if m := fenceLine.FindStringSubmatch(line); m != nil {
		return without(line, fence(m[1]))
	}
	if dividerLine.MatchString(line) {
		return divider(line)
	}
	return nil
}

// without deletes the Markdown at the start of the block, then runs c.
func without(text string, c command) command {
	return richeditorChain(func(s *state, dispatch func(*transaction)) bool {
		if dispatch != nil {
			at := s.Selection.FromPos()
			dispatch(s.Tr().Delete(at.Start(at.Depth), at.Start(at.Depth)+width(text)))
		}
		return true
	}, c)
}

// richeditorChain is Chain that changes nothing unless every command applies.
func richeditorChain(cmds ...command) command {
	return func(s *state, dispatch func(*transaction)) bool {
		c := richeditor.Chain(cmds...)
		return c(s, nil) && (dispatch == nil || c(s, dispatch))
	}
}

func wrap(text string, b Block, attrs richeditor.Attrs, join func(*richeditor.Node) bool) command {
	return func(s *state, dispatch func(*transaction)) bool {
		at := s.Selection.FromPos()
		if at.Parent().Type.Name != "paragraph" {
			return false
		}
		start := at.Start(at.Depth)
		rule := richeditor.WrappingInputRule(nil, s.Schema.Nodes[string(b)], func([]string) richeditor.Attrs { return attrs },
			func(_ []string, before *richeditor.Node) bool { return join == nil || join(before) })
		tr := rule.Handler(s, nil, start, start+width(text))
		if tr == nil || tr.Err != nil {
			return false
		}
		if dispatch != nil {
			dispatch(tr)
		}
		return true
	}
}

// task makes a paragraph a task, also the one a list's item starts with: "- " made that before the box was typed.
func task(checked bool) command {
	return func(s *state, dispatch func(*transaction)) bool {
		at := s.Selection.FromPos()
		if at.Parent().Type.Name != "paragraph" {
			return false
		}
		become := richeditor.WrapInList(s.Schema.Nodes[string(TaskList)], nil)
		if d, name := container(at); isList(name) && d == at.Depth-2 {
			switch {
			case at.Index(at.Depth-1) != 0:
				return false
			case name == string(TaskList):
				become = func(*state, func(*transaction)) bool { return true }
			case at.Node(d).ChildCount() == 1:
				become = convertList(d, TaskList)
			default:
				become = richeditor.Chain(richeditor.LiftListItem(itemOf(s, name)), become)
			}
		}
		return richeditorChain(become, func(s *state, dispatch func(*transaction)) bool {
			at := s.Selection.FromPos()
			if at.Depth < 2 || at.Node(at.Depth-1).Type.Name != "taskItem" {
				return false
			}
			if dispatch != nil {
				tr := s.Tr()
				tr.SetNodeAttribute(at.Before(at.Depth-1), "checked", checked)
				dispatch(tr)
			}
			return true
		})(s, dispatch)
	}
}

func fence(language string) command {
	return func(s *state, dispatch func(*transaction)) bool {
		if s.Selection.FromPos().Parent().Type.Name != "paragraph" {
			return false
		}
		return richeditor.Chain(toCode, SetLanguage(language))(s, dispatch)
	}
}

func divider(text string) command {
	return func(s *state, dispatch func(*transaction)) bool {
		at := s.Selection.FromPos()
		n := at.Parent()
		if n.Type.Name != "paragraph" || !at.Node(at.Depth-1).CanReplaceWith(at.Index(at.Depth-1), at.Index(at.Depth-1), s.Schema.Nodes[string(Divider)], nil) {
			return false
		}
		if dispatch != nil {
			// The line goes before the paragraph, which keeps what followed the caret.
			start := at.Start(at.Depth)
			tr := s.Tr()
			tr.Delete(start, start+width(text)).Insert(at.Before(at.Depth), s.Schema.Nodes[string(Divider)].Create(nil, nil, nil))
			dispatch(tr)
		}
		return true
	}
}

// pairs are the marks that the same characters on both sides make.
var pairs = map[string][]string{
	"*": {"italic"}, "**": {"bold"}, "***": {"bold", "italic"},
	"_": {"italic"}, "__": {"bold"}, "___": {"bold", "italic"},
	"~~": {"strike"}, "==": {"highlight"},
	"`": {"code"}, "``": {"code"},
}

// inlineRule is what the characters before the caret close.
func inlineRule(before string) command {
	last, _ := utf8.DecodeLastRuneInString(before)
	if last == ')' {
		return linkRule(before)
	}
	if last == '$' {
		return formulaRule(before)
	}
	if !strings.ContainsRune("*_~=`", last) {
		return nil
	}
	mark := string(last)
	inner := strings.TrimRight(before, mark)
	delimiter := before[len(inner):]
	names := pairs[delimiter]
	if names == nil || inner == "" {
		return nil
	}
	if end, _ := utf8.DecodeLastRuneInString(inner); last != '`' && unicode.IsSpace(end) {
		return nil
	}
	open := opening(inner, delimiter)
	if open < 0 {
		return nil
	}
	content := inner[open+len(delimiter):]
	if last == '`' {
		if strings.TrimSpace(content) == "" || strings.ContainsRune(content, hidden) {
			return nil
		}
	} else if inCode(before[:open]) || inAddress(before[:open]) {
		return nil
	}
	return func(s *state, dispatch func(*transaction)) bool {
		at := s.Selection.FromPos()
		end := at.Pos - width(delimiter)
		start := at.Start(at.Depth) + width(before[:open])
		if dispatch == nil {
			return true
		}
		tr := s.Tr()
		tr.Delete(end, at.Pos).Delete(start, start+width(delimiter))
		end -= width(delimiter)
		for _, name := range names {
			tr.AddMark(start, end, s.Schema.Marks[name].Create(nil))
		}
		for _, name := range names {
			tr.RemoveStoredMark(s.Schema.Marks[name])
		}
		dispatch(tr)
		return true
	}
}

// opening finds the last place in text where delimiter opens, -1 when there is none. It opens after a space or punctuation, so that 2*3*4 and snake_case_names stay, and before something else than a space.
func opening(text, delimiter string) int {
	c := delimiter[0]
	for end := len(text); end > 0; {
		at := strings.LastIndexByte(text[:end], c)
		if at < 0 {
			return -1
		}
		start := at
		for start > 0 && text[start-1] == c {
			start--
		}
		end = start
		if at+1-start != len(delimiter) || at+1 == len(text) {
			continue
		}
		next, _ := utf8.DecodeRuneInString(text[at+1:])
		before, size := utf8.DecodeLastRuneInString(text[:start])
		if c != '`' && unicode.IsSpace(next) || size > 0 && (before == '\\' || before == hidden || unicode.IsLetter(before) || unicode.IsNumber(before)) {
			continue
		}
		return start
	}
	return -1
}

// inCode says that text ends in code whose closing backtick is not typed yet.
func inCode(text string) bool { return opening(text, "`") >= 0 || opening(text, "``") >= 0 }

// inAddress says that text ends in a web address.
func inAddress(text string) bool {
	return strings.Contains(text[strings.LastIndexFunc(text, unicode.IsSpace)+1:], "://")
}

// notesStart says that text ends in the [[ that starts a link to a note. After a letter it is more likely code, as in a[[1]].
func notesStart(text string) bool {
	start, ok := strings.CutSuffix(text, "[[")
	if !ok {
		return false
	}
	last, size := utf8.DecodeLastRuneInString(start)
	return (size == 0 || unicode.IsSpace(last) || strings.ContainsRune("(\"'", last)) && !inCode(start)
}

// linkRule makes [text](address) a link. An image, ![text](address), stays text: showing it would load it from the web.
func linkRule(before string) command {
	middle := strings.LastIndex(before, "](")
	if middle < 0 {
		return nil
	}
	target := strings.TrimSuffix(before[middle+2:], ")")
	if strings.Count(target, "(") != strings.Count(target, ")") {
		return nil // the address holds this one
	}
	href := Address(strings.TrimSuffix(strings.TrimPrefix(target, "<"), ">"))
	if href == "" || strings.ContainsRune(target, hidden) {
		return nil
	}
	open, depth := -1, 1
	for i := middle - 1; i >= 0 && open < 0; i-- {
		switch before[i] {
		case ']':
			depth++
		case '[':
			if depth--; depth == 0 {
				open = i
			}
		}
	}
	if open < 0 || strings.TrimSpace(before[open+1:middle]) == "" || strings.HasSuffix(before[:open], "!") || strings.HasSuffix(before[:open], `\`) || inCode(before[:open]) {
		return nil
	}
	return func(s *state, dispatch func(*transaction)) bool {
		if dispatch == nil {
			return true
		}
		t := s.Schema.Marks["link"]
		at := s.Selection.FromPos()
		start := at.Start(at.Depth) + width(before[:open])
		textEnd := at.Start(at.Depth) + width(before[:middle])
		tr := s.Tr()
		tr.Delete(textEnd, at.Pos).Delete(start, start+1)
		tr.RemoveMark(start, textEnd-1, nil, t).AddMark(start, textEnd-1, t.Create(richeditor.Attrs{"href": href}))
		dispatch(tr.RemoveStoredMark(t))
		return true
	}
}
