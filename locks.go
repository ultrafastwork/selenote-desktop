package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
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
	keyCloseLocks = "mod+shift+k"
	// lockTick is how often the app looks whether the open locks are still in use.
	lockTick = 10 * time.Second
)

// locking is what the dialogs about locked notes do.
type locking struct {
	on   bool     // put notes under a lock, from another one if they have it, or take them out
	ids  []string // those notes
	lock string   // the lock to put them under, or the one to open or change
	then func()   // what waits for it to open
}

// lockNames are what the locks are called, by ID. A name that two devices each gave a lock gets a number.
func lockNames(locks []vault.Lock) map[string]string {
	out, seen := map[string]string{}, map[string]int{}
	for i, l := range locks {
		name := cmp.Or(l.Name, either(i == 0, say("Main lock"), say("Other lock")))
		low := strings.ToLower(name)
		if seen[low]++; seen[low] > 1 {
			name = fmt.Sprintf("%s (%d)", name, seen[low])
		}
		out[l.ID] = name
	}
	return out
}

// namedLocks are the names to tell the locks by, or none while there is only one and the user gave it no name.
func (s *state) namedLocks() map[string]string {
	locks := s.vault.Locks()
	if len(locks) == 1 && locks[0].Name == "" {
		return nil
	}
	return lockNames(locks)
}

// lockLabel is what the field for the password of a lock says.
func lockLabel(names map[string]string, id string) string {
	if names[id] == "" {
		return say("Password of locked notes")
	}
	return sayf("Password of “%s”", names[id])
}

// wrongLock is an error about a lock that has a name.
type wrongLock struct {
	error
	name string
}

func (e wrongLock) Unwrap() error { return e.error }

// aboutLock puts the name of the lock into an error of the vault.
func aboutLock(err error, names map[string]string) error {
	var of *vault.LockError
	if errors.As(err, &of) && names[of.Lock] != "" {
		return wrongLock{err, names[of.Lock]}
	}
	return err
}

// passwords are what the user types for locks, by ID.
type passwords struct {
	cx *core.Scope
	of map[string]*core.Signal[string]
}

func typing(cx *core.Scope) passwords { return passwords{cx, map[string]*core.Signal[string]{}} }

func (p passwords) signal(lock string) *core.Signal[string] {
	if p.of[lock] == nil {
		p.of[lock] = core.NewSignal(p.cx, "")
	}
	return p.of[lock]
}

func (p passwords) typed(locks []string) map[string]string {
	out := map[string]string{}
	for _, id := range locks {
		out[id] = p.signal(id).GetUntracked()
	}
	return out
}

