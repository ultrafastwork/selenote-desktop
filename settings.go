package main

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// The pages of the settings.
const (
	pageSync       = "sync"
	pageKeys       = "keys"
	pageAppearance = "appearance"
	pageBehaviour  = "behaviour"
	pageEditor     = "editor"
	pageDesktop    = "desktop"
	pagePrivacy    = "privacy"
	pageBackup     = "backup"
	pageFiles      = "files"
	pageUpdates    = "updates"
)

const controlWidth = 170

// openSettings shows the settings, at the page they were left.
func (s *state) openSettings() {
	if s.vault != nil && s.screen.GetUntracked() == screenNotes {
		s.openPanel(panelSettings)
	}
}

// fromSettings opens another dialog, which leads back to the settings as it closes.
func (s *state) fromSettings(open func()) {
	open()
	if s.panel.GetUntracked() != panelSettings {
		s.backTo = panelSettings
	}
}

// pick is a control that chooses from a list.
func pick[T comparable](label, id string, of []choice[T], value func() T, set func(T)) core.Node {
	return ui.Select[T]{PopupStyle: solidPopup, Label: label, TestID: id, Options: optionsOf(id, of), Value: value, OnChange: set, Style: core.Style{Width: core.Pt(controlWidth), CornerRadius: 8}}
}

func optionsOf[T comparable](id string, of []choice[T]) []ui.Option[T] {
	options := make([]ui.Option[T], len(of))
	for i, c := range of {
		options[i] = ui.Option[T]{Value: c.value, Label: c.label, TestID: fmt.Sprintf("%s-%d", id, i)}
	}
	return options
}

