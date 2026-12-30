package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// coloring is what the dialog for a color does: edit the color id, or make one and give it to notes.
type coloring struct {
	id    string
	notes []string
}

// swatches are the note colors every vault has, by their names in vault.Colors.
var swatches = map[string]core.Color{
	"red": core.RGB(0xf44336), "orange": core.RGB(0xff9800), "yellow": core.RGB(0xf2c200), "green": core.RGB(0x4caf50),
	"blue": core.RGB(0x2196f3), "purple": core.RGB(0x9060d8), "gray": core.RGB(0x9e9e9e),
}

// hexColor is a color as the vault keeps it.
func hexColor(c core.Color) string { return fmt.Sprintf("#%06x", uint32(c)>>8) }

func parseHex(value string) core.Color {
	c, err := core.ParseColor(value)
	if err != nil {
		return swatches["gray"]
	}
	return c
}

func colorByID(id string, own []vault.Color) (vault.Color, bool) {
	i := slices.IndexFunc(own, func(c vault.Color) bool { return c.ID == id })
	if i < 0 {
		return vault.Color{}, false
	}
	return own[i], true
}

// swatch is how a note's color looks. One that was deleted is no color.
func (s *state) swatch(color string) (core.Color, bool) {
	if c, ok := swatches[color]; ok {
		return c, true
	}
	if c, ok := colorByID(color, s.palette.Get()); ok {
		return parseHex(c.Value), true
	}
	return core.Transparent, false
}

// colorLabel names a note's color.
func (s *state) colorLabel(color string) string {
	if _, ok := swatches[color]; ok || color == "" {
		return colorName(color)
	}
	c, _ := colorByID(color, s.palette.Get())
	return c.Name
}

// shownColors are the colors in the sidebar: those a note has, and all of the user's own, which can be changed there.
func (s *state) shownColors() []string {
	var out []string
	c := s.counts.Get()
	for _, color := range vault.Colors {
		if c.colors[color] > 0 {
			out = append(out, color)
		}
	}
	for _, own := range s.palette.Get() {
		out = append(out, own.ID)
	}
	return out
}

// dot shows a note's color. One that hardly differs from a light or a dark page has a ring.
func (s *state) dot(color func() string, size core.Points) core.Node {
	return core.View{Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), CornerRadius: size / 2, FlexShrink: core.NoShrink}, StyleFunc: func() core.Style {
		c, _ := s.swatch(color())
		st := core.Style{Background: c}
		if faint(c) {
			st.BorderWidth, st.BorderColor = 1, ui.Alpha(core.ColorText, 0.45)
		}
		return st
	}}
}

// faint says that a color is nearly white or nearly black.
func faint(c core.Color) bool {
	light := (2126*(uint32(c)>>24) + 7152*(uint32(c)>>16&0xff) + 722*(uint32(c)>>8&0xff)) / 10000
	return light > 215 || light < 50
}

// colorItems are the colors to give to notes.
func (s *state) colorItems(ids func() []string) core.Node {
	item := func(color, id string) core.Node {
		it := ui.MenuItem{Text: s.colorLabel(color), TestID: id, Checked: func() bool {
			return every(s.notesOf(ids()), func(n vault.Note) bool {
				if color == "" {
					_, ok := s.swatch(n.Color)
					return !ok
				}
				return n.Color == color
			})
		}, OnSelect: func() { s.markAll(ids(), func(n *vault.Note) { n.Color = color }) }}
		if color != "" {
			it.Leading = s.dot(func() string { return color }, 12)
		}
		return it
	}
	return core.Dynamic(func(*core.Scope) core.Node {
		out := core.Group{item("", "color-")}
		for _, color := range vault.Colors {
			out = append(out, item(color, "color-"+color))
		}
		own := s.palette.Get()
		if len(own) > 0 {
			out = append(out, ui.MenuSeparator{})
		}
		for _, c := range own {
			out = append(out, item(c.ID, "color-own"))
		}
		return append(out, ui.MenuSeparator{}, ui.MenuItem{Text: say("New color…"), Icon: lucide.Plus, TestID: "new-color", OnSelect: func() { s.openColor(coloring{notes: ids()}) }})
	})
}

func (s *state) openColor(c coloring) {
	s.coloring = c
	s.openPanel(panelColor)
}

// colorMenu is the menu of one of the user's own colors in the sidebar.
func (s *state) colorMenu(id string) []core.Node {
	return []core.Node{
		ui.MenuItem{Text: say("Edit…"), Icon: lucide.Pencil, TestID: "edit-color", OnSelect: func() { s.openColor(coloring{id: id}) }},
		ui.MenuSeparator{},
		ui.MenuItem{Text: say("Delete…"), Icon: lucide.Trash, TestID: "delete-color", Variant: ui.MenuItemDanger, OnSelect: func() { s.askColor(id) }},
	}
}

func (s *state) askColor(id string) {
	c, ok := colorByID(id, s.palette.GetUntracked())
	if !ok {
		return
	}
	s.asking.Set(question{open: true, title: sayf("Delete the color %s?", c.Name), about: say("Notes with this color are left without one. The notes themselves stay."), action: say("Delete"), do: func() {
		s.changePalette(func() error { return s.vault.DeleteColor(id) })
	}})
}

// changePalette runs a change of the user's own colors and shows it.
func (s *state) changePalette(change func() error) {
	if s.vault == nil {
		return
	}
	if err := change(); err != nil {
		s.saveErr.Set(explain(err))
	}
	s.refresh()
	s.syncIn(syncDelay)
}

func (s *state) colorPanel(cx *core.Scope) core.Node {
	about := s.coloring
	now, _ := colorByID(about.id, s.palette.GetUntracked())
	title, action, start := say("New color"), say("Create"), core.RGB(0x00897b)
	if now.ID != "" {
		title, action, start = say("Edit color"), say("Save"), parseHex(now.Value)
	}
	name, value := core.NewSignal(cx, now.Name), core.NewSignal(cx, start)
	save := func() {
		to := strings.TrimSpace(name.GetUntracked())
		same := func(other string) bool { return strings.EqualFold(other, to) }
		switch {
		case to == "":
			s.problem.Set(say("Give the color a name."))
			return
		case slices.ContainsFunc(vault.Colors, same), slices.ContainsFunc(s.palette.GetUntracked(), func(c vault.Color) bool { return c.ID != now.ID && same(c.Name) }):
			s.problem.Set(say("There is a color with this name already."))
			return
		}
		hex := hexColor(value.GetUntracked())
		id, err := now.ID, error(nil)
		if id == "" {
			var made vault.Color
			made, err = s.vault.AddColor(to, hex)
			id = made.ID
		} else {
			err = s.vault.EditColor(id, to, hex)
		}
		if err != nil {
			s.problem.Set(explain(err))
			return
		}
		s.openPanel(panelNone)
		if len(about.notes) > 0 {
			s.markAll(about.notes, func(n *vault.Note) { n.Color = id })
		}
		s.refresh()
		s.syncIn(syncDelay)
	}
	return s.dialog(title, "", []core.Node{s.cancel(), s.submit(action, "save-color", save)},
		s.field(say("Name"), "color-name", name, false, true, save),
		ui.ColorPicker{TestID: "color-value", NoAlpha: true, Value: value.Get, OnChange: func(c core.Color, _ string) { value.Set(c) }, Style: core.Style{Width: core.Pct(100)}},
		s.issue(cx),
	)
}