// lockFields are the fields for the passwords of locks, which follow as locks open and close. forgot, if there, is where the way back from the recovery key leads.
func (s *state) lockFields(cx *core.Scope, p passwords, locks func() []string, focus bool, do func(), forgot func(lock string)) core.Node {
	need := core.NewMemo(cx, func() string {
		s.locks.Get()
		if s.vault == nil {
			return ""
		}
		return strings.Join(locks(), " ")
	})
	return core.Dynamic(func(*core.Scope) core.Node {
		var out core.Group
		if need.Get() == "" {
			return out
		}
		names := s.namedLocks()
		for i, id := range strings.Fields(need.Get()) {
			test := "lock-password"
			if i > 0 {
				test = fmt.Sprintf("%s-%d", test, i)
			}
			out = append(out, s.field(lockLabel(names, id), test, p.signal(id), true, focus && i == 0, do))
			if forgot != nil {
				out = append(out, core.View{Style: besideField, Children: []core.Node{link(say("I forgot this password"), either(i == 0, "forgot-lock", fmt.Sprintf("forgot-lock-%d", i)), func() { forgot(id) })}})
			}
		}
		return out
	})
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
func (s *state) lockNotes(on bool, ids ...string) { s.askLock(on, false, ids) }

// moveLocked asks which other lock locked notes go to.
func (s *state) moveLocked(ids ...string) { s.askLock(true, true, ids) }

func (s *state) askLock(on, locked bool, ids []string) {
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
		return !ok || underLock(n) != (locked || !on)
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
		if id != "" && !s.vault.LockOpen(id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for _, id := range about.ids {
		if n, ok := s.vault.Get(id); ok {
			add(n.Locked)
		}
	}
	if about.on {
		add(about.lock)
	}
	return out
}

// change locks or unlocks the notes and says which it could not.
func (l locking) change(v *vault.Vault) (failed string) {
	var problems []string
	for _, id := range l.ids {
		var err error
		if l.on {
			err = v.LockNote(id, l.lock)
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

func (s *state) recoverThen(lock string, then func()) {
	s.locking = locking{lock: lock, then: then}
	s.openPanel(panelRecoverLock)
}

// backToLock goes back to the dialog about notes, once a lock it needs is recovered.
func (s *state) backToLock(about locking) func(lock string) {
	return func(lock string) {
		s.recoverThen(lock, func() {
			s.locking = about
			s.openPanel(panelLock)
		})
	}
}

func (s *state) lockPanel(cx *core.Scope) core.Node {
	about := s.locking
	locks := s.vault.Locks()
	if about.on && len(locks) == 0 {
		return s.firstLockPanel(cx, about)
	}
	names, notes := lockNames(locks), s.notesOf(about.ids)
	moving := about.on && every(notes, underLock)
	var choices []choice[string]
	for _, l := range locks {
		if about.on && !every(notes, func(n vault.Note) bool { return n.Locked == l.ID }) {
			choices = append(choices, choice[string]{l.ID, names[l.ID]})
		}
	}
	if about.on && len(choices) == 0 {
		return s.newLockPanel(cx)
	}
	if about.on && !slices.ContainsFunc(choices, func(c choice[string]) bool { return c.value == about.lock }) {
		about.lock = choices[0].value
	}
	chosen, entered := core.NewSignal(cx, about.lock), typing(cx)
	now := func(lock string) locking { a := about; a.lock = lock; return a }
	do := func() {
		a, v, names := now(chosen.GetUntracked()), s.vault, s.namedLocks()
		typed, failed := entered.typed(s.closedFor(a)), ""
		s.work(func(context.Context) error {
			if err := v.OpenLocks(typed); err != nil {
				return aboutLock(err, names)
			}
			failed = a.change(v)
			return nil
		}, func() {
			if failed == "" {
				s.openPanel(panelNone)
			}
			s.relocked(a)
			s.locking = a // the dialog stays when something went wrong
			s.problem.Set(failed)
		})
	}
	title, detail, action := say("Lock this note"), say("It then opens only with the password of your locked notes. Its title, tags, notebooks and dates stay readable, so keep secrets out of the title."), sayAs("to do", "Lock")
	if n := len(about.ids); n > 1 {
		title, detail = sayf("Lock %s", plural(n, "note")), say("They then open only with the password of your locked notes. Their titles, tags, notebooks and dates stay readable, so keep secrets out of the titles.")
	}
	if len(locks) > 1 {
		detail = say("It then opens only with the password of the lock you choose. Titles, tags, notebooks and dates stay readable, so keep secrets out of the title.")
	}
	switch {
	case !about.on:
		title, detail, action = say("Remove the lock"), sayf("Whoever can open Selenote can then read %s.", s.aboutNotes(about.ids)), say("Remove lock")
	case moving:
		title, detail, action = say("Move to another lock"), sayf("%s: opens with the password of the other lock from then on. Both locks must be open for this.", s.aboutNotes(about.ids)), sayAs("to do", "Move")
	}
	var fields []core.Node
	if about.on && len(locks) > 1 {
		fields = append(fields, labelled(say("Lock"), ui.Select[string]{PopupStyle: solidPopup, Label: say("Lock"), TestID: "choose-lock", Options: optionsOf("choose-lock", choices), Value: chosen.Get, OnChange: chosen.Set, Style: core.Style{Width: core.Pct(100)}}))
	}
	fields = append(fields, s.lockFields(cx, entered, func() []string { return s.closedFor(now(chosen.Get())) }, true, do, func(lock string) { s.backToLock(now(chosen.GetUntracked()))(lock) }))
	if about.on {
		fields = append(fields, core.View{Style: besideField, Children: []core.Node{link(say("Use a new lock…"), "new-lock", func() {
			s.locking = now("")
			s.openPanel(panelNewLock)
		})}})
	}
	return s.dialog(title, detail, []core.Node{s.cancel(), s.submit(action, "confirm-lock", do)}, append(fields, s.issue(cx))...)
}

// newLockPanel makes a further lock, and puts the notes under it that a dialog was about.
func (s *state) newLockPanel(cx *core.Scope) core.Node {
	about := s.locking
	about.on, about.lock = true, ""
	name, password, repeat, other := core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, "")
	entered := typing(cx)
	// Some lock must be open, as the recovery key of the new one comes from there.
	needsOne := core.NewMemo(cx, func() bool {
		s.locks.Get()
		return s.vault != nil && firstOpen(s.vault) == "" && len(s.closedFor(about)) == 0
	})
	do := func() {
		n, p, o, v, names := strings.TrimSpace(name.GetUntracked()), password.GetUntracked(), other.GetUntracked(), s.vault, s.namedLocks()
		for _, taken := range lockNames(v.Locks()) {
			if strings.EqualFold(n, taken) {
				s.problem.Set(explain(vault.ErrLockNamed))
				return
			}
		}
		if p != repeat.GetUntracked() {
			s.problem.Set(say("The two passwords differ."))
			return
		}
		closed := s.closedFor(about)
		typed, failed := entered.typed(closed), ""
		s.work(func(context.Context) error {
			if firstOpen(v) == "" && len(closed) == 0 {
				id, err := v.LockFor(o)
				if err != nil {
					return err
				}
				typed[id] = o
			}
			if err := v.OpenLocks(typed); err != nil {
				return aboutLock(err, names)
			}
			made, err := v.AddLock(n, p, firstOpen(v))
			if err != nil {
				return err
			}
			about.lock = made
			failed = about.change(v)
			return nil
		}, func() {
			s.openPanel(panelNone)
			s.relocked(about)
			if failed != "" {
				s.locking = about
				s.openPanel(panelLock)
				s.problem.Set(failed)
			}
		})
	}
	action := say("Make lock")
	if len(about.ids) > 0 {
		action = sayAs("to do", "Lock")
	}
	return s.dialog(say("New lock"), say("It has a password of its own, and opening it opens no other lock. The recovery key of your locked notes opens it too, so there is no new key to write down."),
		[]core.Node{s.cancel(), s.submit(action, "make-lock", do)},
		s.field(say("Name of the lock"), "lock-name", name, false, true, do),
		s.field(say("Password for this lock"), "new-lock-password", password, true, false, do),
		s.field(say("Repeat password"), "lock-repeat", repeat, true, false, do),
		s.lockFields(cx, entered, func() []string { return s.closedFor(about) }, false, do, nil),
		core.Show{When: needsOne.Get, Then: func(*core.Scope) core.Node {
			label := say("Password of locked notes")
			if len(s.namedLocks()) > 1 {
				label = say("Password of any lock you have")
			}
			return core.Group{s.field(label, "lock-password", other, true, false, do), explanation(say("It proves that the recovery key is yours to use for the new lock."))}
		}},
		explanation(say("The name stays readable while Selenote is unlocked, as titles do. If you sync, first update Selenote on all your devices: version 0.8.0 knows one lock only.")),
		s.issue(cx),
	)
}

// firstOpen is the first lock that is open, if any.
func firstOpen(v *vault.Vault) string {
	for _, l := range v.Locks() {
		if l.Open {
			return l.ID
		}
	}
	return ""
}

func (s *state) lockNamePanel(cx *core.Scope) core.Node {
	lock := s.locking.lock
	was := lockNames(s.vault.Locks())[lock]
	name := core.NewSignal(cx, was)
	rename := func() {
		n, v := strings.TrimSpace(name.GetUntracked()), s.vault
		for id, taken := range lockNames(v.Locks()) {
			if id != lock && strings.EqualFold(n, taken) {
				s.problem.Set(explain(vault.ErrLockNamed))
				return
			}
		}
		s.work(func(context.Context) error { return v.RenameLock(lock, n) }, func() {
			s.openPanel(panelNone)
			s.lockRenamed()
		})
	}
	return s.dialog(say("Rename the lock"), say("The name stays readable while Selenote is unlocked, as titles do."),
		[]core.Node{s.cancel(), s.submit(say("Rename"), "rename", rename)},
		s.field(say("Name of the lock"), "lock-name", name, false, true, rename),
		s.issue(cx),
	)
}

// lockRenamed has the page of a locked note say the new name.
func (s *state) lockRenamed() {
	s.refresh()
	s.syncIn(syncDelay)
	if d := s.draft; d != nil && shut(d.note) {
		s.edit(d.note, d.kept, false)
	}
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
				about.lock = v.Locks()[0].ID
				failed = about.change(v)
			}
			return err
		}, func() {
			s.openPanel(panelNone)
			s.relocked(about)
			s.showLockKey(recovery, "", func() {
				if failed != "" {
					s.locking = about
					s.openPanel(panelLock)
					s.problem.Set(failed)
				}
			})
		})
	}
	return s.dialog(say("Choose a password for locked notes"), say("Your locked notes open with it, also while Selenote itself is unlocked. It must differ from the password of your vault. Later you can add more locks, each with its own password."),
		[]core.Node{s.cancel(), s.submit(sayAs("to do", "Lock"), "confirm-lock", do)},
		s.field(say("Password for locked notes"), "lock-password", password, true, true, do),
		s.field(say("Repeat password"), "lock-repeat", repeat, true, false, do),
		explanation(say("Titles, tags, notebooks and dates stay readable, so keep secrets out of the title. Backups and exports made before still hold the note without this lock.")),
		explanation(say("If you sync, first update Selenote on all your devices. Versions up to 0.7.0 cannot show locked notes, and keep what a note said before.")),
		warning(say("If you lose both this password and the recovery key you get next, nobody can open the notes again.")),
		s.issue(cx),
	)
}

