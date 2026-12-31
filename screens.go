package main

import (
	"context"
	"errors"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

func (s *state) root(cx *core.Scope) core.Node {
	s.window = cx
	s.followIn(cx)
	colors := ui.ColorsOf(cx)
	return core.View{Style: core.Style{FlexGrow: 1}, StyleFunc: func() core.Style {
		return core.Style{Background: colors.Background(), Color: colors.Text()}
	}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
		s.told.Get()
		switch s.screen.Get() {
		case screenCreate:
			return s.createScreen(cx)
		case screenSignIn:
			return s.signInScreen(cx)
		case screenUnlock:
			return s.unlockScreen(cx)
		case screenRecover:
			return s.recoverScreen(cx)
		case screenRecoveryKey:
			return s.recoveryKeyScreen(cx, say("Write down your recovery key"), say("It is the only way back in if you forget your password. It is shown once, and any earlier key no longer works. Keep it on paper or in a password manager, away from this computer. If you lose it, make a new one in the settings while you still know your password."), nil)
		case screenLockKey:
			detail := say("It is the only way to open your locked notes if you forget their password: the recovery key of your vault does not. It is shown once, and any earlier one no longer works. Keep it on paper or in a password manager, away from this computer.")
			if s.keyWithout != "" {
				detail += "\n\n" + sayf("It does not open %s. Keep the earlier key for that.", s.keyWithout)
			}
			return s.recoveryKeyScreen(cx, say("Write down the recovery key of your locked notes"), detail, s.keyNoted)
		case screenRestore:
			return s.restoreScreen(cx)
		case screenNotes:
			return s.notesScreen(cx)
		}
		return s.welcomeScreen(cx)
	})}}
}

// card centers a form in the window.
func (s *state) card(cx *core.Scope, title, detail string, children ...core.Node) core.Node {
	head := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
			core.Icon{SVG: lucide.LockKeyhole(), Style: core.Style{Width: core.Pt(22), Height: core.Pt(22), Color: core.ColorAccent}},
			core.Text{Content: title, Role: core.RoleHeader, TestID: "card-title", Style: ui.TypeHeading},
		}},
		core.Text{Content: detail, Style: ui.TypeBody.Merge(core.Style{Color: core.ColorTextMuted})},
	}
	return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.All(24)}, Children: []core.Node{
		core.View{Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(400), Gap: 14}, Children: append(head, children...)},
	}}
}

// field is a labelled text field over value.
func (s *state) field(label, id string, value *core.Signal[string], masked, focus bool, submit func()) core.Node {
	return core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
		core.Text{Content: label, Style: ui.TypeLabel},
		ui.Input{Label: label, TestID: id, Value: value.Get, OnChange: value.Set, Masked: masked, AutoFocus: focus, Disabled: s.busy.Get,
			OnSubmit: func(string) { submit() }},
	}}
}

// issue shows the last error.
func (s *state) issue(cx *core.Scope) core.Node {
	return core.Show{When: func() bool { return s.problem.Get() != "" }, Then: func(*core.Scope) core.Node {
		return core.Text{TestID: "problem", ContentFunc: s.problem.Get, Style: ui.TypeBody.Merge(core.Style{Color: core.ColorDanger})}
	}}
}

func (s *state) submit(text, id string, press func()) core.Node {
	return ui.Button{Text: text, TestID: id, Busy: s.busy.Get, OnPress: press}
}

func link(text, id string, press func()) core.Node {
	return ui.Button{Text: text, TestID: id, Variant: ui.ButtonGhost, OnPress: press}
}

func (s *state) welcomeScreen(cx *core.Scope) core.Node {
	return s.card(cx, say("Welcome to Selenote"), say("Your notes are encrypted on this device. Nobody else can read them, and that includes the server you sync with."),
		ui.Button{Text: say("Create a new vault"), TestID: "go-create", OnPress: func() { s.show(screenCreate) }},
		ui.Button{Text: say("Sign in to an existing one"), TestID: "go-signin", Variant: ui.ButtonSecondary, OnPress: func() { s.show(screenSignIn) }},
		ui.Button{Text: say("Restore a backup"), TestID: "go-restore", Variant: ui.ButtonSecondary, OnPress: func() { s.show(screenRestore) }},
	)
}

