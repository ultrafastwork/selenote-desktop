package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"sealnote.local/desktop/internal/vault"
)

const (
	navWidth  = 200
	listWidth = 300
	barHeight = 40
)

var fill = core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), MinHeight: core.Pt(0)}

func (s *state) notesScreen(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	column := func(width core.Points, background func() core.Color, child core.Node) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(width), FlexShrink: core.NoShrink, MinHeight: core.Pt(0), Borders: core.Edges{Right: 1}}, StyleFunc: func() core.Style {
			return core.Style{BorderColor: colors.Line(), Background: background()}
		}, Children: []core.Node{child}}
	}
	return core.View{Style: fill.Merge(core.Style{Direction: core.Row}), Children: []core.Node{
		column(navWidth, colors.Surface, s.navigation(cx)),
		column(listWidth, colors.Background, s.list(cx)),
		core.View{Style: fill, Children: []core.Node{
			s.tabBar(cx),
			core.Dynamic(func(cx *core.Scope) core.Node {
				s.opened.Get()
				if s.draft == nil {
					return s.nothingOpen(cx)
				}
				return s.editor(cx, s.draft)
			}),
		}},
		s.panels(cx),
		s.eraseDialog(),
		s.removeDialog(),
	}}
}

// navigation is the column of the vault's sections and tags.
func (s *state) navigation(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	// number follows a count by itself: the sidebar keeps a row, and with it what the row was first given to end with.
	number := func(of func(counts) int) core.Node {
		return core.Text{ContentFunc: func() string {
			if n := of(s.counts.Get()); n > 0 {
				return strconv.Itoa(n)
			}
			return ""
		}, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})}
	}
	item := func(id string, icon func() *core.SVG, of func(counts) int) ui.SidebarItem {
		return ui.SidebarItem{ID: id, Text: strings.TrimPrefix(sectionTitle(id, nil), "#"), Icon: icon, Trailing: number(of), TestID: "go-" + id}
	}
	return core.View{Style: fill, Children: []core.Node{
		core.View{Style: fill.Merge(core.Style{Padding: core.Edges{Top: 8}}), Children: []core.Node{
			ui.Sidebar{TestID: "navigation", Selected: s.section.Get, OnSelect: s.goTo, SectionsFunc: func() []ui.SidebarSection {
				c := s.counts.Get()
				out := []ui.SidebarSection{{Items: []ui.SidebarItem{
					item(sectionNotes, lucide.StickyNote, func(c counts) int { return c.notes }),
					item(sectionStarred, lucide.Star, func(c counts) int { return c.starred }),
					item(sectionTrash, lucide.Trash, func(c counts) int { return c.trash }),
				}}}
				var colored []ui.SidebarItem
				for _, color := range vault.Colors {
					if c.colors[color] > 0 {
						it := item(colorPrefix+color, nil, func(c counts) int { return c.colors[color] })
						it.Leading, it.LeadingWidth = dot(func() string { return color }, 12), 16
						colored = append(colored, it)
					}
				}
				if len(colored) > 0 {
					out = append(out, ui.SidebarSection{Title: "Colors", Collapsible: true, Items: colored})
				}
				out = append(out, s.notebookSection(colors, number))
				if len(c.tags) > 0 {
					tags := ui.SidebarSection{Title: "Tags", Collapsible: true}
					for _, t := range c.tags {
						tags.Items = append(tags.Items, item(tagPrefix+t.name, lucide.Hash, func(c counts) int { return c.tagged(t.name) }))
					}
					out = append(out, tags)
				}
				return out
			}},
		}},
		core.View{Style: core.Style{Gap: 4, Padding: core.Edges{Top: 8, Bottom: 8, Left: 10, Right: 10}, Borders: core.Edges{Top: 1}}, StyleFunc: func() core.Style {
			return core.Style{BorderColor: colors.Line()}
		}, Children: []core.Node{
			core.Text{TestID: "status", ContentFunc: s.status.Get, MaxLines: 3, Style: ui.TypeCaption.Merge(core.Style{Padding: core.Symmetric(0, 6), Color: core.ColorTextMuted})},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
				ui.IconButton{Icon: lucide.RefreshCw, TestID: "sync", LabelFunc: func() string {
					if s.server.Get() == "" {
						return "Turn on sync"
					}
					return "Sync now"
				}, Disabled: s.syncing.Get, OnPress: func() {
					switch {
					case s.server.GetUntracked() == "":
						s.openPanel(panelConnect)
					case s.signedOut.GetUntracked():
						s.openPanel(panelReconnect)
					default:
						s.sync()
					}
				}},
				core.Show{When: func() bool { return s.server.Get() != "" }, Then: func(*core.Scope) core.Node {
					return ui.IconButton{Icon: lucide.CircleUser, Label: "Sync account", TestID: "account", OnPress: func() { s.openPanel(panelAccount) }}
				}},
				ui.IconButton{Icon: func() *core.SVG { return looks[look(cx)].icon() }, LabelFunc: func() string { return looks[look(cx)].label }, TestID: "theme", OnPress: func() { nextLook(s.app) }},
				ui.Menu{TestID: "more", Placement: core.PlaceTop, Trigger: ui.Button{Icon: lucide.Ellipsis, Label: "More", Variant: ui.ButtonGhost, Side: 28}, Children: []core.Node{
					ui.MenuItem{Text: "Import from Notesnook…", Icon: lucide.FileInput, TestID: "import", OnSelect: s.openImport},
					ui.MenuItem{Text: "Change password…", Icon: lucide.KeyRound, TestID: "change-password", OnSelect: func() { s.openPanel(panelPassword) }},
				}},
				ui.IconButton{Icon: lucide.Lock, Label: "Lock", Shortcut: keyLock, TestID: "lock", OnPress: s.lock},
			}},
		}},
	}}
}

