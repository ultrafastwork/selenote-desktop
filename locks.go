package main

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const (
	keyCloseLocks = "mod+shift+l"
	// lockTick is how often the app looks whether the open locks are still in use.
	lockTick = 10 * time.Second
)

// locking is what the dialogs about locked notes do.
type locking struct {
	on   bool     // put notes under the lock, or take them out
	ids  []string // those notes
	lock string   // the lock to open
	then func()   // what waits for it to open
}

func underLock(n vault.Note) bool { return n.Locked != "" }

// shut says that a note cannot be read, as its lock is closed.
func shut(n vault.Note) bool { return n.Locked != "" && !n.Open }

// reveal is a note as it reads, if its lock is open.
func (s *state) reveal(n vault.Note) vault.Note {
	if open, err := s.vault.Reveal(n); err == nil {
		return open
	}
	return n
}

func (s *state) read(id string) (vault.Note, bool) {
	n, ok := s.vault.Get(id)
	if ok {
		n = s.reveal(n)
	}
	return n, ok
}

func (s *state) lockOpen() bool {
	return slices.ContainsFunc(s.locks.Get(), func(l vault.Lock) bool { return l.Open })
}

// lockNotes asks before notes are locked, or before their lock is taken away.
func (s *state) lockNotes(on bool, ids ...string) {
	if s.vault == nil || s.screen.GetUntracked() != screenNotes {
		return
	}
	if s.attaching.GetUntracked() { // what arrives after it would be saved without the lock
		s.notice.Set(say("Files are still being attached. Try again in a moment."))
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
		return !ok || underLock(n) == on
	})
	if len(ids) == 0 {
		s.notice.Set(say("There is nothing in this note yet."))
		return
	}
	s.locking = locking{on: on, ids: ids}
	s.openPanel(panelLock)
}

