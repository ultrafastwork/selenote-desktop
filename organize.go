package main

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	uirich "github.com/nsgo-dev/nsgo/ui/richeditor"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// naming is what the notebook dialog does: edit the notebook id, or make one in parent and put notes in it.
type naming struct {
	id, name, description, parent string
	notes                         []string
}

// history is a note's past, as its dialog shows it.
type history struct {
	note     string
	versions []vault.Version
}

func (s *state) nameNotebook(n naming) {
	s.naming = n
	s.openPanel(panelNotebook)
}

func (s *state) notebookPanel(cx *core.Scope) core.Node {
	about := s.naming
	name, description := core.NewSignal(cx, about.name), core.NewSignal(cx, about.description)
	title, action := say("New notebook"), say("Create")
	if about.id != "" {
		title, action = say("Edit notebook"), say("Save")
	}
	save := func() {
		to, says := strings.TrimSpace(name.GetUntracked()), strings.TrimSpace(description.GetUntracked())
		if to == "" {
			s.problem.Set(say("Give the notebook a name."))
			return
		}
		var err error
		id := about.id
		if id == "" {
			var b vault.Notebook
			b, err = s.vault.AddNotebook(to, says, about.parent)
			id = b.ID
			s.fold(about.parent, false)
		} else {
			err = s.vault.EditNotebook(id, to, says)
		}
		if err != nil {
			s.problem.Set(explain(err))
			return
		}
		s.openPanel(panelNone)
		if len(about.notes) > 0 {
			s.markAll(about.notes, func(n *vault.Note) { n.Notebooks = with(n.Notebooks, id, true) })
		}
		s.refresh()
		s.syncIn(syncDelay)
	}
	return s.dialog(title, "", []core.Node{s.cancel(), s.submit(action, "save-notebook", save)},
		s.field(say("Name"), "notebook-name", name, false, true, save),
		s.field(say("Description (optional)"), "notebook-description", description, false, false, save),
		s.issue(cx),
	)
}

func (s *state) editNotebook(id string) {
	if b := notebookByID(id, s.notebooks.GetUntracked()); b.ID != "" {
		s.nameNotebook(naming{id: id, name: b.Name, description: b.Description})
	}
}

// moveNotebook puts a notebook into another, which unfolds to show it, or at the top.
func (s *state) moveNotebook(id, parent string) {
	if s.vault == nil {
		return
	}
	if err := s.vault.MoveNotebook(id, parent); err != nil {
		s.saveErr.Set(explain(err))
		return
	}
	s.fold(parent, false)
	s.refresh()
	s.syncIn(syncDelay)
}

// useNotebook has new notes go to a notebook, or to none.
func (s *state) useNotebook(id string) {
	if s.vault == nil {
		return
	}
	if err := s.vault.SetDefaultNotebook(id); err != nil {
		s.saveErr.Set(explain(err))
		return
	}
	s.refresh()
	s.syncIn(syncDelay)
}

// notebookItems are the menu items about a notebook's place.
func (s *state) notebookItems(id string) core.Node {
	return core.Group{
		ui.Submenu{Text: say("Move to"), Key: "move", Back: say("Back"), Icon: lucide.FolderInput, TestID: "move-notebook", Children: solid([]core.Node{core.Dynamic(func(*core.Scope) core.Node {
			all := s.notebooks.Get()
			in := notebookByID(notebookByID(id, all).Parent, all).ID // "" too if that one is gone
			out := core.Group{ui.MenuItem{Text: say("Top level"), TestID: "move-to-top", Checked: func() bool { return in == "" }, OnSelect: func() { s.moveNotebook(id, "") }}}
			first := true
			for _, b := range shelve(all) {
				if !vault.CanMove(id, b.ID, all) {
					continue
				}
				if first {
					out, first = append(out, ui.MenuSeparator{}), false
				}
				out = append(out, ui.MenuItem{Text: strings.Repeat("   ", b.depth) + b.Name, TestID: "move-into", Checked: func() bool { return in == b.ID }, OnSelect: func() { s.moveNotebook(id, b.ID) }})
			}
			return out
		})})},
		core.Dynamic(func(*core.Scope) core.Node {
			if s.usual.Get() == id {
				return ui.MenuItem{Text: say("Stop using for new notes"), Icon: lucide.NotebookPen, TestID: "use-notebook", OnSelect: func() { s.useNotebook("") }}
			}
			return ui.MenuItem{Text: say("Use for new notes"), Icon: lucide.NotebookPen, TestID: "use-notebook", OnSelect: func() { s.useNotebook(id) }}
		}),
	}
}