// showLockKey shows a new recovery key of the locked notes, with the names of the locks it does not open, and goes on once it is noted.
func (s *state) showLockKey(recovery, without string, then func()) {
	s.recovery.Set(recovery)
	s.keyWithout = without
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
	entered, only := typing(cx), []string{about.lock}
	open := func() {
		typed, v, names := entered.typed(only), s.vault, s.namedLocks()
		s.work(func(context.Context) error { return aboutLock(v.OpenLocks(typed), names) }, s.opening(about.then))
	}
	detail := say("Enter the password of your locked notes. They stay open until you close them, or leave Selenote alone for a while.")
	if name := s.namedLocks()[about.lock]; name != "" {
		detail = sayf("Enter the password of its lock, “%s”. The notes under it stay open until you close them, or leave Selenote alone for a while.", name)
	}
	return s.dialog(say("This note is locked"), detail,
		[]core.Node{s.cancel(), s.submit(sayAs("to do", "Open"), "open-lock", open)},
		s.lockFields(cx, entered, func() []string { return only }, true, open, func(lock string) { s.recoverThen(lock, about.then) }),
		s.issue(cx),
	)
}

func (s *state) recoverLockPanel(cx *core.Scope) core.Node {
	about := s.locking
	key, password, repeat := core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, "")
	recover := func() {
		k, p, v, names := key.GetUntracked(), password.GetUntracked(), s.vault, s.namedLocks()
		if p != repeat.GetUntracked() {
			s.problem.Set(say("The two passwords differ."))
			return
		}
		s.work(func(context.Context) error {
			if err := v.RecoverLock(about.lock, k, p); err != nil {
				return aboutLock(&vault.LockError{Lock: about.lock, Err: err}, names)
			}
			return nil
		}, func() {
			s.syncIn(syncDelay)
			s.opening(about.then)()
		})
	}
	title, detail := say("Recover your locked notes"), say("Enter the recovery key of your locked notes and choose a new password for them. The recovery key of your vault does not open them.")
	if name := s.namedLocks()[about.lock]; name != "" {
		title, detail = sayf("Recover “%s”", name), say("Enter the recovery key of your locked notes and choose a new password for this lock. Your other locks keep theirs. The recovery key of your vault does not open it.")
	}
	return s.dialog(title, detail,
		[]core.Node{s.cancel(), s.submit(say("Set new password"), "recover-lock", recover)},
		s.field(say("Recovery key of locked notes"), "lock-recovery", key, false, true, recover),
		s.field(say("New password"), "lock-password", password, true, false, recover),
		s.field(say("Repeat password"), "lock-repeat", repeat, true, false, recover),
		s.issue(cx),
	)
}