// list is the column of the section's notes.
func (s *state) list(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	at := func(i int) row {
		if list := s.rows.Get(); i < len(list) {
			return list[i]
		}
		return row{}
	}
	return core.View{Style: fill, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Edges{Top: 10, Left: 14, Right: 12, Bottom: 8}}, Children: []core.Node{
			core.Text{TestID: "section", Role: core.RoleHeader, MaxLines: 1, ContentFunc: func() string { return sectionTitle(s.section.Get(), s.notebooks.Get()) }, Style: ui.TypeHeading.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})},
			core.Show{When: func() bool { return s.section.Get() == sectionTrash && s.counts.Get().trash > 0 }, Then: func(*core.Scope) core.Node {
				return ui.Button{Text: "Empty", TestID: "empty-trash", Variant: ui.ButtonGhost, OnPress: func() {
					var ids []string
					for _, n := range s.vault.Notes("") {
						if !n.Trashed.IsZero() {
							ids = append(ids, n.ID)
						}
					}
					s.erasing.Set(ids)
				}}
			}},
			ui.IconButton{Icon: lucide.Plus, Label: "New note", Shortcut: keyNew, TestID: "new", Variant: ui.IconButtonFilled, Size: 28, Fill: colors.AccentFill, Tint: colors.OnAccent, OnPress: s.newNote},
		}},
		core.View{Style: core.Style{Padding: core.Edges{Left: 12, Right: 12, Bottom: 8}}, Children: []core.Node{
			ui.Input{Label: "Search notes", Placeholder: "Search", TestID: "search", Value: s.query.Get, OnChange: s.search},
		}},
		ui.List{Label: "Notes", TestID: "notes", Style: fill,
			Count: func() int { return len(s.rows.Get()) }, EstimatedSize: 84,
			Key:       func(i int) any { return at(i).note.ID },
			RowLabel:  func(i int) string { return heading(at(i).note) },
			Selection: s.selected,
			OnSelectionChange: func(sel *ui.Selection) {
				if keys := sel.Keys(); len(keys) == 1 {
					s.openNote(keys[0].(string), false)
				}
			},
			ListStyle: core.Style{Padding: core.Edges{Bottom: 12}},
			// The group's name is part of its first row, so the row's own content shows the selection.
			RowStyle: core.Style{Padding: core.All(core.Zero), CornerRadius: core.Zero, Selected: &core.Style{Background: core.Transparent}},
			Row: func(cx *core.Scope, r core.ListRow) core.Node {
				return s.noteRow(cx, func() row { return at(r.Index()) })
			},
			Empty: core.Text{Style: ui.TypeBody.Merge(core.Style{Padding: core.Symmetric(8, 14), Color: core.ColorTextMuted}), ContentFunc: func() string {
				switch {
				case s.query.Get() != "":
					return "No notes match."
				case s.section.Get() == sectionTrash:
					return "The trash is empty."
				case s.section.Get() == sectionStarred:
					return "No favorites yet. Star a note to find it here."
				case strings.HasPrefix(s.section.Get(), notebookPrefix):
					return "This notebook is empty. Press + to write a note in it."
				}
				return "No notes yet. Press + to write one."
			}},
		},
	}}
}

