package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	navWidth   = 220
	stripWidth = 48
	// stripBelow is the window width under which the sidebar folds to a strip of icons.
	stripBelow core.Points = 1040
)

// The sidebar's tabs.
const (
	tabHome      = "home"
	tabNotebooks = "notebooks"
	tabTags      = "tags"
)

// What the sidebar keeps in NSGo's storage, which is not encrypted: never a name of anything in the vault.
const (
	stripKey = "sidebar-strip"
	sortKey  = "sidebar-sort-" // and the tab
)

// foldedByUser says whether the user wants the strip in a wide window too. It follows a change.
func (s *state) foldedByUser() bool {
	v, _ := s.app.Storage().GetItem(stripKey)
	return v != ""
}

func (s *state) keepStrip(on bool) {
	if on {
		s.app.Storage().SetItem(stripKey, "on")
	} else {
		s.app.Storage().RemoveItem(stripKey)
	}
}

func (s *state) sortOf(tab string) string {
	v, _ := s.app.Storage().GetItem(sortKey + tab)
	return v
}

// choose goes to a section from the sidebar, which folds again if it was only opened over the list.
func (s *state) choose(section string) {
	s.peek.Set(false)
	s.goTo(section)
}

// sidebar is the column at the left: all of it, or a strip of icons that opens the rest over the list.
func (s *state) sidebar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	strip := core.NewMemo(cx, func() bool { return s.narrow.Get() || s.foldedByUser() })
	face := func() core.Style { return core.Style{BorderColor: colors.Line(), Background: colors.Surface()} }
	return core.View{Style: core.Style{FlexShrink: core.NoShrink, MinHeight: core.Pt(0), ZIndex: 2}, StyleFunc: func() core.Style {
		if strip.Get() {
			return core.Style{Width: core.Pt(stripWidth)}
		}
		return core.Style{Width: core.Pt(navWidth)}
	}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
		// The border is the content's, since one here would show through a sidebar that is wider.
		style, inside := fill.Merge(core.Style{Borders: core.Edges{Right: 1}}), s.navigation
		switch {
		case !strip.Get():
		case s.peek.Get():
			style = core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0), Width: core.Pt(navWidth), Borders: core.Edges{Right: 1},
				ShadowColor: core.RGBA(0x000000, 0.3), ShadowRadius: 16, ShadowOffset: core.Point{X: 4}}
		default:
			inside = s.strip
		}
		return core.View{Style: style, StyleFunc: face, Children: []core.Node{inside(cx)}}
	})}}
}

// scrim closes a sidebar opened over the list, by a press beside it.
func (s *state) scrim() core.Node {
	return core.Show{When: s.peek.Get, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), ZIndex: 1}, TestID: "scrim", OnPress: func(core.PressEvent) { s.peek.Set(false) }}
	}}
}

