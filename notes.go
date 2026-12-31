package main

import (
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const (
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
	return core.View{Style: fill.Merge(core.Style{Direction: core.Row}), OnLayout: func(b core.Bounds) {
		if narrow := b.Size.Width < stripBelow; narrow != s.narrow.GetUntracked() {
			s.narrow.Set(narrow)
			s.peek.Set(false)
		}
	}, Children: []core.Node{
		s.sidebar(cx),
		column(listWidth, colors.Background, s.list(cx)),
		core.View{Style: fill, StyleFunc: func() core.Style {
			return core.Style{Background: colors.Background(), Color: colors.Text()} // the window's own do not follow another theme
		}, Children: []core.Node{
			s.tabBar(cx),
			core.Dynamic(func(cx *core.Scope) core.Node {
				s.opened.Get()
				if s.draft == nil {
					return s.nothingOpen(cx)
				}
				return s.editor(cx, s.draft)
			}),
		}},
		s.scrim(),
		s.panels(cx),
		s.eraseDialog(),
		s.removeDialog(),
		s.questionDialog(),
		s.shortenDialog(),
	}}
}

// list is the column of the section's notes.
func (s *state) list(cx *core.Scope) core.Node {
	at := func(i int) row {
		if list := s.rows.Get(); i < len(list) {
			return list[i]
		}
		return row{}
	}
	notes := new(core.Ref)
	// A press in the list leaves the keyboard where it was. Delete would then change the open note, not the notes just selected.
	picked := func(*ui.Selection) {
		if !notes.HoldsFocus() {
			core.FocusedRef(cx).Blur()
		}
		s.picked()
	}
	return core.View{Style: fill, Children: []core.Node{
		s.listTop(cx),
		s.selectionBar(),
		core.View{Ref: notes, Style: fill, Children: []core.Node{ui.List{Label: say("Notes"), TestID: "notes", Style: fill,
			Count: func() int { return len(s.rows.Get()) }, EstimatedSize: 84,
			Key:       func(i int) any { return at(i).note.ID },
			RowLabel:  func(i int) string { return heading(at(i).note) },
			Selection: s.selected, OnSelectionChange: picked,
			ListStyle: core.Style{Padding: core.Edges{Bottom: 12}},
			// The group's name is part of its first row, so the row's own content shows the selection.
			RowStyle: core.Style{Padding: core.All(core.Zero), CornerRadius: core.Zero, Selected: &core.Style{Background: core.Transparent}},
			Row: func(cx *core.Scope, r core.ListRow) core.Node {
				return s.noteRow(cx, func() row { return at(r.Index()) })
			},
			Empty: core.Text{Style: ui.TypeBody.Merge(core.Style{Padding: core.Symmetric(8, 14), Color: core.ColorTextMuted}), ContentFunc: func() string {
				switch {
				case s.query.Get() != "":
					return say("No notes match.")
				case s.section.Get() == sectionTrash:
					return say("The trash is empty.")
				case s.section.Get() == sectionArchive:
					return say("The archive is empty. Archive a note from its menu to keep it out of the other lists.")
				case s.section.Get() == sectionReminders:
					return say("No reminders yet. Give a note one from its menu.")
				case s.section.Get() == sectionStarred:
					return say("No favorites yet. Star a note to find it here.")
				case strings.HasPrefix(s.section.Get(), notebookPrefix):
					return say("This notebook is empty. Press + to write a note in it.")
				}
				return say("No notes yet. Press + to write one.")
			}},
		}}},
	}}
}

// sectionName is the title over the list.
func (s *state) sectionName() string {
	section := s.section.Get()
	if color, ok := strings.CutPrefix(section, colorPrefix); ok {
		return s.colorLabel(color)
	}
	return sectionTitle(section, s.notebooks.Get())
}

// listTop is the section's title, or what there is to say of a notebook, with the search.
func (s *state) listTop(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	newNote := func() core.Node {
		return ui.IconButton{Icon: lucide.Plus, Label: say("New note"), Shortcut: keyNew, TestID: "new", Variant: ui.IconButtonFilled, Size: 28, Fill: colors.AccentFill, Tint: colors.OnAccent, OnPress: s.newNote}
	}
	search := func(where string) core.Node {
		return ui.Input{Label: say("Search notes"), Placeholder: where, TestID: "search", Value: s.query.Get, OnChange: s.search}
	}
	// Only another notebook or name builds this again. Every search reads the notebooks anew, and must keep the keyboard.
	type place struct{ id, name string }
	in := core.NewMemo(cx, func() place {
		id, _ := strings.CutPrefix(s.section.Get(), notebookPrefix)
		b := notebookByID(id, s.notebooks.Get())
		return place{b.ID, b.Name}
	})
	bar := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Edges{Top: 10, Left: 14, Right: 12, Bottom: 8}}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if b := in.Get(); b.id != "" {
			return core.Group{
				core.View{Style: bar.Merge(core.Style{Padding: core.Edges{Top: 10, Left: 12, Right: 12, Bottom: 10}}), Children: []core.Node{
					core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{search(sayf("Search in %s", b.name))}},
					newNote(),
				}},
				s.notebookHeader(cx, b.id),
			}
		}
		return core.Group{
			core.View{Style: bar, Children: []core.Node{
				core.Text{TestID: "section", Role: core.RoleHeader, MaxLines: 1, ContentFunc: s.sectionName, Style: ui.TypeHeading.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})},
				core.Show{When: func() bool { return s.section.Get() == sectionTrash && s.counts.Get().trash > 0 }, Then: func(*core.Scope) core.Node {
					return ui.Button{Text: sayAs("to do", "Empty"), TestID: "empty-trash", Variant: ui.ButtonGhost, OnPress: func() {
						var ids []string
						for _, n := range s.vault.Notes("") {
							if !n.Trashed.IsZero() {
								ids = append(ids, n.ID)
							}
						}
						s.erasing.Set(ids)
					}}
				}},
				newNote(),
			}},
			core.View{Style: core.Style{Padding: core.Edges{Left: 12, Right: 12, Bottom: 8}}, Children: []core.Node{search(say("Search"))}},
		}
	})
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
			core.Text{ContentFunc: func() string {
				if s.section.Get() == sectionReminders && !note().Reminder.IsZero() {
					return s.prefs.Get().moment(reminderTime(note().Reminder, s.clock()), s.clock())
				}
				return s.prefs.Get().when(note().Updated, time.Now())
			}, Style: core.Style{FontSize: 11, LineHeight: 15, FlexShrink: core.NoShrink, Color: core.ColorTextMuted}},
			core.Show{When: func() bool { _, ok := s.swatch(note().Color); return ok }, Then: func(*core.Scope) core.Node { return s.dot(func() string { return note().Color }, 9) }},
			glyph(lucide.Pin(), func() bool { return note().Pinned }),
			glyph(lucide.Star(), func() bool { return note().Starred }),
			glyph(lucide.LockKeyhole(), func() bool { return underLock(note()) && !s.openNow(note()) }),
			glyph(lucide.LockKeyholeOpen(), func() bool { return underLock(note()) && s.openNow(note()) }),
			glyph(lucide.PencilOff(), func() bool { return note().ReadOnly }),
			glyph(lucide.Bell(), func() bool { return !note().Reminder.IsZero() }),
			glyph(lucide.Hourglass(), func() bool { return !note().Expires.IsZero() }),
			core.Text{ContentFunc: func() string {
				var b strings.Builder
				for _, t := range note().Tags {
					b.WriteString("#" + t + " ")
				}
				return strings.TrimSpace(b.String())
			}, MaxLines: 1, Style: core.Style{FontSize: 11, LineHeight: 15, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Color: core.ColorAccent}},
		}},
	}}
	// The menu is about all selected notes when this is one of them.
	ids, opened := s.held(cx, func() []string {
		if all := s.chosen(); slices.Contains(all, id()) {
			return all
		}
		return []string{id()}
	})
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
		core.Show{When: func() bool { return at().group != "" }, Then: func(*core.Scope) core.Node {
			return core.Text{ContentFunc: func() string { return at().group }, Style: core.Style{FontSize: 12, LineHeight: 16, FontWeight: core.FontWeightSemibold, Padding: core.Edges{Top: 10, Bottom: 4, Left: 14}, Color: core.ColorAccent}}
		}},
		ui.ContextMenu{Trigger: body, OnOpenChange: opened, Children: solid([]core.Node{s.noteMenu(cx, ids)})},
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
				ui.IconButton{Icon: lucide.X, Label: say("Close tab"), Size: 20, IconSize: 12, TestID: "close-tab", OnPress: func() { s.closeTab(id) }},
			}}
	}
	return core.View{Role: core.RoleTabList, Label: say("Open notes"), Style: core.Style{Direction: core.Row, Height: core.Pt(barHeight), FlexShrink: core.NoShrink, Borders: core.Edges{Bottom: 1}, Overflow: core.Hidden}, StyleFunc: func() core.Style {
		return core.Style{Background: colors.Surface(), BorderColor: colors.Line()}
	}, Children: []core.Node{
		core.Each(s.tabs.Get, func(id string) string { return id }, func(cx *core.Scope, id func() string, _ func() int) core.Node { return tab(cx, id()) }),
	}}
}

