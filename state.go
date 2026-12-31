package main

import (
	"archive/zip"
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/archive"
	"github.com/ultrafastwork/selenote-desktop/internal/crypt"
	"github.com/ultrafastwork/selenote-desktop/internal/notesnook"
	"github.com/ultrafastwork/selenote-desktop/internal/remote"
	"github.com/ultrafastwork/selenote-desktop/internal/spell"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const (
	saveDelay = 400 * time.Millisecond
	// syncDelay follows a save, and syncEvery brings in what other devices did.
	syncDelay = 3 * time.Second
	syncEvery = time.Minute
)

// screen is what the window shows.
type screen int

const (
	screenWelcome screen = iota
	screenCreate
	screenSignIn
	screenUnlock
	screenRecover
	screenRecoveryKey
	screenNotes
	screenRestore
	screenLockKey
)

// panel is the dialog open over the notes.
type panel int

const (
	panelNone panel = iota
	panelConnect
	panelAccount
	panelPassword
	panelReconnect
	panelRestored
	panelCompared
	panelNotebook
	panelTag
	panelHistory
	panelImport
	panelLink
	panelFormula
	panelCard
	panelExport
	panelRecovery
	panelSettings
	panelRestore
	panelQuick
	panelTagName
	panelColor
	panelAttached
	panelUpdate
	panelNews
	panelExportNote
	panelPrint
	panelTools
	panelSpelling
	panelRemind
	panelExpire
	panelDue
	panelLock
	panelOpenLock
	panelRecoverLock
	panelLockPassword
	panelLockRecovery
	panelNewLock
	panelLockName
	panelLostLock
	panelDevices
	panelSignOut
	panelDeleteAccount
	panelGone
)

// draft is the note in the editor.
type draft struct {
	note    vault.Note
	session *richeditor.Session
	toc     *contents
	dirty   bool
	// kept says that the vault has the note, so that its absence means it was deleted.
	kept bool
	// as is what the editor was built with.
	as prefs
	// keep has the next save keep what the note said before as a version.
	keep bool
}

// state is the app's. Everything in it belongs to the engine's goroutine; work that takes time runs on others and comes back through Post.
type state struct {
	app *core.Scope
	// window is the visible window's scope. The app's own belongs to a hidden window: a system dialog opened from it leaves the keyboard there as it closes.
	window *core.Scope
	path   string

	screen  *core.Signal[screen]
	panel   *core.Signal[panel]
	backTo  panel // where the dialog that is open leads as it closes
	behind  panel // where that one leads then
	busy    *core.Signal[bool]
	problem *core.Signal[string]
	// recovery is a new recovery key while it is shown.
	recovery *core.Signal[string]
	keyNoted func() // goes on once the recovery key of the locked notes is noted
	// keyWithout names the locks that it does not open.
	keyWithout string

	vault   *vault.Vault
	session context.Context // ends as the vault locks
	end     context.CancelFunc

	rows     *core.Signal[[]row] // what the list shows
	counts   *core.Signal[counts]
	section  *core.Signal[string]
	query    *core.Signal[string]
	tabs     *core.Signal[[]string] // the notes open, by ID
	erasing  *core.Signal[[]string] // the notes a dialog asks about deleting for good
	selected *ui.Selection
	draft    *draft

	find      *core.Signal[finding] // the bar over the open note
	findField *core.Ref

	notebooks                 *core.Signal[[]vault.Notebook]
	tab                       *core.Signal[string]          // the sidebar's
	folded                    *core.Signal[map[string]bool] // the notebooks whose own are hidden, by ID
	notebookFilter, tagFilter *core.Signal[string]
	pinnedTags                *core.Signal[[]string]
	usual                     *core.Signal[string]        // the notebook that new notes go to, by ID
	narrow                    *core.Signal[bool]          // whether the window has room for only a strip of the sidebar
	peek                      *core.Signal[bool]          // whether the sidebar is open over the list
	naming                    naming                      // what the notebook dialog is about
	linking                   linking                     // what the link dialog is about
	writing                   writing                     // what the formula dialog is about
	carding                   carding                     // what the dialog for a web card is about
	tagging                   []string                    // the notes the tag dialog is about
	renaming                  string                      // the tag the dialog for its name is about
	asking                    *core.Signal[question]      // before something is changed or deleted
	palette                   *core.Signal[[]vault.Color] // the user's own colors
	locks                     *core.Signal[[]vault.Lock]
	locking                   locking        // what the dialogs about locked notes are about
	lostLocks                 []string       // those changed on two devices at once, until the user hears of it
	compared                  vault.Compared // what the user has not heard of yet, after a restore of the server
	lockUsed                  time.Time      // when the app was last used while a lock was open, zero when none is
	stopLocks                 func() bool
	coloring                  coloring                  // what the dialog for a color is about
	inMenu                    *core.Signal[bool]        // a menu of notes is open, and Escape closes that alone
	toolRoom                  *core.Signal[core.Points] // the width the toolbar has
	removing                  *core.Signal[string]      // the notebook a dialog asks about deleting
	history                   *core.Signal[history]     // of the note its dialog is about
	report                    *core.Signal[string]      // of the last import
	files                     *core.Signal[int]         // counts the times attachments arrived
	attaching                 *core.Signal[bool]
	notice                    *core.Signal[string] // what went wrong with an attachment

	prefs     *core.Signal[prefs]
	told      *core.Signal[int]    // counts the changes of language, for which the window is built again
	page      *core.Signal[string] // of the settings
	shorten   *core.Signal[shorten]
	tray      *desktop.Tray // nil unless the user wants one
	stopClean func() bool
	spelling  spelling
	reminders reminders

	backups     *core.Signal[vault.Backups]
	backingUp   *core.Signal[bool]
	backupIssue *core.Signal[string] // why the last backup failed
	stopBackup  func() bool
	update      *core.Signal[update]
	sharing     vault.Note // the note that the dialogs for its export and for printing are about
	unread      []release  // what an update brought, until it is shown
	news        []release  // what its dialog shows
	updated     bool       // whether that is because of an update
	cutBackup   func()     // ends the backup being made, nil when there is none

	opened   *core.Signal[int] // counts the notes put in the editor, which is built again for each
	showing  *core.Memo[bool]  // whether a note is open
	marks    *core.Signal[int] // counts the changes of tags, pins and the like
	unsaved  *core.Signal[bool]
	saveErr  *core.Signal[string]
	stopSave func() bool

	server, email *core.Signal[string] // of the account, "" without one
	status        *core.Signal[string]
	signedOut     *core.Signal[bool]
	restored      *core.Signal[bool] // the server was put back to a backup, and the user has not agreed to go on
	gone          *core.Signal[bool] // the account was deleted from the server, and the user has not chosen how to go on
	evicted       bool               // another device ended the session
	listing       *core.Signal[listing]
	leaving       vault.Device // the one that a dialog asks about signing out
	syncing       *core.Signal[bool]
	again         bool
	stopSync      func() bool
}

func start(app *core.Scope, path string) *state {
	s := &state{
		app: app, path: path,
		screen:         core.NewSignal(app, screenWelcome),
		panel:          core.NewSignal(app, panelNone),
		busy:           core.NewSignal(app, false),
		inMenu:         core.NewSignal(app, false),
		problem:        core.NewSignal(app, ""),
		recovery:       core.NewSignal(app, ""),
		rows:           core.NewSignalFunc(app, []row(nil), nil),
		counts:         core.NewSignalFunc(app, counts{}, nil),
		section:        core.NewSignal(app, sectionNotes),
		tabs:           core.NewSignalFunc(app, []string(nil), slices.Equal[[]string]),
		erasing:        core.NewSignalFunc(app, []string(nil), nil),
		find:           core.NewSignal(app, finding{}),
		findField:      new(core.Ref),
		notebooks:      core.NewSignalFunc(app, []vault.Notebook(nil), slices.Equal[[]vault.Notebook]),
		removing:       core.NewSignal(app, ""),
		asking:         core.NewSignalFunc(app, question{}, nil),
		palette:        core.NewSignalFunc(app, []vault.Color(nil), slices.Equal[[]vault.Color]),
		locks:          core.NewSignalFunc(app, []vault.Lock(nil), slices.Equal[[]vault.Lock]),
		tab:            core.NewSignal(app, tabHome),
		folded:         core.NewSignalFunc(app, map[string]bool{}, nil),
		notebookFilter: core.NewSignal(app, ""),
		tagFilter:      core.NewSignal(app, ""),
		pinnedTags:     core.NewSignalFunc(app, []string(nil), slices.Equal[[]string]),
		usual:          core.NewSignal(app, ""),
		narrow:         core.NewSignal(app, false),
		peek:           core.NewSignal(app, false),
		history:        core.NewSignalFunc(app, history{}, nil),
		report:         core.NewSignal(app, ""),
		files:          core.NewSignal(app, 0),
		attaching:      core.NewSignal(app, false),
		notice:         core.NewSignal(app, ""),
		toolRoom:       core.NewSignal(app, core.Points(600)),
		marks:          core.NewSignal(app, 0),
		unsaved:        core.NewSignal(app, false),
		query:          core.NewSignal(app, ""),
		selected:       ui.NewSelection(app, true),
		opened:         core.NewSignal(app, 0),
		saveErr:        core.NewSignal(app, ""),
		server:         core.NewSignal(app, ""),
		email:          core.NewSignal(app, ""),
		status:         core.NewSignal(app, ""),
		signedOut:      core.NewSignal(app, false),
		restored:       core.NewSignal(app, false),
		gone:           core.NewSignal(app, false),
		listing:        core.NewSignalFunc(app, listing{}, nil),
		syncing:        core.NewSignal(app, false),
		prefs:          core.NewSignal(app, loadPrefs(app)),
		page:           core.NewSignal(app, pageAppearance),
		told:           core.NewSignal(app, 0),
		shorten:        core.NewSignal(app, shorten{}),
		backups:        core.NewSignal(app, checkedBackups(vault.Backups{})),
		backingUp:      core.NewSignal(app, false),
		backupIssue:    core.NewSignal(app, ""),
		update:         core.NewSignalFunc(app, update{}, nil),
		spelling:       newSpelling(app),
		reminders:      newReminders(app),
	}
	if vault.Exists(path) {
		s.screen.Set(screenUnlock)
	}
	s.followLanguage()
	s.findNews()
	s.followLooks()
	app.SetAppearance(looks[look(app)].mode)
	s.showing = core.NewMemo(app, func() bool { s.opened.Get(); return s.draft != nil })
	app.Effect(func() { desktop.SetApplicationMenu(app, s.menu()) })
	s.follow()
	app.OnNotificationPress(s.pressed)
	s.followSpelling()
	app.OnQuit(func(context.Context) {
		if s.cutBackup != nil {
			s.cutBackup()
		}
		if s.vault != nil {
			s.flush()
			s.end()
			s.vault.Close()
			s.vault = nil
		}
	})
	nsgo.SetMainView(app, s.root)
	return s
}

// The shortcuts of the window, which the editor binds too.
const (
	keyNew  = "mod+n"
	keySync = "mod+r"
	keyLock = "mod+l"

	keySettings = "mod+,"
)

func (s *state) menu() []desktop.MenuItem {
	s.told.Get()
	locked := s.screen.Get() != screenNotes
	closed := locked || !s.showing.Get()
	return []desktop.MenuItem{
		{Label: say("File"), Items: []desktop.MenuItem{
			{Label: say("New Note"), Shortcut: keyNew, Disabled: locked, OnSelect: s.newNote},
			{Label: say("Quick Search…"), Shortcut: keyQuick, Disabled: locked, OnSelect: s.openQuick},
			{Label: say("Attachments…"), Disabled: locked, OnSelect: s.openAttached},
			{Label: say("Import Notes…"), Disabled: locked, OnSelect: s.openImport},
			{Label: say("Export Notes…"), Disabled: locked, OnSelect: s.openExport},
			{Separator: true},
			{Label: say("Export This Note…"), Disabled: closed, OnSelect: s.shareOpen(panelExportNote)},
			{Label: say("Print This Note…"), Disabled: closed, OnSelect: s.shareOpen(panelPrint)},
			{Separator: true},
			{Label: say("Sync Now"), Shortcut: keySync, Disabled: locked || s.server.Get() == "", OnSelect: s.sync},
			{Label: say("Lock"), Shortcut: keyLock, Disabled: locked, OnSelect: s.lock},
			{Label: say("Close Locked Notes"), Shortcut: keyCloseLocks, Disabled: locked || !s.lockOpen(), OnSelect: s.closeLocks},
			{Label: say("Settings…"), Shortcut: keySettings, Disabled: locked, OnSelect: s.openSettings},
			{Separator: true},
			{Label: say("Quit Selenote"), Role: desktop.MenuQuit},
		}},
		{Label: say("Edit"), Items: []desktop.MenuItem{
			{Role: desktop.MenuUndo}, {Role: desktop.MenuRedo}, {Separator: true},
			{Role: desktop.MenuCut}, {Role: desktop.MenuCopy}, {Role: desktop.MenuPaste}, {Role: desktop.MenuSelectAll}, {Separator: true},
			{Label: say("Find in Note…"), Shortcut: keyFind, Disabled: closed, OnSelect: func() { s.openFind(false) }},
			{Label: say("Replace in Note…"), Shortcut: keyReplace, Disabled: closed, OnSelect: func() { s.openFind(true) }},
		}},
		{Label: say("View"), Items: []desktop.MenuItem{
			{Label: say("Larger Text"), Shortcut: keyLarger, OnSelect: func() { s.zoomBy(1) }},
			{Label: say("Smaller Text"), Shortcut: keySmaller, OnSelect: func() { s.zoomBy(-1) }},
			{Label: say("Usual Text Size"), Shortcut: keyUsual, OnSelect: s.zoomBack},
		}},
		{Label: say("Help"), Items: []desktop.MenuItem{
			{Label: say("Check for Updates…"), Disabled: locked, OnSelect: s.openUpdate},
			{Label: say("What's New…"), Disabled: locked, OnSelect: s.openNews},
		}},
	}
}

// show goes to another screen, leaving the last one's error behind.
func (s *state) show(to screen) {
	s.problem.Set("")
	s.screen.Set(to)
}

func (s *state) openPanel(p panel) {
	next := panelNone
	if p == panelNone && s.backTo != panelNone {
		p, next = s.backTo, s.behind
	}
	s.backTo, s.behind = next, panelNone
	s.problem.Set("")
	if s.panel.GetUntracked() == panelSettings && p != panelSettings {
		s.rewrite()
	}
	s.panel.Set(p)
}

// rewrite builds the open editor again if the settings for it changed. What was typed is saved first; if that fails, the editor stays as it is.
func (s *state) rewrite() {
	d := s.draft
	if d == nil || d.as == s.prefs.GetUntracked().written() {
		return
	}
	if s.flush(); s.saveErr.GetUntracked() == "" {
		s.edit(s.draft.note, s.draft.kept, false)
	}
}

// work runs f on a goroutine, shows its error, and runs done back on the engine's when there is none.
func (s *state) work(f func(context.Context) error, done func()) {
	if s.busy.GetUntracked() {
		return
	}
	s.busy.Set(true)
	s.problem.Set("")
	ctx := s.session
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		err := f(ctx)
		s.app.Post(func() {
			s.busy.Set(false)
			if err != nil {
				s.problem.Set(explain(err))
				return
			}
			done()
		})
	}()
}

