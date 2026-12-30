package main

import (
	"encoding/json"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// prefsKey is where the preferences are in NSGo's storage, which is not encrypted: they are choices from lists and never a word the user wrote.
const prefsKey = "preferences"

// prefs is what the user chose in the settings, for this device. The zero value of each stands for the first choice.
type prefs struct {
	// LockAfter is how many minutes the computer may be left alone before the vault locks.
	LockAfter int `json:"lockAfter,omitempty"`
	// CloseLocks is how many minutes the app may go unused before the locked notes close.
	CloseLocks int `json:"closeLocks,omitempty"`
	// Hidden keeps the window out of screenshots.
	Hidden bool `json:"hidden,omitempty"`

	Font       string `json:"font,omitempty"`
	FontSize   int    `json:"fontSize,omitempty"`
	LineHeight string `json:"lineHeight,omitempty"`
	NewTitle   string `json:"newTitle,omitempty"`
	NoMarkdown bool   `json:"noMarkdown,omitempty"`
	// Languages are the tags of those that words are checked in, with commas between, "" for the user's in Windows.
	NoSpelling bool   `json:"noSpelling,omitempty"`
	Languages  string `json:"spellLanguages,omitempty"`
	// Outline shows the table of contents beside a note.
	Outline bool `json:"outline,omitempty"`
	// Language is what the app speaks, "" for that of Windows.
	Language string `json:"language,omitempty"`
	// Theme is the name of the colors, and Zoom the size of all text in percent, 0 for the usual.
	Theme string `json:"theme,omitempty"`
	Zoom  int    `json:"zoom,omitempty"`
	// SmallPictures makes pictures smaller as they are attached.
	SmallPictures bool `json:"smallPictures,omitempty"`
	// Tools are the IDs of the toolbar's buttons with commas between, "" for the usual ones.
	Tools string `json:"tools,omitempty"`

	FirstTab string `json:"firstTab,omitempty"`
	Date     string `json:"date,omitempty"`
	Clock    string `json:"clock,omitempty"`
	// TrashDays is how long a note stays in the trash, 0 for ever.
	TrashDays int `json:"trashDays,omitempty"`

	// ReminderTitles has a notification say which note it is about.
	ReminderTitles bool `json:"reminderTitles,omitempty"`

	MinimizeToTray bool `json:"minimizeToTray,omitempty"`
	CloseToTray    bool `json:"closeToTray,omitempty"`
}

// choice is one of what a setting can be.
type choice[T comparable] struct {
	value T
	label string
}

const (
	minFont, maxFont, usualFont = 12, 24, 15
	usualLock                   = 10
	usualClose                  = 5
)

var (
	lockTimes   = []choice[int]{{1, later("1 minute")}, {2, later("2 minutes")}, {5, later("5 minutes")}, {10, later("10 minutes")}, {15, later("15 minutes")}, {30, later("30 minutes")}, {60, later("1 hour")}}
	fonts       = []choice[string]{{"", later("Sans serif")}, {"serif", later("Serif")}, {"mono", later("Monospace")}}
	lineHeights = []choice[string]{{"compact", later("Compact")}, {"", later("Normal")}, {"wide", later("Wide")}}
	newTitles   = []choice[string]{{"", later("Empty")}, {"date", later("Date")}, {"datetime", later("Date and time")}}
	firstTabs   = []choice[string]{{"", later("Home")}, {tabNotebooks, later("Notebooks")}, {tabTags, later("Tags")}}
	clocks      = []choice[string]{{"", later("24-hour")}, {"12", later("12-hour")}}
	trashTimes  = []choice[int]{{0, later("Never")}, {7, later("After 7 days")}, {30, later("After 30 days")}, {90, later("After 90 days")}, {365, later("After 1 year")}}
)

// dates are the ways to write a day, by name: in full, and within this year.
var dates = []struct{ name, long, short string }{
	{"", "2 Jan 2006", "2 Jan"},
	{"month", "Jan 2, 2006", "Jan 2"},
	{"iso", "2006-01-02", "2006-01-02"},
	{"dmy", "02/01/2006", "02/01/2006"},
	{"mdy", "01/02/2006", "01/02/2006"},
}

// known is v if it is one of the choices, else the usual one.
func known[T comparable](v, usual T, of []choice[T]) T {
	for _, c := range of {
		if c.value == v {
			return v
		}
	}
	return usual
}

// checked replaces what no list offers, as after an older version ran or the file was changed.
func (p prefs) checked() prefs {
	p.LockAfter = known(p.LockAfter, usualLock, lockTimes)
	p.CloseLocks = known(p.CloseLocks, usualClose, lockTimes)
	p.Font = known(p.Font, "", fonts)
	if p.FontSize < minFont || p.FontSize > maxFont {
		p.FontSize = usualFont
	}
	p.LineHeight = known(p.LineHeight, "", lineHeights)
	p.NewTitle = known(p.NewTitle, "", newTitles)
	p.FirstTab = known(p.FirstTab, "", firstTabs)
	p.Clock = known(p.Clock, "", clocks)
	p.TrashDays = known(p.TrashDays, 0, trashTimes)
	p.Tools = checkedTools(p.Tools)
	if !languageTags.MatchString(p.Languages) {
		p.Languages = ""
	}
	p.Theme = known(p.Theme, "", themeChoices())
	p.Zoom = known(p.Zoom, 0, zooms)
	p.Language = known(p.Language, "", languages)
	return p
}

func loadPrefs(app *core.Scope) prefs {
	var p prefs
	if text, ok := app.Storage().GetItem(prefsKey); ok && json.Unmarshal([]byte(text), &p) != nil {
		p = prefs{}
	}
	return p.checked()
}

// prefer changes a preference and keeps it for the next start.
func (s *state) prefer(change func(*prefs)) {
	p := s.prefs.GetUntracked()
	change(&p)
	p = p.checked()
	text, err := json.Marshal(p)
	if err == nil {
		err = s.app.Storage().SetItem(prefsKey, string(text))
	}
	if err != nil {
		s.problem.Set(say("This setting could not be kept."))
		return
	}
	s.problem.Set("")
	s.prefs.Set(p)
}

func (p prefs) date() (long, short string) {
	for _, d := range dates {
		if d.name == p.Date {
			return d.long, d.short
		}
	}
	return dates[0].long, dates[0].short
}

// day writes a day in full.
func (p prefs) day(at time.Time) string {
	long, _ := p.date()
	return dated(at, long)
}

func (p prefs) clock(at time.Time) string {
	if p.Clock == "12" {
		return at.Format("3:04 PM")
	}
	return at.Format("15:04")
}

// when is the time of today, else the day.
func (p prefs) when(at, now time.Time) string {
	at = at.In(now.Location())
	_, short := p.date()
	switch {
	case now.Format(time.DateOnly) == at.Format(time.DateOnly):
		return p.clock(at)
	case now.Year() == at.Year():
		return dated(at, short)
	}
	return p.day(at)
}

// title is what a new note is called.
func (p prefs) title(now time.Time) string {
	switch p.NewTitle {
	case "date":
		return p.day(now)
	case "datetime":
		return p.day(now) + " " + p.clock(now)
	}
	return ""
}

// text is the type of a note's text.
func (p prefs) text() core.Style {
	ratio := map[string]float64{"compact": 1.4, "": 1.65, "wide": 2}[p.LineHeight]
	return core.Style{FontFamily: families[p.Font], FontSize: core.Points(p.FontSize), LineHeight: core.Points(math.Round(float64(p.FontSize) * ratio))}
}

// written is what an open editor was built with and cannot follow.
func (p prefs) written() prefs {
	return prefs{Font: p.Font, FontSize: p.FontSize, LineHeight: p.LineHeight, NoMarkdown: p.NoMarkdown}
}

// follow has the app do what the preferences say, from the start and after each change.
func (s *state) follow() {
	app := s.app
	minutes := core.NewMemo(app, func() int { return s.prefs.Get().LockAfter })
	var stop func()
	app.Effect(func() {
		if stop != nil {
			stop()
		}
		stop = desktop.WatchIdle(app, time.Duration(minutes.Get())*time.Minute, func(idle bool) {
			if idle {
				s.lock()
			}
		})
	})

	inTray := core.NewMemo(app, func() bool { p := s.prefs.Get(); return p.MinimizeToTray || p.CloseToTray })
	app.Effect(func() {
		on := inTray.Get()
		app.Untrack(func() {
			if on && s.tray == nil {
				s.tray = s.newTray()
			} else if !on && s.tray != nil {
				s.tray.Remove()
				s.tray = nil
			}
		})
	})
}

// followIn is follow for what needs the window.
func (s *state) followIn(window *core.Scope) {
	hidden := core.NewMemo(window, func() bool { return s.prefs.Get().Hidden })
	was := false
	window.Effect(func() {
		if on := hidden.Get(); on != was {
			was = on
			desktop.SetWindowExcludedFromCapture(window, on)
		}
	})
	w := desktop.CurrentWindow(window) // the main one is not known as such while its first view is built
	w.OnClosing(window, func(c *desktop.WindowClosing) {
		if s.tray != nil && s.prefs.GetUntracked().CloseToTray {
			c.Cancel()
			w.Hide()
		}
	})
	window.Effect(func() {
		if desktop.Minimized(window) && s.tray != nil && s.prefs.GetUntracked().MinimizeToTray {
			w.Hide()
		}
	})
}

// newTray is the icon that brings back a window hidden behind it.
func (s *state) newTray() *desktop.Tray {
	return desktop.NewTray(s.app, desktop.TrayOptions{
		Tooltip: "Selenote",
		View: func(cx *core.Scope) core.Node {
			return core.Icon{SVG: lucide.LockKeyhole(), Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}, StyleFunc: func() core.Style {
				if cx.Dark() {
					return core.Style{Color: core.RGB(0xffffff)}
				}
				return core.Style{Color: core.RGB(0x1c1c1c)}
			}}
		},
		OnClick: s.showWindow,
		Menu: func() []desktop.MenuItem {
			return []desktop.MenuItem{
				{Label: say("Open Selenote"), OnSelect: s.showWindow},
				{Label: say("Lock"), Disabled: s.screen.GetUntracked() != screenNotes, OnSelect: s.lock},
				{Separator: true},
				{Label: say("Quit Selenote"), Role: desktop.MenuQuit},
			}
		},
	})
}

func (s *state) showWindow() {
	if s.window == nil {
		return
	}
	w := desktop.CurrentWindow(s.window)
	w.Show()
	w.Focus()
}

// overdue are the notes that have been in the trash for more than some days.
func overdue(notes []vault.Note, days int, now time.Time) []string {
	if days <= 0 {
		return nil
	}
	var out []string
	for _, n := range notes {
		if !n.Trashed.IsZero() && n.Trashed.Before(now.AddDate(0, 0, -days)) {
			out = append(out, n.ID)
		}
	}
	return out
}

const cleanEvery = time.Hour

// clean puts expired notes in the trash and deletes what has been in the trash for as long as the user chose, now and every hour while the vault is open. A note restored on another device meanwhile comes back with the next sync.
func (s *state) clean() {
	if s.vault == nil {
		return
	}
	if s.stopClean != nil {
		s.stopClean()
	}
	s.stopClean = s.after(cleanEvery, s.clean)
	s.expire()
	if ids := overdue(s.vault.Notes(""), s.prefs.GetUntracked().TrashDays, time.Now()); len(ids) > 0 {
		s.deleteForever(ids...)
	}
}