// notebookHeader is what stands above the notes of a notebook.
func (s *state) notebookHeader(cx *core.Scope, id string) core.Node {
	colors := ui.ColorsOf(cx)
	now := func() vault.Notebook { return notebookByID(id, s.notebooks.Get()) }
	muted := ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})
	return core.View{TestID: "notebook-header", Style: core.Style{Gap: 6, FlexShrink: core.NoShrink, Padding: core.Edges{Top: 10, Bottom: 8, Left: 14, Right: 6}, Borders: core.Edges{Top: 1, Bottom: 1}}, StyleFunc: func() core.Style {
		return core.Style{BorderColor: colors.Line(), Background: colors.Surface()}
	}, Children: []core.Node{
		core.Dynamic(func(*core.Scope) core.Node {
			path := trail(id, s.notebooks.Get())
			if len(path) < 2 {
				return nil
			}
			var out []core.Node
			for i, b := range path[:len(path)-1] {
				if i > 0 {
					out = append(out, core.Icon{SVG: lucide.ChevronRight(), Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), FlexShrink: core.NoShrink, Color: core.ColorTextMuted}})
				}
				out = append(out, core.View{Role: core.RoleLink, Label: b.Name, TestID: "notebook-above", OnPress: func(core.PressEvent) { s.goTo(notebookPrefix + b.ID) },
					Style:    core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), CornerRadius: 3, FocusVisible: ui.FocusRing(1)},
					Children: []core.Node{core.Text{Content: b.Name, MaxLines: 1, Style: muted}}})
			}
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 3}, Children: out}
		}),
		core.Icon{SVG: lucide.Notebook(), Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), Color: core.ColorText}},
		core.Text{TestID: "section", Role: core.RoleHeader, MaxLines: 3, ContentFunc: func() string { return now().Name }, Style: ui.TypeHeading},
		core.Show{When: func() bool { return now().Description != "" }, Then: func(*core.Scope) core.Node {
			return core.Text{TestID: "notebook-about", MaxLines: 5, ContentFunc: func() string { return now().Description }, Style: ui.TypeBody}
		}},
		core.Show{When: func() bool { return s.usual.Get() == id }, Then: func(*core.Scope) core.Node {
			return core.Text{TestID: "notebook-usual", Content: say("New notes go here"), MaxLines: 1, Style: muted}
		}},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
			core.Text{ContentFunc: func() string { return s.prefs.Get().day(now().Updated.Local()) }, Style: muted},
			core.Text{TestID: "notebook-count", ContentFunc: func() string { return plural(s.counts.Get().notebooks[id], "note") }, Style: muted},
			core.View{Style: core.Style{FlexGrow: 1}},
			core.View{Style: core.Style{Direction: core.Row, Gap: 2}, Children: []core.Node{
				ui.IconButton{Icon: func() *core.SVG {
					if now().Pinned {
						return lucide.PinOff()
					}
					return lucide.Pin()
				}, LabelFunc: func() string {
					if now().Pinned {
						return say("Remove from shortcuts")
					}
					return say("Add to shortcuts")
				}, Size: 26, IconSize: 14, TestID: "header-pin", OnPress: func() { s.pin(notebookPrefix+id, !notebookByID(id, s.notebooks.GetUntracked()).Pinned) }},
				ui.IconButton{Icon: lucide.Pencil, Label: say("Edit notebook"), Size: 26, IconSize: 14, TestID: "edit-notebook", OnPress: func() { s.editNotebook(id) }},
			}},
		}},
	}}
}