// enter takes an unlocked vault and shows next.
func (s *state) enter(v *vault.Vault, next screen) {
	s.vault = v
	s.session, s.end = context.WithCancel(context.Background())
	s.query.Set("")
	s.section.Set(sectionNotes)
	s.tab.Set(cmp.Or(s.prefs.GetUntracked().FirstTab, tabHome))
	s.reminders.synced = false
	s.refreshAccount()
	s.refresh()
	s.clean()
	s.show(next)
	s.sync()
	s.loadBackups()
	s.watchLocks()
	if next == screenNotes {
		s.tellNews()
		if s.panel.GetUntracked() == panelNone {
			s.tellDue()
		}
	}
	go v.Tidy() // what it cannot remove now it will the next time
}

// lock forgets the notes and asks for the password again. It waits while the recovery key shows, which cannot be shown again.
func (s *state) lock() {
	if s.vault == nil || s.busy.GetUntracked() || s.screen.GetUntracked() != screenNotes {
		return
	}
	s.flush()
	if s.saveErr.GetUntracked() != "" {
		return // locking would lose what could not be saved
	}
	v := s.vault
	s.end()
	s.vault, s.session, s.end = nil, nil, nil
	for _, stop := range []func() bool{s.stopSave, s.stopSync, s.stopClean, s.stopBackup, s.stopLocks} {
		if stop != nil {
			stop()
		}
	}
	s.stopSave, s.stopSync, s.stopClean, s.stopBackup, s.stopLocks = nil, nil, nil, nil, nil
	s.locks.Set(nil)
	s.locking, s.lostLocks, s.compared = locking{}, nil, vault.Compared{}
	s.lockUsed = time.Time{}
	s.hushTitles()
	s.reminders.due.Set(nil)
	s.reminders.about = nil
	s.forgetSpelling()
	s.spelling.words.Set(nil)
	s.spelling.own = map[string]bool{}
	s.backups.Set(checkedBackups(vault.Backups{}))
	s.backupIssue.Set("")
	s.clearEditor()
	s.find.Set(finding{})
	s.tabs.Set(nil)
	s.erasing.Set(nil)
	s.rows.Set(nil)
	s.counts.Set(counts{})
	s.notebooks.Set(nil)
	s.pinnedTags.Set(nil)
	s.usual.Set("")
	s.notebookFilter.Set("")
	s.tagFilter.Set("")
	s.peek.Set(false)
	s.removing.Set("")
	s.history.Set(history{})
	s.report.Set("")
	s.naming = naming{}
	s.linking, s.writing, s.carding = linking{}, writing{}, carding{}
	s.tagging = nil
	s.renaming = ""
	s.sharing = vault.Note{}
	s.asking.Set(question{})
	s.palette.Set(nil)
	s.coloring = coloring{}
	s.query.Set("")
	s.backTo, s.behind = panelNone, panelNone
	s.listing.Set(listing{})
	s.leaving, s.evicted = vault.Device{}, false
	s.shorten.Set(shorten{})
	s.panel.Set(panelNone)
	s.show(screenUnlock)
	// Close waits for a sync to stop, and the vault can be unlocked again only after it.
	s.busy.Set(true)
	go func() {
		v.Close()
		s.app.Post(func() { s.busy.Set(false) })
	}()
}

