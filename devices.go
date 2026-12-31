package main

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/remote"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// The dialogs for the devices that are signed in, and for deleting the account.

// listing is what the dialog with the devices shows.
type listing struct {
	devices []vault.Device
	loading bool
	problem string
}

// errNoNewAccount is a password that the server refused after the account was deleted.
var errNoNewAccount = errors.New("the server has no new account with this password")

func (s *state) openDevices() {
	if s.vault == nil {
		return
	}
	s.openPanel(panelDevices)
	s.loadDevices()
}

// loadDevices asks the server for the devices. What is known of them stays meanwhile.
func (s *state) loadDevices() {
	v, ctx := s.vault, s.session
	if v == nil {
		return
	}
	s.listing.Update(func(l listing) listing { l.loading, l.problem = true, ""; return l })
	go func() {
		all, err := v.Devices(ctx)
		s.app.Post(func() {
			if s.vault != v {
				return
			}
			if err != nil {
				s.listing.Set(listing{problem: explain(err)})
				if remote.IsUnauthorized(err) || errors.Is(err, vault.ErrAccountGone) {
					s.sync() // which says it everywhere, and asks once this dialog is closed
				}
				return
			}
			s.listing.Set(listing{devices: all})
		})
	}()
}

// deviceRows is how many devices show at once. The rest scroll.
const deviceHeight, deviceRows = 56, 6

func (s *state) devicesPanel(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	line := func() core.Style { return core.Style{BorderColor: colors.Line()} }
	devices := func() []vault.Device { return s.listing.Get().devices }
	list := core.List{Count: func() int { return len(devices()) }, EstimatedSize: deviceHeight, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0)},
		Key: func(i int) any { return devices()[i].ID },
		Row: func(cx *core.Scope, row core.ListRow) core.Node {
			return core.Dynamic(func(*core.Scope) core.Node {
				i, of := row.Index(), devices()
				if i >= len(of) {
					return core.View{}
				}
				return s.deviceRow(of[i], colors)
			})
		}}
	return ui.Dialog{Open: func() bool { return true }, Title: say("Signed-in devices"), Description: say("The devices that sync with your account. Their names are encrypted, so the server cannot read them."), TestID: "dialog",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				s.openPanel(panelNone)
			}
		},
		Style: core.Style{Width: core.Pt(560), MaxWidth: core.Pct(100)},
		Children: []core.Node{
			core.View{StyleFunc: func() core.Style {
				n, borders := len(devices()), core.Edges{Top: 1, Bottom: 1}
				if n > 0 && n <= deviceRows {
					borders.Bottom = 0 // the last row has a line of its own
				}
				return line().Merge(core.Style{Borders: borders, Height: core.Pt(core.Points(deviceHeight*min(max(n, 2), deviceRows)) + borders.Top + borders.Bottom)})
			}, Children: []core.Node{
				core.Show{When: func() bool { return len(devices()) > 0 }, Then: func(*core.Scope) core.Node { return list }, Else: func(*core.Scope) core.Node {
					return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.Symmetric(0, 16)}, Children: []core.Node{
						core.Text{TestID: "no-devices", ContentFunc: func() string {
							l := s.listing.Get()
							return either(l.loading, say("Asking the server…"), l.problem)
						}, Style: ui.TypeBody.Merge(core.Style{Color: core.ColorTextMuted, TextAlign: core.TextAlignCenter})},
					}}
				}},
			}},
			core.Show{When: func() bool { return slices.ContainsFunc(devices(), func(d vault.Device) bool { return d.Name == "" }) }, Then: func(*core.Scope) core.Node {
				return core.Text{TestID: "about-unnamed", Content: say("A device gets its name once Selenote 0.11.0 or later has synced on it."), Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})}
			}},
		},
		Footer: []core.Node{ui.Button{Text: say("Close"), TestID: "close-devices", Variant: ui.ButtonSecondary, OnPress: func() { s.openPanel(panelNone) }}},
	}
}

func deviceTitle(d vault.Device) string {
	if d.Name == "" {
		return say("Unnamed device")
	}
	return d.Name
}

// deviceTimes says since when a device is signed in and when it was last here, as far as the server knows.
func (p prefs) deviceTimes(d vault.Device, now time.Time) string {
	used := sayf("Last used %s", p.when(d.LastUsed, now))
	if d.Current {
		used = say("In use now")
	}
	if d.SignedIn.IsZero() {
		return used
	}
	return sayf("Signed in %s", p.when(d.SignedIn, now)) + " · " + used
}

func (s *state) deviceRow(d vault.Device, colors ui.Colors) core.Node {
	var end core.Node = ui.Button{Text: say("Sign out…"), TestID: "sign-out-device", Variant: ui.ButtonSecondary, OnPress: func() { s.askSignOut(d) }}
	if d.Current {
		end = core.Text{TestID: "this-device", Content: say("This device"), Style: ui.TypeCaption.Merge(core.Style{FontWeight: core.FontWeightSemibold, Color: core.ColorAccent})}
	}
	return core.View{TestID: "device", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12, Height: core.Pt(deviceHeight), Padding: core.Symmetric(0, 8), Borders: core.Edges{Bottom: 1}}, StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} }, Children: []core.Node{
		quietIcon(lucide.Monitor),
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
			core.Text{Content: deviceTitle(d), MaxLines: 1, Style: ui.TypeBody},
			core.Text{Content: s.prefs.GetUntracked().deviceTimes(d, time.Now()), MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})},
		}},
		core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{end}},
	}}
}

