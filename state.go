package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"

	"sealnote.local/desktop/internal/crypt"
	"sealnote.local/desktop/internal/remote"
	"sealnote.local/desktop/internal/vault"
)

const (
	saveDelay = 400 * time.Millisecond
	// syncDelay follows a save, and syncEvery brings in what other devices did.
	syncDelay = 3 * time.Second
	syncEvery = time.Minute
	// lockAfter is how long the computer may be left alone before the vault locks.
	lockAfter = 10 * time.Minute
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
)

// panel is the dialog open over the notes.
type panel int

const (
	panelNone panel = iota
	panelConnect
	panelAccount
	panelPassword
	panelReconnect
)

// draft is the note in the editor.
type draft struct {
	note    vault.Note
	session *richeditor.Session
	dirty   bool
	// kept says that the vault has the note, so that its absence means it was deleted.
	kept bool
}

// state is the app's. Everything in it belongs to the engine's goroutine; work that takes time runs on others and comes back through Post.
type state struct {
	app  *core.Scope
	path string

	screen  *core.Signal[screen]
	panel   *core.Signal[panel]
	busy    *core.Signal[bool]
	problem *core.Signal[string]
	// recovery is the new vault's recovery key while it is shown.
	recovery *core.Signal[string]

	vault   *vault.Vault
	session context.Context // ends as the vault locks
	end     context.CancelFunc

	notes    *core.Signal[[]vault.Note]
	query    *core.Signal[string]
	selected *ui.Selection
	draft    *draft
	opened   *core.Signal[int] // counts the notes put in the editor, which is built again for each
	saveErr  *core.Signal[string]
	stopSave func() bool

	server, email *core.Signal[string] // of the account, "" without one
	status        *core.Signal[string]
	signedOut     *core.Signal[bool]
	syncing       *core.Signal[bool]
	again         bool
	stopSync      func() bool
}

func start(app *core.Scope, path string) {
	s := &state{
		app: app, path: path,
		screen:    core.NewSignal(app, screenWelcome),
		panel:     core.NewSignal(app, panelNone),
		busy:      core.NewSignal(app, false),
		problem:   core.NewSignal(app, ""),
		recovery:  core.NewSignal(app, ""),
		notes:     core.NewSignalFunc(app, []vault.Note(nil), nil),
		query:     core.NewSignal(app, ""),
		selected:  ui.NewSelection(app, false),
		opened:    core.NewSignal(app, 0),
		saveErr:   core.NewSignal(app, ""),
		server:    core.NewSignal(app, ""),
		email:     core.NewSignal(app, ""),
		status:    core.NewSignal(app, ""),
		signedOut: core.NewSignal(app, false),
		syncing:   core.NewSignal(app, false),
	}
	if vault.Exists(path) {
		s.screen.Set(screenUnlock)
	}
	app.Effect(func() { desktop.SetApplicationMenu(app, s.menu()) })
	desktop.WatchIdle(app, lockAfter, func(idle bool) {
		if idle {
			s.lock()
		}
	})
	app.OnQuit(func(context.Context) {
		if s.vault != nil {
			s.flush()
			s.end()
			s.vault.Close()
			s.vault = nil
		}
	})
	nsgo.SetMainView(app, s.root)
}

func (s *state) menu() []desktop.MenuItem {
	locked := s.screen.Get() != screenNotes
	return []desktop.MenuItem{
		{Label: "File", Items: []desktop.MenuItem{
			{Label: "New Note", Shortcut: "mod+n", Disabled: locked, OnSelect: s.newNote},
			{Separator: true},
			{Label: "Sync Now", Shortcut: "mod+r", Disabled: locked || s.server.Get() == "", OnSelect: s.sync},
			{Label: "Lock", Shortcut: "mod+l", Disabled: locked, OnSelect: s.lock},
			{Separator: true},
			{Role: desktop.MenuQuit},
		}},
		{Label: "Edit", Items: []desktop.MenuItem{
			{Role: desktop.MenuUndo}, {Role: desktop.MenuRedo}, {Separator: true},
			{Role: desktop.MenuCut}, {Role: desktop.MenuCopy}, {Role: desktop.MenuPaste}, {Role: desktop.MenuSelectAll},
		}},
	}
}

// show goes to another screen, leaving the last one's error behind.
func (s *state) show(to screen) {
	s.problem.Set("")
	s.screen.Set(to)
}

func (s *state) openPanel(p panel) {
	s.problem.Set("")
	s.panel.Set(p)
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
	s.refreshAccount()
	s.refresh()
	s.show(next)
	s.sync()
}

