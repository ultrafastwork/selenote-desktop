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

	"sealnote.local/desktop/internal/notedoc"
	"sealnote.local/desktop/internal/vault"
)

// naming is what the notebook dialog does: rename the notebook id, or make one in parent and put note in it.
type naming struct{ id, name, parent, note string }

// history is a note's past, as its dialog shows it.
type history struct {
	note     string
	versions []vault.Version
}

// notebookSection is the part of the navigation that lists the notebooks.
func (s *state) notebookSection(colors ui.Colors, number func(func(counts) int) core.Node) ui.SidebarSection {
	out := ui.SidebarSection{Title: "Notebooks", Collapsible: true,
		Actions: ui.IconButton{Icon: lucide.Plus, Label: "New notebook", Size: 22, IconSize: 14, TestID: "new-notebook", OnPress: func() { s.nameNotebook(naming{}) }}}
	for _, b := range shelve(s.notebooks.Get()) {
		indent := core.Points(14 * min(b.depth, 5))
		out.Items = append(out.Items, ui.SidebarItem{ID: notebookPrefix + b.ID, Text: b.Name, TestID: "notebook", Trailing: number(func(c counts) int { return c.notebooks[b.ID] }),
			Leading: core.View{Style: core.Style{Padding: core.Edges{Left: indent}}, Children: []core.Node{
				core.Icon{SVG: lucide.Notebook(), Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), Color: core.ColorAccent}},
			}}, LeadingWidth: 16 + indent,
			Menu: []core.Node{
				ui.MenuItem{Text: "New notebook inside…", Icon: lucide.Plus, OnSelect: func() { s.nameNotebook(naming{parent: b.ID}) }},
				ui.MenuItem{Text: "Rename…", Icon: lucide.Pencil, OnSelect: func() { s.nameNotebook(naming{id: b.ID, name: b.Name}) }},
				ui.MenuSeparator{},
				ui.MenuItem{Text: "Delete…", Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: func() { s.removing.Set(b.ID) }},
			}})
	}
	if len(out.Items) == 0 {
		out.Note = core.Text{Content: "None yet", Style: ui.TypeCaption.Merge(core.Style{Padding: core.Symmetric(2, 10), Color: core.ColorTextMuted})}
	}
	return out
}

func (s *state) nameNotebook(n naming) {
	s.naming = n
	s.openPanel(panelNotebook)
}

func (s *state) notebookPanel(cx *core.Scope) core.Node {
	about := s.naming
	name := core.NewSignal(cx, about.name)
	title, action := "New notebook", "Create"
	if about.id != "" {
		title, action = "Rename notebook", "Rename"
	}
	save := func() {
		to := strings.TrimSpace(name.GetUntracked())
		if to == "" {
			s.problem.Set("Give the notebook a name.")
			return
		}
		var err error
		id := about.id
		if id == "" {
			var b vault.Notebook
			b, err = s.vault.AddNotebook(to, about.parent)
			id = b.ID
		} else {
			err = s.vault.RenameNotebook(id, to)
		}
		if err != nil {
			s.problem.Set(explain(err))
			return
		}
		s.openPanel(panelNone)
		if about.note != "" {
			s.mark(about.note, func(n *vault.Note) { toggleNotebook(n, id) })
		}
		s.refresh()
		s.syncIn(syncDelay)
	}
	return s.dialog(title, "", []core.Node{s.cancel(), s.submit(action, "save-notebook", save)},
		s.field("Name", "notebook-name", name, false, true, save),
		s.issue(cx),
	)
}

// removeDialog asks before a notebook is deleted.
func (s *state) removeDialog() core.Node {
	return ui.AlertDialog{Open: func() bool { return s.removing.Get() != "" }, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			s.removing.Set("")
		}
	},
		Title:       "Delete this notebook?",
		Description: "The notebooks inside it go too. All their notes stay in your vault.",
		Actions: []ui.AlertAction{
			{Text: "Cancel", Variant: ui.ButtonSecondary, Role: core.AlertCancel},
			{Text: "Delete", Variant: ui.ButtonDanger, Role: core.AlertDestructive, TestID: "confirm-remove", OnPress: func() {
				if err := s.vault.DeleteNotebook(s.removing.GetUntracked()); err != nil {
					s.saveErr.Set(explain(err))
				}
				s.refresh()
				s.syncIn(syncDelay)
			}},
		}}
}

func toggleNotebook(n *vault.Note, id string) {
	if i := slices.Index(n.Notebooks, id); i >= 0 {
		n.Notebooks = slices.Delete(slices.Clone(n.Notebooks), i, i+1)
	} else {
		n.Notebooks = append(slices.Clone(n.Notebooks), id)
	}
}