func (s *state) noteRow(cx *core.Scope, at func() row) core.Node {
	colors := ui.ColorsOf(cx)
	note := func() vault.Note { return at().note }
	id := func() string { return note().ID }
	chosen := func() bool { return s.selected.Has(id()) }
	glyph := func(icon *core.SVG, when func() bool) core.Node {
		return core.Show{When: when, Then: func(*core.Scope) core.Node {
			return core.Icon{SVG: icon, Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), FlexShrink: core.NoShrink, Color: core.ColorAccent}}
		}}
	}
	body := core.View{Style: core.Style{Gap: 3, Padding: core.Edges{Top: 9, Bottom: 9, Left: 12, Right: 12}, Borders: core.Edges{Left: 2}, MinWidth: core.Pt(0)}, StyleFunc: func() core.Style {
		if chosen() {
			return core.Style{BorderColor: colors.Accent(), Background: colors.Inset()}
		}
		return core.Style{BorderColor: core.Transparent, Hover: &core.Style{Background: colors.Surface()}}
	}, Children: []core.Node{
		core.Text{ContentFunc: func() string { return heading(note()) }, MaxLines: 1, Style: ui.TypeBody.Merge(core.Style{FontSize: 14, FontWeight: core.FontWeightSemibold})},
		core.Show{When: func() bool { return preview(note()) != "" }, Then: func(*core.Scope) core.Node {
			return core.Text{ContentFunc: func() string { return preview(note()) }, MaxLines: 2, Style: ui.TypeCaption.Merge(core.Style{LineHeight: 17, Color: core.ColorTextMuted})}
		}},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, MinWidth: core.Pt(0)}, Children: []core.Node{
			core.Text{ContentFunc: func() string { return when(note().Updated, time.Now()) }, Style: core.Style{FontSize: 11, LineHeight: 15, FlexShrink: core.NoShrink, Color: core.ColorTextMuted}},
			core.Show{When: func() bool { return note().Color != "" }, Then: func(*core.Scope) core.Node { return dot(func() string { return note().Color }, 9) }},
			glyph(lucide.Pin(), func() bool { return note().Pinned }),
			glyph(lucide.Star(), func() bool { return note().Starred }),
			core.Text{ContentFunc: func() string {
				var b strings.Builder
				for _, t := range note().Tags {
					b.WriteString("#" + t + " ")
				}
				return strings.TrimSpace(b.String())
			}, MaxLines: 1, Style: core.Style{FontSize: 11, LineHeight: 15, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Color: core.ColorAccent}},
		}},
	}}
	trashed := func() bool { return !note().Trashed.IsZero() }
	menu := []core.Node{core.Dynamic(func(*core.Scope) core.Node {
		if trashed() {
			return core.Group{
				ui.MenuItem{Text: "Restore", Icon: lucide.RotateCcw, OnSelect: func() { s.restore(id()) }},
				ui.MenuItem{Text: "Delete forever", Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: func() { s.erasing.Set([]string{id()}) }},
			}
		}
		pin, star := "Pin", "Add to favorites"
		if note().Pinned {
			pin = "Unpin"
		}
		if note().Starred {
			star = "Remove from favorites"
		}
		return core.Group{
			ui.MenuItem{Text: "Open in new tab", Icon: lucide.Plus, OnSelect: func() { s.openNote(id(), true) }},
			ui.MenuItem{Text: pin, Icon: lucide.Pin, OnSelect: func() { s.mark(id(), togglePin) }},
			ui.MenuItem{Text: star, Icon: lucide.Star, OnSelect: func() { s.mark(id(), toggleStar) }},
			core.Group(s.organize(id, note)),
			ui.MenuSeparator{},
			ui.MenuItem{Text: "Move to trash", Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: func() { s.trash(id()) }},
		}
	})}
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
		core.Show{When: func() bool { return at().group != "" }, Then: func(*core.Scope) core.Node {
			return core.Text{ContentFunc: func() string { return at().group }, Style: core.Style{FontSize: 12, LineHeight: 16, FontWeight: core.FontWeightSemibold, Padding: core.Edges{Top: 10, Bottom: 4, Left: 14}, Color: core.ColorAccent}}
		}},
		ui.ContextMenu{Trigger: body, Children: menu},
	}}
}

