package main

import (
	"cmp"
	"slices"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// reminders is what the app knows of them. Only alarms stays while the vault is locked, and it has no word of a note and does not say which one it is about.
type reminders struct {
	alarms []vault.Reminder
	rung   time.Time // when it was last looked which are due
	stop   func() bool
	due    *core.Signal[[]due]
	shown  map[string]string // the notes that notifications with a title are about, by the notification's ID
	about  []string          // the notes that the dialogs for a reminder and for expiring are about
	muted  *core.Signal[bool]
	// synced says that a sync ended since the vault was opened: what another device changed about a note counts before it expires here.
	synced bool
	asked  bool // whether Windows was asked to let notifications through
}

func newReminders(app *core.Scope) reminders {
	return reminders{rung: app.WallTime(), due: core.NewSignalFunc(app, []due(nil), slices.Equal[[]due]), muted: core.NewSignal(app, false)}
}

// due is a reminder the user has not dealt with.
type due struct {
	id, title string
	at        time.Time
}

const (
	quietNotice  = "reminder"  // the ID of the notification that names no note
	titledNotice = "reminder-" // and with a number, of those that do
	// ringEvery is the longest wait before the clock is read again: a timer does not count while the computer sleeps.
	ringEvery = time.Minute
)

func (s *state) clock() time.Time { return s.app.WallTime().Local() }

// remember takes the reminders of all notes, and looks at them in time.
func (s *state) remember(all []vault.Note) {
	r, now := &s.reminders, s.clock()
	r.alarms = nil
	var list []due
	for _, n := range all {
		if n.Reminder.IsZero() || !n.Trashed.IsZero() {
			continue
		}
		r.alarms = append(r.alarms, n.Reminder)
		if at := n.Reminder.Due(now); !at.IsZero() {
			list = append(list, due{n.ID, heading(n), at})
		}
	}
	slices.SortFunc(list, func(a, b due) int { return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.id, b.id)) })
	r.due.Set(list)
	if len(r.alarms) > 0 && !r.asked { // they may come from another device or a file, with no dialog that asks
		r.asked = true
		s.app.RequestNotificationPermission(nil)
	}
	s.wind()
}

// wind sets the timer for the next reminder.
func (s *state) wind() {
	r, now := &s.reminders, s.clock()
	if r.stop != nil {
		r.stop()
		r.stop = nil
	}
	wait := time.Duration(-1)
	for _, a := range r.alarms {
		if next := a.Next(r.rung); !next.IsZero() {
			if d := max(next.Sub(now), 0); wait < 0 || d < wait {
				wait = d
			}
		}
	}
	if wait >= 0 {
		r.stop = s.after(min(wait, ringEvery), s.ring)
	}
}

// ring shows a notification for what came due since the last time, locked or not.
func (s *state) ring() {
	r, now := &s.reminders, s.clock()
	from := r.rung
	r.rung = now
	rings := func(a vault.Reminder) bool {
		next := a.Next(from)
		return !next.IsZero() && !next.After(now) && !a.Due(now).IsZero()
	}
	rang := slices.ContainsFunc(r.alarms, rings)
	if rang {
		quiet := false // whether to say only that there is one
		if s.vault != nil && s.prefs.GetUntracked().ReminderTitles {
			for _, n := range s.vault.Notes("") {
				if n.Trashed.IsZero() && !n.Reminder.IsZero() && rings(n.Reminder) {
					if underLock(n) {
						quiet = true
						continue
					}
					s.notify(n)
				}
			}
		} else {
			quiet = true
		}
		if quiet {
			s.app.ShowNotification(core.Notification{ID: quietNotice, Title: say("You have a reminder"), Body: say("Open Selenote to see it.")}, nil)
		}
	}
	if rang && s.vault != nil {
		s.refresh()
	} else {
		s.wind()
	}
}

// notify shows the title of a note outside the app, which the user must have asked for. Windows learns nothing else of it, not even its ID.
func (s *state) notify(n vault.Note) {
	r := &s.reminders
	if r.shown == nil {
		r.shown = map[string]string{}
	}
	id := titledNotice + strconv.Itoa(len(r.shown)+1)
	r.shown[id] = n.ID
	s.app.ShowNotification(core.Notification{ID: id, Title: heading(n), Body: say("Reminder")}, nil)
}

// hushTitles takes back the notifications that name a note.
func (s *state) hushTitles() {
	for id := range s.reminders.shown {
		s.app.CloseNotification(id)
	}
	s.reminders.shown = nil
}

