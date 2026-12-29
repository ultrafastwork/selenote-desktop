package main

import (
	"errors"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/nsgo-dev/nsgo/updater"
)

// update is what the settings know of a newer version, besides what the updater keeps.
type update struct {
	looking   bool
	installed bool // the newest version is running
	found     updater.Update
	problem   string
}

// lookForUpdate asks whether there is a newer version.
func (s *state) lookForUpdate() {
	if s.update.GetUntracked().looking {
		return
	}
	s.update.Set(update{looking: true})
	updater.Find(s.app, false, func(u updater.Update) {
		switch {
		case u.Err != nil:
			s.update.Set(update{problem: "Selenote could not look for a newer version. Check your connection and try again."})
		case !u.Found():
			s.update.Set(update{installed: true})
		default:
			s.update.Set(update{found: u})
		}
	})
}

// getUpdate downloads the version that was found. It installs as Selenote quits, or at restartToUpdate.
func (s *state) getUpdate() {
	u := s.update.GetUntracked().found
	if u.Size == 0 { // this copy cannot replace itself
		s.app.OpenURL(u.Page, nil)
		return
	}
	updater.Download(s.app, u, func(err error) {
		switch {
		case errors.Is(err, updater.ErrGone):
			s.lookForUpdate()
		case err != nil:
			s.update.Set(update{found: u, problem: "The download failed. Try again."})
		default:
			updater.InstallOnQuit(s.app)
		}
	})
}

// restartToUpdate installs the downloaded version now, unless the open note cannot be saved.
func (s *state) restartToUpdate() {
	s.flush()
	if s.unsaved.GetUntracked() {
		s.update.Update(func(u update) update {
			u.problem = "The open note could not be saved, so Selenote did not restart."
			return u
		})
		return
	}
	updater.Install(s.app, func(err error) {
		if err != nil {
			s.update.Update(func(u update) update { u.problem = "The new version could not be installed. Try again."; return u })
		}
	})
}

// updateItems are the rows about updates in the settings.
func (s *state) updateItems(cx *core.Scope) []ui.SettingsItem {
	info := core.App()
	name := "Selenote"
	if info.Version != "" {
		name += " " + info.Version
	}
	// Untracked: a download changes the updater's status many times a second, and each would build all the settings anew.
	if core.Untracked(cx, func() updater.Capability { return updater.CapabilityOf(s.app) }).Managed == updater.ManagedDevelopment {
		return []ui.SettingsItem{{ID: "version", Title: name, Description: "This is a development copy, which does not update itself."}}
	}

	about := func() string {
		u, now := s.update.Get(), updater.Status(s.app)
		switch {
		case u.problem != "":
			return u.problem
		case now.Phase == updater.PhaseReady:
			return "Version " + now.Available.Version + " is ready. It installs when you quit Selenote."
		case now.Phase == updater.PhaseDownloading:
			return "Downloading version " + now.Available.Version + "…"
		case now.Phase == updater.PhaseInstalling:
			return "Installing…"
		case u.looking:
			return "Looking for a newer version…"
		case u.found.Found():
			return "Version " + u.found.Version + " is available."
		case u.installed:
			return "This is the newest version."
		}
		return "Each new version is checked against Selenote's signature before it installs."
	}
	button := func(text, id string, variant ui.ButtonVariant, busy bool, do func()) core.Node {
		return ui.Button{Text: text, TestID: id, Variant: variant, Disabled: func() bool { return busy }, OnPress: do}
	}
	step := core.NewMemo(cx, func() updater.Phase { return updater.Status(s.app).Phase })
	control := core.Dynamic(func(*core.Scope) core.Node {
		u, phase := s.update.Get(), step.Get()
		switch {
		case phase == updater.PhaseReady:
			return button("Restart now", "restart-update", ui.ButtonPrimary, false, s.restartToUpdate)
		case phase != updater.PhaseIdle:
			return button("Updating…", "updating", ui.ButtonSecondary, true, nil)
		case u.found.Found() && u.found.Size == 0:
			return button("Open the page", "get-update", ui.ButtonPrimary, false, s.getUpdate)
		case u.found.Found():
			return button("Download", "get-update", ui.ButtonPrimary, false, s.getUpdate)
		}
		return button("Check now", "check-update", ui.ButtonSecondary, u.looking, s.lookForUpdate)
	})

	return []ui.SettingsItem{
		{ID: "version", Title: name, DescriptionFunc: about, Keywords: []string{"version", "update", "upgrade"}, Control: control},
		{ID: "auto-check", Title: "Check for updates", Description: "Asks GitHub once a day whether there is a newer version. Nothing about you or your notes is sent.", Keywords: []string{"automatic"},
			Control: ui.Switch{Label: "Check for updates", TestID: "auto-check", Checked: func() bool { return updater.Status(s.app).AutomaticChecks }, OnChange: func(on bool) { updater.SetAutomaticChecks(s.app, on) }}},
		{ID: "auto-update", Title: "Update by itself", Description: "Downloads a new version and installs it when you quit Selenote.", Keywords: []string{"automatic", "download"},
			Control: ui.Switch{Label: "Update by itself", TestID: "auto-update", Checked: func() bool { return updater.Status(s.app).AutomaticDownloads }, Disabled: func() bool { return !updater.Status(s.app).AutomaticChecks }, OnChange: func(on bool) { updater.SetAutomaticDownloads(s.app, on) }}},
	}
}
