package main

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/spell"
)

const spellDelay = 300 * time.Millisecond

// newSpeller makes the spell checker. Tests have their own, which knows the same words on every computer.
var newSpeller = spell.New

// spelling is what the app knows of the words in its notes. It is forgotten as the vault locks.
type spelling struct {
	checker   spell.Checker
	languages *core.Signal[[]spell.Language] // that Windows can check
	words     *core.Signal[[]string]         // the user's own
	own       map[string]bool                // the same in small letters
	wrong     map[string]bool                // whether a word that was checked is misspelled
	round     int                            // counts the times all of it became void
	busy      bool
	stop      func() bool
}

func newSpelling(app *core.Scope) spelling {
	return spelling{checker: newSpeller(), wrong: map[string]bool{}, own: map[string]bool{},
		languages: core.NewSignalFunc(app, []spell.Language(nil), slices.Equal[[]spell.Language]),
		words:     core.NewSignalFunc(app, []string(nil), slices.Equal[[]string])}
}

var languageTags = regexp.MustCompile(`^[A-Za-z0-9-]+(,[A-Za-z0-9-]+)*$`)

// noLanguage stands for none at all, as "" is the user's own in Windows.
const noLanguage = "none"

// spellsIn reports whether words are checked in a language.
func (p prefs) spellsIn(l spell.Language) bool {
	if p.Languages == "" {
		return l.Usual
	}
	return slices.Contains(strings.Split(p.Languages, ","), l.Tag)
}

func (s *state) setLanguage(tag string, on bool) {
	s.prefer(func(p *prefs) {
		var out []string
		for _, l := range s.spelling.languages.GetUntracked() {
			if l.Tag == tag && on || l.Tag != tag && p.spellsIn(l) {
				out = append(out, l.Tag)
			}
		}
		if p.Languages = strings.Join(out, ","); len(out) == 0 {
			p.Languages = noLanguage
		}
	})
}

// misspelled says which words of the open note to underline.
func (s *state) misspelled(word string) bool {
	return s.spelling.wrong[word] && !s.spelling.own[strings.ToLower(word)]
}

// followSpelling starts over when the choices for it change.
func (s *state) followSpelling() {
	type choices struct {
		off  bool
		tags string
	}
	chosen := core.NewMemo(s.app, func() choices { p := s.prefs.Get(); return choices{p.NoSpelling, p.Languages} })
	s.app.Effect(func() {
		chosen.Get()
		s.app.Untrack(func() {
			s.forgetSpelling()
			s.respell()
			s.spellSoon()
		})
	})
}

// forgetSpelling drops all that was learned of words, and what is on its way.
func (s *state) forgetSpelling() {
	sp := &s.spelling
	sp.round++
	sp.wrong = map[string]bool{}
	sp.busy = false
	if sp.stop != nil {
		sp.stop()
		sp.stop = nil
	}
}

// respell draws the lines under the words of the open note again.
func (s *state) respell() {
	if s.draft != nil && s.draft.session != nil {
		notedoc.Respell(s.draft.session)
	}
}

// ownWords takes the user's own words from the vault.
func (s *state) ownWords(words []string) {
	own := map[string]bool{}
	for _, w := range words {
		own[strings.ToLower(w)] = true
	}
	s.spelling.words.Set(words)
	if !maps.Equal(own, s.spelling.own) {
		s.spelling.own = own
		s.respell()
	}
}

// spellSoon checks the open note once the user pauses.
func (s *state) spellSoon() {
	if s.spelling.stop != nil {
		s.spelling.stop()
	}
	if s.vault == nil || s.prefs.GetUntracked().NoSpelling {
		return
	}
	s.spelling.stop = s.after(spellDelay, s.spell)
}

// spell asks the checker about the words of the open note that it was not asked about yet.
func (s *state) spell() {
	sp, d, p := &s.spelling, s.draft, s.prefs.GetUntracked()
	if sp.busy || d == nil || d.session == nil || s.vault == nil || p.NoSpelling || locked(d.note) {
		return
	}
	words := slices.DeleteFunc(notedoc.Words(d.session.State().Doc), func(w string) bool { _, known := sp.wrong[w]; return known })
	if len(words) == 0 {
		return
	}
	sp.busy = true
	round, languages, checker := sp.round, sp.languages.GetUntracked(), sp.checker
	go func() {
		var wrong []string
		var err error
		if languages == nil {
			languages, err = checker.Languages()
		}
		if err == nil {
			wrong, err = checker.Wrong(chosenTags(languages, p), words)
		}
		s.app.Post(func() {
			if sp.languages.Set(languages); round != sp.round {
				return
			}
			sp.busy = false
			if err != nil {
				return // without a checker nothing is underlined
			}
			for _, w := range words {
				sp.wrong[w] = false
			}
			for _, w := range wrong {
				sp.wrong[w] = true
			}
			s.respell()
			s.spell() // what was written meanwhile
		})
	}()
}