// askSignOut asks for the password to sign out a device, and leads back to the list.
func (s *state) askSignOut(d vault.Device) {
	from := s.backTo
	s.leaving = d
	s.openPanel(panelSignOut)
	s.backTo, s.behind = panelDevices, from
}

func (s *state) signOutPanel(cx *core.Scope) core.Node {
	d := s.leaving
	password := core.NewSignal(cx, "")
	signOut := func() {
		p, v := password.GetUntracked(), s.vault
		s.work(func(ctx context.Context) error { return v.SignOutDevice(ctx, d.ID, p) }, func() {
			s.listing.Update(func(l listing) listing {
				l.devices = slices.DeleteFunc(slices.Clone(l.devices), func(o vault.Device) bool { return o.ID == d.ID })
				return l
			})
			s.openPanel(panelNone)
			s.loadDevices()
		})
	}
	title := say("Sign out the unnamed device?")
	if d.Name != "" {
		title = sayf("Sign out “%s”?", d.Name)
	}
	return s.dialog(title, say("It stops syncing at once. The notes that are on it stay there: this does not erase them."),
		[]core.Node{s.cancel(), ui.Button{Text: say("Sign out"), TestID: "sign-out", Variant: ui.ButtonDanger, Busy: s.busy.Get, OnPress: signOut}},
		passage(say("If the device is lost or stolen, change your password too. Whoever knows the password can sign in again.")),
		s.field(say("Vault password"), "password", password, true, true, signOut),
		s.issue(cx),
	)
}

func (s *state) deleteAccountPanel(cx *core.Scope) core.Node {
	password, sure := core.NewSignal(cx, ""), core.NewSignal(cx, false)
	remove := func() {
		if !sure.GetUntracked() {
			return
		}
		p, v := password.GetUntracked(), s.vault
		s.flush()
		s.work(func(ctx context.Context) error { return v.DeleteAccount(ctx, p) }, func() {
			s.refreshAccount()
			s.refresh()
			s.openPanel(panelNone)
		})
	}
	return s.dialog(say("Delete your account?"), sayf("This deletes the account %s from %s, with all its notes and attachments there. It cannot be undone.", s.email.GetUntracked(), s.server.GetUntracked()),
		[]core.Node{s.cancel(), ui.Button{Text: say("Delete account"), TestID: "delete-account-now", Variant: ui.ButtonDanger, Busy: s.busy.Get, Disabled: func() bool { return !sure.Get() }, OnPress: remove}},
		passage(say("Your notes stay on this device and on your others. They stop syncing. You can turn on sync again later, with a new account.")),
		passage(say("Backups of the server keep the account, still encrypted, until they are deleted in their turn. If the server is ever put back to one of them, the account is there again.")),
		s.field(say("Vault password"), "password", password, true, true, remove),
		ui.Checkbox{Text: say("Delete my account and its notes from the server"), TestID: "sure", Checked: sure.Get, OnChange: sure.Set, Disabled: s.busy.Get},
		s.issue(cx),
	)
}

// askGone pauses the sync after the account was deleted, and asks how to go on when no other dialog is open.
func (s *state) askGone() {
	s.gone.Set(true)
	s.status.Set(say("Sync is paused: the account was deleted from the server."))
	if s.panel.GetUntracked() == panelNone && s.screen.GetUntracked() == screenNotes {
		s.openPanel(panelGone)
	}
}

func (s *state) gonePanel(cx *core.Scope) core.Node {
	password := core.NewSignal(cx, "")
	signIn := func() {
		p, v := password.GetUntracked(), s.vault
		s.flush()
		s.work(func(ctx context.Context) error {
			err := v.Reconnect(ctx, p)
			if errors.Is(err, vault.ErrWrongPassword) {
				return errNoNewAccount
			}
			return err
		}, func() {
			s.refreshAccount()
			s.openPanel(panelNone)
			s.sync()
		})
	}
	alone := func() {
		v := s.vault
		s.flush()
		s.work(v.Disconnect, func() {
			s.refreshAccount()
			s.openPanel(panelNone)
		})
	}
	return s.dialog(say("The account was deleted"), sayf("%s is no longer on the server, or it was made again. All your notes are still on this device, also what was not sent yet.", s.email.GetUntracked()),
		[]core.Node{
			ui.Button{Text: say("Not now"), TestID: "gone-later", Variant: ui.ButtonGhost, Disabled: s.busy.Get, OnPress: func() { s.openPanel(panelNone) }},
			ui.Button{Text: say("Stop syncing"), TestID: "gone-alone", Variant: ui.ButtonSecondary, Disabled: s.busy.Get, OnPress: alone},
			s.submit(say("Sign in"), "gone-sign-in", signIn),
		},
		passage(say("If the account was made again with the same email, sign in with its password. Your notes from here then go there too, and where two texts differ, both are kept.")),
		passage(say("If not, stop syncing. You can turn on sync again later, with a new account.")),
		s.field(say("Password"), "password", password, true, true, signIn),
		s.issue(cx),
	)
}
