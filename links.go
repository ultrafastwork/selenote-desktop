package main

import (
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// linkChoices is how many notes the link dialog offers at once.
const linkChoices = 50

// linking is the link its dialog is about.
type linking struct {
	session *richeditor.Session
	link    notedoc.Linked
	// typed says that the text there is the [[ that asked for a note, and goes.
	typed bool
}

// openLink follows a link in a note: to another note, or to the web and mail. A note may come from elsewhere, and other schemes can start programs.
func (s *state) openLink(cx *core.Scope, href string) {
	if id, ok := vault.LinkedNote(href); ok {
		// The editor that was pressed goes away, so not before it is done with the press.
		s.app.Post(func() { s.openLinked(id) })
		return
	}
	low := strings.ToLower(href)
	for _, scheme := range []string{"https://", "http://", "mailto:"} {
		if strings.HasPrefix(low, scheme) {
			cx.OpenURL(href, nil)
			return
		}
	}
}

// openLinked shows a note in a tab of its own, so that the one that led there stays.
func (s *state) openLinked(id string) {
	if s.vault == nil {
		return
	}
	if _, ok := s.vault.Get(id); !ok {
		s.notice.Set(say("The note this links to is no longer in your vault."))
		return
	}
	if s.panel.GetUntracked() != panelNone { // the version history, whose notes have links too
		s.openPanel(panelNone)
	}
	s.openNote(id, true)
}

// linkHint draws what shows as the pointer rests on a link: the title of a note, or the address. Where the text can be edited, a press alone only moves the caret, so it says what opens the link.
func (s *state) linkHint(editable bool) func(base.LinkHint) core.Node {
	how := ""
	if editable {
		how = say("Ctrl+click to open")
	}
	return func(h base.LinkHint) core.Node {
		id, ok := vault.LinkedNote(h.Head + h.Rest)
		if !ok {
			if h.Title == "" {
				h.Title = how
			}
			return ui.LinkHint(h)
		}
		if s.vault != nil {
			if n, ok := s.vault.Get(id); ok {
				return ui.LinkHint{Title: heading(n), Rest: how}
			}
		}
		return ui.LinkHint{Rest: say("This note is no longer in your vault")}
	}
}
func (s *state) editLink(session *richeditor.Session) {
	s.linking = linking{session: session, link: notedoc.LinkAt(session.State())}
	s.openPanel(panelLink)
}

// linkTyped asks for the note that the [[ just typed is to link to.
func (s *state) linkTyped(session *richeditor.Session, l notedoc.Linked) {
	s.app.Post(func() {
		if s.draft != nil && s.draft.session == session {
			s.linking = linking{session, l, true}
			s.openPanel(panelLink)
		}
	})
}

// notesToLink are the notes that a search in the link dialog finds, those with it in their title first.
func (s *state) notesToLink(query, not string) []vault.Note {
	if s.vault == nil {
		return nil
	}
	var titled, others []vault.Note
	for _, n := range s.vault.Notes(query) {
		switch {
		case n.ID == not || !n.Trashed.IsZero():
		case matches(heading(n), query):
			titled = append(titled, n)
		default:
			others = append(others, n)
		}
	}
	out := append(titled, others...)
	return out[:min(len(out), linkChoices)]
}

// linkPanel links to a note or an address with one field: what is typed is searched for among the notes, and is the address if it can be one.
func (s *state) linkPanel(cx *core.Scope) core.Node {
	const web = "address"
	about := s.linking
	colors := ui.ColorsOf(cx)
	shown, find := about.link.Text, about.link.Href
	if about.typed {
		shown = ""
	}
	linked, toNote := vault.LinkedNote(about.link.Href)
	if toNote {
		find = ""
	}
	text, query := core.NewSignal(cx, shown), core.NewSignal(cx, find)
	own := ""
	if s.draft != nil {
		own = s.draft.note.ID
	}
	change := func(c richeditor.Command) {
		// A sync may have put a newer version of the note in the editor.
		if s.draft == nil || s.draft.session != about.session || !about.session.Run(c) {
			s.problem.Set(say("The note changed meanwhile. Close this and try again."))
			return
		}
		s.openPanel(panelNone)
		s.app.Post(about.session.Focus)
	}
	toAddress := func() {
		to := notedoc.Address(query.GetUntracked())
		if to == "" {
			s.problem.Set(say("Choose a note, or enter a web or email address, such as example.com."))
			return
		}
		says := text.GetUntracked()
		if says == "" && about.typed {
			says = to
		}
		change(notedoc.SetLink(about.link, says, to))
	}
	toNoteID := func(id string) {
		n, ok := s.vault.Get(id)
		if !ok {
			s.problem.Set(say("That note is no longer in your vault."))
			return
		}
		says := text.GetUntracked()
		if says == "" && (about.typed || about.link.Text == "") {
			says = heading(n)
		}
		change(notedoc.SetNoteLink(about.link, says, vault.NotePrefix+id))
	}
	save := func() {
		if toNote && strings.TrimSpace(query.GetUntracked()) == "" {
			change(notedoc.SetNoteLink(about.link, text.GetUntracked(), about.link.Href))
			return
		}
		toAddress()
	}
	items := func() []base.CommandItem {
		s.rows.Get()
		q := query.Get()
		var out []base.CommandItem
		if to := notedoc.Address(q); to != "" {
			out = append(out, base.CommandItem{ID: web, Label: to, Description: say("Link to this address"), Leading: quietIcon(lucide.Globe)})
		}
		for _, n := range s.notesToLink(q, own) {
			out = append(out, base.CommandItem{ID: n.ID, Label: heading(n), Description: s.where(n), Leading: quietIcon(lucide.StickyNote), Checked: n.ID == linked})
		}
		return out
	}
	title, footer := say("Add link"), []core.Node{s.cancel(), s.submit(say("Save"), "save-link", save)}
	if about.link.Href != "" {
		title = say("Edit link")
		remove := ui.Button{Text: say("Remove link"), TestID: "remove-link", Variant: ui.ButtonDanger, OnPress: func() { change(notedoc.RemoveLink(about.link)) }}
		footer = append([]core.Node{remove}, footer...)
	}
	detail := ""
	if toNote {
		detail = say("Links to a note that is no longer in your vault.")
		if n, ok := s.vault.Get(linked); ok {
			detail = sayf("Links to the note “%s”.", heading(n))
		}
	}
	return s.dialog(title, detail, footer,
		core.View{Style: core.Style{BorderWidth: 1, CornerRadius: ui.RadiusControl, Height: core.Pt(280), Overflow: core.Hidden}, StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} }, Children: []core.Node{
			ui.Command{TestID: "link-address", Label: say("Notes"), SearchLabel: say("Note or address"), Placeholder: say("Find a note, or enter a web address"), EmptyText: say("No notes match."), AutoFocus: true,
				Items: items, NoFilter: true, DefaultQuery: find, OnQueryChange: func(q string) {
					s.problem.Set("")
					query.Set(q)
				},
				OnSelect: func(id string) {
					if id == web {
						toAddress()
						return
					}
					toNoteID(id)
				},
				OnCancel: func() { s.openPanel(panelNone) },
				Style:    core.Style{Height: core.Pct(100)}},
		}},
		s.field(say("Text"), "link-text", text, false, false, save),
		s.issue(cx),
	)
}