func (s *state) lockPasswordPanel(cx *core.Scope) core.Node {
	lock := s.locking.lock
	current, password, repeat := core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, "")
	change := func() {
		c, p, v, names := current.GetUntracked(), password.GetUntracked(), s.vault, s.namedLocks()
		if p != repeat.GetUntracked() {
			s.problem.Set(say("The two passwords differ."))
			return
		}
		s.work(func(context.Context) error {
			if err := v.ChangeLockPassword(lock, c, p); err != nil {
				return aboutLock(&vault.LockError{Lock: lock, Err: err}, names)
			}
			return nil
		}, func() {
			s.openPanel(panelNone)
			s.refresh()
			s.syncIn(syncDelay)
		})
	}
	title, detail := say("Change the password of locked notes"), say("Your locked notes and their recovery key stay as they are. Older backups still open with the password you have now.")
	if name := s.namedLocks()[lock]; name != "" {
		title = sayf("Change the password of “%s”", name)
	}
	return s.dialog(title, detail,
		[]core.Node{s.cancel(), s.submit(say("Change password"), "change-lock", change)},
		s.field(say("Current password"), "lock-current", current, true, true, change),
		s.field(say("New password"), "lock-password", password, true, false, change),
		s.field(say("Repeat password"), "lock-repeat", repeat, true, false, change),
		s.issue(cx),
	)
}

