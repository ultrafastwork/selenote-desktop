package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const (
	backupSuffix = ".selenote"
	// backupCheck is how often the app looks whether a backup is due.
	backupCheck = time.Hour
	usualKeep   = 5

	failedBackup = "The last backup failed"
)

var (
	backupTimes = []choice[string]{{"", later("Never")}, {"day", later("Every day")}, {"week", later("Every week")}, {"month", later("Every month")}}
	keepCounts  = []choice[int]{{3, later("3 backups")}, {5, later("5 backups")}, {10, later("10 backups")}, {30, later("30 backups")}}
)

var errBackupFolder = errors.New("the backup folder is missing")

func checkedBackups(b vault.Backups) vault.Backups {
	b.Every = known(b.Every, "", backupTimes)
	b.Keep = known(b.Keep, usualKeep, keepCounts)
	if b.Dir == "" {
		b.Every = ""
	}
	return b
}

// backupDue goes by days, not hours: someone who opens the app each morning gets a backup each morning.
func backupDue(b vault.Backups, now time.Time) bool {
	if b.Every == "" || b.Dir == "" {
		return false
	}
	last := b.Last.In(now.Location())
	if b.Last.IsZero() || last.After(now) { // the clock was set back
		return true
	}
	y, m, d := last.Date()
	switch b.Every {
	case "day":
		d++
	case "week":
		d += 7
	case "month":
		m++
	}
	return !now.Before(time.Date(y, m, d, 0, 0, 0, 0, now.Location()))
}

// ownBackups are the names of the backups this device made in dir, the oldest first.
func ownBackups(dir, tag, suffix string) ([]string, error) {
	if tag == "" {
		return nil, nil
	}
	name := regexp.MustCompile(`^Selenote backup \d{4}-\d\d-\d\d \d\d\.\d\d\.\d\d ` + regexp.QuoteMeta(tag+suffix) + `$`)
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range files {
		if f.Type().IsRegular() && name.MatchString(f.Name()) {
			out = append(out, f.Name())
		}
	}
	slices.Sort(out)
	return out, nil
}

// writeBackup makes a backup as b says and removes the oldest of its own over the limit, never before the new one is there. Unless asked for, it leaves out one that would be the same as the last: a row of equal copies would push out the older ones that differ. It returns what b becomes.
func writeBackup(ctx context.Context, path string, b vault.Backups, asked bool, now time.Time) (vault.Backups, error) {
	if info, err := os.Stat(b.Dir); err != nil || !info.IsDir() {
		return b, errBackupFolder
	}
	if b.Tag == "" {
		b.Tag = vault.NewID()[:6]
	}
	state, err := vault.State(ctx, path)
	if err != nil {
		return b, err
	}
	old, err := ownBackups(b.Dir, b.Tag, backupSuffix)
	if err != nil {
		return b, err
	}
	if !asked && state == b.State && len(old) > 0 {
		return b, nil
	}
	name, at := "", now
	for {
		name = "Selenote backup " + at.Format("2006-01-02 15.04.05") + " " + b.Tag + backupSuffix
		if !slices.Contains(old, name) {
			break
		}
		at = at.Add(time.Second)
	}
	if err := vault.Backup(ctx, path, filepath.Join(b.Dir, name)); err != nil {
		return b, err
	}
	b.Last, b.State = now, state
	// What cannot be removed now is tried again with the next backup.
	for i := range len(old) - (b.Keep - 1) {
		_ = os.Remove(filepath.Join(b.Dir, old[i]))
	}
	cut, _ := ownBackups(b.Dir, b.Tag, backupSuffix+".part") // by the end of the app or the computer
	for _, f := range cut {
		_ = os.Remove(filepath.Join(b.Dir, f))
	}
	return b, nil
}

// loadBackups reads how backups are to be made from the vault that was just unlocked.
func (s *state) loadBackups() {
	b, err := s.vault.Backups()
	if err != nil {
		s.backupIssue.Set(explain(err))
	}
	s.backups.Set(checkedBackups(b))
	s.autoBackup()
}