func chosenTags(of []spell.Language, p prefs) (out []string) {
	for _, l := range of {
		if p.spellsIn(l) {
			out = append(out, l.Tag)
		}
	}
	return out
}

// findLanguages asks Windows which languages it can check.
func (s *state) findLanguages() {
	if s.spelling.languages.GetUntracked() != nil {
		return
	}
	checker := s.spelling.checker
	go func() {
		found, err := checker.Languages()
		s.app.Post(func() {
			if err == nil {
				s.spelling.languages.Set(found)
			} else {
				s.problem.Set(explain(err))
			}
		})
	}()
}

// textMenu is the menu of a secondary click on the note's text: what a misspelled word may have been, and the usual editing.
func (s *state) textMenu(cx *core.Scope, d *draft) func(core.ContextMenuEvent) {
	return func(e core.ContextMenuEvent) {
		v := d.session
		v.Focus()
		pos, ok := v.PosAtPageCoords(float64(e.PagePosition.X), float64(e.PagePosition.Y))
		if ok {
			pressAt(v, pos)
		}
		word, found := notedoc.WordAt(v.State().Doc, pos)
		if !ok || !found || !v.Editable() || s.prefs.GetUntracked().NoSpelling || !s.misspelled(word.Text) {
			cx.PopupMenu(editItems(cx, v), e.PagePosition, nil)
			return
		}
		sp := &s.spelling
		round, tags, checker := sp.round, chosenTags(sp.languages.GetUntracked(), s.prefs.GetUntracked()), sp.checker
		go func() {
			to, _ := checker.Suggest(tags, word.Text) // without any, the word can still be kept
			s.app.Post(func() {
				if s.draft != d || round != sp.round {
					return
				}
				var items []core.MenuItem
				for _, t := range to {
					items = append(items, core.MenuItem{Label: t, OnSelect: func() { notedoc.ReplaceWord(v, word, t) }})
				}
				if len(to) == 0 {
					items = append(items, core.MenuItem{Label: say("No suggestions"), Disabled: true})
				}
				items = append(items, core.MenuItem{Separator: true}, core.MenuItem{Label: say("Add to My Words"), OnSelect: func() { s.keepWord(word.Text) }}, core.MenuItem{Separator: true})
				cx.PopupMenu(append(items, editItems(cx, v)...), e.PagePosition, nil)
			})
		}()
	}
}

// withTextMenu gives the editor its menu, and nothing around it.
func (s *state) withTextMenu(d *draft, editor core.Node) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		core.ProvideInputContextMenu(cx, s.textMenu(cx, d))
		return editor
	})
}

// pressAt puts the cursor where a secondary click was, unless that is in the selection. A picture or a card is selected.
func pressAt(v *richeditor.Session, pos int) {
	st := v.State()
	if sel := st.Selection; !sel.Empty() {
		for _, r := range sel.Ranges() {
			if pos >= r.From.Pos && pos <= r.To.Pos {
				return
			}
		}
	}
	r := st.Doc.Resolve(pos)
	if !r.Parent().IsTextblock() {
		for _, at := range []struct {
			node *richeditor.Node
			pos  int
		}{{r.NodeAfter(), pos}, {r.NodeBefore(), pos - 1}} {
			if at.node != nil && at.node.NodeSize() == 1 {
				v.Dispatch(st.Tr().SetSelection(richeditor.NodeSelectionAt(st.Doc, at.pos)))
				return
			}
		}
	}
	v.Dispatch(st.Tr().SetSelection(richeditor.NewTextSelection(r, nil)))
}

// editItems are the usual commands for text. NSGo's own menu of them gives way to that of the app.
func editItems(cx *core.Scope, v *richeditor.Session) []core.MenuItem {
	copied := func(text, html string) {
		if text != "" || html != "" {
			cx.SetClipboard(text, core.ClipboardOptions{HTML: html})
		}
	}
	none, fixed := v.State().Selection.Empty(), !v.Editable()
	return []core.MenuItem{
		{Label: say("Cut"), Disabled: none || fixed, OnSelect: func() { copied(v.Cut()) }},
		{Label: say("Copy"), Disabled: none, OnSelect: func() { copied(v.Copy()) }},
		{Label: say("Paste"), Disabled: fixed, OnSelect: func() { core.FocusedRef(cx).Paste() }},
		{Separator: true},
		{Label: say("Select All"), OnSelect: func() { v.Run(richeditor.SelectAll) }},
	}
}