// pressed brings up what a notification is about, or the lock.
func (s *state) pressed(id string) {
	s.showWindow()
	if s.vault == nil || s.screen.GetUntracked() != screenNotes {
		return
	}
	if note := s.reminders.shown[id]; note != "" {
		s.openLinked(note)
	} else if s.panel.GetUntracked() == panelNone {
		s.tellDue()
	}
}

// tellDue shows the reminders that are due, if there are any.
func (s *state) tellDue() {
	if len(s.reminders.due.GetUntracked()) > 0 {
		s.openPanel(panelDue)
	}
}

// dealWith says that the user has seen to the reminders of notes. One that repeats comes back the next time.
func (s *state) dealWith(ids ...string) {
	now := s.clock()
	for _, id := range ids {
		n, ok := s.vault.Get(id)
		if !ok {
			continue
		}
		if s.remind(n.Reminder.Dealt(now), id); s.saveErr.GetUntracked() != "" {
			s.problem.Set(s.saveErr.GetUntracked())
			return
		}
	}
	if len(s.reminders.due.GetUntracked()) == 0 && s.panel.GetUntracked() == panelDue {
		s.openPanel(panelNone)
	}
}

func (s *state) remind(r vault.Reminder, ids ...string) {
	s.flag(func(v *vault.Vault, _ bool, ids ...string) error { return v.Remind(r, ids...) }, true, ids)
}

// expireAt has notes go to the trash at a time, or never if it is zero.
func (s *state) expireAt(at time.Time, ids ...string) {
	s.flag(func(v *vault.Vault, _ bool, ids ...string) error { return v.Expire(at, ids...) }, true, ids)
}

// expired are the notes whose time has come, but for the one that is open.
func expired(notes []vault.Note, open string, now time.Time) []string {
	var out []string
	for _, n := range notes {
		if !n.Expires.IsZero() && !n.Expires.After(now) && n.Trashed.IsZero() && n.ID != open {
			out = append(out, n.ID)
		}
	}
	return out
}

// expire puts the expired notes in the trash, as if the user did so now: what empties the trash counts from today. With an account it waits for the first sync, however that ends.
func (s *state) expire() {
	if s.vault == nil || s.server.GetUntracked() != "" && !s.reminders.synced {
		return
	}
	open := ""
	if s.draft != nil {
		open = s.draft.note.ID
	}
	ids := expired(s.vault.Notes(""), open, s.clock())
	if len(ids) == 0 {
		return
	}
	if s.trash(ids...); s.saveErr.GetUntracked() == "" {
		s.expireAt(time.Time{}, ids...) // or it would go again after it is brought back
	}
}

// keepRestored takes the past expiry off notes that come out of the trash.
func (s *state) keepRestored(ids []string) {
	if s.vault == nil {
		return
	}
	now := s.clock()
	for _, id := range ids {
		if n, ok := s.vault.Get(id); ok && !n.Expires.IsZero() && !n.Expires.After(now) {
			s.expireAt(time.Time{}, id)
		}
	}
}

// planFor opens the dialog for a reminder or for expiring, about notes as they are saved.
func (s *state) planFor(p panel, ids ...string) {
	if s.vault == nil || s.screen.GetUntracked() != screenNotes {
		return
	}
	ids = slices.Clone(ids)
	if d := s.draft; d != nil {
		if at := slices.Index(ids, d.note.ID); at >= 0 {
			if s.flush(); s.saveErr.GetUntracked() != "" {
				return
			}
			ids[at] = s.draft.note.ID
		}
	}
	ids = slices.DeleteFunc(ids, func(id string) bool {
		n, ok := s.vault.Get(id)
		return !ok || !n.Trashed.IsZero()
	})
	if len(ids) == 0 {
		s.notice.Set(say("There is nothing in this note yet."))
		return
	}
	s.reminders.about = ids
	s.openPanel(p)
	if p == panelRemind {
		s.app.NotificationPermission(func(p core.NotificationPermission) { s.reminders.muted.Set(p == core.NotificationsDenied) })
	}
}

// A date picker holds what the clock on the wall says as if it were UTC.
func toPicker(at time.Time) base.DateValue {
	at = at.Local()
	return base.DateValue{Start: time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), 0, 0, time.UTC)}
}

func fromPicker(v base.DateValue) time.Time {
	if !v.IsSet() {
		return time.Time{}
	}
	t := v.Start
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, time.Local)
}

