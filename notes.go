package main

import (
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	uirich "github.com/nsgo-dev/nsgo/ui/richeditor"

	"sealnote.local/desktop/internal/vault"
)

// heading is what the list calls a note: its title, else its first line.
func heading(n vault.Note) string {
	if t := strings.TrimSpace(n.Title); t != "" {
		return t
	}
	if line, _, _ := strings.Cut(strings.TrimSpace(n.Text), "\n"); line != "" {
		return line
	}
	return "Untitled note"
}

// summary is the line under it: when the note changed, and its first words.
func summary(n vault.Note, now time.Time) string {
	at := n.Updated.Local()
	day := at.Format("2 Jan 2006")
	if now.Format(time.DateOnly) == at.Format(time.DateOnly) {
		day = at.Format("15:04")
	}
	text := []rune(n.Text)
	if len(text) > 120 {
		text = text[:120]
	}
	return strings.TrimSpace(day + "  " + strings.Join(strings.Fields(string(text)), " "))
}

func (s *state) notesScreen(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{FlexGrow: 1, Direction: core.Row, MinHeight: core.Pt(0)}, Children: []core.Node{
		core.View{Style: core.Style{Width: core.Pt(290), FlexShrink: core.NoShrink, MinHeight: core.Pt(0), Borders: core.Edges{Right: 1}}, StyleFunc: func() core.Style {
			return core.Style{BorderColor: colors.Line(), Background: colors.Surface()}
		}, Children: []core.Node{s.sidebar(cx)}},
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), MinHeight: core.Pt(0)}, Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				s.opened.Get()
				if s.draft == nil {
					return s.nothingOpen(cx)
				}
				return s.editor(cx, s.draft)
			}),
		}},
		s.panels(cx),
	}}
}

func (s *state) sidebar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	at := func(i int) vault.Note {
		if list := s.notes.Get(); i < len(list) {
			return list[i]
		}
		return vault.Note{}
	}
	return core.View{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.All(12)}, Children: []core.Node{
			ui.Input{Label: "Search notes", Placeholder: "Search", TestID: "search", Value: s.query.Get, OnChange: s.search, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)}},
			ui.IconButton{Icon: lucide.SquarePen, Label: "New note", Shortcut: "mod+n", TestID: "new", OnPress: s.newNote},
		}},
		ui.List{Label: "Notes", TestID: "notes", Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}, ListStyle: core.Style{Padding: core.Symmetric(0, 8)},
			Count: func() int { return len(s.notes.Get()) }, EstimatedSize: 52, Gap: 2,
			Key:       func(i int) any { return at(i).ID },
			RowLabel:  func(i int) string { return heading(at(i)) },
			Selection: s.selected,
			OnSelectionChange: func(sel *ui.Selection) {
				if keys := sel.Keys(); len(keys) == 1 {
					s.openNote(keys[0].(string))
				}
			},
			Row: func(cx *core.Scope, row core.ListRow) core.Node {
				note := func() vault.Note { return at(row.Index()) }
				return ui.ListRow{TitleFunc: func() string { return heading(note()) }, SubtitleFunc: func() string { return summary(note(), time.Now()) }}
			},
			Empty: core.Text{Style: ui.TypeBody.Merge(core.Style{Padding: core.All(16)}), StyleFunc: ui.Colored(colors.Muted), ContentFunc: func() string {
				if s.query.Get() != "" {
					return "No notes match."
				}
				return "No notes yet. Press New note to write one."
			}},
		},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Padding: core.Symmetric(8, 12), Borders: core.Edges{Top: 1}}, StyleFunc: func() core.Style {
			return core.Style{BorderColor: colors.Line()}
		}, Children: []core.Node{
			core.Text{TestID: "status", ContentFunc: s.status.Get, MaxLines: 2, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)}), StyleFunc: ui.Colored(colors.Muted)},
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
			ui.IconButton{Icon: lucide.KeyRound, Label: "Change password", TestID: "change-password", OnPress: func() { s.openPanel(panelPassword) }},
			ui.IconButton{Icon: lucide.Lock, Label: "Lock", Shortcut: "mod+l", TestID: "lock", OnPress: s.lock},
		}},
	}}
}

func (s *state) nothingOpen(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 12}, Children: []core.Node{
		core.Text{Content: "Select a note, or start a new one.", Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)},
		ui.Button{Text: "New note", Icon: lucide.SquarePen, Variant: ui.ButtonSecondary, OnPress: s.newNote},
	}}
}

// openLink opens web and mail links only: a note may come from elsewhere, and other schemes can start programs.
func openLink(cx *core.Scope, href string) {
	low := strings.ToLower(href)
	for _, scheme := range []string{"https://", "http://", "mailto:"} {
		if strings.HasPrefix(low, scheme) {
			cx.OpenURL(href, nil)
			return
		}
	}
}