// settings are the pages and all that is on them.
func (s *state) settings(cx *core.Scope) []ui.SettingsCategory {
	toggle := func(label, id string, on func(prefs) bool, set func(*prefs, bool)) core.Node {
		return ui.Switch{Label: label, TestID: id, Checked: func() bool { return on(s.prefs.Get()) }, OnChange: func(v bool) { s.prefer(func(p *prefs) { set(p, v) }) }}
	}
	online := func() bool { return !s.signedOut.Get() && !s.gone.Get() }
	needsServer := func(text, id string, do func()) core.Node {
		return ui.Button{Text: text, TestID: id, Variant: ui.ButtonSecondary, Disabled: func() bool { return !online() }, OnPress: func() { s.fromSettings(do) }}
	}
	button := func(text, id string, do func()) core.Node {
		return ui.Button{Text: text, TestID: id, Variant: ui.ButtonSecondary, OnPress: func() { s.fromSettings(do) }}
	}
	open := func(p panel) func() { return func() { s.openPanel(p) } }

	var themes []choice[int]
	for i, l := range looks {
		themes = append(themes, choice[int]{i, say(l.label)})
	}
	now := time.Now()
	var days []choice[string]
	for _, d := range dates {
		days = append(days, choice[string]{d.name, dated(now, d.long)})
	}

	places := []choice[string]{{"", say("None")}}
	for _, b := range shelve(s.notebooks.GetUntracked()) {
		places = append(places, choice[string]{b.ID, notebookPath(b.ID, s.notebooks.GetUntracked())})
	}

	var groups []ui.SettingsGroup
	account := []ui.SettingsItem{{ID: "account", Title: say("Sync account"), Description: say("Keep your notes on more than one device. Your server stores only encrypted notes."), Control: button(say("Turn on sync…"), "connect-sync", open(panelConnect))}}
	if s.server.GetUntracked() != "" {
		account = []ui.SettingsItem{
			{ID: "account", Title: say("Sync account"), DescriptionFunc: func() string { return sayf("Signed in as %s on %s", s.email.Get(), s.server.Get()) }, Control: button(say("Manage…"), "account", open(panelAccount))},
			{ID: "now", Title: say("Sync now"), DescriptionFunc: s.status.Get, Keywords: []string{"server", "refresh"}, Control: core.Dynamic(func(*core.Scope) core.Node {
				if s.signedOut.Get() {
					return button(say("Sign in again…"), "sign-in-again", open(panelReconnect))
				}
				if s.gone.Get() {
					return button(say("Choose…"), "choose-gone", open(panelGone))
				}
				if s.restored.Get() {
					return button(say("Go on…"), "go-on", open(panelRestored))
				}
				return ui.Button{Text: say("Sync"), TestID: "sync-now", Variant: ui.ButtonSecondary, Disabled: s.syncing.Get, OnPress: s.sync}
			})},
			{ID: "devices", Title: say("Signed-in devices"), Description: say("See which devices sync with your account, and sign one out."), Keywords: []string{"sessions", "computer", "log out", "lost"}, Control: needsServer(say("Show…"), "devices", s.openDevices)},
		}
		groups = []ui.SettingsGroup{{Title: say("Account"), Items: []ui.SettingsItem{
			{ID: "delete-account", Title: say("Delete account"), Description: say("Deletes your account and its notes from the server. Your devices keep theirs."), Keywords: []string{"remove", "erase"}, Control: needsServer(say("Delete…"), "delete-account", open(panelDeleteAccount))},
		}}}
	}
	groups = append([]ui.SettingsGroup{{Title: say("Sync"), Items: account}}, groups...)

	hide := ui.SettingsItem{ID: "hide", Title: say("Hide from screenshots"), Description: say("Keeps this window out of screenshots, recordings and screen sharing."), Keywords: []string{"privacy", "capture"},
		Control: toggle(say("Hide from screenshots"), "hide", func(p prefs) bool { return p.Hidden }, func(p *prefs, on bool) { p.Hidden = on })}
	if !desktop.CanExcludeWindowsFromCapture(s.window) {
		hide.Description, hide.Control = say("This computer cannot keep a window out of screenshots."), ui.Switch{Label: say("Hide from screenshots"), TestID: "hide", Checked: func() bool { return false }, Disabled: func() bool { return true }}
	}

	atLogin := core.NewSignal(cx, false)
	desktop.LaunchAtLogin(cx, atLogin.Set)

	return []ui.SettingsCategory{
		{ID: pageSync, Section: say("Account"), Title: say("Sync"), Icon: lucide.RefreshCw, Groups: groups},
		{ID: pageKeys, Section: say("Account"), Title: say("Password and recovery"), Icon: lucide.KeyRound, Groups: []ui.SettingsGroup{{Title: say("Password and recovery"), Items: []ui.SettingsItem{
			{ID: "password", Title: say("Password"), Description: say("It opens your notes on every device."), Control: button(say("Change…"), "change-password", open(panelPassword))},
			{ID: "recovery", Title: say("Recovery key"), Description: say("Make a new one if you lost yours or someone may have seen it."), Control: button(say("Make new key…"), "new-recovery", open(panelRecovery))},
		}}}},

		{ID: pageAppearance, Section: say("Customization"), Title: say("Appearance"), Icon: lucide.Palette, Groups: []ui.SettingsGroup{{Title: say("General"), Items: []ui.SettingsItem{
			{ID: "language", Title: say("Language"), Description: say("Of the app. Your notes stay as you wrote them."), Keywords: []string{"language", "bahasa", "indonesia", "english"},
				Control: pick(say("Language"), "language", translated(languages), func() string { return s.prefs.Get().Language }, func(v string) { s.prefer(func(p *prefs) { p.Language = v }) })},
		}}, {Title: say("Theme"), Items: []ui.SettingsItem{
			{ID: "theme", Title: say("Color scheme"), Description: say("Light, dark, or whichever Windows uses."), Keywords: []string{"dark mode"},
				Control: pick(say("Color scheme"), "theme", themes, func() int { return look(s.app) }, func(i int) { setLook(s.app, i) })},
			{ID: "colors", Title: say("Theme"), Description: say("The colors of the app, each with a light and a dark side."), Keywords: []string{"colors", "accent"},
				Control: pick(say("Theme"), "colors", translated(themeChoices()), func() string { return s.prefs.Get().Theme }, func(v string) { s.prefer(func(p *prefs) { p.Theme = v }) })},
			{ID: "zoom", Title: say("Text size"), Description: say("Of all text in the app, notes too. Ctrl with +, - or 0 does the same."), Keywords: []string{"zoom", "larger", "smaller"},
				Control: pick(say("Text size"), "zoom", translated(zooms), func() int { return s.prefs.Get().Zoom }, func(v int) { s.prefer(func(p *prefs) { p.Zoom = v }) })},
		}}}},
		{ID: pageBehaviour, Section: say("Customization"), Title: say("Behaviour"), Icon: lucide.SlidersHorizontal, Groups: []ui.SettingsGroup{
			{Title: say("General"), Items: []ui.SettingsItem{
				{ID: "first-tab", Title: say("First sidebar tab"), Description: say("The tab that shows when you unlock."),
					Control: pick(say("First sidebar tab"), "first-tab", translated(firstTabs), func() string { return s.prefs.Get().FirstTab }, func(v string) { s.prefer(func(p *prefs) { p.FirstTab = v }) })},
			}},
			{Title: say("Date and time"), Items: []ui.SettingsItem{
				{ID: "date", Title: say("Date format"), Description: say("How days are written."),
					Control: pick(say("Date format"), "date", days, func() string { return s.prefs.Get().Date }, func(v string) { s.prefer(func(p *prefs) { p.Date = v }) })},
				{ID: "clock", Title: say("Time format"), Description: say("How the time of day is written."),
					Control: pick(say("Time format"), "clock", translated(clocks), func() string { return s.prefs.Get().Clock }, func(v string) { s.prefer(func(p *prefs) { p.Clock = v }) })},
			}},
			{Title: say("Trash"), Items: []ui.SettingsItem{
				{ID: "trash", Title: say("Empty the trash"), Description: say("Deletes notes forever, on all your devices, once they have been in the trash this long."), Keywords: []string{"clear", "delete"},
					Control: pick(say("Empty the trash"), "trash-days", translated(trashTimes), func() int { return s.prefs.Get().TrashDays }, s.keepTrash)},
			}},
		}},
		{ID: pageEditor, Section: say("Customization"), Title: say("Editor"), Icon: lucide.PenLine, Groups: []ui.SettingsGroup{
			{Title: say("Text"), Items: []ui.SettingsItem{
				{ID: "font", Title: say("Font"), Description: say("The font of your notes."),
					Control: pick(say("Font"), "font", translated(fonts), func() string { return s.prefs.Get().Font }, func(v string) { s.prefer(func(p *prefs) { p.Font = v }) })},
				{ID: "font-size", Title: say("Font size"), Description: sayf("From %d to %d.", minFont, maxFont),
					Control: ui.NumberInput{Label: say("Font size"), TestID: "font-size", Min: minFont, Max: maxFont, Value: func() float64 { return float64(s.prefs.Get().FontSize) }, OnChange: func(v float64) { s.prefer(func(p *prefs) { p.FontSize = int(v) }) }, Style: core.Style{Width: core.Pt(80)}}},
				{ID: "line-height", Title: say("Line height"), Description: say("The space between lines."),
					Control: pick(say("Line height"), "line-height", translated(lineHeights), func() string { return s.prefs.Get().LineHeight }, func(v string) { s.prefer(func(p *prefs) { p.LineHeight = v }) })},
			}},
			{Title: say("Writing"), Items: []ui.SettingsItem{
				{ID: "new-title", Title: say("Title of a new note"), Description: say("What a note is called until you name it."),
					Control: pick(say("Title of a new note"), "new-title", translated(newTitles), func() string { return s.prefs.Get().NewTitle }, func(v string) { s.prefer(func(p *prefs) { p.NewTitle = v }) })},
				{ID: "new-notebook", Title: say("Notebook for new notes"), Description: say("Where a note goes that you do not start in a notebook. All your devices use the same one."), Keywords: []string{"default"},
					Control: pick(say("Notebook for new notes"), "default-notebook", places, s.usual.Get, s.useNotebook)},
				{ID: "spelling", Title: say("Spell check"), Description: say("Underlines words that are written wrong. Windows checks them on this computer, and none is sent anywhere."), Keywords: []string{"spelling", "typo"},
					Control: toggle(say("Spell check"), "spelling", func(p prefs) bool { return !p.NoSpelling }, func(p *prefs, on bool) { p.NoSpelling = !on })},
				{ID: "languages", Title: say("Languages and your words"), Description: say("What the spell check knows."), Keywords: []string{"dictionary", "spelling"}, Control: button(say("Choose…"), "choose-spelling", s.openSpelling)},
				{ID: "tools", Title: say("Toolbar buttons"), Description: say("Which formatting has a button over the note."), Keywords: []string{"formatting", "customize"}, Control: button(say("Choose…"), "choose-tools", open(panelTools))},
				{ID: "small-pictures", Title: say("Make pictures smaller"), Description: say("Fits new pictures into 2000 pixels, which saves space and makes sync faster. The original is not kept. Pictures already in your notes do not change."), Keywords: []string{"image", "compress", "photo"},
					Control: toggle(say("Make pictures smaller"), "small-pictures", func(p prefs) bool { return p.SmallPictures }, func(p *prefs, on bool) { p.SmallPictures = on })},
				{ID: "markdown", Title: say("Markdown shortcuts"), Description: say("Turns what you type, such as # or **bold**, into formatting."),
					Control: toggle(say("Markdown shortcuts"), "markdown", func(p prefs) bool { return !p.NoMarkdown }, func(p *prefs, on bool) { p.NoMarkdown = !on })},
			}},
		}},
		{ID: pageDesktop, Section: say("Customization"), Title: say("Desktop"), Icon: lucide.Monitor, Groups: []ui.SettingsGroup{{Title: say("Desktop"), Items: []ui.SettingsItem{
			{ID: "login", Title: say("Start with Windows"), Description: say("Opens Selenote, locked, when you sign in to Windows."), Keywords: []string{"startup", "login"},
				Control: ui.Switch{Label: say("Start with Windows"), TestID: "at-login", Checked: atLogin.Get, OnChange: func(on bool) {
					desktop.SetLaunchAtLogin(cx, on)
					desktop.LaunchAtLogin(cx, atLogin.Set) // Windows can refuse
				}}},
			{ID: "minimize", Title: say("Minimize to the system tray"), Description: say("The minimize button hides the window behind an icon by the clock."),
				Control: toggle(say("Minimize to the system tray"), "minimize-tray", func(p prefs) bool { return p.MinimizeToTray }, func(p *prefs, on bool) { p.MinimizeToTray = on })},
			{ID: "close", Title: say("Close to the system tray"), Description: say("The close button hides the window too, and Selenote keeps running. Your notes still lock by themselves."),
				Control: toggle(say("Close to the system tray"), "close-tray", func(p prefs) bool { return p.CloseToTray }, func(p *prefs, on bool) { p.CloseToTray = on })},
		}}}},

		{ID: pagePrivacy, Section: say("Privacy and security"), Title: say("Lock and privacy"), Icon: lucide.ShieldCheck, Groups: []ui.SettingsGroup{
			{Title: say("Lock"), Items: []ui.SettingsItem{
				{ID: "lock", Title: say("Lock when you are away"), Description: say("How long the computer may go unused before Selenote asks for your password."), Keywords: []string{"timeout", "idle"},
					Control: pick(say("Lock when you are away"), "lock-after", translated(lockTimes), func() int { return s.prefs.Get().LockAfter }, func(v int) { s.prefer(func(p *prefs) { p.LockAfter = v }) })},
			}},
			{Title: say("Locked notes"), Items: s.lockSettings(button)},
			{Title: say("Privacy"), Items: []ui.SettingsItem{hide,
				{ID: "reminder-titles", Title: say("Titles in reminders"), Description: say("Shows the note's title in the notification. Others may see it on your screen, and Windows keeps it in its list of notifications. While Selenote is locked, a notification never has a title."), Keywords: []string{"notification", "reminder"},
					Control: toggle(say("Titles in reminders"), "reminder-titles", func(p prefs) bool { return p.ReminderTitles }, func(p *prefs, on bool) { p.ReminderTitles = on })},
			}},
		}},

		{ID: pageBackup, Section: say("Your notes"), Title: say("Backup"), Icon: lucide.DatabaseBackup, Groups: []ui.SettingsGroup{{Title: say("Backup"), Items: s.backupItems(button)}}},
		{ID: pageFiles, Section: say("Your notes"), Title: say("Import and export"), Icon: lucide.ArrowDownUp, Groups: []ui.SettingsGroup{{Title: say("Import and export"), Items: []ui.SettingsItem{
			{ID: "import", Title: say("Import notes"), Description: say("From Notesnook, or from a file that Selenote exported."), Control: button(say("Import…"), "import", s.openImport)},
			{ID: "export", Title: say("Export notes"), Description: say("Saves all your notes and attachments in one file, which is not encrypted."), Control: button(say("Export…"), "export", s.openExport)},
		}}, {Title: say("Attachments"), Items: []ui.SettingsItem{
			{ID: "attachments", Title: say("All attachments"), Description: say("The pictures and files in your notes, their size, and the notes that have them."), Control: button(say("Show…"), "attachments", s.openAttached)},
		}}}},

		{ID: pageUpdates, Section: say("About"), Title: say("Updates"), Icon: lucide.CloudDownload, Groups: []ui.SettingsGroup{{Title: say("Updates"), Items: s.updateItems(cx)}}},
	}
}