func (s *state) createScreen(cx *core.Scope) core.Node {
	password, repeat := core.NewSignal(cx, ""), core.NewSignal(cx, "")
	create := func() {
		p := password.GetUntracked()
		if p != repeat.GetUntracked() {
			s.problem.Set(say("The two passwords differ."))
			return
		}
		var v *vault.Vault
		var recovery string
		s.work(func(context.Context) (err error) {
			v, recovery, err = vault.Create(s.path, p)
			return err
		}, func() {
			s.recovery.Set(recovery)
			s.enter(v, screenRecoveryKey)
		})
	}
	return s.card(cx, say("Create your vault"), say("Choose a password of at least 10 characters. It cannot be reset without the recovery key you get next."),
		s.field(say("Password"), "password", password, true, true, create),
		s.field(say("Repeat password"), "repeat", repeat, true, false, create),
		s.issue(cx),
		s.submit(say("Create vault"), "create", create),
		link(say("Back"), "back", func() { s.show(screenWelcome) }),
	)
}

// recoveryKeyScreen shows a new recovery key, and goes on to the notes and then once it is noted.
func (s *state) recoveryKeyScreen(cx *core.Scope, title, detail string, then func()) core.Node {
	colors := ui.ColorsOf(cx)
	noted := core.NewSignal(cx, false)
	return s.card(cx, title, detail,
		core.View{Style: core.Style{Padding: core.All(14), CornerRadius: ui.RadiusControl}, StyleFunc: func() core.Style {
			return core.Style{Background: colors.Inset()}
		}, Children: []core.Node{
			core.Text{TestID: "recovery-key", ContentFunc: s.recovery.Get, Selectable: core.SelectableOn, Style: ui.TypeCode.Merge(core.Style{FontSize: 15, LineHeight: 24})},
		}},
		ui.Button{Text: say("Copy for one minute"), Icon: lucide.Copy, Variant: ui.ButtonSecondary, OnPress: func() {
			cx.SetClipboard(s.recovery.GetUntracked(), core.ClipboardOptions{Sensitive: true, Expire: time.Minute})
		}},
		ui.Checkbox{Text: say("I have saved my recovery key"), TestID: "noted", Checked: noted.Get, OnChange: noted.Set},
		ui.Button{Text: say("Continue"), TestID: "continue", Disabled: func() bool { return !noted.Get() }, OnPress: func() {
			s.recovery.Set("")
			s.keyNoted, s.keyWithout = nil, ""
			s.show(screenNotes)
			if then != nil {
				then()
			}
		}},
	)
}

func (s *state) unlockScreen(cx *core.Scope) core.Node {
	password := core.NewSignal(cx, "")
	unlock := func() {
		p := password.GetUntracked()
		var v *vault.Vault
		s.work(func(context.Context) (err error) {
			v, err = vault.Unlock(s.path, p)
			return err
		}, func() { s.enter(v, screenNotes) })
	}
	return s.card(cx, say("Unlock Selenote"), say("Enter your password to open your notes."),
		s.field(say("Password"), "password", password, true, true, unlock),
		s.issue(cx),
		s.submit(say("Unlock"), "unlock", unlock),
		link(say("I forgot my password"), "forgot", func() { s.show(screenRecover) }),
	)
}

func (s *state) recoverScreen(cx *core.Scope) core.Node {
	key, password, repeat := core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, "")
	recover := func() {
		k, p, r := key.GetUntracked(), password.GetUntracked(), repeat.GetUntracked()
		if p != r {
			s.problem.Set(say("The two passwords differ."))
			return
		}
		var v *vault.Vault
		s.work(func(ctx context.Context) (err error) {
			v, err = vault.Recover(ctx, s.path, k, p)
			return err
		}, func() { s.enter(v, screenNotes) })
	}
	return s.card(cx, say("Recover your vault"), say("Enter your recovery key and choose a new password. A vault that syncs needs its server to be reachable for this."),
		s.field(say("Recovery key"), "recovery", key, false, true, recover),
		s.field(say("New password"), "password", password, true, false, recover),
		s.field(say("Repeat password"), "repeat", repeat, true, false, recover),
		s.issue(cx),
		s.submit(say("Set new password"), "recover", recover),
		link(say("Back"), "back", func() { s.show(screenUnlock) }),
	)
}

func (s *state) signInScreen(cx *core.Scope) core.Node {
	server, email, password := core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, "")
	signIn := func() {
		sv, em, p := server.GetUntracked(), email.GetUntracked(), password.GetUntracked()
		var v *vault.Vault
		s.work(func(ctx context.Context) (err error) {
			v, err = vault.SignIn(ctx, s.path, sv, em, p)
			return err
		}, func() { s.enter(v, screenNotes) })
	}
	return s.card(cx, say("Sign in"), say("Bring the notes of an account you have on a sync server to this device."),
		s.field(say("Server"), "server", server, false, true, signIn),
		s.field(say("Email"), "email", email, false, false, signIn),
		s.field(say("Password"), "password", password, true, false, signIn),
		s.issue(cx),
		s.submit(say("Sign in"), "signin", signIn),
		link(say("Back"), "back", func() { s.show(screenWelcome) }),
	)
}