// lockRecoveryPanel makes one new recovery key for all locks. It asks before it leaves one out, as nobody can open that one with the new key.
func (s *state) lockRecoveryPanel(cx *core.Scope) core.Node {
	entered := typing(cx)
	var ids []string
	for _, l := range s.vault.Locks() {
		ids = append(ids, l.ID)
	}
	all := func() []string { return ids }
	do := func() {
		typed, v, names := entered.typed(ids), s.vault, s.namedLocks()
		var left []string
		for _, id := range ids {
			if len(ids) > 1 && typed[id] == "" {
				left = append(left, fmt.Sprintf("“%s”", names[id]))
				delete(typed, id)
			}
		}
		if len(typed) == 0 {
			s.problem.Set(say("Enter the passwords of your locks."))
			return
		}
		without := strings.Join(left, ", ")
		replace := func() {
			s.flush()
			var recovery string
			s.work(func(context.Context) (err error) {
				recovery, err = v.ReplaceLockRecovery(typed)
				return aboutLock(err, names)
			}, func() {
				s.backTo = panelNone // on to the notes, once the key is noted
				s.openPanel(panelNone)
				s.refresh()
				s.syncIn(syncDelay)
				s.showLockKey(recovery, without, nil)
			})
		}
		if without == "" {
			replace()
			return
		}
		s.asking.Set(question{open: true, title: sayf("Leave out %s?", without), about: say("You gave no password for it. The new recovery key will not open it: only the key you have now does, so keep that one too."), action: say("Leave out"), do: replace})
	}
	detail := say("Make a new one if you lost it or someone else may have seen it. The key you have now stops working, except for older backups.")
	if len(ids) > 1 {
		detail = say("Make a new one if you lost it or someone else may have seen it. One key opens all your locks, so enter the password of each. The key you have now stops working, except for older backups.")
	}
	return s.dialog(say("New recovery key for locked notes"), detail,
		[]core.Node{s.cancel(), s.submit(say("Make new key"), "replace-lock-recovery", do)},
		s.lockFields(cx, entered, all, true, do, nil),
		s.issue(cx),
	)
}

// tellLost says which locks were changed on two devices at once, when no other dialog is open. What was set here is void then, and the user may be about to throw the old recovery key away.
func (s *state) tellLost() {
	s.lostLocks = append(s.lostLocks, s.vault.LostLocks()...)
	if len(s.lostLocks) > 0 && s.panel.GetUntracked() == panelNone && s.screen.GetUntracked() == screenNotes {
		s.openPanel(panelLostLock)
	}
}

