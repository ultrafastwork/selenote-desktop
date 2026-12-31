package main

import "github.com/nsgo-dev/nsgo/core"

// solidPopup gives the list of a ui.Select a background nothing shines through.
var solidPopup = core.Style{Background: core.ColorSurface}

// solid lays such a background under the items of a menu. The one of NSGo is half clear on Windows 11: where a light menu reached past the window over something dark, its items could not be read.
func solid(items []core.Node) []core.Node {
	back := core.View{TestID: "menu-back", NoFocus: true, Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Background: core.ColorSurface, CornerRadius: 7}}
	return append([]core.Node{back}, items...)
}
