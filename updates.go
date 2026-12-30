package main

import (
	"cmp"
	"errors"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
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

// updateStatus is what the updater knows. The drawings of the interface replace it, as a browser has no updater.
var updateStatus = updater.Status

// lookForUpdate asks whether there is a newer version.
func (s *state) lookForUpdate() {
	if s.update.GetUntracked().looking {
		return
	}
	s.update.Set(update{looking: true})
	updater.Find(s.app, false, func(u updater.Update) {
		switch {
		case u.Err != nil:
			s.update.Set(update{problem: say("Selenote could not look for a newer version. Check your connection and try again.")})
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
			s.update.Set(update{found: u, problem: say("The download failed. Try again.")})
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
			u.problem = say("The open note could not be saved, so Selenote did not restart.")
			return u
		})
		return
	}
	updater.Install(s.app, func(err error) {
		if err != nil {
			s.update.Update(func(u update) update { u.problem = say("The new version could not be installed. Try again."); return u })
		}
	})
}

// developing says that this copy was not installed and does not update itself. It is read once: a download changes the updater's status many times a second, and each would build all around it anew.
func (s *state) developing(cx *core.Scope) bool {
	return core.Untracked(cx, func() updater.Capability { return updater.CapabilityOf(s.app) }).Managed == updater.ManagedDevelopment
}

const developmentCopy = "This is a development copy, which does not update itself."

// versionName is the app's name with its version.
func versionName() string {
	if v := core.App().Version; v != "" {
		return "Selenote " + v
	}
	return "Selenote"
}

// updateState says how far looking for a newer version or getting it is.
func (s *state) updateState() string {
	u, now := s.update.Get(), updateStatus(s.app)
	switch {
	case u.problem != "":
		return u.problem
	case now.Phase == updater.PhaseReady:
		return sayf("Version %s is ready. It installs when you quit Selenote.", now.Available.Version)
	case now.Phase == updater.PhaseDownloading:
		return sayf("Downloading version %s…", now.Available.Version)
	case now.Phase == updater.PhaseInstalling:
		return say("Installing…")
	case u.looking:
		return say("Looking for a newer version…")
	case u.found.Found():
		return sayf("Version %s is available.", u.found.Version)
	case u.installed:
		return say("This is the newest version.")
	}
	return say("Each new version is checked against Selenote's signature before it installs.")
}

// updateButton does the next step of an update.
func (s *state) updateButton(cx *core.Scope) core.Node {
	button := func(text, id string, variant ui.ButtonVariant, busy bool, do func()) core.Node {
		return ui.Button{Text: text, TestID: id, Variant: variant, Disabled: func() bool { return busy }, OnPress: do}
	}
	step := core.NewMemo(cx, func() updater.Phase { return updateStatus(s.app).Phase })
	return core.Dynamic(func(*core.Scope) core.Node {
		u, phase := s.update.Get(), step.Get()
		switch {
		case phase == updater.PhaseReady:
			return button(say("Restart now"), "restart-update", ui.ButtonPrimary, false, s.restartToUpdate)
		case phase != updater.PhaseIdle:
			return button(say("Updating…"), "updating", ui.ButtonSecondary, true, nil)
		case u.found.Found() && u.found.Size == 0:
			return button(say("Open the page"), "get-update", ui.ButtonPrimary, false, s.getUpdate)
		case u.found.Found():
			return button(say("Download"), "get-update", ui.ButtonPrimary, false, s.getUpdate)
		}
		return button(say("Check now"), "check-update", ui.ButtonSecondary, u.looking, s.lookForUpdate)
	})
}

// updateItems are the rows about updates in the settings.
func (s *state) updateItems(cx *core.Scope) []ui.SettingsItem {
	news := ui.SettingsItem{ID: "news", Title: say("What's new"), Description: say("What changed in this version and in earlier ones."), Keywords: []string{"changes", "changelog", "release notes"},
		Control: ui.Button{Text: say("Show…"), TestID: "show-news", Variant: ui.ButtonSecondary, OnPress: func() { s.fromSettings(s.openNews) }}}
	if s.developing(cx) {
		return []ui.SettingsItem{{ID: "version", Title: versionName(), Description: say(developmentCopy)}, news}
	}
	return []ui.SettingsItem{
		{ID: "version", Title: versionName(), DescriptionFunc: s.updateState, Keywords: []string{"version", "update", "upgrade"}, Control: s.updateButton(cx)},
		news,
		{ID: "auto-check", Title: say("Check for updates"), Description: say("Asks GitHub once a day whether there is a newer version. Nothing about you or your notes is sent."), Keywords: []string{"automatic"},
			Control: ui.Switch{Label: say("Check for updates"), TestID: "auto-check", Checked: func() bool { return updateStatus(s.app).AutomaticChecks }, OnChange: func(on bool) { updater.SetAutomaticChecks(s.app, on) }}},
		{ID: "auto-update", Title: say("Update by itself"), Description: say("Downloads a new version and installs it when you quit Selenote."), Keywords: []string{"automatic", "download"},
			Control: ui.Switch{Label: say("Update by itself"), TestID: "auto-update", Checked: func() bool { return updateStatus(s.app).AutomaticDownloads }, Disabled: func() bool { return !updateStatus(s.app).AutomaticChecks }, OnChange: func(on bool) { updater.SetAutomaticDownloads(s.app, on) }}},
	}
}

// openUpdate looks for a newer version, unless one is found or on its way, and shows what comes of it.
func (s *state) openUpdate() {
	if s.vault == nil || s.screen.GetUntracked() != screenNotes {
		return
	}
	s.openPanel(panelUpdate)
	var phase updater.Phase
	s.app.Untrack(func() { phase = updateStatus(s.app).Phase })
	if !s.developing(s.app) && phase == updater.PhaseIdle && !s.update.GetUntracked().found.Found() {
		s.lookForUpdate()
	}
}

// updatePanel is what the settings say about a newer version, without them, and what is new in it.
func (s *state) updatePanel(cx *core.Scope) core.Node {
	done := ui.Button{Text: say("Close"), TestID: "close-update", Variant: ui.ButtonSecondary, OnPress: func() { s.openPanel(panelNone) }}
	if s.developing(cx) {
		return s.dialog(versionName(), say(developmentCopy), []core.Node{done})
	}
	notes := core.NewMemo(cx, func() string { return updateStatus(s.app).Available.Notes.Markdown })
	history := core.Show{When: func() bool { return notes.Get() == "" }, Then: func(*core.Scope) core.Node {
		return ui.Button{Text: say("What's new"), TestID: "whats-new", Variant: ui.ButtonGhost, OnPress: s.openNews}
	}}
	return s.dialog(versionName(), "", []core.Node{history, done, s.updateButton(cx)},
		core.Text{TestID: "update-state", ContentFunc: s.updateState, Style: ui.TypeBody},
		core.Show{When: func() bool { return notes.Get() != "" }, Then: func(*core.Scope) core.Node {
			return core.Scroll{Style: core.Style{MaxHeight: core.Pt(300)}, Children: []core.Node{core.View{Style: core.Style{Padding: core.Edges{Right: 14}}, Children: []core.Node{releaseNotes("update-notes", notes.Get)}}}}
		}},
	)
}

// updateNews is what the sidebar says of a newer version, "" while there is nothing to do about one.
func (s *state) updateNews() string {
	now := updateStatus(s.app)
	switch {
	case now.Phase == updater.PhaseReady:
		return say("Update ready")
	case now.Phase == updater.PhaseIdle && now.Available.Version != "":
		return say("Update available")
	}
	return ""
}

// updateNotice shows updateNews at the foot of the sidebar.
func (s *state) updateNotice(cx *core.Scope) core.Node {
	news := core.NewMemo(cx, s.updateNews)
	return core.Show{When: func() bool { return news.Get() != "" }, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Padding: core.Edges{Top: 4, Bottom: 4, Left: 5}, FlexShrink: core.NoShrink}, Children: []core.Node{
			ui.Button{TextFunc: news.Get, TestID: "update-notice", Icon: lucide.CircleArrowUp, Tint: func() core.Color { return core.ColorAccent }, Variant: ui.ButtonGhost, OnPress: s.openUpdate},
		}}
	}}
}

// checkButton looks for a newer version at any time, and stands out once there is one.
func (s *state) checkButton(cx *core.Scope) core.Node {
	news := core.NewMemo(cx, s.updateNews)
	return ui.IconButton{Icon: lucide.CircleArrowUp, LabelFunc: func() string { return cmp.Or(news.Get(), say("Check for updates")) }, TestID: "check-updates", Tint: func() core.Color {
		if news.Get() != "" {
			return core.ColorAccent
		}
		return core.ColorText
	}, OnPress: s.openUpdate}
}