// settingsPanel is the settings: pages at the left, and the rows of one, or of a search, at the right.
func (s *state) settingsPanel(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	line := func() core.Style { return core.Style{BorderColor: colors.Line()} }
	query := core.NewSignal(cx, "")
	pages := s.settings(cx)
	shown := func() ui.SettingsCategory {
		for _, p := range pages {
			if p.ID == s.page.Get() {
				return p
			}
		}
		return pages[0]
	}
	var sections []ui.SidebarSection
	for i, p := range pages {
		if i == 0 || p.Section != pages[i-1].Section {
			sections = append(sections, ui.SidebarSection{Title: p.Section})
		}
		last := &sections[len(sections)-1]
		last.Items = append(last.Items, ui.SidebarItem{ID: p.ID, Text: p.Title, Icon: p.Icon, TestID: "page-" + p.ID, IconTint: tint(func() bool { return query.Get() == "" && s.page.Get() == p.ID })})
	}
	heading := func(text string) core.Node {
		return core.Text{Content: text, Role: core.RoleHeader, Style: ui.TypeCaption.Merge(core.Style{FontWeight: core.FontWeightSemibold, Color: core.ColorAccent, Padding: core.Edges{Top: 18, Bottom: 2}})}
	}
	rows := func() core.Node {
		found := ui.SearchSettings(pages, query.Get())
		page := s.page.Get()
		var out core.Group
		last := ui.SettingsResult{Category: -1}
		for _, r := range found {
			p := pages[r.Category]
			if query.Get() == "" && p.ID != page {
				continue
			}
			g := p.Groups[r.Group]
			if r.Category != last.Category || r.Group != last.Group {
				title := g.Title
				if query.Get() != "" && p.Title != title {
					title = p.Title + " › " + title
				}
				if title != p.Title || query.Get() != "" { // the page says it already
					out = append(out, heading(title))
				}
			}
			last = r
			it := g.Items[r.Item]
			about := it.DescriptionFunc
			if about == nil {
				about = func() string { return it.Description }
			}
			out = append(out, core.View{TestID: "setting-" + it.ID, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 20, MinHeight: core.Pt(58), Padding: core.Symmetric(10, 0), Borders: core.Edges{Bottom: 1}}, StyleFunc: line, Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 2}, Children: []core.Node{
					core.Text{Content: it.Title, Style: ui.TypeBody.Merge(core.Style{FontWeight: core.FontWeightSemibold})},
					core.Text{ContentFunc: about, Style: ui.TypeCaption.Merge(core.Style{LineHeight: 17, Color: core.ColorTextMuted})},
				}},
				core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{it.Control}},
			}})
		}
		if len(out) == 0 {
			return core.Text{TestID: "no-settings", Content: say("No settings match."), Style: ui.TypeBody.Merge(core.Style{Padding: core.Edges{Top: 20}, Color: core.ColorTextMuted})}
		}
		return out
	}
	window := cx.Env().Window
	return ui.Dialog{Open: func() bool { return true }, Label: say("Settings"), TestID: "settings", Bare: true,
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				s.openPanel(panelNone)
			}
		},
		Children: []core.Node{core.View{Style: core.Style{Direction: core.Row, MinHeight: core.Pt(0), FlexShrink: core.Shrink(1)}, StyleFunc: func() core.Style {
			w := window()
			return core.Style{Width: core.Pt(min(900, w.Width-48)), Height: core.Pt(min(620, w.Height-64))}
		}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(navWidth), FlexShrink: core.NoShrink, MinHeight: core.Pt(0), Borders: core.Edges{Right: 1}}, StyleFunc: func() core.Style {
				return core.Style{Background: colors.Surface(), BorderColor: colors.Line()}
			}, Children: []core.Node{
				core.View{Style: core.Style{Padding: core.Edges{Top: 12, Bottom: 8, Left: 10, Right: 10}, FlexShrink: core.NoShrink}, Children: []core.Node{
					ui.Input{Label: say("Search settings"), Placeholder: say("Search settings"), TestID: "search-settings", Value: query.Get, OnChange: query.Set}}},
				ui.Sidebar{Sections: sections, Selected: func() string {
					if query.Get() != "" {
						return ""
					}
					return s.page.Get()
				}, OnSelect: func(id string) {
					query.Set("")
					s.page.Set(id)
				}},
			}},
			core.View{Style: fill, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexShrink: core.NoShrink, Padding: core.Edges{Top: 12, Bottom: 2, Left: 24, Right: 12}}, Children: []core.Node{
					core.Text{TestID: "settings-title", Role: core.RoleHeader, MaxLines: 1, ContentFunc: func() string {
						if query.Get() != "" {
							return say("Search results")
						}
						return shown().Title
					}, Style: ui.TypeHeading.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})},
					ui.IconButton{Icon: lucide.X, Label: say("Close"), TestID: "close-settings", OnPress: func() { s.openPanel(panelNone) }},
				}},
				core.Scroll{Style: fill, Children: []core.Node{core.View{Style: core.Style{Padding: core.Edges{Left: 24, Right: 24, Bottom: 24}}, Children: []core.Node{
					s.issue(cx),
					core.Dynamic(func(*core.Scope) core.Node { return rows() }),
				}}}},
			}},
		}}},
	}
}

