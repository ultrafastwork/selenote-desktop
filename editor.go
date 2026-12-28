package main

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	uirich "github.com/nsgo-dev/nsgo/ui/richeditor"

	"sealnote.local/desktop/internal/vault"
)

const (
	// pageWidth keeps lines short enough to read in a wide window.
	pageWidth = 760
	pageInset = 28
)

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

func extensions(cx *core.Scope) []richeditor.Extension {
	return append(richeditor.StarterKit(richeditor.StarterOptions{Link: richeditor.LinkOptions{Open: func(href string) { openLink(cx, href) }}}),
		richeditor.TableKit(richeditor.TableOptions{}))
}

func (s *state) editor(cx *core.Scope, d *draft) core.Node {
	colors := ui.ColorsOf(cx)
	trashed := !d.note.Trashed.IsZero()
	session, err := richeditor.NewSession(richeditor.SessionConfig{Extensions: extensions(cx), JSON: d.note.Doc, ReadOnly: trashed})
	if err != nil {
		// Showing an empty editor would invite writing over the note.
		return core.View{Style: core.Style{Padding: core.All(24)}, Children: []core.Node{
			core.Text{Content: "This note cannot be shown. A newer version of Sealnote may have written it.", Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Danger)}}}
	}
	d.session = session
	title := core.NewSignal(cx, d.note.Title)
	rev := core.NewSignal(cx, 0)
	cx.Cleanup(session.Subscribe(func(*richeditor.State, []*richeditor.Transaction) { rev.Update(func(n int) int { return n + 1 }) }))

	// page centers what it holds over the text.
	page := func(style core.Style, children ...core.Node) core.Node {
		return core.View{Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(pageWidth), AlignSelf: core.AlignCenter, Padding: core.Symmetric(0, pageInset), FlexShrink: core.NoShrink}.Merge(style), Children: children}
	}
	bar := func(border core.Edges, children ...core.Node) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, FlexShrink: core.NoShrink, Borders: border, Padding: core.Symmetric(4, 10)}, StyleFunc: func() core.Style {
			return core.Style{BorderColor: colors.Line()}
		}, Children: children}
	}
	top := bar(core.Edges{Bottom: 1}, s.formatting(session, rev), core.View{Style: core.Style{FlexGrow: 1}}, s.actions(d))
	if trashed {
		top = bar(core.Edges{Bottom: 1},
			core.Text{Content: "This note is in the trash.", Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, Padding: core.Symmetric(0, 6)}), StyleFunc: ui.Colored(colors.Muted)},
			ui.Button{Text: "Restore", Icon: lucide.RotateCcw, TestID: "restore", Variant: ui.ButtonSecondary, OnPress: func() { s.restore(d.note.ID) }},
			ui.Button{Text: "Delete forever", TestID: "delete-forever", Variant: ui.ButtonDanger, OnPress: func() { s.erasing.Set([]string{d.note.ID}) }})
	}
	plain := core.Style{Background: core.Transparent, BorderColor: core.Transparent, Padding: core.All(core.Zero)}

	return core.View{Style: fill, Children: []core.Node{
		top,
		page(core.Style{Padding: core.Edges{Top: 26, Left: pageInset, Right: pageInset}, Gap: 6},
			core.Show{When: func() bool { return s.notebooksOf(d) != "" }, Then: func(*core.Scope) core.Node {
				return core.Text{TestID: "notebooks-of", MaxLines: 1, ContentFunc: func() string { return s.notebooksOf(d) }, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}
			}},
			ui.Input{Label: "Title", Placeholder: "Note title", TestID: "title", Value: title.Get, AutoFocus: !d.kept, Readonly: trashed,
				Style: plain.Merge(core.Style{Height: core.Pt(42), FontSize: 28, FontWeight: core.FontWeightSemibold}),
				OnChange: func(t string) {
					title.Set(t)
					d.note.Title = t
					s.changed()
				},
				OnSubmit: func(string) { session.Focus() }},
			core.Show{When: func() bool { return !trashed }, Then: func(*core.Scope) core.Node {
				return ui.TagInput{Label: "Tags", TestID: "tags", Placeholder: "Add a tag",
					Tags:        func() []string { s.marks.Get(); return d.note.Tags },
					OnChange:    func(tags []string) { s.mark(d.note.ID, func(n *vault.Note) { n.Tags = cleanTags(tags) }) },
					RemoveLabel: func(tag string) string { return "Remove tag " + tag },
					Style:       plain}
			}},
		),
		core.View{Style: fill, OnFileDrop: s.dropFiles, Children: []core.Node{uirich.View{Editor: session, TestID: "editor", Label: "Note", Placeholder: "Start writing…",
			NodeViews: s.nodeViews(),
			OnChange:  func(int) { s.changed() },
			Styles:    richeditor.Styles{Content: core.Style{FontSize: 15, LineHeight: 25, Gap: 10, Width: core.Pct(100), MaxWidth: core.Pt(pageWidth), AlignSelf: core.AlignCenter, Padding: core.Edges{Top: 10, Bottom: 48, Left: pageInset, Right: pageInset}}},
			Style:     fill}}},
		core.Show{When: func() bool { return s.notice.Get() != "" }, Then: func(*core.Scope) core.Node {
			return bar(core.Edges{Top: 1}, core.Text{TestID: "notice", ContentFunc: s.notice.Get, Style: ui.TypeBody.Merge(core.Style{FlexShrink: core.Shrink(1)}), StyleFunc: ui.Colored(colors.Danger)})
		}},
		core.Show{When: func() bool { return s.saveErr.Get() != "" }, Then: func(*core.Scope) core.Node {
			return bar(core.Edges{Top: 1}, core.Text{TestID: "save-error", ContentFunc: func() string { return "Not saved. " + s.saveErr.Get() }, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Danger)})
		}},
		bar(core.Edges{Top: 1},
			core.Text{TestID: "words", Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1, Padding: core.Symmetric(0, 6)}), StyleFunc: ui.Colored(colors.Muted), ContentFunc: func() string {
				rev.Get()
				n := len(strings.Fields(session.Text()))
				if n == 1 {
					return "1 word"
				}
				return fmt.Sprintf("%d words", n)
			}},
			core.Text{TestID: "saved", Style: ui.TypeCaption.Merge(core.Style{Padding: core.Symmetric(0, 6)}), StyleFunc: ui.Colored(colors.Muted), ContentFunc: func() string {
				s.marks.Get()
				switch {
				case s.attaching.Get():
					return "Attaching…"
				case s.saveErr.Get() != "":
					return "Not saved"
				case s.unsaved.Get():
					return "Saving…"
				case !d.kept:
					return "New note"
				}
				return "Saved, edited " + d.note.Updated.Local().Format("2 Jan 2006 15:04")
			}},
		),
	}}
}

