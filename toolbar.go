package main

import (
	"slices"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	uirich "github.com/nsgo-dev/nsgo/ui/richeditor"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
)

// blockLook is how the toolbar shows a kind of block.
type blockLook struct {
	name, shortcut string
	icon           func() *core.SVG
}

var blockLooks = map[notedoc.Block]blockLook{
	notedoc.Paragraph:    {later("Paragraph"), "mod+alt+0", lucide.Pilcrow},
	notedoc.Heading1:     {later("Heading 1"), "mod+alt+1", lucide.Heading1},
	notedoc.Heading2:     {later("Heading 2"), "mod+alt+2", lucide.Heading2},
	notedoc.Heading3:     {later("Heading 3"), "mod+alt+3", lucide.Heading3},
	notedoc.Heading4:     {later("Heading 4"), "mod+alt+4", lucide.Heading4},
	notedoc.Heading5:     {later("Heading 5"), "mod+alt+5", lucide.Heading5},
	notedoc.Heading6:     {later("Heading 6"), "mod+alt+6", lucide.Heading6},
	notedoc.BulletList:   {later("Bulleted list"), "mod+shift+8", lucide.List},
	notedoc.OrderedList:  {later("Numbered list"), "mod+shift+7", lucide.ListOrdered},
	notedoc.TaskList:     {later("Checklist"), "mod+shift+9", lucide.ListChecks},
	notedoc.Quote:        {later("Quote"), "mod+shift+b", lucide.TextQuote},
	notedoc.CodeBlock:    {later("Code block"), "mod+alt+c", lucide.SquareCode},
	notedoc.Attachment:   {name: later("Attachment")},
	notedoc.Divider:      {name: later("Divider")},
	notedoc.Summary:      {name: later("Section title")},
	notedoc.FormulaBlock: {name: later("Formula")},
	notedoc.Embed:        {name: later("Web page")},
}

// blockGroups are the kinds to turn a block into. The two smallest headings are only typed.
var blockGroups = [][]notedoc.Block{
	{notedoc.Paragraph, notedoc.Heading1, notedoc.Heading2, notedoc.Heading3, notedoc.Heading4},
	{notedoc.BulletList, notedoc.OrderedList, notedoc.TaskList},
	{notedoc.Quote, notedoc.CodeBlock},
}

// tool is a command that has a button while there is room for one, and is in the menu of more formatting otherwise.
type tool struct {
	label, shortcut, id string
	icon                func() *core.SVG
	run                 richeditor.Command
	mark                string
	active              func(*richeditor.Session) bool
	// choices, in place of run, are what a menu of it holds.
	choices []core.Node
	// keep says how long the button stays as the window narrows: 0 is the first to go.
	keep int
	// button is its ID among toolChoices.
	button string
}

const (
	alwaysKept = 9
	toolSide   = 28
	toolGap    = 2
	blockWidth = 128
	// toolbarRest is what the toolbar needs beside the tools: the block menu, the menus to insert and for more, and two lines between groups.
	toolbarRest = blockWidth + 2*toolSide + 2*9 + 6*toolGap
)