// panels is the dialog over the notes, for what concerns the account.
func (s *state) panels(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		switch s.panel.Get() {
		case panelConnect:
			return s.connectPanel(cx)
		case panelAccount:
			return s.accountPanel(cx)
		case panelPassword:
			return s.passwordPanel(cx)
		case panelReconnect:
			return s.reconnectPanel(cx)
		case panelRestored:
			return s.restoredPanel(cx)
		case panelCompared:
			return s.comparedPanel()
		case panelDevices:
			return s.devicesPanel(cx)
		case panelSignOut:
			return s.signOutPanel(cx)
		case panelDeleteAccount:
			return s.deleteAccountPanel(cx)
		case panelGone:
			return s.gonePanel(cx)
		case panelNotebook:
			return s.notebookPanel(cx)
		case panelTag:
			return s.tagPanel(cx)
		case panelTagName:
			return s.tagNamePanel(cx)
		case panelSpelling:
			return s.spellingPanel(cx)
		case panelRemind:
			return s.remindPanel(cx)
		case panelExpire:
			return s.expirePanel(cx)
		case panelDue:
			return s.duePanel(cx)
		case panelLock:
			return s.lockPanel(cx)
		case panelOpenLock:
			return s.openLockPanel(cx)
		case panelRecoverLock:
			return s.recoverLockPanel(cx)
		case panelLockPassword:
			return s.lockPasswordPanel(cx)
		case panelLockRecovery:
			return s.lockRecoveryPanel(cx)
		case panelNewLock:
			return s.newLockPanel(cx)
		case panelLockName:
			return s.lockNamePanel(cx)
		case panelLostLock:
			return s.lostLockPanel()
		case panelTools:
			return s.toolsPanel(cx)
		case panelColor:
			return s.colorPanel(cx)
		case panelUpdate:
			return s.updatePanel(cx)
		case panelExportNote:
			return s.exportNotePanel(cx)
		case panelPrint:
			return s.printPanel(cx)
		case panelNews:
			return s.newsPanel(cx)
		case panelAttached:
			return s.attachedPanel(cx)
		case panelHistory:
			return s.historyPanel(cx)
		case panelImport:
			return s.importPanel(cx)
		case panelLink:
			return s.linkPanel(cx)
		case panelFormula:
			return s.formulaPanel(cx)
		case panelCard:
			return s.cardPanel(cx)
		case panelExport:
			return s.exportPanel(cx)
		case panelRecovery:
			return s.recoveryPanel(cx)
		case panelRestore:
			return s.restorePanel(cx)
		case panelSettings:
			return s.settingsPanel(cx)
		case panelQuick:
			return s.quickPanel(cx)
		}
		return core.View{}
	})
}

func (s *state) dialog(title, detail string, footer []core.Node, children ...core.Node) core.Node {
	return ui.Dialog{Open: func() bool { return true }, Title: title, Description: detail, TestID: "dialog",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open && !s.busy.GetUntracked() {
				s.openPanel(panelNone)
			}
		},
		Children: children, Footer: footer}
}

// question is what a dialog asks before something is done that takes effort to undo. Its words are found as it opens, so that they stay while it closes.
type question struct {
	open                 bool
	title, about, action string
	do                   func()
}

func (s *state) questionDialog() core.Node {
	return ui.AlertDialog{Open: func() bool { return s.asking.Get().open }, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			s.asking.Update(func(q question) question { q.open = false; return q })
		}
	},
		TitleFunc:       func() string { return s.asking.Get().title },
		DescriptionFunc: func() string { return s.asking.Get().about },
		Actions: []ui.AlertAction{
			{Text: say("Cancel"), Variant: ui.ButtonSecondary, Role: core.AlertCancel},
			{TextFunc: func() string { return s.asking.Get().action }, Variant: ui.ButtonDanger, Role: core.AlertDestructive, TestID: "confirm-question", OnPress: func() { s.asking.GetUntracked().do() }},
		}}
}

func (s *state) cancel() core.Node {
	return ui.Button{Text: say("Cancel"), Variant: ui.ButtonSecondary, Disabled: s.busy.Get, OnPress: func() { s.openPanel(panelNone) }}
}