// dateFormat is how a date picker writes a day, and the time if it has one. It knows no month but the English ones.
func (p prefs) dateFormat(timed bool) string {
	day := map[string]string{"iso": "%Y-%m-%d", "dmy": "%d/%m/%Y", "mdy": "%m/%d/%Y"}[p.Date]
	if day == "" {
		switch {
		case spoken.Load() != nil:
			day = "%d/%m/%Y"
		case p.Date == "month":
			day = "%b %d, %Y"
		default:
			day = "%d %b %Y"
		}
	}
	switch {
	case !timed:
		return day
	case p.Clock == "12":
		return day + " %I:%M %p"
	}
	return day + " %H:%M"
}

// moment is a time to come or just past: the time of today, else the day with it.
func (p prefs) moment(at, now time.Time) string {
	at = at.In(now.Location())
	if at.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return p.clock(at)
	}
	return p.when(at, now) + " " + p.clock(at)
}

// aboutNotes names the notes that a dialog is about.
func (s *state) aboutNotes(ids []string) string {
	if len(ids) == 1 {
		n, _ := s.vault.Get(ids[0])
		return heading(n)
	}
	return plural(len(ids), "note")
}

func labelled(label string, control core.Node) core.Node {
	return core.View{Style: core.Style{Gap: 4}, Children: []core.Node{core.Text{Content: label, Style: ui.TypeLabel}, control}}
}

func explanation(text string) core.Node {
	return core.Text{Content: text, Style: ui.TypeCaption.Merge(core.Style{LineHeight: 17, Color: core.ColorTextMuted})}
}

// dayPicker chooses a day that is not over, and its time if timed.
func (s *state) dayPicker(label, id string, timed bool, value *core.Signal[base.DateValue], presets []base.DatePreset) core.Node {
	p, today := s.prefs.GetUntracked(), s.clock()
	first := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	d := ui.DatePicker{Label: label, TestID: id, Value: value.Get, OnChange: value.Set, Presets: presets, DateFormat: p.dateFormat(timed), Placeholder: say("Choose a day"),
		DisabledMatcher: func(day time.Time) bool {
			return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC).Before(first)
		},
		Style: core.Style{Width: core.Pct(100)}}
	if timed {
		d.TimePrecision, d.TimeLabel, d.DefaultTime, d.HourCycle = base.TimeMinute, say("Time"), base.TimeOfDay{Hour: 9}, either(p.Clock == "12", base.HourCycle12, base.HourCycle23)
	}
	return labelled(label, d)
}

func preset(label string, at time.Time) base.DatePreset {
	return base.DatePreset{Label: label, Value: toPicker(at)}
}

var repeats = []choice[string]{{"", later("Never")}, {"daily", later("Every day")}, {"weekly", later("Every week")}, {"monthly", later("Every month")}, {"yearly", later("Every year")}}

func (s *state) remindPanel(cx *core.Scope) core.Node {
	ids, now := s.reminders.about, s.clock()
	n, _ := s.vault.Get(ids[0])
	old := n.Reminder
	at := func(days, hour int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()+days, hour, 0, 0, 0, time.Local)
	}
	// A reminder that comes back shows the next time. Its first one is kept unless the user picks another, for the last day of a month stands for longer months too.
	first := old.Next(now)
	if first.IsZero() {
		first = at(1, 9)
	}
	shown := toPicker(first)
	when, every := core.NewSignal(cx, shown), core.NewSignal(cx, old.Every)
	presets := []base.DatePreset{preset(say("In an hour"), now.Add(time.Hour))}
	if now.Hour() < 18 {
		presets = append(presets, preset(say("This evening"), at(0, 19)))
	}
	presets = append(presets, preset(say("Tomorrow"), at(1, 9)), preset(say("In a week"), at(7, 9)), preset(say("In a month"), now.AddDate(0, 1, 0)))
	save := func() {
		r := vault.Reminder{At: fromPicker(when.GetUntracked()), Every: every.GetUntracked()}
		if !r.At.After(s.clock()) {
			s.problem.Set(say("Choose a time that is still to come."))
			return
		}
		if len(ids) == 1 && !old.IsZero() && old.Every == r.Every && when.GetUntracked() == shown && !old.Next(now).IsZero() {
			r = old
		}
		if s.remind(r, ids...); s.saveErr.GetUntracked() != "" {
			s.problem.Set(s.saveErr.GetUntracked())
			return
		}
		s.openPanel(panelNone)
	}
	footer := []core.Node{s.cancel(), s.submit(say("Save"), "save-reminder", save)}
	if s.anyOf(ids, func(n vault.Note) bool { return !n.Reminder.IsZero() }) {
		footer = append([]core.Node{ui.Button{Text: say("Remove"), TestID: "remove-reminder", Variant: ui.ButtonSecondary, OnPress: func() { s.remind(vault.Reminder{}, ids...); s.openPanel(panelNone) }}}, footer...)
	}
	about := s.aboutNotes(ids)
	return s.dialog(say("Reminder"), about, footer,
		s.dayPicker(say("When"), "remind-at", true, when, presets),
		labelled(say("Repeat"), ui.Select[string]{PopupStyle: solidPopup, Label: say("Repeat"), TestID: "remind-every", Options: optionsOf("remind-every", translated(repeats)), Value: every.Get, OnChange: every.Set, Style: core.Style{Width: core.Pct(100)}}),
		explanation(say("Selenote reminds you while it runs, also when it is locked. If it was closed, you see the reminder once you unlock it. A note has one reminder.")),
		core.Show{When: s.reminders.muted.Get, Then: func(*core.Scope) core.Node {
			return warning(say("Windows does not let Selenote show notifications. Allow them in the settings of Windows, under Notifications."))
		}},
		s.issue(cx),
	)
}