// after runs f once d has passed, for as long as the app runs.
func (s *state) after(d time.Duration, f func()) (stop func() bool) {
	s.app.Run(func() { stop = s.app.AfterFunc(d, f) })
	return stop
}

func (s *state) refresh() {
	if s.vault == nil {
		return
	}
	all := s.vault.Notes("")
	s.remember(all)
	c := count(all)
	section := s.section.GetUntracked()
	notebooks := s.vault.Notebooks()
	s.notebooks.Set(notebooks)
	s.pinnedTags.Set(s.vault.PinnedTags())
	s.ownWords(s.vault.Words())
	palette := s.vault.Palette()
	s.palette.Set(palette)
	s.usual.Set(s.vault.DefaultNotebook())
	s.locks.Set(s.vault.Locks())
	gone := false
	if tag, ok := strings.CutPrefix(section, tagPrefix); ok {
		gone = !slices.ContainsFunc(c.tags, func(t tagCount) bool { return t.name == tag })
	} else if color, ok := strings.CutPrefix(section, colorPrefix); ok {
		_, own := colorByID(color, palette)
		gone = !own && (c.colors[color] == 0 || swatches[color] == 0)
	} else if id, ok := strings.CutPrefix(section, notebookPrefix); ok {
		gone = !slices.ContainsFunc(notebooks, func(b vault.Notebook) bool { return b.ID == id })
	}
	if gone {
		section = sectionNotes
		s.section.Set(section)
	}
	if q := s.query.GetUntracked(); q != "" {
		all = s.vault.Notes(q)
	}
	s.counts.Set(c)
	now := time.Now()
	if section == sectionReminders {
		now = s.clock()
	}
	s.rows.Set(rows(all, section, now))
	s.prune()
}