// navigation is the whole sidebar.
func (s *state) navigation(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	line := func() core.Style { return core.Style{BorderColor: colors.Line()} }
	bar := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 2, Height: core.Pt(barHeight), FlexShrink: core.NoShrink, Padding: core.Edges{Left: 10, Right: 6}, Borders: core.Edges{Bottom: 1}}
	tab := func(name, label string, icon func() *core.SVG) core.Node {
		return ui.IconButton{Icon: icon, Label: label, Size: 30, IconSize: 16, TestID: "tab-" + name, Selected: func() bool { return s.tab.Get() == name }, Tint: tint(func() bool { return s.tab.Get() == name }), OnPress: func() { s.tab.Set(name) }}
	}
	return core.View{Style: fill, Children: []core.Node{
		core.View{Style: bar, StyleFunc: line, Children: []core.Node{
			core.Text{Content: "Selenote", MaxLines: 1, Style: ui.TypeBody.Merge(core.Style{FontWeight: core.FontWeightSemibold, FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Padding: core.Edges{Left: 6}})},
			s.quickButton(),
			s.lockButton(),
			s.settingsButton(),
			ui.IconButton{Icon: lucide.PanelLeft, Label: say("Fold the sidebar"), TestID: "fold-sidebar", OnPress: func() {
				if s.peek.GetUntracked() {
					s.peek.Set(false)
					return
				}
				s.keepStrip(true)
			}},
		}},
		core.View{Style: bar.Merge(core.Style{Padding: core.Edges{Left: 8, Right: 6}}), Role: core.RoleGroup, Label: say("Sidebar"), StyleFunc: line, Children: []core.Node{
			tab(tabHome, say("Home"), lucide.House),
			tab(tabNotebooks, say("Notebooks"), lucide.Notebook),
			tab(tabTags, say("Tags"), lucide.Hash),
			core.View{Style: core.Style{FlexGrow: 1}},
			core.Dynamic(func(*core.Scope) core.Node {
				switch name := s.tab.Get(); name {
				case tabNotebooks:
					return core.Group{
						ui.IconButton{Icon: lucide.Plus, Label: say("New notebook"), TestID: "new-notebook", OnPress: func() { s.nameNotebook(naming{}) }},
						s.sortMenu(name),
					}
				case tabTags:
					return s.sortMenu(name)
				}
				return nil
			}),
		}},
		core.View{Style: core.Style{Height: core.Pt(8), FlexShrink: core.NoShrink}},
		core.Dynamic(func(cx *core.Scope) core.Node {
			switch s.tab.Get() {
			case tabNotebooks:
				return core.Group{s.notebookTree(cx), s.filter(say("Filter notebooks"), "filter-notebooks", s.notebookFilter)}
			case tabTags:
				return core.Group{s.tagList(), s.filter(say("Filter tags"), "filter-tags", s.tagFilter)}
			}
			return s.home()
		}),
		core.Show{When: func() bool { return s.backupIssue.Get() != "" }, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, Padding: core.Edges{Top: 4, Bottom: 4, Left: 6}, FlexShrink: core.NoShrink}, Children: []core.Node{
				ui.Button{Text: say(failedBackup), TestID: "backup-failed", Icon: lucide.TriangleAlert, Variant: ui.ButtonGhost, OnPress: s.openBackups},
			}}
		}},
		s.dueNotice(),
		s.updateNotice(cx),
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Padding: core.Edges{Top: 4, Bottom: 4, Left: 16, Right: 6}, Borders: core.Edges{Top: 1}, FlexShrink: core.NoShrink}, StyleFunc: line, Children: []core.Node{
			core.Text{TestID: "status", ContentFunc: s.status.Get, MaxLines: 3, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Color: core.ColorTextMuted})},
			s.checkButton(cx), s.syncButton(),
		}},
	}}
}

// tint is the color of a sidebar icon: only the chosen one stands out.
func tint(chosen func() bool) func() core.Color {
	return func() core.Color {
		if chosen() {
			return core.ColorAccent
		}
		return core.ColorTextMuted
	}
}

func (s *state) in(section string) func() bool {
	return func() bool { return s.section.Get() == section }
}

// number follows a count by itself: the sidebar keeps a row, and with it what the row was first given to end with.
func (s *state) number(of func(counts) int) core.Node {
	return core.Text{ContentFunc: func() string { return strconv.Itoa(of(s.counts.Get())) }, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})}
}

func (s *state) place(id string, icon func() *core.SVG, of func(counts) int) ui.SidebarItem {
	return ui.SidebarItem{ID: id, Text: strings.TrimPrefix(sectionTitle(id, nil), "#"), Icon: icon, IconTint: tint(s.in(id)), Trailing: s.number(of), TestID: "go-" + id}
}

// places are the sections every vault has, with their icons.
var places = []struct {
	id   string
	icon func() *core.SVG
	of   func(counts) int
}{
	{sectionNotes, lucide.StickyNote, func(c counts) int { return c.notes }},
	{sectionStarred, lucide.Star, func(c counts) int { return c.starred }},
	{sectionReminders, lucide.Bell, func(c counts) int { return c.reminders }},
	{sectionArchive, lucide.Archive, func(c counts) int { return c.archived }},
	{sectionTrash, lucide.Trash, func(c counts) int { return c.trash }},
}