// removeDialog asks before a notebook is deleted.
func (s *state) removeDialog() core.Node {
	return ui.AlertDialog{Open: func() bool { return s.removing.Get() != "" }, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			s.removing.Set("")
		}
	},
		Title:       say("Delete this notebook?"),
		Description: say("The notebooks inside it go too. All their notes stay in your vault."),
		Actions: []ui.AlertAction{
			{Text: say("Cancel"), Variant: ui.ButtonSecondary, Role: core.AlertCancel},
			{Text: say("Delete"), Variant: ui.ButtonDanger, Role: core.AlertDestructive, TestID: "confirm-remove", OnPress: func() {
				if err := s.vault.DeleteNotebook(s.removing.GetUntracked()); err != nil {
					s.saveErr.Set(explain(err))
				}
				s.refresh()
				s.syncIn(syncDelay)
			}},
		}}
}

// organize is the part of the menus about where notes belong, and what one said before.
func (s *state) organize(ids func() []string) []core.Node {
	notes := func() []vault.Note { return s.notesOf(ids()) }
	return []core.Node{
		ui.Submenu{Text: say("Notebooks"), Key: "notebooks", Back: say("Back"), Icon: lucide.Notebook, TestID: "menu-notebooks", Children: solid([]core.Node{core.Dynamic(func(*core.Scope) core.Node {
			var out core.Group
			for _, b := range shelve(s.notebooks.Get()) {
				in := func(n vault.Note) bool { return slices.Contains(n.Notebooks, b.ID) }
				out = append(out, ui.MenuItem{Text: strings.Repeat("   ", b.depth) + b.Name, NoCloseOnSelect: true, TestID: "in-notebook",
					Checked: func() bool { return every(notes(), in) },
					OnSelect: func() {
						on := !every(notes(), in)
						s.markAll(ids(), func(n *vault.Note) { n.Notebooks = with(n.Notebooks, b.ID, on) })
					}})
			}
			if len(out) > 0 {
				out = append(out, ui.MenuSeparator{})
			}
			return append(out, ui.MenuItem{Text: say("New notebook…"), Icon: lucide.Plus, TestID: "in-new-notebook", OnSelect: func() { s.nameNotebook(naming{notes: ids()}) }})
		})})},
		ui.Submenu{Text: say("Color"), Key: "color", Back: say("Back"), Icon: lucide.Palette, TestID: "menu-color", Children: solid([]core.Node{s.colorItems(ids)})},
		ui.Submenu{Text: say("Tags"), Key: "tags", Back: say("Back"), Icon: lucide.Hash, TestID: "menu-tags", Children: solid([]core.Node{s.tagItems(ids)})},
		ui.MenuItem{Text: say("Duplicate"), Icon: lucide.Copy, TestID: "duplicate", OnSelect: func() { s.duplicate(ids()...) }},
		s.dateItems(ids),
		s.flagItems(ids),
		s.lockItem(ids),
		core.Show{When: func() bool { return len(ids()) == 1 }, Then: func(*core.Scope) core.Node {
			return core.Group{
				ui.MenuItem{Text: say("Export…"), Icon: lucide.Upload, TestID: "export-note", OnSelect: func() { s.exportNote(ids()[0]) }},
				ui.MenuItem{Text: say("Print or PDF…"), Icon: lucide.Printer, TestID: "print-note", OnSelect: func() { s.printNote(ids()[0]) }},
				ui.MenuItem{Text: say("Version history…"), Icon: lucide.ClockArrowLeft, TestID: "history", OnSelect: func() { s.openHistory(ids()[0]) }},
			}
		}},
	}
}

func (s *state) openHistory(id string) {
	if d := s.draft; d != nil && d.note.ID == id {
		if s.flush(); s.saveErr.GetUntracked() != "" {
			return
		}
		id = s.draft.note.ID
	}
	if n, ok := s.vault.Get(id); ok && underLock(n) && !s.vault.LockOpen(n.Locked) {
		s.withLock(n, func() { s.openHistory(id) })
		return
	}
	versions, err := s.vault.Versions(id)
	if err != nil {
		s.saveErr.Set(explain(err))
		return
	}
	s.history.Set(history{id, versions})
	s.openPanel(panelHistory)
}

func (s *state) restoreVersion(id string, ver vault.Version) {
	n, err := s.vault.Restore(id, ver)
	if err != nil {
		s.problem.Set(explain(err))
		return
	}
	s.openPanel(panelNone)
	if d := s.draft; d != nil && d.note.ID == id {
		s.edit(n, true, false)
	}
	s.refresh()
	s.syncIn(syncDelay)
}