func (s *state) refreshAccount() {
	server, email, ok := s.vault.Account()
	s.server.Set(server)
	s.email.Set(email)
	s.signedOut.Set(false)
	s.restored.Set(false)
	s.gone.Set(s.vault.Gone())
	if !ok {
		s.status.Set(say("On this device only"))
	}
}

func (s *state) search(q string) {
	s.query.Set(q)
	s.refresh()
}

// goTo shows a section of the vault in the list.
func (s *state) goTo(section string) {
	s.section.Set(section)
	s.deselect()
	s.refresh()
}

// edit puts n in the editor, in its own tab if it has one, else in the current one or, if fresh, a new one.
func (s *state) edit(n vault.Note, kept, fresh bool) {
	at := -1
	again := s.draft != nil && s.draft.note.ID == n.ID // only built anew, so that several selected notes stay so
	if s.draft != nil {
		at = slices.Index(s.tabs.GetUntracked(), s.draft.note.ID)
	}
	s.draft = &draft{note: n, kept: kept, as: s.prefs.GetUntracked().written()}
	s.notice.Set("")
	s.unsaved.Set(false)
	tabs := slices.Clone(s.tabs.GetUntracked())
	switch {
	case slices.Contains(tabs, n.ID):
	case at >= 0 && !fresh:
		tabs[at] = n.ID
	default:
		tabs = append(tabs, n.ID)
	}
	s.setTabs(tabs)
	if !again || !s.several() {
		s.selected.Set(n.ID)
	}
	s.opened.Update(func(i int) int { return i + 1 })
}

