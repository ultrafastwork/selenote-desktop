package vault

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// kindColor is a color the user made: its name is Title and its value Color. A note names it by its ID, where it has one of Colors otherwise. Versions up to 0.3.1 keep both as they are, and show such a note as one without a color.
const kindColor = "color"

// Color is a color of the user's own.
type Color struct {
	ID, Name string
	Value    string // as "#rrggbb"
}

var colorValue = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Palette returns the user's own colors by name.
func (v *Vault) Palette() []Color {
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []Color
	for _, e := range v.notes {
		if n := e.note; n.Kind == kindColor && !n.Deleted && colorValue.MatchString(n.Color) {
			out = append(out, Color{n.ID, n.Title, n.Color})
		}
	}
	slices.SortFunc(out, func(a, b Color) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return out
}

func (v *Vault) AddColor(name, value string) (Color, error) {
	if !colorValue.MatchString(value) {
		return Color{}, ErrNotColor
	}
	n := v.NewNote()
	n.Kind, n.Title, n.Color = kindColor, name, value
	n, err := v.Save(n)
	return Color{n.ID, n.Title, n.Color}, err
}

func (v *Vault) EditColor(id, name, value string) error {
	if !colorValue.MatchString(value) {
		return ErrNotColor
	}
	return v.changeNotebook(id, func(n *Note) { n.Title, n.Color = name, value })
}

// DeleteColor removes a color. Its ID stays in its notes, where it counts for nothing.
func (v *Vault) DeleteColor(id string) error { return v.Delete(id) }