// setBackups changes how backups are made and keeps it in the vault.
func (s *state) setBackups(change func(*vault.Backups)) {
	if s.vault == nil {
		return
	}
	b := s.backups.GetUntracked()
	change(&b)
	b = checkedBackups(b)
	if err := s.vault.SetBackups(b); err != nil {
		s.problem.Set(explain(err))
		return
	}
	s.problem.Set("")
	s.backups.Set(b)
}

// autoBackup makes a backup if one is due, and looks again every hour while the vault is open.
func (s *state) autoBackup() {
	if s.vault == nil {
		return
	}
	if s.stopBackup != nil {
		s.stopBackup()
	}
	s.stopBackup = s.after(backupCheck, s.autoBackup)
	if backupDue(s.backups.GetUntracked(), time.Now()) {
		s.backUp(false)
	}
}

// backUp makes a backup beside whatever else goes on. It needs no key, so a lock does not stop it.
func (s *state) backUp(asked bool) {
	b := s.backups.GetUntracked()
	if s.vault == nil || s.backingUp.GetUntracked() || b.Dir == "" {
		return
	}
	s.flush()
	s.backingUp.Set(true)
	v := s.vault
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.cutBackup = func() { cancel(); <-done }
	go func() {
		made, err := writeBackup(ctx, s.path, b, asked, time.Now())
		cancel()
		close(done)
		s.app.Post(func() {
			s.backingUp.Set(false)
			s.cutBackup = nil
			if s.vault != v {
				return // locked meanwhile: the next unlock looks again
			}
			if err != nil {
				s.backupIssue.Set(explain(err))
				return
			}
			s.backupIssue.Set("")
			s.setBackups(func(now *vault.Backups) {
				now.Tag = made.Tag
				if now.Dir == b.Dir {
					now.Last, now.State = made.Last, made.State
				}
			})
			if s.backups.GetUntracked().Dir != b.Dir {
				s.autoBackup()
			}
		})
	}()
}

// chooseBackupDir asks for the folder and then runs next.
func (s *state) chooseBackupDir(next func()) {
	v := s.vault
	s.window.PickDirectories(core.PickDirectoriesOptions{Title: say("Choose a folder for the backups"), Button: say("Use this folder"), Write: true}, func(dirs []core.Directory, err error) {
		switch {
		case err != nil:
			s.problem.Set(explain(err))
		case len(dirs) > 0 && v != nil && s.vault == v:
			s.setBackups(func(b *vault.Backups) {
				if b.Dir != dirs[0].Path {
					b.Dir, b.Last, b.State = dirs[0].Path, time.Time{}, ""
				}
			})
			s.backupIssue.Set("")
			next()
		}
	})
}

// scheduleBackups sets how often backups are made. The first time it asks where.
func (s *state) scheduleBackups(every string) {
	set := func() {
		s.setBackups(func(b *vault.Backups) { b.Every = every })
		s.autoBackup()
	}
	if every != "" && s.backups.GetUntracked().Dir == "" {
		s.chooseBackupDir(set)
		return
	}
	set()
}

// openBackups opens the settings at the backups.
func (s *state) openBackups() {
	s.page.Set(pageBackup)
	s.openSettings()
}

func (s *state) backupStatus() string {
	b := s.backups.Get()
	switch {
	case s.backingUp.Get():
		return say("Backing up…")
	case s.backupIssue.Get() != "":
		return s.backupIssue.Get()
	case b.Last.IsZero():
		return say("No backup yet.")
	}
	p, at := s.prefs.Get(), b.Last.Local()
	return sayf("The last one was made on %s at %s.", p.day(at), p.clock(at))
}