// closedFor are the locks to open before the notes can be changed.
func (s *state) closedFor(about locking) []string {
	var out []string
	add := func(id string) {
		if !s.vault.LockOpen(id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	if about.on {
		add(s.vault.Locks()[0].ID)
		return out
	}
	for _, id := range about.ids {
		if n, ok := s.vault.Get(id); ok && underLock(n) {
			add(n.Locked)
		}
	}
	return out
}

// change locks or unlocks the notes and says which it could not.
func (l locking) change(v *vault.Vault) (failed string) {
	var problems []string
	for _, id := range l.ids {
		var err error
		if l.on {
			err = v.LockNote(id, v.Locks()[0].ID)
		} else {
			err = v.UnlockNote(id)
		}
		if err != nil {
			n, _ := v.Get(id)
			problems = append(problems, heading(n)+": "+explain(err))
		}
	}
	if len(problems) == 0 {
		return ""
	}
	return firstOf(problems)
}

// relocked shows what became of the notes of the lock dialog.
func (s *state) relocked(about locking) {
	s.locking = locking{}
	if about.on {
		s.hushTitles() // Windows keeps what a reminder said
	}
	s.refresh()
	s.files.Update(func(i int) int { return i + 1 })
	if d := s.draft; d != nil && slices.Contains(about.ids, d.note.ID) {
		if n, ok := s.read(d.note.ID); ok {
			s.edit(n, true, false)
		}
	}
	s.syncIn(syncDelay)
}

// besideField puts the words of a link in line with the field above it, and not its unseen frame.
var besideField = core.Style{AlignItems: core.AlignStart, Margin: core.Edges{Left: -14}}

func forgotLock(s *state, lock func() string, then func()) core.Node {
	return link(say("I forgot this password"), "forgot-lock", func() {
		s.locking = locking{lock: lock(), then: then}
		s.openPanel(panelRecoverLock)
	})
}

func (s *state) lockPanel(cx *core.Scope) core.Node {
	about := s.locking
	if about.on && len(s.vault.Locks()) == 0 {
		return s.firstLockPanel(cx, about)
	}
	password := core.NewSignal(cx, "")
	closed := s.closedFor(about)
	do := func() {
		p, v := password.GetUntracked(), s.vault
		failed := ""
		s.work(func(context.Context) error {
			for _, id := range closed {
				if v.LockOpen(id) {
					continue
				}
				if err := v.OpenLock(id, p); err != nil {
					return err
				}
			}
			failed = about.change(v)
			return nil
		}, func() {
			if failed == "" {
				s.openPanel(panelNone)
			}
			s.relocked(about)
			s.locking = about // the dialog stays when something went wrong
			s.problem.Set(failed)
		})
	}
	title, detail, action := say("Lock this note"), say("It then opens only with the password of your locked notes. Its title, tags, notebooks and dates stay readable, so keep secrets out of the title."), sayAs("to do", "Lock")
	if n := len(about.ids); n > 1 {
		title, detail = sayf("Lock %s", plural(n, "note")), say("They then open only with the password of your locked notes. Their titles, tags, notebooks and dates stay readable, so keep secrets out of the titles.")
	}
	if !about.on {
		title, detail, action = say("Remove the lock"), sayf("Whoever can open Selenote can then read %s.", s.aboutNotes(about.ids)), say("Remove lock")
	}
	var fields []core.Node
	if len(closed) > 0 {
		fields = append(fields, s.field(say("Password of locked notes"), "lock-password", password, true, true, do),
			core.View{Style: besideField, Children: []core.Node{forgotLock(s, func() string { return closed[0] }, func() {
				s.locking = about
				s.openPanel(panelLock)
			})}})
	}
	return s.dialog(title, detail, []core.Node{s.cancel(), s.submit(action, "confirm-lock", do)}, append(fields, s.issue(cx))...)
}

// firstLockPanel makes the lock along with the first notes under it.
func (s *state) firstLockPanel(cx *core.Scope, about locking) core.Node {
	password, repeat := core.NewSignal(cx, ""), core.NewSignal(cx, "")
	do := func() {
		p, v := password.GetUntracked(), s.vault
		if p != repeat.GetUntracked() {
			s.problem.Set(say("The two passwords differ."))
			return
		}
		var recovery, failed string
		s.work(func(context.Context) (err error) {
			if recovery, err = v.CreateLock(p); err == nil {
				failed = about.change(v)
			}
			return err
		}, func() {
			s.openPanel(panelNone)
			s.relocked(about)
			s.showLockKey(recovery, func() {
				if failed != "" {
					s.locking = about
					s.openPanel(panelLock)
					s.problem.Set(failed)
				}
			})
		})
	}
	return s.dialog(say("Choose a password for locked notes"), say("All your locked notes open with it, also while Selenote itself is unlocked. It must differ from the password of your vault."),
		[]core.Node{s.cancel(), s.submit(sayAs("to do", "Lock"), "confirm-lock", do)},
		s.field(say("Password for locked notes"), "lock-password", password, true, true, do),
		s.field(say("Repeat password"), "lock-repeat", repeat, true, false, do),
		explanation(say("Titles, tags, notebooks and dates stay readable, so keep secrets out of the title. Backups and exports made before still hold the note without this lock.")),
		explanation(say("If you sync, first update Selenote on all your devices. Versions up to 0.7.0 cannot show locked notes, and keep what a note said before.")),
		warning(say("If you lose both this password and the recovery key you get next, nobody can open the notes again.")),
		s.issue(cx),
	)
}

// showLockKey shows a new recovery key of the locked notes, and goes on once it is noted.
func (s *state) showLockKey(recovery string, then func()) {
	s.recovery.Set(recovery)
	s.keyNoted = then
	s.show(screenLockKey)
}

// lockOpened shows what a lock that was just opened kept.
func (s *state) lockOpened() {
	s.refresh()
	s.files.Update(func(i int) int { return i + 1 })
	if d := s.draft; d != nil && shut(d.note) {
		if n, ok := s.read(d.note.ID); ok {
			s.edit(n, true, false)
		}
	}
}

// opening is lockOpened for a dialog, with what waited for the lock.
func (s *state) opening(then func()) func() {
	return func() {
		s.openPanel(panelNone)
		s.locking = locking{}
		s.lockOpened()
		if then != nil {
			then()
		}
	}
}

// withLock runs then once the lock of a note is open, and asks for its password if it is not.
func (s *state) withLock(n vault.Note, then func()) {
	if !underLock(n) || s.vault.LockOpen(n.Locked) {
		then()
		return
	}
	s.locking = locking{lock: n.Locked, then: then}
	s.openPanel(panelOpenLock)
}

func (s *state) openLockPanel(cx *core.Scope) core.Node {
	about := s.locking
	password := core.NewSignal(cx, "")
	open := func() {
		p, v := password.GetUntracked(), s.vault
		s.work(func(context.Context) error { return v.OpenLock(about.lock, p) }, s.opening(about.then))
	}
	return s.dialog(say("This note is locked"), say("Enter the password of your locked notes. They stay open until you close them, or leave Selenote alone for a while."),
		[]core.Node{s.cancel(), s.submit(sayAs("to do", "Open"), "open-lock", open)},
		s.field(say("Password of locked notes"), "lock-password", password, true, true, open),
		core.View{Style: besideField, Children: []core.Node{forgotLock(s, func() string { return about.lock }, about.then)}},
		s.issue(cx),
	)
}

func (s *state) recoverLockPanel(cx *core.Scope) core.Node {
	about := s.locking
	key, password, repeat := core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, "")
	recover := func() {
		k, p, v := key.GetUntracked(), password.GetUntracked(), s.vault
		if p != repeat.GetUntracked() {
			s.problem.Set(say("The two passwords differ."))
			return
		}
		s.work(func(context.Context) error { return v.RecoverLock(about.lock, k, p) }, func() {
			s.syncIn(syncDelay)
			s.opening(about.then)()
		})
	}
	return s.dialog(say("Recover your locked notes"), say("Enter the recovery key of your locked notes and choose a new password for them. The recovery key of your vault does not open them."),
		[]core.Node{s.cancel(), s.submit(say("Set new password"), "recover-lock", recover)},
		s.field(say("Recovery key of locked notes"), "lock-recovery", key, false, true, recover),
		s.field(say("New password"), "lock-password", password, true, false, recover),
		s.field(say("Repeat password"), "lock-repeat", repeat, true, false, recover),
		s.issue(cx),
	)
}

func (s *state) lockPasswordPanel(cx *core.Scope) core.Node {
	current, password, repeat := core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, "")
	change := func() {
		c, p, v := current.GetUntracked(), password.GetUntracked(), s.vault
		if p != repeat.GetUntracked() {
			s.problem.Set(say("The two passwords differ."))
			return
		}
		s.work(func(context.Context) error {
			id, err := v.LockFor(c)
			if err != nil {
				return err
			}
			return v.ChangeLockPassword(id, c, p)
		}, func() {
			s.openPanel(panelNone)
			s.syncIn(syncDelay)
		})
	}
	return s.dialog(say("Change the password of locked notes"), say("Your locked notes and their recovery key stay as they are. Older backups still open with the password you have now."),
		[]core.Node{s.cancel(), s.submit(say("Change password"), "change-lock", change)},
		s.field(say("Current password"), "lock-current", current, true, true, change),
		s.field(say("New password"), "lock-password", password, true, false, change),
		s.field(say("Repeat password"), "lock-repeat", repeat, true, false, change),
		s.issue(cx),
	)
}