func (s *state) home() core.Node {
	return ui.Sidebar{TestID: "navigation", Selected: s.section.Get, OnSelect: s.choose, SectionsFunc: func() []ui.SidebarSection {
		var top, colored []ui.SidebarItem
		for _, p := range places {
			top = append(top, s.place(p.id, p.icon, p.of))
		}
		for _, color := range s.shownColors() {
			name := func() string { return s.colorLabel(color) }
			it := ui.SidebarItem{ID: colorPrefix + color, TextFunc: name, LabelFunc: name, Trailing: s.number(func(c counts) int { return c.colors[color] }), TestID: "go-" + colorPrefix + color,
				Leading: s.dot(func() string { return color }, 12), LeadingWidth: 16}
			if _, own := colorByID(color, s.palette.Get()); own {
				it.TestID, it.Menu = "own-color", solid(s.colorMenu(color))
			}
			colored = append(colored, it)
		}
		out := []ui.SidebarSection{{Items: top}}
		if len(colored) > 0 {
			out = append(out, ui.SidebarSection{Title: say("Colors"), Collapsible: true, Items: colored})
		}
		pinned := ui.SidebarSection{Title: say("Shortcuts"), Collapsible: true}
		for _, p := range s.shortcuts() {
			it := ui.SidebarItem{ID: p.section, Text: p.name, Icon: p.icon, IconTint: tint(s.in(p.section)), Trailing: s.number(p.of), TestID: "shortcut",
				Menu: solid([]core.Node{ui.MenuItem{Text: say("Remove from shortcuts"), Icon: lucide.PinOff, TestID: "unpin", OnSelect: func() { s.pin(p.section, false) }}})}
			if tag, ok := strings.CutPrefix(p.section, tagPrefix); ok {
				it.Menu = solid(s.tagMenu(tag, func() bool { return true }))
			}
			pinned.Items = append(pinned.Items, it)
		}
		if len(pinned.Items) == 0 {
			pinned.Note = core.Text{Content: say("Right-click a notebook or a tag to keep it here."), Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})}
		}
		return append(out, pinned)
	}}
}

// shortcut is a notebook or a tag the user keeps at hand.
type shortcut struct {
	section, name string
	icon          func() *core.SVG
	of            func(counts) int
}

// shortcuts are the pinned notebooks, then the pinned tags that a note still has.
func (s *state) shortcuts() []shortcut {
	var out []shortcut
	for _, b := range s.notebooks.Get() {
		if b.Pinned {
			out = append(out, shortcut{notebookPrefix + b.ID, b.Name, lucide.Notebook, func(c counts) int { return c.notebooks[b.ID] }})
		}
	}
	c := s.counts.Get()
	for _, t := range s.pinnedTags.Get() {
		if c.tagged(t) > 0 {
			out = append(out, shortcut{tagPrefix + t, t, lucide.Hash, func(c counts) int { return c.tagged(t) }})
		}
	}
	return out
}

// pin makes the notebook or tag of a section a shortcut, or an ordinary one again.
func (s *state) pin(section string, on bool) {
	if s.vault == nil {
		return
	}
	var err error
	if id, ok := strings.CutPrefix(section, notebookPrefix); ok {
		err = s.vault.PinNotebook(id, on)
	} else {
		err = s.vault.PinTag(strings.TrimPrefix(section, tagPrefix), on)
	}
	if err != nil {
		s.saveErr.Set(explain(err))
		return
	}
	s.refresh()
	s.syncIn(syncDelay)
}