func (s *state) anyOf(ids []string, is func(vault.Note) bool) bool {
	return slices.ContainsFunc(ids, func(id string) bool {
		n, ok := s.vault.Get(id)
		return ok && is(n)
	})
}

func (s *state) expirePanel(cx *core.Scope) core.Node {
	ids, now := s.reminders.about, s.clock()
	n, _ := s.vault.Get(ids[0])
	in := func(years, months, days int) time.Time {
		return time.Date(now.Year()+years, now.Month()+time.Month(months), now.Day()+days, 0, 0, 0, 0, time.Local)
	}
	first := n.Expires
	if !first.After(now) {
		first = in(0, 1, 0)
	}
	when := core.NewSignal(cx, toPicker(first))
	save := func() {
		at := fromPicker(when.GetUntracked())
		if !at.After(s.clock()) {
			s.problem.Set(say("Choose a day after today."))
			return
		}
		if s.expireAt(at, ids...); s.saveErr.GetUntracked() != "" {
			s.problem.Set(s.saveErr.GetUntracked())
			return
		}
		s.openPanel(panelNone)
	}
	footer := []core.Node{s.cancel(), s.submit(say("Save"), "save-expiry", save)}
	if s.anyOf(ids, func(n vault.Note) bool { return !n.Expires.IsZero() }) {
		footer = append([]core.Node{ui.Button{Text: say("Never expire"), TestID: "never-expire", Variant: ui.ButtonSecondary, OnPress: func() { s.expireAt(time.Time{}, ids...); s.openPanel(panelNone) }}}, footer...)
	}
	fate := say("You can bring it back from there. The trash is emptied only by you.")
	if s.prefs.GetUntracked().TrashDays > 0 {
		fate = say("You can bring it back from there, until the trash is emptied as you chose in the settings.")
	}
	return s.dialog(say("Expires"), s.aboutNotes(ids), footer,
		s.dayPicker(say("Goes to the trash on"), "expire-at", false, when, []base.DatePreset{preset(say("Tomorrow"), in(0, 0, 1)), preset(say("In a week"), in(0, 0, 7)), preset(say("In a month"), in(0, 1, 0)), preset(say("In a year"), in(1, 0, 0))}),
		explanation(say("As that day begins, the note goes to the trash by itself, on all your devices. While it is open, it waits until you close it.")+" "+fate),
		s.issue(cx),
	)
}