// where says in which notebook a note is, else when it changed.
func (s *state) where(n vault.Note) string {
	if n.Archived {
		return sectionTitle(sectionArchive, nil)
	}
	for _, id := range n.Notebooks {
		if name := notebookPath(id, s.notebooks.Get()); name != "" {
			return name
		}
	}
	return s.prefs.Get().when(n.Updated, time.Now())
}

// linkedFrom says how many notes link to the open one, and lists them.
func (s *state) linkedFrom(d *draft) core.Node {
	from := func() []vault.Note {
		s.rows.Get()
		if s.vault == nil {
			return nil
		}
		return s.vault.LinksTo(d.note.ID)
	}
	count := func() string { return sayf("Linked from %s", plural(len(from()), "note")) }
	return core.Show{When: func() bool { return len(from()) > 0 }, Then: func(*core.Scope) core.Node {
		return ui.Menu{TestID: "linked-from", LabelFunc: count, Align: core.AlignEnd, Placement: core.PlaceTop, MaxHeight: 320,
			Trigger: ui.Button{Variant: ui.ButtonGhost, Style: core.Style{Height: core.Pt(16), Padding: core.Symmetric(0, 6)}},
			Face: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, Height: core.Pct(100), Padding: core.Symmetric(0, 6)}, Children: []core.Node{
				core.Icon{SVG: lucide.Link(), Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), FlexShrink: core.NoShrink, Color: core.ColorTextMuted}},
				core.Text{ContentFunc: count, TestID: "linked-count", MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})},
			}},
			Children: solid([]core.Node{core.Dynamic(func(*core.Scope) core.Node {
				var out core.Group
				for _, n := range from() {
					out = append(out, ui.MenuItem{Text: heading(n), Icon: lucide.FileText, TestID: "linking-note", OnSelect: func() { s.openLinked(n.ID) }})
				}
				return out
			})})}
	}}
}