// pinItem is the menu item that pins a section, or takes the pin away.
func (s *state) pinItem(section string, pinned func() bool) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		if pinned() {
			return ui.MenuItem{Text: say("Remove from shortcuts"), Icon: lucide.PinOff, TestID: "unpin", OnSelect: func() { s.pin(section, false) }}
		}
		return ui.MenuItem{Text: say("Add to shortcuts"), Icon: lucide.Pin, TestID: "pin-shortcut", OnSelect: func() { s.pin(section, true) }}
	})
}

// nothing is what a tab says when it has no rows.
func nothing(text string) core.Node {
	return core.Text{Content: text, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})}
}

// notebookTree is the notebooks in one another.
func (s *state) notebookTree(cx *core.Scope) core.Node {
	tree := core.NewMemoFunc(cx, func() []branch {
		return branches(s.notebooks.Get(), s.counts.Get().notebooks, s.folded.Get(), s.notebookFilter.Get(), s.sortOf(tabNotebooks))
	}, nil)
	return ui.Sidebar{TestID: "navigation", Selected: s.section.Get, OnSelect: s.choose, SectionsFunc: func() []ui.SidebarSection {
		var out ui.SidebarSection
		for _, b := range tree.Get() {
			out.Items = append(out.Items, s.notebookItem(b.ID, tree.Get))
		}
		if len(out.Items) == 0 {
			out.Note = nothing(say("No notebooks yet. Press + to make one."))
			if s.notebookFilter.Get() != "" {
				out.Note = nothing(say("No notebooks match."))
			}
		}
		return []ui.SidebarSection{out}
	}}
}

// notebookItem is the row of a notebook. The sidebar keeps a row's content as it was first given, so all that can change follows the tree.
func (s *state) notebookItem(id string, tree func() []branch) ui.SidebarItem {
	now := func() branch {
		all := tree()
		if i := slices.IndexFunc(all, func(b branch) bool { return b.ID == id }); i >= 0 {
			return all[i]
		}
		return branch{}
	}
	name := func() string { return now().Name }
	content := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, StyleFunc: func() core.Style {
		return core.Style{Padding: core.Edges{Left: core.Points(14 * min(now().depth, 6))}}
	}, Children: []core.Node{
		// A notebook with others inside has the arrow in place of its icon, so that all rows start at the same edge as in the other tabs.
		core.View{TestID: "notebook-lead", Style: core.Style{Width: core.Pt(16), Height: core.Pt(18), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: core.NoShrink}, Children: []core.Node{
			core.Show{When: func() bool { return now().parent }, Then: func(*core.Scope) core.Node {
				return ui.IconButton{Size: 18, IconSize: 16, Tint: tint(s.in(notebookPrefix + id)), Style: core.Style{FlexShrink: core.NoShrink}, TestID: "fold", Icon: func() *core.SVG {
					if now().folded {
						return lucide.ChevronRight()
					}
					return lucide.ChevronDown()
				}, LabelFunc: func() string {
					if now().folded {
						return say("Unfold")
					}
					return say("Fold")
				}, OnPress: func() { s.fold(id, !s.folded.GetUntracked()[id]) }}
			}, Else: func(*core.Scope) core.Node {
				color := tint(s.in(notebookPrefix + id))
				return core.Icon{SVGFunc: func() *core.SVG {
					if s.usual.Get() == id {
						return lucide.NotebookPen()
					}
					return lucide.Notebook()
				}, Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), FlexShrink: core.NoShrink}, StyleFunc: func() core.Style { return core.Style{Color: color()} }}
			}},
		}},
		core.Text{ContentFunc: name, MaxLines: 1, Style: core.Style{FontSize: 13, FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Color: core.ColorText}},
		s.number(func(c counts) int { return c.notebooks[id] }),
	}}
	return ui.SidebarItem{ID: notebookPrefix + id, LabelFunc: name, TextFunc: name, Content: content, TestID: "notebook", Menu: solid([]core.Node{
		s.pinItem(notebookPrefix+id, func() bool { return now().Pinned }),
		ui.MenuItem{Text: say("New notebook inside…"), Icon: lucide.Plus, TestID: "new-inside", OnSelect: func() { s.nameNotebook(naming{parent: id}) }},
		s.notebookItems(id),
		ui.MenuItem{Text: say("Edit…"), Icon: lucide.Pencil, OnSelect: func() { s.editNotebook(id) }},
		ui.MenuSeparator{},
		ui.MenuItem{Text: say("Delete…"), Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: func() { s.removing.Set(id) }},
	})}
}