func (s *state) lockRecoveryPanel(cx *core.Scope) core.Node {
	password := core.NewSignal(cx, "")
	replace := func() {
		p, v := password.GetUntracked(), s.vault
		s.flush()
		var recovery string
		s.work(func(context.Context) error {
			id, err := v.LockFor(p)
			if err == nil {
				recovery, err = v.ReplaceLockRecovery(map[string]string{id: p})
			}
			return err
		}, func() {
			s.backTo = panelNone // on to the notes, once the key is noted
			s.openPanel(panelNone)
			s.syncIn(syncDelay)
			s.showLockKey(recovery, nil)
		})
	}
	return s.dialog(say("New recovery key for locked notes"), say("Make a new one if you lost it or someone else may have seen it. The key you have now stops working, except for older backups."),
		[]core.Node{s.cancel(), s.submit(say("Make new key"), "replace-lock-recovery", replace)},
		s.field(say("Password of locked notes"), "lock-password", password, true, true, replace),
		s.issue(cx),
	)
}

// watchLocks closes the locks once the app has not been used for as long as the user chose, now and then while the vault is open.
func (s *state) watchLocks() {
	if s.stopLocks != nil {
		s.stopLocks()
	}
	v := s.vault
	s.stopLocks = s.after(lockTick, func() {
		desktop.IdleTime(s.app, func(idle time.Duration, known bool) {
			s.app.Post(func() {
				if s.vault == v && v != nil {
					s.restLocks(idle, known)
					s.watchLocks()
				}
			})
		})
	})
}