func togglePin(n *vault.Note)  { n.Pinned = !n.Pinned }
func toggleStar(n *vault.Note) { n.Starred = !n.Starred }

// tabBar shows the open notes over the editor.
func (s *state) tabBar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	tab := func(cx *core.Scope, id string) core.Node {
		current := func() bool { s.opened.Get(); return s.draft != nil && s.draft.note.ID == id }
		title := func() string { return s.tabTitle(id) }
		return core.View{Role: core.RoleTab, TestID: "tab", LabelFunc: title, Selected: current, OnPress: func(core.PressEvent) { s.openNote(id, false) },
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Padding: core.Edges{Left: 12, Right: 6}, MaxWidth: core.Pt(190), MinWidth: core.Pt(70), FlexShrink: core.Shrink(1), Borders: core.Edges{Right: 1, Top: 2}, Cursor: core.CursorDefault},
			StyleFunc: func() core.Style {
				if current() {
					return core.Style{Background: colors.Background(), Color: colors.Text(), BorderColors: core.EdgeColors{Top: colors.Accent(), Right: colors.Line()}}
				}
				return core.Style{Color: colors.Muted(), BorderColors: core.EdgeColors{Top: colors.Surface(), Right: colors.Line()}, Hover: &core.Style{Background: colors.Hover()}}
			}, Children: []core.Node{
				core.Text{ContentFunc: title, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})},
				ui.IconButton{Icon: lucide.X, Label: "Close tab", Size: 20, IconSize: 12, TestID: "close-tab", OnPress: func() { s.closeTab(id) }},
			}}
	}
	return core.View{Role: core.RoleTabList, Label: "Open notes", Style: core.Style{Direction: core.Row, Height: core.Pt(barHeight), FlexShrink: core.NoShrink, Borders: core.Edges{Bottom: 1}, Overflow: core.Hidden}, StyleFunc: func() core.Style {
		return core.Style{Background: colors.Surface(), BorderColor: colors.Line()}
	}, Children: []core.Node{
		core.Each(s.tabs.Get, func(id string) string { return id }, func(cx *core.Scope, id func() string, _ func() int) core.Node { return tab(cx, id()) }),
	}}
}

func (s *state) nothingOpen(cx *core.Scope) core.Node {
	return core.View{Style: fill.Merge(core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 14}), Children: []core.Node{
		core.Icon{SVG: lucide.LockKeyhole(), Style: core.Style{Width: core.Pt(44), Height: core.Pt(44), Color: ui.ColorFaint}},
		core.Text{Content: "Select a note, or start a new one.", Style: ui.TypeBody.Merge(core.Style{Color: core.ColorTextMuted})},
		ui.Button{Text: "New note", Icon: lucide.Plus, OnPress: s.newNote},
	}}
}

// eraseDialog asks before notes are deleted for good.
func (s *state) eraseDialog() core.Node {
	return ui.AlertDialog{Open: func() bool { return len(s.erasing.Get()) > 0 }, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			s.erasing.Set(nil)
		}
	},
		TitleFunc: func() string {
			if n := len(s.erasing.Get()); n > 1 {
				return fmt.Sprintf("Delete %d notes forever?", n)
			}
			return "Delete this note forever?"
		},
		Description: "This removes it from all your devices and cannot be undone.",
		Actions: []ui.AlertAction{
			{Text: "Cancel", Variant: ui.ButtonSecondary, Role: core.AlertCancel},
			{Text: "Delete forever", Variant: ui.ButtonDanger, Role: core.AlertDestructive, TestID: "confirm-delete", OnPress: func() { s.deleteForever(s.erasing.GetUntracked()...) }},
		}}
}