// formatting is the toolbar over a note, on one line at any width.
func (s *state) formatting(cx *core.Scope, session *richeditor.Session, rev *core.Signal[int]) core.Node {
	named := func(command string, args richeditor.Attrs) richeditor.Command {
		return func(st *richeditor.State, dispatch func(*richeditor.Transaction)) bool {
			c := session.Command(command, args)
			return c != nil && c(st, dispatch)
		}
	}
	mark := func(label, name, command, shortcut string, icon func() *core.SVG, keep int) tool {
		return tool{label: label, shortcut: shortcut, id: "cmd-" + command, icon: icon, run: named(command, nil), mark: name, keep: keep, button: name}
	}
	history := []tool{
		{label: say("Undo"), shortcut: "mod+z", id: "cmd-undo", icon: lucide.Undo2, run: richeditor.Undo, button: "undo"},
		{label: say("Redo"), shortcut: "mod+y", id: "cmd-redo", icon: lucide.Redo2, run: richeditor.Redo, button: "redo"},
	}
	marks := []tool{
		mark(say("Bold"), "bold", "toggleBold", "mod+b", lucide.Bold, alwaysKept),
		mark(say("Italic"), "italic", "toggleItalic", "mod+i", lucide.Italic, 8), // goes only in a table, in the smallest window
		mark(say("Underline"), "underline", "toggleUnderline", "mod+u", lucide.Underline, 2),
		mark(say("Strikethrough"), "strike", "toggleStrike", "mod+shift+s", lucide.Strikethrough, 1),
		mark(say("Inline code"), "code", "toggleCode", "mod+e", lucide.Code, 4),
		mark(say("Highlight"), "highlight", "toggleHighlight", "mod+shift+h", lucide.Highlighter, 3),
		{label: say("Link"), shortcut: "mod+k", id: "cmd-link", icon: lucide.Link, keep: 5, mark: "link", button: "link", run: func(st *richeditor.State, dispatch func(*richeditor.Transaction)) bool {
			if !notedoc.CanLink(st) {
				return false
			}
			if dispatch != nil {
				s.editLink(session)
			}
			return true
		}},
	}
	// run leaves the keyboard with the note, once the menu that asked is gone.
	run := func(c richeditor.Command) {
		session.Run(c)
		s.app.Post(session.Focus)
	}
	color := tool{label: say("Text color"), id: "text-color", icon: lucide.Baseline, keep: 3, button: "color", choices: styleItems(session, rev, run, notedoc.Ink)}
	inMenu := slices.Clone(marks) // where the color is with the font and the size
	marks = slices.Insert(marks, len(marks)-1, color)
	// extras are in other menus too, so nothing more is needed where they have no room.
	turns := func(b notedoc.Block) tool {
		look := blockLooks[b]
		return tool{label: look.name, shortcut: look.shortcut, id: "tool-" + string(b), icon: look.icon, keep: 6, button: string(b), run: notedoc.Turn(b),
			active: func(session *richeditor.Session) bool { return notedoc.Current(session.State()) == b }}
	}
	extras := []tool{turns(notedoc.BulletList), turns(notedoc.OrderedList), turns(notedoc.TaskList), turns(notedoc.Quote), turns(notedoc.CodeBlock),
		{label: say("Attachment…"), id: "tool-attach", icon: lucide.Paperclip, keep: 6, button: "attach", run: func(_ *richeditor.State, dispatch func(*richeditor.Transaction)) bool {
			if dispatch != nil {
				s.chooseFiles()
			}
			return !s.attaching.Get()
		}},
		{label: say("Table"), id: "tool-table", icon: lucide.Table, keep: 6, button: "table", run: notedoc.InsertTable},
		{label: say("Clear formatting"), shortcut: `mod+\`, id: "tool-clear", icon: lucide.RemoveFormatting, keep: 6, button: "clear", run: notedoc.ClearFormatting},
	}
	all := append(append(append([]tool{}, history...), marks...), extras...)
	chosen := core.NewMemo(cx, func() string { return s.prefs.Get().Tools })
	wanted := func(t tool) bool { return prefs{Tools: chosen.Get()}.hasTool(t.button) }
	any := func(tools []tool) bool { return slices.ContainsFunc(tools, wanted) }
	inTable := core.NewMemo(cx, func() bool { rev.Get(); return session.IsActive("table", nil) })
	// from is the first keep that has a button.
	from := core.NewMemo(cx, func() int {
		room := s.toolRoom.Get() - toolbarRest
		if inTable.Get() {
			room -= toolSide + toolGap
		}
		for keep := range alwaysKept {
			need := core.Points(0)
			for _, t := range all {
				if t.keep >= keep && wanted(t) {
					need += toolSide + toolGap
				}
			}
			if keep == 0 && any(history) {
				need += 9 + toolGap // the line after undo and redo
			}
			if keep <= 6 && any(extras) {
				need += 9 + toolGap // the line before them
			}
			if need <= room {
				return keep
			}
		}
		return alwaysKept
	})
	shown := func(t tool) func() bool { return func() bool { return t.keep >= from.Get() && wanted(t) } }
	some := func(tools []tool) func() bool {
		return func() bool { return slices.ContainsFunc(tools, func(t tool) bool { return shown(t)() }) }
	}
	hidden := func(tools []tool) func() bool {
		return func() bool { return slices.ContainsFunc(tools, func(t tool) bool { return !shown(t)() }) }
	}
	// closed gives the keyboard back to the note when Escape closes a menu. On Windows it would be nowhere.
	closed := func(open bool, why base.Reason) {
		if !open && why == base.ReasonCancel {
			s.app.Post(session.Focus)
		}
	}
	menu := func(id, label string, icon func() *core.SVG, items ...core.Node) core.Node {
		return ui.Menu{TestID: id, OnOpenChange: closed, Trigger: ui.Button{Icon: icon, Label: label, Variant: ui.ButtonGhost, Side: toolSide, IconSize: 16}, Children: solid(items)}
	}
	button := func(t tool) core.Node {
		return core.Show{When: shown(t), Then: func(*core.Scope) core.Node {
			if t.choices != nil {
				return menu(t.id, t.label, t.icon, t.choices...)
			}
			return uirich.ToolbarButton{Run: t.run, Active: t.mark, ActiveFunc: t.active, Icon: t.icon, Label: t.label, Shortcut: t.shortcut, TestID: t.id, Style: core.Style{Width: core.Pt(toolSide), Height: core.Pt(toolSide)}}
		}}
	}
	buttons := func(tools []tool) (out []core.Node) {
		for _, t := range tools {
			out = append(out, button(t))
		}
		return out
	}
	item := func(t tool) ui.MenuItem {
		it := ui.MenuItem{Text: t.label, Icon: t.icon, Shortcut: t.shortcut, TestID: t.id,
			Disabled: func() bool { rev.Get(); return !session.Can(t.run) }, OnSelect: func() { run(t.run) }}
		if t.mark != "" {
			it.Checked = func() bool { rev.Get(); return session.IsActive(t.mark, nil) }
		}
		if t.active != nil {
			it.Checked = func() bool { rev.Get(); return t.active(session) }
		}
		return it
	}
	collapsed := func(tools []tool) (out []core.Node) {
		for _, t := range tools {
			out = append(out, core.Show{When: func() bool { return !shown(t)() }, Then: func(*core.Scope) core.Node {
				if t.choices != nil {
					return ui.Submenu{Text: t.label, Key: t.id, Back: say("Back"), Icon: t.icon, TestID: t.id, Children: solid(t.choices)}
				}
				return item(t)
			}})
		}
		return out
	}

	insert := menu("insert-menu", say("Insert"), lucide.Plus,
		ui.MenuItem{Text: say("Attachment…"), Icon: lucide.Paperclip, TestID: "attach", Disabled: s.attaching.Get, OnSelect: s.chooseFiles},
		ui.MenuSeparator{},
		item(tool{label: say("Formula…"), shortcut: keyFormula, id: "cmd-formula", icon: lucide.Sigma, run: func(st *richeditor.State, dispatch func(*richeditor.Transaction)) bool {
			if !notedoc.CanFormula(st) {
				return false
			}
			if dispatch != nil {
				s.editFormula(session, notedoc.FormulaAt(st))
			}
			return true
		}}),
		item(tool{label: say("Web page or video…"), id: "cmd-card", icon: lucide.Globe, run: func(st *richeditor.State, dispatch func(*richeditor.Transaction)) bool {
			c := notedoc.CardAt(st)
			if !notedoc.SetCard(notedoc.Card{}, "example.com", "")(st, nil) {
				return false
			}
			if dispatch != nil {
				s.editCard(session, c)
			}
			return true
		}}),
		item(tool{label: say("Table"), id: "cmd-table", icon: lucide.Table, run: notedoc.InsertTable}),
		item(tool{label: say("Divider"), id: "cmd-divider", icon: lucide.Minus, run: notedoc.InsertDivider}),
		item(tool{label: say("Collapsible section"), id: "cmd-details", icon: lucide.ListCollapse, run: notedoc.InsertDetails}),
	)
	align := func(label, to, shortcut string, icon func() *core.SVG) core.Node {
		return item(tool{label: label, id: "cmd-align-" + to, icon: icon, shortcut: shortcut, run: named("setTextAlign", richeditor.Attrs{"alignment": to}), active: func(session *richeditor.Session) bool {
			at := session.State().Selection.FromPos().Parent().AttrStr("textAlign")
			return at == to || at == "" && to == "left"
		}})
	}
	more := append(collapsed(history),
		core.Show{When: hidden(history), Then: func(*core.Scope) core.Node { return ui.MenuSeparator{} }})
	more = append(more, collapsed(inMenu)...)
	more = append(more, core.Show{When: hidden(inMenu), Then: func(*core.Scope) core.Node { return ui.MenuSeparator{} }})
	more = append(more, collapsed([]tool{color})...)
	more = append(more,
		ui.Submenu{Text: say("Font"), Key: "font", Back: say("Back"), Icon: lucide.Type, TestID: "text-font", Children: solid(styleItems(session, rev, run, notedoc.Font))},
		ui.Submenu{Text: say("Size"), Key: "size", Back: say("Back"), Icon: lucide.AArrowUp, TestID: "text-size", Children: solid(styleItems(session, rev, run, notedoc.Size))},
		ui.MenuSeparator{},
		align(say("Align left"), "left", "mod+shift+l", lucide.TextAlignStart),
		align(say("Center"), "center", "mod+shift+e", lucide.TextAlignCenter),
		align(say("Align right"), "right", "mod+shift+r", lucide.TextAlignEnd),
		ui.MenuSeparator{},
		item(mark(say("Superscript"), "superscript", "toggleSuperscript", "mod+.", lucide.Superscript, 0)),
		item(mark(say("Subscript"), "subscript", "toggleSubscript", "mod+,", lucide.Subscript, 0)),
		ui.MenuSeparator{},
		item(tool{label: say("Clear formatting"), id: "cmd-clear", icon: lucide.RemoveFormatting, shortcut: `mod+\`, run: notedoc.ClearFormatting}),
		core.Show{When: func() bool { rev.Get(); return notedoc.InDetails(session.State()) }, Then: func(*core.Scope) core.Node {
			return item(tool{label: say("Remove section, keep its text"), id: "cmd-remove-details", icon: lucide.ListCollapse, run: notedoc.RemoveDetails})
		}},
	)
	cells := func(label, command string, icon func() *core.SVG) core.Node {
		return item(tool{label: label, id: "cmd-" + command, icon: icon, run: named(command, nil)})
	}
	table := func(*core.Scope) core.Node {
		remove := item(tool{label: say("Delete table"), id: "cmd-deleteTable", icon: lucide.Trash, run: named("deleteTable", nil)})
		remove.Variant = ui.MenuItemDanger
		return menu("table-menu", say("Table"), lucide.TableProperties,
			cells(say("Insert row above"), "addRowBefore", lucide.BetweenHorizontalStart),
			cells(say("Insert row below"), "addRowAfter", lucide.BetweenHorizontalEnd),
			cells(say("Delete row"), "deleteRow", lucide.Rows3),
			ui.MenuSeparator{},
			cells(say("Insert column before"), "addColumnBefore", lucide.BetweenVerticalStart),
			cells(say("Insert column after"), "addColumnAfter", lucide.BetweenVerticalEnd),
			cells(say("Delete column"), "deleteColumn", lucide.Columns3),
			ui.MenuSeparator{},
			cells(say("Header row"), "toggleHeaderRow", lucide.PanelTop),
			cells(say("Header column"), "toggleHeaderColumn", lucide.PanelLeft),
			cells(say("Merge cells"), "mergeCells", lucide.TableCellsMerge),
			cells(say("Split cell"), "splitCell", lucide.TableCellsSplit),
			ui.MenuSeparator{},
			remove)
	}

	tools := []core.Node{
		core.Show{When: some(history), Then: func(*core.Scope) core.Node { return ui.ToolbarGroup{Label: say("History"), Children: buttons(history)} }},
		core.Show{When: some(history), Then: func(*core.Scope) core.Node { return ui.ToolbarSeparator{} }},
		s.blockMenu(cx, session, rev, run, closed),
		ui.ToolbarSeparator{},
		core.Show{When: some(marks), Then: func(*core.Scope) core.Node { return ui.ToolbarGroup{Label: say("Text"), Children: buttons(marks)} }},
		core.Show{When: some(marks), Then: func(*core.Scope) core.Node { return ui.ToolbarSeparator{} }},
		core.Show{When: some(extras), Then: func(*core.Scope) core.Node { return ui.ToolbarGroup{Label: say("Blocks"), Children: buttons(extras)} }},
		core.Show{When: some(extras), Then: func(*core.Scope) core.Node { return ui.ToolbarSeparator{} }},
		ui.ToolbarGroup{Label: say("Insert and more"), Children: []core.Node{insert, core.Show{When: inTable.Get, Then: table}, menu("more-menu", say("More formatting"), lucide.ALargeSmall, more...)}},
	}
	// The room does not depend on what is in it, so what is shown never changes the room.
	return core.View{Style: core.Style{Direction: core.Row, FlexGrow: 1, FlexShrink: core.Shrink(1), FlexBasis: core.Pt(0), MinWidth: core.Pt(0)}, OnLayout: func(b core.Bounds) { s.toolRoom.Set(b.Size.Width) }, Children: []core.Node{
		uirich.Toolbar{Editor: session, Label: say("Formatting"), TestID: "toolbar", Style: core.Style{Background: core.Transparent, Padding: core.All(core.Zero), FlexShrink: core.NoShrink}, Children: tools},
	}}
}

// styleNames are what the menus call the looks of text.
var styleNames = map[string]string{"sans": later("Sans-serif"), "serif": later("Serif"), "mono": later("Monospace"), "small": later("Small"), "large": later("Large"), "larger": later("Larger"), "huge": later("Huge")}

// styleItems are the looks of a family to choose from, after the usual one.
func styleItems(session *richeditor.Session, rev *core.Signal[int], run func(richeditor.Command), f notedoc.Family) (out []core.Node) {
	for _, name := range append([]string{""}, notedoc.Styles[f]...) {
		set := notedoc.SetStyle(f, name)
		it := ui.MenuItem{Text: say(styleNames[name]), TestID: "text-" + notedoc.MarkName(f, name), OnSelect: func() { run(set) },
			Checked:  func() bool { rev.Get(); return notedoc.StyleOf(session.State(), f) == name },
			Disabled: func() bool { rev.Get(); return !session.Can(set) }}
		if name == "" {
			it.Text = say("Default")
		}
		if f == notedoc.Ink {
			color := core.ColorText
			if name != "" {
				it.Text = colorName(name)
				color = core.ThemeColor(notedoc.MarkName(f, name))
			}
			it.Leading = core.View{Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), CornerRadius: 6, FlexShrink: core.NoShrink, Background: color}}
		}
		out = append(out, it)
	}
	return out
}

// blockMenu says what the block the caret is in is, and turns it into something else.
func (s *state) blockMenu(cx *core.Scope, session *richeditor.Session, rev *core.Signal[int], run func(richeditor.Command), closed func(bool, base.Reason)) core.Node {
	current := core.NewMemo(cx, func() notedoc.Block { rev.Get(); return notedoc.Current(session.State()) })
	name := func() string { return say(blockLooks[current.Get()].name) }
	var items []core.Node
	for i, group := range blockGroups {
		if i > 0 {
			items = append(items, ui.MenuSeparator{})
		}
		for _, b := range group {
			look := blockLooks[b]
			turn := notedoc.Turn(b)
			items = append(items, ui.MenuItem{Text: say(look.name), Icon: look.icon, Shortcut: look.shortcut, TestID: "turn-" + string(b),
				Checked:  func() bool { return current.Get() == b },
				Disabled: func() bool { rev.Get(); return current.Get() != b && !session.Can(turn) },
				OnSelect: func() { run(turn) }})
		}
	}
	return ui.Menu{TestID: "block-menu", OnOpenChange: closed, LabelFunc: func() string { return sayf("Block type: %s", name()) }, Children: solid(items),
		Trigger: ui.Button{Variant: ui.ButtonGhost, Style: core.Style{Width: core.Pt(blockWidth), Height: core.Pt(toolSide)}},
		Face: core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, Width: core.Pct(100), Height: core.Pct(100), Padding: core.Symmetric(0, 8)}, Children: []core.Node{
			core.Text{ContentFunc: name, TestID: "block-type", MaxLines: 1, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})},
			core.Icon{SVG: lucide.ChevronDown(), Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), FlexShrink: core.NoShrink, Color: core.ColorTextMuted}},
		}}}
}