// setTabs keeps the tabs whose notes still exist.
func (s *state) setTabs(tabs []string) {
	s.tabs.Set(slices.DeleteFunc(slices.Clone(tabs), func(id string) bool {
		if s.draft != nil && s.draft.note.ID == id {
			return false
		}
		_, ok := s.vault.Get(id)
		return !ok
	}))
}

// clearEditor empties the editor, whose draft must be saved or unwanted.
func (s *state) clearEditor() {
	s.draft = nil
	s.unsaved.Set(false)
	s.selected.Clear()
	s.opened.Update(func(i int) int { return i + 1 })
}

func (s *state) closeTab(id string) {
	current := s.draft != nil && s.draft.note.ID == id
	if current {
		if s.flush(); s.saveErr.GetUntracked() != "" {
			return
		}
		id = s.draft.note.ID // a conflict copy has another
	}
	s.dropTab(id)
}

// dropTab closes a tab without saving, and shows the one beside it if it was the current.
func (s *state) dropTab(id string) {
	tabs := slices.Clone(s.tabs.GetUntracked())
	at := slices.Index(tabs, id)
	if at >= 0 {
		tabs = slices.Delete(tabs, at, at+1)
	}
	if s.draft == nil || s.draft.note.ID != id {
		s.setTabs(tabs)
		return
	}
	s.clearEditor()
	s.setTabs(tabs)
	if tabs = s.tabs.GetUntracked(); len(tabs) > 0 {
		s.openNote(tabs[min(max(at, 0), len(tabs)-1)], false)
	}
}

// tabTitle follows the note a tab shows.
func (s *state) tabTitle(id string) string {
	s.opened.Get()
	s.rows.Get()
	if s.draft != nil && s.draft.note.ID == id {
		return heading(s.draft.note)
	}
	if s.vault != nil {
		if n, ok := s.vault.Get(id); ok {
			return heading(n)
		}
	}
	return ""
}

