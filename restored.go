package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// The dialogs for a server that was put back to a backup. Nothing syncs until the user agrees, which they are asked for once each time the vault is unlocked and whenever they sync by hand.

// errOldPassword is a password that the server refused as this device signed in again.
var errOldPassword = errors.New("the server does not know this password")

// askRestored pauses the sync and asks whether to go on, when no other dialog is open.
func (s *state) askRestored() {
	s.restored.Set(true)
	s.status.Set(say("Sync is paused: the server was put back to a backup."))
	if s.panel.GetUntracked() == panelNone && s.screen.GetUntracked() == screenNotes {
		s.openPanel(panelRestored)
	}
}

func (s *state) restoredPanel(cx *core.Scope) core.Node {
	accept := func() {
		v := s.vault
		s.work(func(context.Context) error { return v.AcceptRestore() }, func() {
			s.restored.Set(false)
			s.openPanel(panelNone)
			s.sync()
		})
	}
	return s.dialog(say("The server was put back to a backup"), say("Go on only if you, or whoever runs your server, did this. If not, choose Not now and ask them. Your notes stay here and you can use them, but nothing is synced until you go on."),
		[]core.Node{
			ui.Button{Text: say("Not now"), TestID: "restored-later", Variant: ui.ButtonSecondary, Disabled: s.busy.Get, OnPress: func() { s.openPanel(panelNone) }},
			s.submit(say("Go on"), "restored-go-on", accept),
		},
		passage(say("This device then compares all its notes with the server and sends what the server lost. Where a note was changed on both sides, both texts are kept.")),
		passage(say("If you changed your password after the backup, the older one that you just signed in with counts again, on this device too. Change it again in the settings.")),
		s.issue(cx),
	)
}

func passage(text string) core.Node {
	return core.Text{Content: text, Style: ui.TypeBody}
}

// tellCompared says what the user has to know after the notes were compared with a restored server, when no other dialog is open.
func (s *state) tellCompared() {
	if c, ok := s.vault.Compared(); ok {
		s.compared = c
	}
	if c := s.compared; (c.Copies > 0 || len(c.Locks) > 0 || c.Recovery) && s.panel.GetUntracked() == panelNone && s.screen.GetUntracked() == screenNotes {
		s.openPanel(panelCompared)
	}
}

func (s *state) comparedPanel() core.Node {
	c := s.compared
	s.compared = vault.Compared{}
	var about []core.Node
	if c.Copies > 0 {
		about = append(about, passage(sayf("%s had changes on both sides. Both texts are kept, one of them as a conflict copy.", plural(c.Copies, "note"))))
	}
	names := lockNames(s.vault.Locks())
	var locks []string
	for _, id := range c.Locks {
		if name := fmt.Sprintf("“%s”", names[id]); names[id] != "" && !slices.Contains(locks, name) {
			locks = append(locks, name)
		}
	}
	if len(locks) > 0 {
		about = append(about, passage(sayf("%s: another device changed this lock too. What this device set counts, and a password or recovery key from the other one does not work.", strings.Join(locks, ", "))))
	}
	if c.Recovery {
		about = append(about, passage(say("The recovery key of your vault was replaced after the backup, and the server does not know the new one. Make another in the settings, once all your devices have synced. Until then, keep the old one too.")))
	}
	return s.dialog(say("Your notes and the server match again"), "", []core.Node{ui.Button{Text: say("Done"), TestID: "compared-done", OnPress: func() { s.openPanel(panelNone) }}}, about...)
}