func (s *state) keepWord(word string) {
	if s.vault == nil {
		return
	}
	if err := s.vault.AddWord(word); err != nil {
		s.notice.Set(explain(err))
		return
	}
	s.wordsChanged()
}

func (s *state) dropWord(word string) {
	if s.vault == nil {
		return
	}
	if err := s.vault.DeleteWord(word); err != nil {
		s.problem.Set(explain(err))
		return
	}
	s.wordsChanged()
}

func (s *state) wordsChanged() {
	s.ownWords(s.vault.Words())
	s.syncIn(syncDelay)
}

func (s *state) openSpelling() {
	s.openPanel(panelSpelling)
	s.findLanguages()
}

// spellingPanel chooses the languages and shows the user's own words.
func (s *state) spellingPanel(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	word := core.NewSignal(cx, "")
	add := func() {
		if w := strings.TrimSpace(word.GetUntracked()); w != "" && !strings.ContainsAny(w, " \t") {
			s.keepWord(w)
			word.Set("")
		}
	}
	row := func(children ...core.Node) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Height: core.Pt(34), FlexShrink: core.NoShrink}, Children: children}
	}
	name := func(text string) core.Node {
		return core.Text{Content: text, MaxLines: 1, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})}
	}
	quiet := func(id, text string) core.Node {
		return core.Text{TestID: id, Content: text, Style: ui.TypeCaption.Merge(core.Style{Padding: core.Symmetric(8, 0), Color: core.ColorTextMuted})}
	}
	column := func(title string, above core.Node, rows func(*core.Scope) core.Node) core.Node {
		children := []core.Node{core.Text{Content: title, Role: core.RoleHeader, Style: ui.TypeLabel}}
		if above != nil {
			children = append(children, above)
		}
		children = append(children, core.Scroll{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, Children: []core.Node{core.Dynamic(rows)}})
		return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(0), Gap: 8, Height: core.Pt(300)}, Children: children}
	}
	return ui.Dialog{Open: func() bool { return true }, Title: say("Spell check"), Description: say("Windows checks the words on this computer, and none of them is sent anywhere. A word is right if one of the languages knows it."), TestID: "dialog",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				s.openPanel(panelNone)
			}
		},
		Style:  core.Style{Width: core.Pt(620), MaxWidth: core.Pct(100)},
		Footer: []core.Node{ui.Button{Text: say("Done"), TestID: "close-spelling", OnPress: func() { s.openPanel(panelNone) }}},
		Children: []core.Node{core.View{Style: core.Style{Direction: core.Row, Gap: 28}, Children: []core.Node{
			column(say("Languages"), nil, func(*core.Scope) core.Node {
				all := s.spelling.languages.Get()
				if len(all) == 0 {
					return quiet("no-languages", say("Windows has no language to check here."))
				}
				// The user's own first, as Windows may have dozens.
				all = slices.Clone(all)
				slices.SortStableFunc(all, func(a, b spell.Language) int { return either(a.Usual == b.Usual, 0, either(a.Usual, -1, 1)) })
				var out core.Group
				for _, l := range all {
					out = append(out, row(name(l.Name), ui.Switch{Label: l.Name, TestID: "spell-" + l.Tag, Checked: func() bool { return s.prefs.Get().spellsIn(l) }, OnChange: func(on bool) { s.setLanguage(l.Tag, on) }}))
				}
				return out
			}),
			column(say("My words"), core.View{Style: core.Style{Direction: core.Row, Gap: 8, FlexShrink: core.NoShrink}, Children: []core.Node{
				ui.Input{Label: say("Add a word"), Placeholder: say("Add a word"), TestID: "new-word", Value: word.Get, OnChange: word.Set, OnSubmit: func(string) { add() }, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}},
				ui.IconButton{Icon: lucide.Plus, Label: say("Add"), TestID: "add-word", OnPress: add},
			}}, func(*core.Scope) core.Node {
				words := s.spelling.words.Get()
				if len(words) == 0 {
					return quiet("no-words", say("Right-click an underlined word in a note to add it. Your words are encrypted with your notes."))
				}
				var out core.Group
				for _, w := range words {
					out = append(out, core.View{Style: core.Style{Borders: core.Edges{Bottom: 1}, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} }, Children: []core.Node{
						row(name(w), ui.IconButton{Icon: lucide.X, Label: sayf("Remove %s", w), TestID: "drop-word", OnPress: func() { s.dropWord(w) }})}})
				}
				return out
			}),
		}}, s.issue(cx)},
	}
}
