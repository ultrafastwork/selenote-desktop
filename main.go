// Command Sealnote is a desktop app for end-to-end encrypted notes.
package main

import (
	"path/filepath"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

func main() {
	nsgo.Run(func(app *core.Scope) { start(app, filepath.Join(app.DataDir(), "vault.db")) },
		nsgo.WindowSize(1240, 780), nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 940, MinHeight: 520}))
}