// duePanel is the list of reminders that wait for the user.
func (s *state) duePanel(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	list := s.reminders.due
	rows := core.Each(list.Get, func(d due) string { return d.id }, func(cx *core.Scope, d func() due, _ func() int) core.Node {
		return core.View{TestID: "due", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Height: core.Pt(52), FlexShrink: core.NoShrink, Borders: core.Edges{Bottom: 1}}, StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Line()} }, Children: []core.Node{
			quietIcon(lucide.Bell),
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
				core.Text{ContentFunc: func() string { return d().title }, MaxLines: 1, Style: ui.TypeBody},
				core.Text{ContentFunc: func() string { return s.prefs.Get().moment(d().at, s.clock()) }, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})},
			}},
			ui.Button{Text: say("Open"), TestID: "open-due", Variant: ui.ButtonGhost, OnPress: func() { s.openLinked(d().id) }},
			ui.Button{Text: say("Done"), TestID: "done-due", Variant: ui.ButtonSecondary, OnPress: func() { s.dealWith(d().id) }},
		}}
	})
	return s.dialog(say("Reminders"), "", []core.Node{
		ui.Button{Text: say("Later"), TestID: "close-due", Variant: ui.ButtonSecondary, OnPress: func() { s.openPanel(panelNone) }},
		ui.Button{Text: say("All done"), TestID: "all-done", OnPress: func() {
			var ids []string
			for _, d := range list.GetUntracked() {
				ids = append(ids, d.id)
			}
			s.dealWith(ids...)
		}}},
		core.Scroll{Style: core.Style{MaxHeight: core.Pt(364)}, Children: []core.Node{core.View{Children: []core.Node{rows}}}},
		s.issue(cx),
	)
}

func (s *state) dueText() string { return sayf("Reminders due: %d", len(s.reminders.due.Get())) }

// dueNotice says at the foot of the sidebar that reminders wait.
func (s *state) dueNotice() core.Node {
	return core.Show{When: func() bool { return len(s.reminders.due.Get()) > 0 }, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Padding: core.Edges{Top: 4, Bottom: 4, Left: 5}, FlexShrink: core.NoShrink}, Children: []core.Node{
			ui.Button{TextFunc: s.dueText, TestID: "due-notice", Icon: lucide.BellRing, Tint: func() core.Color { return core.ColorAccent }, Variant: ui.ButtonGhost, OnPress: s.tellDue},
		}}
	}}
}

// dateItems are the menu items for both.
func (s *state) dateItems(ids func() []string) core.Node {
	return core.Group{
		ui.MenuItem{Text: say("Reminder…"), Icon: lucide.Bell, TestID: "remind", OnSelect: func() { s.planFor(panelRemind, ids()...) }},
		ui.MenuItem{Text: say("Expires…"), Icon: lucide.Hourglass, TestID: "expire", OnSelect: func() { s.planFor(panelExpire, ids()...) }},
	}
}

// datesOf shows over a note when its reminder comes and when it expires, each a way to change it.
func (s *state) datesOf(d *draft) core.Node {
	note := func() vault.Note { s.marks.Get(); s.rows.Get(); return d.note }
	chip := func(id string, icon func() *core.SVG, when func() bool, text func() string, press func()) core.Node {
		return core.Show{When: when, Then: func(*core.Scope) core.Node {
			return core.View{Role: core.RoleButton, LabelFunc: text, TestID: id, OnPress: func(core.PressEvent) { press() },
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, CornerRadius: 3, FlexShrink: core.NoShrink, FocusVisible: ui.FocusRing(1)}, Children: []core.Node{
					core.Icon{SVG: icon(), Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), FlexShrink: core.NoShrink, Color: core.ColorAccent}},
					core.Text{ContentFunc: text, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})},
				}}
		}}
	}
	has := func() (bool, bool) {
		n := note()
		return !n.Reminder.IsZero() && n.Trashed.IsZero(), !n.Expires.IsZero() && n.Trashed.IsZero()
	}
	return core.Show{When: func() bool { a, b := has(); return a || b }, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Gap: 14}, Children: []core.Node{
			chip("reminder-of", lucide.Bell, func() bool { a, _ := has(); return a }, func() string {
				at, every := reminderTime(note().Reminder, s.clock()), note().Reminder.Every
				text := s.prefs.Get().moment(at, s.clock())
				for _, c := range repeats {
					if c.value == every && every != "" {
						text += ", " + say(c.label)
					}
				}
				return text
			}, func() {
				if !d.note.Reminder.Due(s.clock()).IsZero() {
					s.tellDue()
					return
				}
				s.planFor(panelRemind, d.note.ID)
			}),
			chip("expiry-of", lucide.Hourglass, func() bool { _, b := has(); return b }, func() string {
				return sayf("Goes to the trash on %s", s.prefs.Get().day(note().Expires.Local()))
			}, func() { s.planFor(panelExpire, d.note.ID) }),
		}}
	}}
}

// reminderTime is the time that a reminder is about now: the one that is due, else the next.
func reminderTime(r vault.Reminder, now time.Time) time.Time {
	if at := r.Due(now); !at.IsZero() {
		return at
	}
	return r.Next(now)
}
