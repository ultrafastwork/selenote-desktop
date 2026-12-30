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
	options := make([]ui.Option[T], len(of))
	for i, c := range of {
		options[i] = ui.Option[T]{Value: c.value, Label: c.label, TestID: fmt.Sprintf("%s-%d", id, i)}
	}
	return ui.Select[T]{Label: label, TestID: id, Options: options, Value: value, OnChange: set, Style: core.Style{Width: core.Pt(controlWidth), CornerRadius: 8}}
}

// settings are the pages and all that is on them.
func (s *state) settings(cx *core.Scope) []ui.SettingsCategory {
	toggle := func(label, id string, on func(prefs) bool, set func(*prefs, bool)) core.Node {
		return ui.Switch{Label: label, TestID: id, Checked: func() bool { return on(s.prefs.Get()) }, OnChange: func(v bool) { s.prefer(func(p *prefs) { set(p, v) }) }}
	}
	button := func(text, id string, do func()) core.Node {
		return ui.Button{Text: text, TestID: id, Variant: ui.ButtonSecondary, OnPress: func() { s.fromSettings(do) }}
	}
	open := func(p panel) func() { return func() { s.openPanel(p) } }

	var themes []choice[int]
	for i, l := range looks {
		themes = append(themes, choice[int]{i, l.label})
	}
	now := time.Now()
	var days []choice[string]
	for _, d := range dates {
		days = append(days, choice[string]{d.name, now.Format(d.long)})
	}

	places := []choice[string]{{"", "None"}}
	for _, b := range shelve(s.notebooks.GetUntracked()) {
		places = append(places, choice[string]{b.ID, notebookPath(b.ID, s.notebooks.GetUntracked())})
	}

	account := []ui.SettingsItem{{ID: "account", Title: "Sync account", Description: "Keep your notes on more than one device. Your server stores only encrypted notes.", Control: button("Turn on sync…", "connect-sync", open(panelConnect))}}
	if s.server.GetUntracked() != "" {
		account = []ui.SettingsItem{
			{ID: "account", Title: "Sync account", DescriptionFunc: func() string { return "Signed in as " + s.email.Get() + " on " + s.server.Get() }, Control: button("Manage…", "account", open(panelAccount))},
			{ID: "now", Title: "Sync now", DescriptionFunc: s.status.Get, Keywords: []string{"server", "refresh"}, Control: core.Dynamic(func(*core.Scope) core.Node {
				if s.signedOut.Get() {
					return button("Sign in again…", "sign-in-again", open(panelReconnect))
				}
				return ui.Button{Text: "Sync", TestID: "sync-now", Variant: ui.ButtonSecondary, Disabled: s.syncing.Get, OnPress: s.sync}
			})},
		}
	}

	hide := ui.SettingsItem{ID: "hide", Title: "Hide from screenshots", Description: "Keeps this window out of screenshots, recordings and screen sharing.", Keywords: []string{"privacy", "capture"},
		Control: toggle("Hide from screenshots", "hide", func(p prefs) bool { return p.Hidden }, func(p *prefs, on bool) { p.Hidden = on })}
	if !desktop.CanExcludeWindowsFromCapture(s.window) {
		hide.Description, hide.Control = "This computer cannot keep a window out of screenshots.", ui.Switch{Label: "Hide from screenshots", TestID: "hide", Checked: func() bool { return false }, Disabled: func() bool { return true }}
	}

	atLogin := core.NewSignal(cx, false)
	desktop.LaunchAtLogin(cx, atLogin.Set)

	return []ui.SettingsCategory{
		{ID: pageSync, Section: "Account", Title: "Sync", Icon: lucide.RefreshCw, Groups: []ui.SettingsGroup{{Title: "Sync", Items: account}}},
		{ID: pageKeys, Section: "Account", Title: "Password and recovery", Icon: lucide.KeyRound, Groups: []ui.SettingsGroup{{Title: "Password and recovery", Items: []ui.SettingsItem{
			{ID: "password", Title: "Password", Description: "It opens your notes on every device.", Control: button("Change…", "change-password", open(panelPassword))},
			{ID: "recovery", Title: "Recovery key", Description: "Make a new one if you lost yours or someone may have seen it.", Control: button("Make new key…", "new-recovery", open(panelRecovery))},
		}}}},

		{ID: pageAppearance, Section: "Customization", Title: "Appearance", Icon: lucide.Palette, Groups: []ui.SettingsGroup{{Title: "Theme", Items: []ui.SettingsItem{
			{ID: "theme", Title: "Color scheme", Description: "Light, dark, or whichever Windows uses.", Keywords: []string{"dark mode"},
				Control: pick("Color scheme", "theme", themes, func() int { return look(s.app) }, func(i int) { setLook(s.app, i) })},
			{ID: "colors", Title: "Theme", Description: "The colors of the app, each with a light and a dark side.", Keywords: []string{"colors", "accent"},
				Control: pick("Theme", "colors", themeChoices(), func() string { return s.prefs.Get().Theme }, func(v string) { s.prefer(func(p *prefs) { p.Theme = v }) })},
			{ID: "zoom", Title: "Text size", Description: "Of all text in the app, notes too. Ctrl with +, - or 0 does the same.", Keywords: []string{"zoom", "larger", "smaller"},
				Control: pick("Text size", "zoom", zooms, func() int { return s.prefs.Get().Zoom }, func(v int) { s.prefer(func(p *prefs) { p.Zoom = v }) })},
		}}}},
		{ID: pageBehaviour, Section: "Customization", Title: "Behaviour", Icon: lucide.SlidersHorizontal, Groups: []ui.SettingsGroup{
			{Title: "General", Items: []ui.SettingsItem{
				{ID: "first-tab", Title: "First sidebar tab", Description: "The tab that shows when you unlock.",
					Control: pick("First sidebar tab", "first-tab", firstTabs, func() string { return s.prefs.Get().FirstTab }, func(v string) { s.prefer(func(p *prefs) { p.FirstTab = v }) })},
			}},
			{Title: "Date and time", Items: []ui.SettingsItem{
				{ID: "date", Title: "Date format", Description: "How days are written.",
					Control: pick("Date format", "date", days, func() string { return s.prefs.Get().Date }, func(v string) { s.prefer(func(p *prefs) { p.Date = v }) })},
				{ID: "clock", Title: "Time format", Description: "How the time of day is written.",
					Control: pick("Time format", "clock", clocks, func() string { return s.prefs.Get().Clock }, func(v string) { s.prefer(func(p *prefs) { p.Clock = v }) })},
			}},
			{Title: "Trash", Items: []ui.SettingsItem{
				{ID: "trash", Title: "Empty the trash", Description: "Deletes notes forever, on all your devices, once they have been in the trash this long.", Keywords: []string{"clear", "delete"},
					Control: pick("Empty the trash", "trash-days", trashTimes, func() int { return s.prefs.Get().TrashDays }, s.keepTrash)},
			}},
		}},
		{ID: pageEditor, Section: "Customization", Title: "Editor", Icon: lucide.PenLine, Groups: []ui.SettingsGroup{
			{Title: "Text", Items: []ui.SettingsItem{
				{ID: "font", Title: "Font", Description: "The font of your notes.",
					Control: pick("Font", "font", fonts, func() string { return s.prefs.Get().Font }, func(v string) { s.prefer(func(p *prefs) { p.Font = v }) })},
				{ID: "font-size", Title: "Font size", Description: fmt.Sprintf("From %d to %d.", minFont, maxFont),
					Control: ui.NumberInput{Label: "Font size", TestID: "font-size", Min: minFont, Max: maxFont, Value: func() float64 { return float64(s.prefs.Get().FontSize) }, OnChange: func(v float64) { s.prefer(func(p *prefs) { p.FontSize = int(v) }) }, Style: core.Style{Width: core.Pt(80)}}},
				{ID: "line-height", Title: "Line height", Description: "The space between lines.",
					Control: pick("Line height", "line-height", lineHeights, func() string { return s.prefs.Get().LineHeight }, func(v string) { s.prefer(func(p *prefs) { p.LineHeight = v }) })},
			}},
			{Title: "Writing", Items: []ui.SettingsItem{
				{ID: "new-title", Title: "Title of a new note", Description: "What a note is called until you name it.",
					Control: pick("Title of a new note", "new-title", newTitles, func() string { return s.prefs.Get().NewTitle }, func(v string) { s.prefer(func(p *prefs) { p.NewTitle = v }) })},
				{ID: "new-notebook", Title: "Notebook for new notes", Description: "Where a note goes that you do not start in a notebook. All your devices use the same one.", Keywords: []string{"default"},
					Control: pick("Notebook for new notes", "default-notebook", places, s.usual.Get, s.useNotebook)},
				{ID: "spelling", Title: "Spell check", Description: "Underlines words that are written wrong. Windows checks them on this computer, and none is sent anywhere.", Keywords: []string{"spelling", "typo"},
					Control: toggle("Spell check", "spelling", func(p prefs) bool { return !p.NoSpelling }, func(p *prefs, on bool) { p.NoSpelling = !on })},
				{ID: "languages", Title: "Languages and your words", Description: "What the spell check knows.", Keywords: []string{"dictionary", "spelling"}, Control: button("Choose…", "choose-spelling", s.openSpelling)},
				{ID: "tools", Title: "Toolbar buttons", Description: "Which formatting has a button over the note.", Keywords: []string{"formatting", "customize"}, Control: button("Choose…", "choose-tools", open(panelTools))},
				{ID: "small-pictures", Title: "Make pictures smaller", Description: "Fits new pictures into 2000 pixels, which saves space and makes sync faster. The original is not kept. Pictures already in your notes do not change.", Keywords: []string{"image", "compress", "photo"},
					Control: toggle("Make pictures smaller", "small-pictures", func(p prefs) bool { return p.SmallPictures }, func(p *prefs, on bool) { p.SmallPictures = on })},
				{ID: "markdown", Title: "Markdown shortcuts", Description: "Turns what you type, such as # or **bold**, into formatting.",
					Control: toggle("Markdown shortcuts", "markdown", func(p prefs) bool { return !p.NoMarkdown }, func(p *prefs, on bool) { p.NoMarkdown = !on })},
			}},
		}},
		{ID: pageDesktop, Section: "Customization", Title: "Desktop", Icon: lucide.Monitor, Groups: []ui.SettingsGroup{{Title: "Desktop", Items: []ui.SettingsItem{
			{ID: "login", Title: "Start with Windows", Description: "Opens Selenote, locked, when you sign in to Windows.", Keywords: []string{"startup", "login"},
				Control: ui.Switch{Label: "Start with Windows", TestID: "at-login", Checked: atLogin.Get, OnChange: func(on bool) {
					desktop.SetLaunchAtLogin(cx, on)
					desktop.LaunchAtLogin(cx, atLogin.Set) // Windows can refuse
				}}},
			{ID: "minimize", Title: "Minimize to the system tray", Description: "The minimize button hides the window behind an icon by the clock.",
				Control: toggle("Minimize to the system tray", "minimize-tray", func(p prefs) bool { return p.MinimizeToTray }, func(p *prefs, on bool) { p.MinimizeToTray = on })},
			{ID: "close", Title: "Close to the system tray", Description: "The close button hides the window too, and Selenote keeps running. Your notes still lock by themselves.",
				Control: toggle("Close to the system tray", "close-tray", func(p prefs) bool { return p.CloseToTray }, func(p *prefs, on bool) { p.CloseToTray = on })},
		}}}},

		{ID: pagePrivacy, Section: "Privacy and security", Title: "Lock and privacy", Icon: lucide.ShieldCheck, Groups: []ui.SettingsGroup{
			{Title: "Lock", Items: []ui.SettingsItem{
				{ID: "lock", Title: "Lock when you are away", Description: "How long the computer may go unused before Selenote asks for your password.", Keywords: []string{"timeout", "idle"},
					Control: pick("Lock when you are away", "lock-after", lockTimes, func() int { return s.prefs.Get().LockAfter }, func(v int) { s.prefer(func(p *prefs) { p.LockAfter = v }) })},
			}},
			{Title: "Privacy", Items: []ui.SettingsItem{hide}},
		}},

		{ID: pageBackup, Section: "Your notes", Title: "Backup", Icon: lucide.DatabaseBackup, Groups: []ui.SettingsGroup{{Title: "Backup", Items: s.backupItems(button)}}},
		{ID: pageFiles, Section: "Your notes", Title: "Import and export", Icon: lucide.ArrowDownUp, Groups: []ui.SettingsGroup{{Title: "Import and export", Items: []ui.SettingsItem{
			{ID: "import", Title: "Import notes", Description: "From Notesnook, or from a file that Selenote exported.", Control: button("Import…", "import", s.openImport)},
			{ID: "export", Title: "Export notes", Description: "Saves all your notes and attachments in one file, which is not encrypted.", Control: button("Export…", "export", s.openExport)},
		}}, {Title: "Attachments", Items: []ui.SettingsItem{
			{ID: "attachments", Title: "All attachments", Description: "The pictures and files in your notes, their size, and the notes that have them.", Control: button("Show…", "attachments", s.openAttached)},
		}}}},

		{ID: pageUpdates, Section: "About", Title: "Updates", Icon: lucide.CloudDownload, Groups: []ui.SettingsGroup{{Title: "Updates", Items: s.updateItems(cx)}}},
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
			return core.Text{TestID: "no-settings", Content: "No settings match.", Style: ui.TypeBody.Merge(core.Style{Padding: core.Edges{Top: 20}, Color: core.ColorTextMuted})}
		}
		return out
	}
	window := cx.Env().Window
	return ui.Dialog{Open: func() bool { return true }, Label: "Settings", TestID: "settings", Bare: true,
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
					ui.Input{Label: "Search settings", Placeholder: "Search settings", TestID: "search-settings", Value: query.Get, OnChange: query.Set}}},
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
							return "Search results"
						}
						return shown().Title
					}, Style: ui.TypeHeading.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})},
					ui.IconButton{Icon: lucide.X, Label: "Close", TestID: "close-settings", OnPress: func() { s.openPanel(panelNone) }},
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
		TitleFunc: func() string { return "Delete " + plural(s.shorten.Get().notes, "note") + " forever now?" },
		DescriptionFunc: func() string {
			return "In the trash for more than " + plural(s.shorten.Get().days, "day") + " already. This removes them from all your devices and cannot be undone."
		},
		Actions: []ui.AlertAction{
			{Text: "Cancel", Variant: ui.ButtonSecondary, Role: core.AlertCancel},
			{Text: "Delete forever", Variant: ui.ButtonDanger, Role: core.AlertDestructive, TestID: "confirm-shorten", OnPress: func() {
				days := s.shorten.GetUntracked().days
				s.prefer(func(p *prefs) { p.TrashDays = days })
				s.clean()
			}},
		}}
}