// newNote starts a note that belongs in the section shown, and in the default notebook unless that is another.
func (s *state) newNote() {
	if s.vault == nil || s.screen.GetUntracked() != screenNotes {
		return
	}
	if s.flush(); s.saveErr.GetUntracked() != "" {
		return
	}
	n := s.vault.NewNote()
	n.Title = s.prefs.GetUntracked().title(time.Now())
	if usual := s.vault.DefaultNotebook(); usual != "" {
		n.Notebooks = []string{usual}
	}
	switch section := s.section.GetUntracked(); {
	case section == sectionTrash || section == sectionArchive || section == sectionReminders:
		s.goTo(sectionNotes)
	case section == sectionStarred:
		n.Starred = true
	case strings.HasPrefix(section, tagPrefix):
		n.Tags = []string{strings.TrimPrefix(section, tagPrefix)}
	case strings.HasPrefix(section, colorPrefix):
		n.Color = strings.TrimPrefix(section, colorPrefix)
	case strings.HasPrefix(section, notebookPrefix):
		n.Notebooks = []string{strings.TrimPrefix(section, notebookPrefix)}
	}
	s.edit(n, false, true)
}

func (s *state) openNote(id string, fresh bool) {
	if s.vault == nil || s.draft != nil && s.draft.note.ID == id {
		return
	}
	if s.flush(); s.saveErr.GetUntracked() != "" {
		s.selected.Set(s.draft.note.ID)
		return
	}
	s.problem.Set("") // a locked note shows it
	if n, ok := s.read(id); ok {
		s.edit(n, true, fresh)
	}
}

// mark changes a note in what is not its text: its tags, pin, star or place in the trash.
func (s *state) mark(id string, change func(*vault.Note)) { s.markAll([]string{id}, change) }

// markAll is mark for several notes. It stops at the first that cannot be saved. The IDs it returns are the notes' own after it: a conflict copy has another.
func (s *state) markAll(ids []string, change func(*vault.Note)) []string {
	if s.vault == nil || len(ids) == 0 {
		return nil
	}
	ids = slices.Clone(ids)
	if d := s.draft; d != nil && slices.Contains(ids, d.note.ID) {
		at := slices.Index(ids, d.note.ID)
		if s.flush(); s.saveErr.GetUntracked() != "" {
			return nil
		}
		if d.kept {
			ids[at] = s.draft.note.ID
		} else { // nothing written yet, so nothing to save
			change(&d.note)
			s.marks.Update(func(i int) int { return i + 1 })
			if ids = slices.Delete(ids, at, at+1); len(ids) == 0 {
				return nil
			}
		}
	}
	s.saveErr.Set("")
	for _, id := range ids {
		n, ok := s.vault.Get(id)
		if !ok {
			continue
		}
		change(&n)
		saved, err := s.vault.Save(n)
		if err != nil {
			s.saveErr.Set(explain(err))
			break
		}
		if d := s.draft; d != nil && d.note.ID == id {
			d.note = s.reveal(saved)
		}
	}
	s.marks.Update(func(i int) int { return i + 1 })
	s.refresh()
	s.syncIn(syncDelay)
	return ids
}

// currentLast puts the open note after the others, as closing its tab opens the one beside it.
func (s *state) currentLast(ids []string) []string {
	if d := s.draft; d != nil && slices.Contains(ids, d.note.ID) {
		return append(with(ids, d.note.ID, false), d.note.ID)
	}
	return ids
}

func (s *state) trash(ids ...string) {
	now := time.Now().UTC()
	for _, id := range s.currentLast(s.markAll(ids, func(n *vault.Note) { n.Trashed = now })) {
		if n, ok := s.vault.Get(id); ok && !n.Trashed.IsZero() {
			s.dropTab(id)
		}
	}
}

func (s *state) restore(ids ...string) {
	s.keepRestored(ids)
	ids = s.markAll(ids, func(n *vault.Note) { n.Trashed = time.Time{} })
	if d := s.draft; d != nil && slices.Contains(ids, d.note.ID) && d.note.Trashed.IsZero() {
		s.edit(d.note, true, false) // it can be written in again
	}
}

// duplicate copies notes. The copy of a single one opens in a tab beside it.
func (s *state) duplicate(ids ...string) {
	if s.vault == nil {
		return
	}
	at := -1
	if s.draft != nil {
		at = slices.Index(ids, s.draft.note.ID)
	}
	if s.flush(); s.saveErr.GetUntracked() != "" {
		return
	}
	ids = slices.Clone(ids)
	if at >= 0 {
		if ids[at] = s.draft.note.ID; !s.draft.kept {
			return // still empty
		}
	}
	var last vault.Note
	for _, id := range slices.Backward(ids) { // the last changed is the first in the list, so the copies stand as their notes do
		n, err := s.vault.Duplicate(id)
		if err != nil {
			s.saveErr.Set(explain(err))
			break
		}
		last = n
	}
	s.refresh()
	s.syncIn(syncDelay)
	if len(ids) == 1 && last.ID != "" {
		s.openNote(last.ID, true)
	}
}