// organize is the part of a note's menus about where it belongs and what it said before.
func (s *state) organize(id func() string, note func() vault.Note) []core.Node {
	return []core.Node{
		ui.Submenu{Text: "Notebooks", Key: "notebooks", Back: "Back", Icon: lucide.Notebook, TestID: "menu-notebooks", Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node {
			var out core.Group
			for _, b := range shelve(s.notebooks.Get()) {
				out = append(out, ui.MenuItem{Text: strings.Repeat("   ", b.depth) + b.Name, NoCloseOnSelect: true, TestID: "in-notebook",
					Checked:  func() bool { return slices.Contains(note().Notebooks, b.ID) },
					OnSelect: func() { s.mark(id(), func(n *vault.Note) { toggleNotebook(n, b.ID) }) }})
			}
			if len(out) > 0 {
				out = append(out, ui.MenuSeparator{})
			}
			return append(out, ui.MenuItem{Text: "New notebook…", Icon: lucide.Plus, TestID: "in-new-notebook", OnSelect: func() { s.nameNotebook(naming{note: id()}) }})
		})}},
		ui.Submenu{Text: "Color", Key: "color", Back: "Back", Icon: lucide.Palette, TestID: "menu-color", Children: colorItems(note, func(color string) {
			s.mark(id(), func(n *vault.Note) { n.Color = color })
		})},
		ui.MenuItem{Text: "Version history…", Icon: lucide.ClockArrowLeft, TestID: "history", OnSelect: func() { s.openHistory(id()) }},
	}
}

func colorItems(note func() vault.Note, choose func(string)) []core.Node {
	var out []core.Node
	for _, color := range append([]string{""}, vault.Colors...) {
		it := ui.MenuItem{Text: colorName(color), TestID: "color-" + color, Checked: func() bool { return note().Color == color }, OnSelect: func() { choose(color) }}
		if color != "" {
			it.Leading = dot(func() string { return color }, 12)
		}
		out = append(out, it)
	}
	return out
}

func (s *state) openHistory(id string) {
	if d := s.draft; d != nil && d.note.ID == id {
		if s.flush(); s.saveErr.GetUntracked() != "" {
			return
		}
		id = s.draft.note.ID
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
		return s.dialog("Version history", "There are no earlier versions of this note on this device yet. Sealnote keeps one when you change a note after a pause, and every few minutes while you write.",
			[]core.Node{ui.Button{Text: "Close", OnPress: func() { s.openPanel(panelNone) }}})
	}
	var items []core.Node
	for i, ver := range h.versions {
		items = append(items, core.View{Role: core.RoleButton, TestID: "version", Label: ver.Saved.Local().Format("2 January 2006 15:04"), OnPress: func(core.PressEvent) { chosen.Set(i) },
			Style: core.Style{Padding: core.Symmetric(7, 10), CornerRadius: ui.RadiusControl, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style {
				if chosen.Get() == i {
					return core.Style{Background: colors.Inset()}
				}
				return core.Style{Hover: &core.Style{Background: colors.Surface()}}
			}, Children: []core.Node{core.Text{Content: ver.Saved.Local().Format("2 Jan 2006, 15:04"), Style: ui.TypeCaption}}})
	}
	preview := core.Dynamic(func(cx *core.Scope) core.Node {
		ver := h.versions[chosen.Get()]
		session, err := richeditor.NewSession(richeditor.SessionConfig{Extensions: notedoc.Extensions(notedoc.Options{OpenLink: func(href string) { openLink(cx, href) }}), JSON: ver.Doc, ReadOnly: true})
		if err != nil {
			return core.Text{Content: "This version cannot be shown.", Style: ui.TypeBody.Merge(core.Style{Color: core.ColorDanger})}
		}
		title := heading(vault.Note{Title: ver.Title, Text: ver.Text})
		return core.View{Style: fill, Children: []core.Node{
			core.Text{Content: title, TestID: "version-title", MaxLines: 2, Style: ui.TypeHeading.Merge(core.Style{Padding: core.Edges{Left: 16, Right: 16, Top: 12}})},
			uirich.View{Editor: session, TestID: "version-text", Label: "Version", NodeViews: s.nodeViews(), Styles: richeditor.Styles{Marks: noteMarks, Nodes: noteNodes}, Style: fill},
		}}
	})
	return ui.Dialog{Open: func() bool { return true }, Title: "Version history", Description: "Versions are kept on this device only, up to 50 for each note.", TestID: "dialog",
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
			ui.Button{Text: "Close", Variant: ui.ButtonSecondary, OnPress: func() { s.openPanel(panelNone) }},
			ui.Button{Text: "Restore this version", TestID: "restore-version", OnPress: func() { s.restoreVersion(h.note, h.versions[chosen.GetUntracked()]) }},
		}}
}