// remoteImage stands in for a picture on the web, which showing would tell its server that the note was read.
func remoteImage(cx *core.Scope, p richeditor.NodeProps) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Text{Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted), ContentFunc: func() string {
		if alt := p.Node().AttrStr("alt"); alt != "" {
			return "[Image not loaded: " + alt + "]"
		}
		return "[Image not loaded]"
	}}
}

func (s *state) editor(cx *core.Scope, d *draft) core.Node {
	colors := ui.ColorsOf(cx)
	exts := append(richeditor.StarterKit(richeditor.StarterOptions{Link: richeditor.LinkOptions{Open: func(href string) { openLink(cx, href) }}}),
		richeditor.TableKit(richeditor.TableOptions{}))
	session, err := richeditor.NewSession(richeditor.SessionConfig{Extensions: exts, JSON: d.note.Doc})
	if err != nil {
		// Showing an empty editor would invite writing over the note.
		return core.View{Style: core.Style{Padding: core.All(24)}, Children: []core.Node{
			core.Text{Content: "This note cannot be shown. A newer version of Sealnote may have written it.", Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Danger)}}}
	}
	d.session = session
	title := core.NewSignal(cx, d.note.Title)
	rev := core.NewSignal(cx, 0)
	cx.Cleanup(session.Subscribe(func(*richeditor.State, []*richeditor.Transaction) { rev.Update(func(n int) int { return n + 1 }) }))

	button := func(icon func() *core.SVG, label, command string, args richeditor.Attrs, mark string) core.Node {
		b := ui.IconButton{Icon: icon, Label: label, Size: 28, TestID: "cmd-" + command,
			Disabled: func() bool { rev.Get(); return !session.CanNamed(command, args) },
			OnPress: func() {
				session.RunNamed(command, args)
				session.Focus()
			}}
		if mark != "" {
			b.Selected = func() bool { rev.Get(); return session.IsActive(mark, args) }
		}
		return b
	}
	bar := ui.Toolbar{Label: "Formatting", Children: []core.Node{
		button(lucide.Bold, "Bold", "toggleBold", nil, "bold"),
		button(lucide.Italic, "Italic", "toggleItalic", nil, "italic"),
		button(lucide.Strikethrough, "Strikethrough", "toggleStrike", nil, "strike"),
		button(lucide.Code, "Code", "toggleCode", nil, "code"),
		button(lucide.Heading1, "Heading 1", "toggleHeading", richeditor.Attrs{"level": 1}, "heading"),
		button(lucide.Heading2, "Heading 2", "toggleHeading", richeditor.Attrs{"level": 2}, "heading"),
		button(lucide.List, "Bulleted list", "toggleBulletList", nil, "bulletList"),
		button(lucide.ListOrdered, "Numbered list", "toggleOrderedList", nil, "orderedList"),
		button(lucide.ListChecks, "Checklist", "toggleTaskList", nil, "taskList"),
		button(lucide.TextQuote, "Quote", "toggleBlockquote", nil, "blockquote"),
		button(lucide.Table, "Table", "insertTable", richeditor.Attrs{"rows": 3, "cols": 3, "withHeaderRow": true}, ""),
		button(lucide.Undo2, "Undo", "undo", nil, ""),
		button(lucide.Redo2, "Redo", "redo", nil, ""),
	}}

	confirming := core.NewSignal(cx, false)
	return core.View{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Padding: core.Edges{Top: 12, Left: 16, Right: 16, Bottom: 8}, Gap: 8}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			ui.Input{Label: "Title", Placeholder: "Title", TestID: "title", Value: title.Get, AutoFocus: !d.kept,
				Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), Height: core.Pt(38), FontSize: 18, FontWeight: core.FontWeightSemibold},
				OnChange: func(t string) {
					title.Set(t)
					d.note.Title = t
					s.changed()
				},
				OnSubmit: func(string) { session.Focus() }},
			ui.IconButton{Icon: lucide.Trash, Label: "Delete note", TestID: "delete", OnPress: func() { confirming.Set(true) }},
		}},
		bar,
		uirich.View{Editor: session, TestID: "editor", Label: "Note", Placeholder: "Write something…",
			NodeViews: map[string]richeditor.NodeView{"image": remoteImage, "inlineImage": remoteImage},
			OnChange:  func(int) { s.changed() },
			Style:     core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)}},
		core.Show{When: func() bool { return s.saveErr.Get() != "" }, Then: func(*core.Scope) core.Node {
			return core.Text{TestID: "save-error", ContentFunc: func() string { return "Not saved. " + s.saveErr.Get() }, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Danger)}
		}},
		ui.AlertDialog{Open: confirming.Get, OnOpenChange: func(open bool, _ base.Reason) { confirming.Set(open) },
			Title: "Delete this note?", Description: "It is removed from all your devices. This cannot be undone.",
			Actions: []ui.AlertAction{
				{Text: "Cancel", Variant: ui.ButtonSecondary, Role: core.AlertCancel},
				{Text: "Delete", Variant: ui.ButtonDanger, Role: core.AlertDestructive, TestID: "confirm-delete", OnPress: s.deleteNote},
			}},
	}}
}