// fold hides or shows the notebooks inside one.
func (s *state) fold(id string, on bool) {
	next := map[string]bool{}
	for k := range s.folded.GetUntracked() {
		next[k] = true
	}
	if on {
		next[id] = true
	} else {
		delete(next, id)
	}
	s.folded.Set(next)
}

func (s *state) tagList() core.Node {
	return ui.Sidebar{TestID: "navigation", Selected: s.section.Get, OnSelect: s.choose, SectionsFunc: func() []ui.SidebarSection {
		var out ui.SidebarSection
		for _, t := range tagsBy(s.counts.Get().tags, s.tagFilter.Get(), s.sortOf(tabTags)) {
			it := s.place(tagPrefix+t.name, lucide.Hash, func(c counts) int { return c.tagged(t.name) })
			it.Menu = solid(s.tagMenu(t.name, func() bool { return slices.Contains(s.pinnedTags.Get(), t.name) }))
			out.Items = append(out.Items, it)
		}
		if len(out.Items) == 0 {
			out.Note = nothing(say("No tags yet. Add one under a note's title."))
			if s.tagFilter.Get() != "" {
				out.Note = nothing(say("No tags match."))
			}
		}
		return []ui.SidebarSection{out}
	}}
}

func (s *state) filter(label, id string, value *core.Signal[string]) core.Node {
	return core.View{Style: core.Style{Padding: core.Edges{Top: 6, Bottom: 8, Left: 10, Right: 10}, FlexShrink: core.NoShrink}, Children: []core.Node{
		ui.Input{Label: label, Placeholder: label, TestID: id, Value: value.Get, OnChange: func(v string) { value.Set(v) }},
	}}
}

func (s *state) sortMenu(tab string) core.Node {
	var items []core.Node
	for _, o := range orders {
		items = append(items, ui.MenuItem{Text: say(o.label), TestID: "sort-" + o.name, Checked: func() bool { return s.sortOf(tab) == o.name }, OnSelect: func() {
			s.app.Storage().SetItem(sortKey+tab, o.name)
		}})
	}
	return ui.Menu{TestID: "sort", Align: core.AlignEnd, Trigger: ui.Button{Icon: lucide.ArrowUpDown, Label: say("Sort"), Variant: ui.ButtonGhost, Side: 28}, Children: solid(items)}
}

func (s *state) lockButton() core.Node {
	return ui.IconButton{Icon: lucide.Lock, Label: say("Lock"), Shortcut: keyLock, TestID: "lock", OnPress: s.lock}
}

func (s *state) syncButton() core.Node {
	return ui.IconButton{Icon: lucide.RefreshCw, TestID: "sync", LabelFunc: func() string {
		if s.server.Get() == "" {
			return say("Turn on sync")
		}
		return say("Sync now")
	}, Disabled: s.syncing.Get, OnPress: func() {
		switch {
		case s.server.GetUntracked() == "":
			s.openPanel(panelConnect)
		case s.signedOut.GetUntracked():
			s.openPanel(panelReconnect)
		default:
			s.sync()
		}
	}}
}

func (s *state) settingsButton() core.Node {
	return ui.IconButton{Icon: lucide.Settings, Label: say("Settings"), Shortcut: keySettings, TestID: "open-settings", OnPress: s.openSettings}
}