func (s *state) lostLockPanel() core.Node {
	names := lockNames(s.vault.Locks())
	var lost []string
	for _, id := range s.lostLocks {
		if name := fmt.Sprintf("“%s”", names[id]); names[id] != "" && !slices.Contains(lost, name) {
			lost = append(lost, name)
		}
	}
	s.lostLocks = nil
	return s.dialog(say("A lock was changed on two devices"), sayf("%s: what the other device set counts. If you just gave this lock a new password or recovery key here, that one does not work. Do it again, and keep the recovery key you had before.", strings.Join(lost, ", ")),
		[]core.Node{ui.Button{Text: say("Done"), TestID: "lost-lock-done", OnPress: func() { s.openPanel(panelNone) }}})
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
	s.app.Untrack(func() { here, open = s.window != nil && s.window.Env().WindowFocused(), s.vault.AnyLockOpen() })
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
			return core.Group{
				ui.MenuItem{Text: say("Move to another lock…"), Icon: lucide.LockKeyhole, TestID: "move-lock", OnSelect: func() { s.moveLocked(ids()...) }},
				ui.MenuItem{Text: say("Remove lock…"), Icon: lucide.LockKeyholeOpen, TestID: "unlock-note", OnSelect: func() { s.lockNotes(false, ids()...) }},
			}
		}
		return ui.MenuItem{Text: say("Lock with a password…"), Icon: lucide.LockKeyhole, TestID: "lock-note", OnSelect: func() { s.lockNotes(true, ids()...) }}
	})
}

// lockedPage stands in place of the editor for a note whose lock is closed.
func (s *state) lockedPage(cx *core.Scope, d *draft) core.Node {
	colors := ui.ColorsOf(cx)
	password := core.NewSignal(cx, "")
	names := s.namedLocks()
	open := func() {
		p, v := password.GetUntracked(), s.vault
		s.work(func(context.Context) error { return aboutLock(v.OpenLock(d.note.Locked, p), names) }, func() {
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
				s.field(lockLabel(names, d.note.Locked), "lock-password", password, true, false, open),
				core.Show{When: func() bool { return s.problem.Get() != "" && s.panel.Get() == panelNone }, Then: func(*core.Scope) core.Node {
					return core.Text{TestID: "lock-problem", ContentFunc: s.problem.Get, Style: ui.TypeBody.Merge(core.Style{Color: core.ColorDanger})}
				}},
				s.submit(sayAs("to do", "Open"), "open-lock", open),
				link(say("I forgot this password"), "forgot-lock", func() { s.recoverThen(d.note.Locked, nil) }),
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
	locks := s.vault.Locks()
	if len(locks) == 0 {
		return items
	}
	names, notes := lockNames(locks), map[string]int{}
	for _, n := range s.vault.Notes("") {
		notes[n.Locked]++
	}
	key, others := "", []string{}
	for i, l := range locks {
		change := func(p panel) func() { return func() { s.locking = locking{lock: l.ID}; s.openPanel(p) } }
		id := func(name string) string { return either(i == 0, name, fmt.Sprintf("%s-%d", name, i)) }
		about := sayf("Holds %s.", plural(notes[l.ID], "note"))
		if i == 0 {
			about = sayf("Holds %s. Notes you lock go here unless you choose another lock.", plural(notes[l.ID], "note"))
		}
		items = append(items, ui.SettingsItem{ID: id("lock-of-notes"), Title: names[l.ID], Description: about, Keywords: append(words, "password", "rename"),
			Control: core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
				button(say("Rename…"), id("rename-lock"), change(panelLockName)),
				button(say("Change password…"), id("change-lock-password"), change(panelLockPassword)),
			}}})
		switch {
		case l.Recovery == "":
		case key == "":
			key = l.Recovery
		case key != l.Recovery:
			others = append(others, fmt.Sprintf("“%s”", names[l.ID]))
		}
	}
	recovery := say("It is another key than that of your vault. Make a new one if you lost yours or someone may have seen it.")
	if len(others) > 0 {
		recovery = sayf("Your locks have different recovery keys: %s has its own. Make a new key to have one for all.", strings.Join(others, ", "))
	}
	return append(items,
		ui.SettingsItem{ID: "add-lock", Title: say("Another lock"), Description: say("For notes that need a password of their own, such as those about money. Opening one lock opens no other."), Keywords: append(words, "password"), Control: button(say("New lock…"), "add-lock", func() { s.locking = locking{}; s.openPanel(panelNewLock) })},
		ui.SettingsItem{ID: "lock-recovery", Title: say("Recovery key of locked notes"), Description: recovery, Keywords: words, Control: button(say("Make new key…"), "new-lock-recovery", func() { s.openPanel(panelLockRecovery) })})
}

// openNow says whether the lock of a note is open, and follows it.
func (s *state) openNow(n vault.Note) bool {
	return slices.ContainsFunc(s.locks.Get(), func(l vault.Lock) bool { return l.ID == n.Locked && l.Open })
}