// keepTrash sets how long notes stay in the trash. It asks first if that deletes some of them at once.
func (s *state) keepTrash(days int) {
	if n := len(overdue(s.vault.Notes(""), days, time.Now())); n > 0 {
		s.shorten.Set(shorten{days, n})
		return
	}
	s.prefer(func(p *prefs) { p.TrashDays = days })
}

// shorten is a time in the trash to confirm, and how many notes it deletes now.
type shorten struct{ days, notes int }

func (s *state) shortenDialog() core.Node {
	return ui.AlertDialog{Open: func() bool { return s.shorten.Get().notes > 0 }, OnOpenChange: func(open bool, _ base.Reason) {
		if !open {
			s.shorten.Set(shorten{})
		}
	},
		TitleFunc: func() string { return sayf("Delete %s forever now?", plural(s.shorten.Get().notes, "note")) },
		DescriptionFunc: func() string {
			return sayf("In the trash for more than %s already. This removes them from all your devices and cannot be undone.", plural(s.shorten.Get().days, "day"))
		},
		Actions: []ui.AlertAction{
			{Text: say("Cancel"), Variant: ui.ButtonSecondary, Role: core.AlertCancel},
			{Text: say("Delete forever"), Variant: ui.ButtonDanger, Role: core.AlertDestructive, TestID: "confirm-shorten", OnPress: func() {
				days := s.shorten.GetUntracked().days
				s.prefer(func(p *prefs) { p.TrashDays = days })
				s.clean()
			}},
		}}
}