// restLocks takes the last key press or move of the pointer for a use of the app when its window has the keyboard.
func (s *state) restLocks(idle time.Duration, known bool) {
	now := s.clock()
	here, open := false, false
	s.app.Untrack(func() { here, open = s.window != nil && s.window.Env().WindowFocused(), s.lockOpen() })
	if !open {
		s.lockUsed = time.Time{}
		return
	}
	if s.lockUsed.IsZero() { // opened since the last look
		s.lockUsed = now
	}
	limit := time.Duration(s.prefs.GetUntracked().CloseLocks) * time.Minute
	// After a longer rest, as when the computer slept, the first touch must not keep them open.
	if at := now.Add(-idle); known && here && at.After(s.lockUsed) && at.Sub(s.lockUsed) < limit {
		s.lockUsed = at
	}
	if now.Sub(s.lockUsed) >= limit {
		s.closeLocks()
	}
}

// closeLocks closes all locks, once what was typed is saved, and forgets what the app shows of their notes. While something is at work with them they stay open, and the next tick tries again.
func (s *state) closeLocks() {
	if s.vault == nil || s.busy.GetUntracked() || s.attaching.GetUntracked() || s.screen.GetUntracked() != screenNotes {
		return
	}
	if s.flush(); s.saveErr.GetUntracked() != "" {
		return
	}
	d := s.draft
	open := d != nil && d.note.Open
	past, _ := s.vault.Get(s.history.GetUntracked().note)
	s.lockUsed = time.Time{}
	err := s.vault.CloseLocks()
	if p := s.panel.GetUntracked(); p != panelNone && p != panelSettings && (open || s.sharing.Open || underLock(past)) {
		s.backTo = panelNone
		s.openPanel(panelNone) // it may show some of a note
	}
	s.sharing = vault.Note{}
	s.history.Set(history{})
	s.linking, s.writing, s.carding = linking{}, writing{}, carding{}
	s.forgetSpelling()
	s.files.Update(func(i int) int { return i + 1 })
	s.refresh()
	if open {
		if n, ok := s.vault.Get(d.note.ID); ok {
			s.find.Set(finding{})
			s.edit(n, true, false)
		}
	} else {
		s.app.Post(s.spellSoon)
	}
	if err != nil {
		s.notice.Set(explain(err))
	}
}

// lockItem is the menu item for the lock of notes.
func (s *state) lockItem(ids func() []string) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		if every(s.notesOf(ids()), underLock) {
			return ui.MenuItem{Text: say("Remove lock…"), Icon: lucide.LockKeyholeOpen, TestID: "unlock-note", OnSelect: func() { s.lockNotes(false, ids()...) }}
		}
		return ui.MenuItem{Text: say("Lock with a password…"), Icon: lucide.LockKeyhole, TestID: "lock-note", OnSelect: func() { s.lockNotes(true, ids()...) }}
	})
}