func (s *state) backupItems(button func(text, id string, do func()) core.Node) []ui.SettingsItem {
	return []ui.SettingsItem{
		{ID: "backup-every", Title: say("Automatic backups"), Description: say("Saves an encrypted copy of all your notes and attachments while Selenote is open, if something changed."), Keywords: []string{"schedule", "copy"},
			Control: pick(say("Automatic backups"), "backup-every", translated(backupTimes), func() string { return s.backups.Get().Every }, s.scheduleBackups)},
		{ID: "backup-folder", Title: say("Backup folder"), DescriptionFunc: func() string {
			if dir := s.backups.Get().Dir; dir != "" {
				return dir
			}
			return say("Best on another drive or in a synced folder. A copy on this drive is lost with it.")
		}, Control: ui.Button{Text: say("Choose…"), TestID: "backup-folder", Variant: ui.ButtonSecondary, OnPress: func() { s.chooseBackupDir(s.autoBackup) }}},
		{ID: "backup-keep", Title: say("Backups to keep"), Description: say("A new backup replaces the oldest one that this device made."),
			Control: pick(say("Backups to keep"), "backup-keep", translated(keepCounts), func() int { return s.backups.Get().Keep }, func(n int) { s.setBackups(func(b *vault.Backups) { b.Keep = n }) })},
		{ID: "backup-now", Title: say("Back up now"), DescriptionFunc: s.backupStatus,
			Control: ui.Button{Text: say("Back up"), TestID: "backup-now", Variant: ui.ButtonSecondary, Busy: s.backingUp.Get, OnPress: func() {
				if s.backups.GetUntracked().Dir == "" {
					s.chooseBackupDir(func() { s.backUp(true) })
					return
				}
				s.backUp(true)
			}}},
		{ID: "backup-restore", Title: say("Restore from a backup"), Description: say("Brings back notes that are gone. It removes and changes nothing you have now."), Keywords: []string{"recover", "lost"},
			Control: button(say("Restore…"), "backup-restore", func() { s.openPanel(panelRestore) })},
	}
}

// backupForm is what opens a backup: the file, and its password or recovery key.
type backupForm struct {
	file, password, recovery *core.Signal[string]
	byKey                    *core.Signal[bool]
}

func newBackupForm(cx *core.Scope) backupForm {
	return backupForm{core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, ""), core.NewSignal(cx, false)}
}

func (s *state) backupFile(f backupForm) core.Node {
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		ui.Button{Text: say("Choose backup…"), TestID: "choose-backup", Variant: ui.ButtonSecondary, Disabled: s.busy.Get, OnPress: func() {
			s.window.PickFiles(core.PickFilesOptions{Types: []string{backupSuffix}, TypesName: say("Selenote backups"), Title: say("Choose a backup")}, func(files []core.File, err error) {
				if err != nil {
					s.problem.Set(explain(err))
				} else if len(files) > 0 {
					s.problem.Set("")
					f.file.Set(files[0].Path)
				}
			})
		}},
		core.Show{When: func() bool { return f.file.Get() != "" }, Then: func(*core.Scope) core.Node {
			return core.Text{TestID: "backup-file", ContentFunc: func() string { return filepath.Base(f.file.Get()) }, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})}
		}},
	}}
}

func (s *state) backupSwitch(f backupForm) core.Node {
	return core.Dynamic(func(*core.Scope) core.Node {
		if f.byKey.Get() {
			return link(say("Use the password"), "backup-by-password", func() { s.problem.Set(""); f.byKey.Set(false) })
		}
		return link(say("I forgot the password"), "backup-by-key", func() { s.problem.Set(""); f.byKey.Set(true) })
	})
}