func (s *state) nothingOpen(cx *core.Scope) core.Node {
	return core.View{Style: fill.Merge(core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 14}), Children: []core.Node{
		core.Icon{SVG: lucide.LockKeyhole(), Style: core.Style{Width: core.Pt(44), Height: core.Pt(44), Color: ui.ColorFaint}},
		core.Text{Content: say("Select a note, or start a new one."), Style: ui.TypeBody.Merge(core.Style{Color: core.ColorTextMuted})},
		ui.Button{Text: say("New note"), Icon: lucide.Plus, OnPress: s.newNote},
		core.Show{When: func() bool { return s.saveErr.Get() != "" }, Then: func(*core.Scope) core.Node {
			return core.Text{TestID: "save-error", ContentFunc: func() string { return sayf("Not saved. %s", s.saveErr.Get()) }, Style: ui.TypeBody.Merge(core.Style{Color: core.ColorDanger})}
		}},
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
				return sayf("Delete %d notes forever?", n)
			}
			return say("Delete this note forever?")
		},
		Description: say("This removes it from all your devices and cannot be undone."),
		Actions: []ui.AlertAction{
			{Text: say("Cancel"), Variant: ui.ButtonSecondary, Role: core.AlertCancel},
			{Text: say("Delete forever"), Variant: ui.ButtonDanger, Role: core.AlertDestructive, TestID: "confirm-delete", OnPress: func() { s.deleteForever(s.erasing.GetUntracked()...) }},
		}}
}