// lock forgets the notes and asks for the password again. It waits while the recovery key shows, which is not shown again.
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
	for _, stop := range []func() bool{s.stopSave, s.stopSync} {
		if stop != nil {
			stop()
		}
	}
	s.stopSave, s.stopSync = nil, nil
	s.closeNote()
	s.notes.Set(nil)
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
	if s.vault != nil {
		s.notes.Set(s.vault.Notes(s.query.GetUntracked()))
	}
}

func (s *state) refreshAccount() {
	server, email, ok := s.vault.Account()
	s.server.Set(server)
	s.email.Set(email)
	s.signedOut.Set(false)
	if !ok {
		s.status.Set("On this device only")
	}
}

func (s *state) search(q string) {
	s.query.Set(q)
	s.refresh()
}

// edit puts n in the editor.
func (s *state) edit(n vault.Note, kept bool) {
	s.draft = &draft{note: n, kept: kept}
	s.selected.Set(n.ID)
	s.opened.Update(func(i int) int { return i + 1 })
}

func (s *state) closeNote() {
	s.draft = nil
	s.selected.Clear()
	s.opened.Update(func(i int) int { return i + 1 })
}

func (s *state) newNote() {
	if s.vault == nil || s.screen.GetUntracked() != screenNotes {
		return
	}
	if s.flush(); s.saveErr.GetUntracked() != "" {
		return
	}
	s.edit(s.vault.NewNote(), false)
}

func (s *state) openNote(id string) {
	if s.vault == nil || s.draft != nil && s.draft.note.ID == id {
		return
	}
	if s.flush(); s.saveErr.GetUntracked() != "" {
		s.selected.Set(s.draft.note.ID)
		return
	}
	if n, ok := s.vault.Get(id); ok {
		s.edit(n, true)
	}
}

func (s *state) deleteNote() {
	if s.draft == nil {
		return
	}
	if err := s.vault.Delete(s.draft.note.ID); err != nil {
		s.saveErr.Set(explain(err))
		return
	}
	s.saveErr.Set("")
	s.closeNote()
	s.refresh()
	s.syncIn(syncDelay)
}

// changed notes an edit of the draft, which is saved once the typing rests.
func (s *state) changed() {
	if s.draft == nil {
		return
	}
	s.draft.dirty = true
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
	saved, err := s.vault.Save(n)
	if err != nil {
		s.saveErr.Set(explain(err))
		return
	}
	s.saveErr.Set("")
	d.dirty, d.kept, d.note = false, true, saved
	if saved.ID != n.ID {
		s.edit(saved, true) // a conflict copy
	}
	s.refresh()
	s.selected.Set(saved.ID)
	s.syncIn(syncDelay)
}

func (s *state) syncIn(d time.Duration) {
	if s.server.GetUntracked() == "" || s.signedOut.GetUntracked() {
		return
	}
	if s.stopSync != nil {
		s.stopSync()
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
	s.status.Set("Syncing…")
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
		s.flush()
		s.refresh()
		s.reopen()
	}
	next := syncEvery
	switch {
	case err == nil:
		s.signedOut.Set(false)
		s.status.Set("Synced " + time.Now().Format("15:04"))
		if again {
			next = 0
		}
	case remote.IsUnauthorized(err):
		s.signedOut.Set(true)
		s.status.Set("Signed out. Your notes stay on this device.")
		if s.panel.GetUntracked() == panelNone && s.screen.GetUntracked() == screenNotes {
			s.openPanel(panelReconnect)
		}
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
	n, ok := s.vault.Get(d.note.ID)
	switch {
	case !ok:
		s.closeNote()
	case n.Doc != d.note.Doc || n.Title != d.note.Title:
		s.edit(n, true)
	default:
		d.note = n
	}
}

// explain says what went wrong in words for the user.
func explain(err error) string {
	var re *remote.Error
	switch {
	case errors.Is(err, vault.ErrWrongPassword):
		return "That password is not right."
	case errors.Is(err, vault.ErrWrongRecovery):
		return "That is not this vault's recovery key."
	case errors.Is(err, vault.ErrShortPassword):
		return "Use at least 10 characters."
	case errors.Is(err, vault.ErrTooLarge):
		return "This note is too large. Shorten it or split it."
	case errors.Is(err, vault.ErrTampered):
		return "Sync stopped: the server sent data that does not match this vault."
	case errors.Is(err, crypt.ErrWeakKDF):
		return "The server asked for unsafe encryption settings, so your password was not used."
	case errors.Is(err, remote.ErrInsecure):
		return "The server address must start with https://."
	case errors.As(err, &re):
		if re.Status == http.StatusUnauthorized {
			return "The server did not accept these details."
		}
		return re.Message
	case errors.Is(err, context.Canceled):
		return "Cancelled."
	}
	var ne interface{ Timeout() bool }
	if errors.As(err, &ne) {
		return "The server cannot be reached."
	}
	return "Something went wrong: " + err.Error()
}