// restorePanel adds what a backup has to the open vault.
func (s *state) restorePanel(cx *core.Scope) core.Node {
	f, report := newBackupForm(cx), core.NewSignal(cx, "")
	restore := func() {
		if f.file.GetUntracked() == "" {
			s.problem.Set(say("Choose a backup first."))
			return
		}
		v, file := s.vault, f.file.GetUntracked()
		sec := vault.Secret{Password: f.password.GetUntracked()}
		if f.byKey.GetUntracked() {
			sec = vault.Secret{Recovery: f.recovery.GetUntracked()}
		}
		s.flush()
		var r vault.Restored
		s.work(func(ctx context.Context) (err error) {
			r, err = v.RestoreFrom(ctx, s.path, file, sec)
			return err
		}, func() {
			s.files.Update(func(i int) int { return i + 1 })
			s.refresh()
			s.syncIn(0)
			s.backTo = panelNone // on to the notes, not the settings
			report.Set(describeRestored(r))
		})
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if text := report.Get(); text != "" {
			return s.dialog(say("Restore finished"), "", []core.Node{ui.Button{Text: say("Done"), TestID: "restore-done", OnPress: func() { s.openPanel(panelNone) }}},
				core.Text{TestID: "restore-report", Content: text, Selectable: core.SelectableOn, Style: ui.TypeBody})
		}
		return s.dialog(say("Restore from a backup"), say("Notes that are gone come back. Notes that changed since stay as they are now, and what the backup has of them goes to their version history."),
			[]core.Node{s.cancel(), s.submit(say("Restore"), "restore", restore)},
			s.backupFile(f),
			core.Dynamic(func(cx *core.Scope) core.Node {
				if f.byKey.Get() {
					return s.field(say("Recovery key when it was made"), "recovery", f.recovery, false, false, restore)
				}
				return s.field(say("Password when it was made"), "password", f.password, true, false, restore)
			}),
			s.issue(cx),
			s.backupSwitch(f),
		)
	})
}

func describeRestored(r vault.Restored) string {
	if r.Notes+r.Notebooks+r.Changed == 0 {
		return say("Nothing was missing: every note in the backup is here.")
	}
	out := sayf("Brought back %s, %s and %s.", plural(r.Notes, "note"), plural(r.Notebooks, "notebook"), plural(r.Files, "attachment"))
	if r.Changed > 0 {
		out += "\n\n" + sayf("Changed since the backup and left as now: %s. Their version history has the text from the backup.", plural(r.Changed, "note"))
	}
	return out
}

// restoreScreen makes the vault of a new device from a backup.
func (s *state) restoreScreen(cx *core.Scope) core.Node {
	f, repeat := newBackupForm(cx), core.NewSignal(cx, "")
	restore := func() {
		file, sec := f.file.GetUntracked(), vault.Secret{Password: f.password.GetUntracked()}
		if file == "" {
			s.problem.Set(say("Choose a backup first."))
			return
		}
		if f.byKey.GetUntracked() {
			if sec.Recovery = f.recovery.GetUntracked(); sec.Recovery == "" {
				s.problem.Set(explain(vault.ErrWrongRecovery))
				return
			}
			if sec.Password != repeat.GetUntracked() {
				s.problem.Set(say("The two passwords differ."))
				return
			}
		}
		var v *vault.Vault
		s.work(func(context.Context) (err error) {
			if v, err = vault.NewFromBackup(s.path, file, sec); err != nil {
				return err
			}
			// The device it came from may still make backups in the same folder.
			if b, err := v.Backups(); err == nil {
				b.Tag, b.Last, b.State = "", time.Time{}, ""
				_ = v.SetBackups(b)
			}
			return nil
		}, func() { s.enter(v, screenNotes) })
	}
	return s.card(cx, say("Restore a backup"), say("Choose a file that Selenote's automatic backups made. If you sync and your server still works, go back and sign in instead: it has your latest notes."),
		s.backupFile(f),
		core.Dynamic(func(cx *core.Scope) core.Node {
			if f.byKey.Get() {
				return core.View{Style: core.Style{Gap: 14}, Children: []core.Node{
					s.field(say("Recovery key when it was made"), "recovery", f.recovery, false, false, restore),
					s.field(say("New password"), "password", f.password, true, false, restore),
					s.field(say("Repeat password"), "repeat", repeat, true, false, restore),
				}}
			}
			return s.field(say("Password when it was made"), "password", f.password, true, false, restore)
		}),
		s.issue(cx),
		s.submit(say("Restore"), "restore", restore),
		s.backupSwitch(f),
		link(say("Back"), "back", func() { s.show(screenWelcome) }),
	)
}