// deleteForever removes notes on every device.
func (s *state) deleteForever(ids ...string) {
	for _, id := range s.currentLast(ids) {
		if err := s.vault.Delete(id); err != nil {
			s.saveErr.Set(explain(err))
			break
		}
		s.dropTab(id)
	}
	s.refresh()
	s.syncIn(syncDelay)
}

// changed notes an edit of the draft, which is saved once the typing rests.
func (s *state) changed() {
	if s.draft == nil {
		return
	}
	s.draft.dirty = true
	s.unsaved.Set(true)
	if s.stopSave != nil {
		s.stopSave()
	}
	s.stopSave = s.after(saveDelay, s.flush)
}

// flush saves the draft now if it has changed.
func (s *state) flush() {
	d := s.draft
	if s.vault == nil || d == nil || !d.dirty {
		return
	}
	n := d.note
	if d.session != nil {
		n.Doc, n.Text = d.session.JSON(), d.session.Text()
	}
	save := s.vault.Save
	if d.keep {
		save = s.vault.SaveKeeping
	}
	saved, err := save(n)
	if err != nil {
		s.saveErr.Set(explain(err))
		return
	}
	s.saveErr.Set("")
	d.dirty, d.keep, d.kept, d.note = false, false, true, saved
	s.unsaved.Set(false)
	if saved.ID != n.ID {
		s.edit(saved, true, false) // a conflict copy
	}
	s.refresh()
	if !s.several() {
		s.selected.Set(saved.ID)
	}
	s.syncIn(syncDelay)
}

func (s *state) syncIn(d time.Duration) {
	if s.stopSync != nil {
		s.stopSync() // also when none follows, or it would ask the user again
	}
	if s.server.GetUntracked() == "" || s.signedOut.GetUntracked() || s.restored.GetUntracked() || s.gone.GetUntracked() {
		return
	}
	s.stopSync = s.after(d, s.sync)
}

// sync runs a sync now, or once more after the one that is running.
func (s *state) sync() {
	if s.vault == nil || s.server.GetUntracked() == "" {
		return
	}
	if s.syncing.GetUntracked() {
		s.again = true
		return
	}
	s.flush()
	s.syncing.Set(true)
	s.status.Set(say("Syncing…"))
	v, ctx := s.vault, s.session
	go func() {
		changed, err := v.Sync(ctx)
		s.app.Post(func() { s.synced(v, changed, err) })
	}()
}

func (s *state) synced(v *vault.Vault, changed bool, err error) {
	s.syncing.Set(false)
	again := s.again
	s.again = false
	if s.vault != v {
		s.sync() // locked meanwhile, and maybe unlocked again
		return
	}
	if changed {
		s.files.Update(func(i int) int { return i + 1 })
		s.flush()
		s.refresh()
		s.reopen()
		s.setTabs(s.tabs.GetUntracked())
	}
	s.tellLost()
	s.tellCompared()
	if !s.reminders.synced {
		s.reminders.synced = true
		s.expire()
	}
	next := syncEvery
	switch {
	case err == nil:
		s.signedOut.Set(false)
		s.restored.Set(false)
		s.status.Set(sayf("Synced %s", s.prefs.GetUntracked().clock(time.Now())))
		if again {
			next = 0
		}
	case remote.IsUnauthorized(err):
		s.evicted = remote.SignedOut(err)
		s.signedOut.Set(true)
		s.status.Set(say("Signed out. Your notes stay on this device."))
		if s.panel.GetUntracked() == panelNone && s.screen.GetUntracked() == screenNotes {
			s.openPanel(panelReconnect)
		}
	case errors.Is(err, vault.ErrRestored):
		s.signedOut.Set(false)
		s.askRestored()
	case errors.Is(err, vault.ErrAccountGone):
		s.signedOut.Set(false)
		s.restored.Set(false)
		s.askGone()
	case errors.Is(err, vault.ErrNoAccount):
	default:
		s.status.Set(explain(err))
	}
	s.syncIn(next)
}

// reopen brings the editor up to date with a sync that changed its note.
func (s *state) reopen() {
	d := s.draft
	if d == nil || d.dirty || !d.kept {
		return
	}
	n, ok := s.read(d.note.ID)
	switch {
	case !ok:
		s.dropTab(d.note.ID)
	case n.Doc != d.note.Doc || n.Locked != d.note.Locked || n.Open != d.note.Open || n.Title != d.note.Title || locked(n) != locked(d.note) || n.Trashed.IsZero() != d.note.Trashed.IsZero():
		s.edit(n, true, false)
	default:
		d.note = n
		s.marks.Update(func(i int) int { return i + 1 })
	}
}