func (s *state) historyPanel(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	h := s.history.GetUntracked()
	chosen := core.NewSignal(cx, 0)
	if len(h.versions) == 0 {
		return s.dialog(say("Version history"), say("There are no earlier versions of this note on this device yet. Selenote keeps one when you change a note after a pause, and every few minutes while you write."),
			[]core.Node{ui.Button{Text: say("Close"), OnPress: func() { s.openPanel(panelNone) }}})
	}
	var items []core.Node
	p := s.prefs.GetUntracked()
	for i, ver := range h.versions {
		items = append(items, core.View{Role: core.RoleButton, TestID: "version", Label: dated(ver.Saved.Local(), "2 January 2006 15:04"), OnPress: func(core.PressEvent) { chosen.Set(i) },
			Style: core.Style{Padding: core.Symmetric(7, 10), CornerRadius: ui.RadiusControl, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style {
				if chosen.Get() == i {
					return core.Style{Background: colors.Inset()}
				}
				return core.Style{Hover: &core.Style{Background: colors.Surface()}}
			}, Children: []core.Node{core.Text{Content: p.day(ver.Saved.Local()) + ", " + p.clock(ver.Saved.Local()), Style: ui.TypeCaption}}})
	}
	preview := core.Dynamic(func(cx *core.Scope) core.Node {
		ver := h.versions[chosen.Get()]
		if ver.Hidden { // under another lock than the note is now
			return core.Text{Content: say("This version is locked."), Style: ui.TypeBody.Merge(core.Style{Padding: core.All(16), Color: core.ColorTextMuted})}
		}
		session, err := richeditor.NewSession(richeditor.SessionConfig{Extensions: notedoc.Extensions(notedoc.Options{OpenLink: func(href string) { s.openLink(cx, href) }}), JSON: ver.Doc, ReadOnly: true})
		if err != nil {
			return core.Text{Content: say("This version cannot be shown."), Style: ui.TypeBody.Merge(core.Style{Color: core.ColorDanger})}
		}
		title := heading(vault.Note{Title: ver.Title, Text: ver.Text})
		return core.View{Style: fill, Children: []core.Node{
			core.Text{Content: title, TestID: "version-title", MaxLines: 2, Style: ui.TypeHeading.Merge(core.Style{Padding: core.Edges{Left: 16, Right: 16, Top: 12}})},
			uirich.View{Editor: session, TestID: "version-text", Label: say("Version"), NodeViews: s.nodeViews(), LinkHint: s.linkHint(false), Styles: richeditor.Styles{Marks: noteMarks(core.Style{FontSize: 14, LineHeight: 22}), Nodes: noteNodes}, Style: fill},
		}}
	})
	about := say("Versions are kept on this device only, up to 50 for each note.")
	now, _ := s.vault.Get(h.note)
	if now.ReadOnly {
		about += " " + say("This note is read-only: allow editing to restore one.")
	}
	return ui.Dialog{Open: func() bool { return true }, Title: say("Version history"), Description: about, TestID: "dialog",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				s.openPanel(panelNone)
			}
		},
		Style: core.Style{Width: core.Pt(780), MaxWidth: core.Pct(100)},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, Height: core.Pt(400), Borders: core.Edges{Top: 1, Bottom: 1}}, StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} }, Children: []core.Node{
				core.Scroll{Style: core.Style{Width: core.Pt(180), FlexShrink: core.NoShrink, Borders: core.Edges{Right: 1}, Padding: core.Edges{Top: 8, Right: 8, Bottom: 8}}, StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} }, Children: items},
				preview,
			}},
			s.issue(cx),
		},
		Footer: []core.Node{
			ui.Button{Text: say("Close"), Variant: ui.ButtonSecondary, OnPress: func() { s.openPanel(panelNone) }},
			ui.Button{Text: say("Restore this version"), TestID: "restore-version", Disabled: func() bool { return now.ReadOnly || h.versions[chosen.Get()].Hidden }, OnPress: func() { s.restoreVersion(h.note, h.versions[chosen.GetUntracked()]) }},
		}}
}