func (s *state) connectPanel(cx *core.Scope) core.Node {
	server, email, password, recovery := core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, "")
	connect := func() {
		sv, em, p, r, v := server.GetUntracked(), email.GetUntracked(), password.GetUntracked(), recovery.GetUntracked(), s.vault
		s.work(func(ctx context.Context) error { return v.Register(ctx, sv, em, p, r) }, func() {
			s.refreshAccount()
			s.openPanel(panelNone)
			s.sync()
		})
	}
	return s.dialog(say("Turn on sync"), say("This makes an account on your server. The server stores only encrypted notes."),
		[]core.Node{s.cancel(), s.submit(say("Create account"), "connect", connect)},
		s.field(say("Server"), "server", server, false, true, connect),
		s.field(say("Email"), "email", email, false, false, connect),
		s.field(say("Vault password"), "password", password, true, false, connect),
		s.field(say("Recovery key"), "recovery", recovery, false, false, connect),
		s.issue(cx),
	)
}

func (s *state) accountPanel(cx *core.Scope) core.Node {
	disconnect := func() {
		v := s.vault
		s.flush()
		s.work(v.Disconnect, func() {
			s.refreshAccount()
			s.openPanel(panelNone)
		})
	}
	return s.dialog(say("Sync"), sayf("Signed in as %s on %s. Turning sync off keeps your notes here and on the server.", s.email.GetUntracked(), s.server.GetUntracked()),
		[]core.Node{
			ui.Button{Text: say("Turn off sync"), TestID: "disconnect", Variant: ui.ButtonDanger, Busy: s.busy.Get, OnPress: disconnect},
			ui.Button{Text: say("Done"), OnPress: func() { s.openPanel(panelNone) }},
		},
		s.issue(cx),
	)
}

func (s *state) passwordPanel(cx *core.Scope) core.Node {
	current, password, repeat := core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, "")
	change := func() {
		c, p, v := current.GetUntracked(), password.GetUntracked(), s.vault
		if p != repeat.GetUntracked() {
			s.problem.Set(say("The two passwords differ."))
			return
		}
		s.work(func(ctx context.Context) error { return v.ChangePassword(ctx, c, p) }, func() {
			s.openPanel(panelNone)
			s.sync()
		})
	}
	return s.dialog(say("Change password"), say("Your other devices will ask for the new password. Your recovery key stays the same."),
		[]core.Node{s.cancel(), s.submit(say("Change password"), "change", change)},
		s.field(say("Current password"), "current", current, true, true, change),
		s.field(say("New password"), "password", password, true, false, change),
		s.field(say("Repeat password"), "repeat", repeat, true, false, change),
		s.issue(cx),
	)
}

// recoveryPanel replaces the recovery key and shows the new one as a new vault's.
func (s *state) recoveryPanel(cx *core.Scope) core.Node {
	password := core.NewSignal(cx, "")
	replace := func() {
		p, v := password.GetUntracked(), s.vault
		s.flush()
		var recovery string
		s.work(func(ctx context.Context) (err error) {
			recovery, err = v.ReplaceRecovery(ctx, p)
			return err
		}, func() {
			s.recovery.Set(recovery)
			s.backTo = panelNone // on to the notes, once the key is noted
			s.openPanel(panelNone)
			s.show(screenRecoveryKey)
			s.refresh()
			s.sync()
		})
	}
	return s.dialog(say("New recovery key"), say("Make a new one if you lost your recovery key or someone else may have seen it. The key you have now stops working at once. If you sync, the server must be reachable, and your other devices learn of it at their next sync."),
		[]core.Node{s.cancel(), s.submit(say("Make new key"), "replace-recovery", replace)},
		s.field(say("Vault password"), "password", password, true, true, replace),
		s.issue(cx),
	)
}

func (s *state) reconnectPanel(cx *core.Scope) core.Node {
	password := core.NewSignal(cx, "")
	reconnect := func() {
		p, v := password.GetUntracked(), s.vault
		s.work(func(ctx context.Context) error {
			err := v.Reconnect(ctx, p)
			if errors.Is(err, vault.ErrWrongPassword) {
				return errOldPassword
			}
			return err
		}, func() {
			s.openPanel(panelNone)
			s.sync()
		})
	}
	about := say("The server ended this device's session. If you changed your password on another device, enter the new one.")
	if s.evicted {
		about = say("Another of your devices signed this one out. Your notes are still here, also what was not sent yet. Enter your password to sync again. If this was not you, change your password.")
	}
	return s.dialog(say("Sign in again"), about,
		[]core.Node{s.cancel(), s.submit(say("Sign in"), "reconnect", reconnect)},
		s.field(say("Password"), "password", password, true, true, reconnect),
		s.issue(cx),
	)
}