// lockedPage stands in place of the editor for a note whose lock is closed.
func (s *state) lockedPage(cx *core.Scope, d *draft) core.Node {
	colors := ui.ColorsOf(cx)
	password := core.NewSignal(cx, "")
	open := func() {
		p, v := password.GetUntracked(), s.vault
		s.work(func(context.Context) error { return v.OpenLock(d.note.Locked, p) }, func() {
			s.lockOpened()
			s.toNote()
		})
	}
	top := noteBar(colors, core.Edges{Bottom: 1},
		core.Icon{SVG: lucide.LockKeyhole(), Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), Margin: core.Edges{Left: 6}, FlexShrink: core.NoShrink, Color: core.ColorTextMuted}},
		core.Text{TestID: "is-locked", Content: say("This note is locked."), MaxLines: 1, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Padding: core.Symmetric(0, 4), Color: core.ColorTextMuted})},
		s.actions(d))
	if !d.note.Trashed.IsZero() {
		top = s.trashBar(colors, d)
	}
	return core.View{Style: fill, Children: []core.Node{
		top,
		notePage(core.Style{Padding: core.Edges{Top: 21, Left: pageInset, Right: pageInset}, Gap: 1},
			s.placeOf(d),
			s.datesOf(d),
			core.Text{TestID: "locked-title", Role: core.RoleHeader, Content: heading(d.note), MaxLines: 2, Style: core.Style{FontSize: 28, LineHeight: 36, FontWeight: core.FontWeightSemibold, Padding: core.Symmetric(8, 0)}},
			s.tagsOf(d),
		),
		core.View{Style: fill.Merge(core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.All(24)}), Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(300), Gap: 12}, Children: []core.Node{
				core.Icon{SVG: lucide.LockKeyhole(), Style: core.Style{Width: core.Pt(36), Height: core.Pt(36), AlignSelf: core.AlignCenter, Margin: core.Edges{Bottom: 4}, Color: ui.ColorFaint}},
				s.field(say("Password of locked notes"), "lock-password", password, true, false, open),
				core.Show{When: func() bool { return s.problem.Get() != "" && s.panel.Get() == panelNone }, Then: func(*core.Scope) core.Node {
					return core.Text{TestID: "lock-problem", ContentFunc: s.problem.Get, Style: ui.TypeBody.Merge(core.Style{Color: core.ColorDanger})}
				}},
				s.submit(sayAs("to do", "Open"), "open-lock", open),
				forgotLock(s, func() string { return d.note.Locked }, nil),
			}},
		}},
		s.troubles(colors),
	}}
}

// lockSettings are what can be changed about locked notes.
func (s *state) lockSettings(button func(text, id string, do func()) core.Node) []ui.SettingsItem {
	words := []string{"lock", "private", "secret"}
	items := []ui.SettingsItem{{ID: "close-locks", Title: say("Close locked notes"), Description: say("How long Selenote may go unused before your locked notes ask for their password again. Lock a note from its menu."), Keywords: append(words, "timeout", "idle"),
		Control: pick(say("Close locked notes"), "close-locks", translated(lockTimes), func() int { return s.prefs.Get().CloseLocks }, func(v int) { s.prefer(func(p *prefs) { p.CloseLocks = v }) })}}
	if len(s.locks.GetUntracked()) == 0 {
		return items
	}
	return append(items,
		ui.SettingsItem{ID: "lock-password", Title: say("Password of locked notes"), Description: say("It opens the notes you locked, on every device."), Keywords: words, Control: button(say("Change…"), "change-lock-password", func() { s.openPanel(panelLockPassword) })},
		ui.SettingsItem{ID: "lock-recovery", Title: say("Recovery key of locked notes"), Description: say("It is another key than that of your vault. Make a new one if you lost yours or someone may have seen it."), Keywords: words, Control: button(say("Make new key…"), "new-lock-recovery", func() { s.openPanel(panelLockRecovery) })})
}

// openLocks opens the lock of a password that was given beside another, or nothing for none.
func openLocks(v *vault.Vault, password string) ([]string, error) {
	if strings.TrimSpace(password) == "" {
		return nil, nil
	}
	id, err := v.LockFor(password)
	if err != nil {
		return nil, err
	}
	return []string{id}, v.OpenLock(id, password)
}

// openNow says whether the lock of a note is open, and follows it.
func (s *state) openNow(n vault.Note) bool {
	return slices.ContainsFunc(s.locks.Get(), func(l vault.Lock) bool { return l.ID == n.Locked && l.Open })
}