// explain says what went wrong in words for the user.
func explain(err error) string {
	var re *remote.Error
	var of wrongLock
	switch {
	case errors.As(err, &of) && errors.Is(err, vault.ErrLockPassword):
		return sayf("That is not the password of “%s”.", of.name)
	case errors.As(err, &of) && errors.Is(err, vault.ErrLockRecovery):
		return sayf("That recovery key does not open “%s”.", of.name)
	case errors.Is(err, vault.ErrLockTaken):
		return say("Another lock has this password already. Each lock needs its own.")
	case errors.Is(err, vault.ErrLockName):
		return sayf("Give the lock a name of up to %d characters.", vault.MaxLockName)
	case errors.Is(err, vault.ErrLockNamed):
		return say("Another lock has this name already.")
	case errors.Is(err, vault.ErrLockExists):
		return say("Another device made a lock meanwhile. Close this and try again.")
	case errors.Is(err, vault.ErrLockChanged):
		return say("This lock was just changed on another device. Try again.")
	case errors.Is(err, vault.ErrWrongPassword):
		return say("That password is not right.")
	case errors.Is(err, vault.ErrWrongRecovery):
		return say("That is not this vault's recovery key.")
	case errors.Is(err, vault.ErrLockPassword):
		return say("That is not the password of your locked notes.")
	case errors.Is(err, vault.ErrLockRecovery):
		return say("That is not the recovery key of your locked notes.")
	case errors.Is(err, vault.ErrSamePassword):
		return say("Locked notes and the vault cannot have the same password.")
	case errors.Is(err, vault.ErrLockClosed):
		return say("This note is locked.")
	case errors.Is(err, vault.ErrNoLock):
		return say("What opens this note is not on this device yet. Sync, and try again.")
	case errors.Is(err, vault.ErrLockNewer):
		return say("A newer version of Selenote locked this note. Update Selenote to open it.")
	case errors.Is(err, vault.ErrFileAway):
		return say("Some of its attachments are not on this device yet. Sync, and try again.")
	case errors.Is(err, vault.ErrShortPassword):
		return say("Use at least 10 characters.")
	case errors.Is(err, vault.ErrTooLarge):
		return say("This note is too large. Shorten it or split it.")
	case errors.Is(err, vault.ErrFileTooLarge):
		return say("Files can be up to 50 MB.")
	case errors.Is(err, zip.ErrFormat), errors.Is(err, notesnook.ErrNotExport):
		return say("This is not a zip file of exported notes. A Notesnook backup (.nnbackupz) does not work here.")
	case errors.Is(err, spell.ErrUnavailable):
		return say("This computer has no spell checker.")
	case errors.Is(err, vault.ErrNotBackup):
		return say("This is not a Selenote backup, or it is damaged.")
	case errors.Is(err, errBackupFolder):
		return say("The backup folder cannot be found. Is its drive connected?")
	case errors.Is(err, archive.ErrNewer):
		return say("A newer version of Selenote made this file. Update Selenote to import it.")
	case errors.Is(err, errOldPassword):
		return say("The server does not know this password. If the server was put back to a backup, enter the password from that time. If you first turned on sync after the backup, turn it off and on again on one device. The others then only sign in again.")
	case errors.Is(err, errNoNewAccount):
		return say("The server has no account with this email and password.")
	case errors.Is(err, vault.ErrAccountGone):
		return say("The account was deleted from the server.")
	case errors.Is(err, vault.ErrOldServer):
		return say("This needs a newer version of the server. Ask whoever runs it to update it. Sync goes on as before.")
	case remote.SignedOut(err):
		return say("Another device signed this one out.")
	case errors.Is(err, vault.ErrWentBack):
		return say("Sync stopped: the server has an older state than this device. Whoever runs it has to put it back with its restore command.")
	case errors.Is(err, vault.ErrTampered):
		return say("Sync stopped: the server sent data that does not match this vault.")
	case errors.Is(err, crypt.ErrWeakKDF):
		return say("The server asked for unsafe encryption settings, so your password was not used.")
	case errors.Is(err, remote.ErrInsecure):
		return say("The server address must start with https://.")
	case errors.As(err, &re):
		if re.Status == http.StatusUnauthorized {
			return say("This device is signed out. Sync to sign in again.")
		}
		return re.Message
	case errors.Is(err, context.Canceled):
		return say("Cancelled.")
	}
	var ne interface{ Timeout() bool }
	if errors.As(err, &ne) {
		return say("The server cannot be reached.")
	}
	return sayf("Something went wrong: %s", err.Error())
}