// strip is the sidebar as icons only.
func (s *state) strip(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	const size = 32
	rule := func() core.Node {
		return core.View{Style: core.Style{Height: core.Pt(1), Width: core.Pt(24), FlexShrink: core.NoShrink}, StyleFunc: func() core.Style { return core.Style{Background: colors.Line()} }}
	}
	open := func(tab string) func() {
		return func() {
			s.tab.Set(tab)
			s.peek.Set(true)
		}
	}
	shown := func(prefix string) func() bool {
		return func() bool { return strings.HasPrefix(s.section.Get(), prefix) }
	}
	button := func(section, label, id string, icon func() *core.SVG) core.Node {
		return ui.IconButton{Icon: icon, Label: label, Size: size, IconSize: 17, TestID: id, Selected: s.in(section), Tint: tint(s.in(section)), OnPress: func() { s.choose(section) }}
	}
	group := core.Style{AlignItems: core.AlignCenter, Gap: 4, FlexShrink: core.NoShrink}
	return core.View{Style: fill.Merge(core.Style{AlignItems: core.AlignCenter, Gap: 6, Padding: core.Edges{Top: 6, Bottom: 6}}), Children: []core.Node{
		core.View{Style: group, Children: []core.Node{
			ui.IconButton{Icon: lucide.PanelLeft, Label: say("Open the sidebar"), Size: size, IconSize: 17, TestID: "open-sidebar", OnPress: func() {
				if s.narrow.GetUntracked() {
					s.peek.Set(true)
					return
				}
				s.keepStrip(false)
			}},
			ui.IconButton{Icon: lucide.Notebook, Label: say("Notebooks"), Size: size, IconSize: 17, TestID: "strip-notebooks", Selected: shown(notebookPrefix), Tint: tint(shown(notebookPrefix)), OnPress: open(tabNotebooks)},
			ui.IconButton{Icon: lucide.Hash, Label: say("Tags"), Size: size, IconSize: 17, TestID: "strip-tags", Selected: shown(tagPrefix), Tint: tint(shown(tagPrefix)), OnPress: open(tabTags)},
			rule(),
		}},
		core.Scroll{Style: fill.Merge(core.Style{Width: core.Pt(stripWidth - 1)}), Children: []core.Node{core.View{Style: group, Children: []core.Node{core.Dynamic(func(*core.Scope) core.Node {
			var out core.Group
			for _, p := range places {
				out = append(out, button(p.id, sectionTitle(p.id, nil), "go-"+p.id, p.icon))
			}
			for _, color := range s.shownColors() {
				section := colorPrefix + color
				out = append(out, core.View{Role: core.RoleButton, Label: s.colorLabel(color), TestID: "go-" + section, Selected: s.in(section), OnPress: func(core.PressEvent) { s.choose(section) },
					Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, CornerRadius: ui.RadiusControl,
						Hover: &core.Style{Background: ui.Alpha(core.ColorText, 0.08)}, Selected: &core.Style{Background: ui.Alpha(core.ColorText, 0.12)}, FocusVisible: ui.FocusRing(-2)},
					Children: []core.Node{s.dot(func() string { return color }, 12)}})
			}
			if pinned := s.shortcuts(); len(pinned) > 0 {
				out = append(out, rule())
				for _, p := range pinned {
					out = append(out, button(p.section, p.name, "shortcut", p.icon))
				}
			}
			return out
		})}}}},
		core.View{Style: group, Children: []core.Node{
			core.Show{When: func() bool { return s.backupIssue.Get() != "" }, Then: func(*core.Scope) core.Node {
				return ui.IconButton{Icon: lucide.TriangleAlert, Label: say(failedBackup), TestID: "backup-failed", OnPress: s.openBackups}
			}},
			core.Show{When: func() bool { return len(s.reminders.due.Get()) > 0 }, Then: func(*core.Scope) core.Node {
				return ui.IconButton{Icon: lucide.BellRing, LabelFunc: s.dueText, TestID: "due-notice", Tint: func() core.Color { return core.ColorAccent }, OnPress: s.tellDue}
			}},
			s.checkButton(cx), s.quickButton(), s.syncButton(), s.settingsButton(), s.lockButton(),
		}},
	}}
}