func (s *state) formatting(session *richeditor.Session, rev *core.Signal[int]) core.Node {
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
	return ui.Toolbar{Label: "Formatting", Style: core.Style{Background: core.Transparent, Padding: core.All(core.Zero), FlexShrink: core.Shrink(1), Wrap: core.Wrap}, Children: []core.Node{
		button(lucide.Undo2, "Undo", "undo", nil, ""),
		button(lucide.Redo2, "Redo", "redo", nil, ""),
		button(lucide.Heading1, "Heading 1", "toggleHeading", richeditor.Attrs{"level": 1}, "heading"),
		button(lucide.Heading2, "Heading 2", "toggleHeading", richeditor.Attrs{"level": 2}, "heading"),
		button(lucide.Bold, "Bold", "toggleBold", nil, "bold"),
		button(lucide.Italic, "Italic", "toggleItalic", nil, "italic"),
		button(lucide.Strikethrough, "Strikethrough", "toggleStrike", nil, "strike"),
		button(lucide.Code, "Code", "toggleCode", nil, "code"),
		button(lucide.List, "Bulleted list", "toggleBulletList", nil, "bulletList"),
		button(lucide.ListOrdered, "Numbered list", "toggleOrderedList", nil, "orderedList"),
		button(lucide.ListChecks, "Checklist", "toggleTaskList", nil, "taskList"),
		button(lucide.TextQuote, "Quote", "toggleBlockquote", nil, "blockquote"),
		button(lucide.Table, "Table", "insertTable", richeditor.Attrs{"rows": 3, "cols": 3, "withHeaderRow": true}, ""),
	}}
}

// notebooksOf names the notebooks a note is in.
func (s *state) notebooksOf(d *draft) string {
	s.marks.Get()
	var out []string
	for _, id := range d.note.Notebooks {
		if name := notebookPath(id, s.notebooks.Get()); name != "" {
			out = append(out, name)
		}
	}
	return strings.Join(out, ", ")
}

// actions are the buttons for the open note as a whole.
func (s *state) actions(d *draft) core.Node {
	is := func(f func(vault.Note) bool) func() bool {
		return func() bool { s.marks.Get(); return f(d.note) }
	}
	pinned, starred := is(func(n vault.Note) bool { return n.Pinned }), is(func(n vault.Note) bool { return n.Starred })
	label := func(on func() bool, yes, no string) func() string {
		return func() string {
			if on() {
				return yes
			}
			return no
		}
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 2, FlexShrink: core.NoShrink}, Children: []core.Node{
		ui.IconButton{Icon: lucide.Paperclip, Label: "Attach files", TestID: "attach", Disabled: s.attaching.Get, OnPress: s.chooseFiles},
		ui.IconButton{Icon: lucide.Pin, LabelFunc: label(pinned, "Unpin", "Pin"), Selected: pinned, TestID: "pin", OnPress: func() { s.mark(d.note.ID, togglePin) }},
		ui.IconButton{Icon: lucide.Star, LabelFunc: label(starred, "Remove from favorites", "Add to favorites"), Selected: starred, TestID: "star", OnPress: func() { s.mark(d.note.ID, toggleStar) }},
		ui.Menu{TestID: "note-menu", Align: core.AlignEnd, Trigger: ui.Button{Icon: lucide.Ellipsis, Label: "Notebooks, color and history", Variant: ui.ButtonGhost, Side: 28},
			Children: s.organize(func() string { return d.note.ID }, func() vault.Note { s.marks.Get(); return d.note })},
		ui.IconButton{Icon: lucide.Trash, Label: "Move to trash", TestID: "delete", OnPress: func() {
			if !d.kept && !d.dirty {
				s.dropTab(d.note.ID) // nothing was written
				return
			}
			s.trash(d.note.ID)
		}},
	}}
}
