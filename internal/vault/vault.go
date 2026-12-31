// Package vault keeps the notes: encrypted in a local SQLite file, decrypted in memory while unlocked, and synced through a server that cannot read them.
package vault

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/crypt"
	"github.com/ultrafastwork/selenote-desktop/internal/remote"
)

var (
	ErrWrongPassword = errors.New("vault: wrong password")
	ErrWrongRecovery = errors.New("vault: wrong recovery key")
	ErrTooLarge      = errors.New("vault: the note is too large")
	ErrNoAccount     = errors.New("vault: not connected to a server")
	ErrTampered      = errors.New("vault: the server sent data that does not belong to this vault")
	ErrShortPassword = fmt.Errorf("vault: the password needs at least %d characters", MinPassword)
	// ErrRestored asks for AcceptRestore: the server was put back to a backup, and until the user agrees nothing is synced.
	ErrRestored     = errors.New("vault: the server was put back to a backup")
	ErrWentBack     = errors.New("vault: the server has an older state than this device has seen")
	ErrExists       = errors.New("vault: a vault already exists here")
	ErrFileTooLarge = errors.New("vault: the file is too large")
	ErrNoFile       = errors.New("vault: the file is not on this device")
	ErrNotBackup    = errors.New("vault: this file is not a backup")
	ErrNotColor     = errors.New("vault: not a color")
)

const (
	MinPassword = 10
	// maxBlob is the largest item the server takes.
	maxBlob = 4 << 20
	// pushItems and pushBytes keep a push within the server's limits, base64 included.
	pushItems = 100
	pushBytes = 10 << 20
	// MaxFile is the largest attachment.
	MaxFile = 50 << 20
)

const schema = `
CREATE TABLE IF NOT EXISTS meta (
	name  TEXT PRIMARY KEY,
	value BLOB NOT NULL
) STRICT;
CREATE TABLE IF NOT EXISTS notes (
	id       TEXT PRIMARY KEY,
	base_rev INTEGER NOT NULL,
	dirty    INTEGER NOT NULL,
	blob     BLOB NOT NULL
) STRICT;
CREATE TABLE IF NOT EXISTS versions (
	seq     INTEGER PRIMARY KEY AUTOINCREMENT,
	note_id TEXT NOT NULL,
	files   TEXT NOT NULL,
	blob    BLOB NOT NULL
) STRICT;
CREATE INDEX IF NOT EXISTS versions_note ON versions(note_id, seq);
CREATE TABLE IF NOT EXISTS files (
	id    TEXT PRIMARY KEY,
	added INTEGER NOT NULL,
	blob  BLOB NOT NULL
) STRICT;
`

// The names of meta's rows.
const (
	metaKDF      = "kdf"
	metaWrapped  = "wrapped_key"
	metaRecovery = "recovery_wrapped_key"
	metaAccount  = "account" // sealed
	metaCursor   = "cursor"
	metaBackups  = "backups" // sealed
	metaSwept    = "swept"   // there once no blob from before secure_delete can be left
)

// Note is a note in the clear. Doc is the editor's document as JSON and Text what it says, for the list and the search.
type Note struct {
	ID      string    `json:"-"`
	Title   string    `json:"title,omitempty"`
	Doc     string    `json:"doc,omitempty"`
	Text    string    `json:"text,omitempty"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
	Tags    []string  `json:"tags,omitempty"`
	Pinned  bool      `json:"pinned,omitempty"`
	Starred bool      `json:"starred,omitempty"`
	Color   string    `json:"color,omitempty"`
	// Notebooks are the IDs of those the note is in. One that no longer exists counts for nothing.
	Notebooks []string `json:"notebooks,omitempty"`
	// Kind is empty for a note, kindNotebook for a notebook, whose name is Title and whose description is Text, kindTag for the shortcut of the tag in Title, kindArchived, kindReadOnly, kindReminder or kindExpires for what is so of the note in Parent, kindDefault for the choice of the notebook in Parent, kindColor for a color the user made, kindWord for a word of the user's own in Title, kindRecovery for the wrapped vault key in Doc, and kindLock for a lock, whose name is Title and whose parts are in Doc.
	Kind   string `json:"kind,omitempty"`
	Parent string `json:"parent,omitempty"` // the notebook a notebook is in, or the note an item is about
	// Trashed is when the note went to the trash, zero for one that is not there.
	Trashed time.Time `json:"trashed,omitzero"`
	// Deleted marks a note that is gone for good.
	Deleted bool `json:"deleted,omitempty"`

	// Archived and ReadOnly are kept beside the note: Archive and Protect change them, and Save does not.
	Archived bool `json:"-"`
	ReadOnly bool `json:"-"`
	// Reminder and Expires are kept there too, by Remind and Expire. Expires is when the note goes to the trash, zero for never.
	Reminder Reminder  `json:"-"`
	Expires  time.Time `json:"-"`

	// Locked is the ID of the lock that the note is under, and then Doc is sealed and Text empty, unless Open says that they are as they read. Only Reveal opens a note, and Save seals it again.
	Locked string `json:"-"`
	Open   bool   `json:"-"`

	// gen tells an editor's copy from before a sync replaced the note.
	gen int
}

// sameContent takes a note in the trash for the same whenever it went there: an expired one goes on each device by itself, and that is no conflict.
func (n Note) sameContent(o Note) bool {
	return n.sameWords(o) && n.Deleted == o.Deleted && n.Pinned == o.Pinned && n.Starred == o.Starred &&
		n.Trashed.IsZero() == o.Trashed.IsZero() && slices.Equal(n.Tags, o.Tags) && n.Color == o.Color && slices.Equal(n.Notebooks, o.Notebooks) &&
		n.Kind == o.Kind && n.Parent == o.Parent
}

// sameWords leaves out a note's Text, which follows its Doc. A notebook's is its description.
func (n Note) sameWords(o Note) bool {
	return n.Title == o.Title && n.Doc == o.Doc && (n.Kind != kindNotebook || n.Text == o.Text)
}

type account struct {
	Server string `json:"server"`
	Email  string `json:"email"`
	Token  string `json:"token"`
	// History names the last restore of the server that the user of this device agreed to, empty for none. Comparing says that its notes are still being compared with the server's since then.
	History   string `json:"history,omitempty"`
	Comparing bool   `json:"comparing,omitempty"`
	// Again says, while comparing, that this device had notes from a server that was restored before. Then its revisions need not follow from those of the other devices, or theirs from its.
	Again bool `json:"again,omitempty"`
	// Named is the name of this device that the server has for Token.
	Named string `json:"named,omitempty"`
	// Gone says that the server has the account no more, or another one in its place. The notes here follow from the old one until Reconnect or Disconnect.
	Gone bool `json:"gone,omitempty"`
}

// entry is a note with where it stands against the server: base is the revision last seen there, and edits counts the changes since, 0 when there are none.
type entry struct {
	note  Note
	low   string
	files []string // the attachments it holds, by ID
	lock  string   // the lock it is under
	base  int64
	edits int
}

// rev is the revision the entry's blob is sealed as: an edited note's is the one the server will give it.
func (e *entry) rev() int64 {
	if e.edits > 0 {
		return e.base + 1
	}
	return e.base
}

// Vault is an unlocked vault. Its methods may be called from any goroutine.
type Vault struct {
	db  *sql.DB
	box *crypt.Box

	syncing sync.Mutex // held through a sync and whatever changes the account

	mu      sync.Mutex // guards what follows and the writes that go with it
	key     []byte
	notes   map[string]*entry
	flags   map[flag][]string // the items about each note, nil until they are asked for
	account *account
	now     func() time.Time
	last    map[string]time.Time // when each note's newest version was kept, since the vault opened
	stale   bool                 // files here and on the server may differ
	locks   map[string]*openLock // the open ones, by ID
	freed   map[string]string    // the attachments copied out from under a lock, by the locked ones
	lost    []string             // the locks whose change here gave way to another device's
	shut    bool                 // the vault is closed
	device  string               // what this computer calls itself
	unnamed bool                 // the server knows no names

	offered string   // the history of a restored server that the user has not agreed to
	found   Compared // since the comparison began
	done    bool     // that it ended is not told yet

	// These are guarded by syncing: while the notes are compared, the revisions the server has and how far it was read.
	there map[string]int64
	upTo  int64
}

// Exists reports whether there is a vault at path.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func source(path string, q url.Values) string {
	q.Add("_pragma", "busy_timeout(5000)")
	return "file:" + (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath() + "?" + q.Encode()
}

func openDB(path string) (*sql.DB, error) {
	q := url.Values{}
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Add("_pragma", "secure_delete(ON)") // or the old blob of a changed note stays in the file
	q.Set("_txlock", "immediate")
	db, err := sql.Open("sqlite", source(path, q))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("vault: open %s: %w", filepath.Base(path), err)
	}
	return db, nil
}

type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func setMeta(x execer, name string, value []byte) error {
	_, err := x.Exec(`INSERT INTO meta (name, value) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET value = excluded.value`, name, value)
	return err
}

func getMeta(db *sql.DB, name string) ([]byte, error) {
	var v []byte
	err := db.QueryRow(`SELECT value FROM meta WHERE name = ?`, name).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return v, err
}

func inTx(db *sql.DB, f func(*sql.Tx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// create makes the file of a new vault, whole or not at all: it is built beside path and moved there once done.
func create(path string, kdf crypt.KDF, wrapped, recovery, key []byte, acc *account) (*Vault, error) {
	if Exists(path) {
		return nil, ErrExists
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	tmp := path + ".new"
	if err := removeDB(tmp); err != nil { // left by a creation that was cut short
		return nil, err
	}
	db, err := openDB(tmp)
	if err != nil {
		return nil, err
	}
	err = inTx(db, func(tx *sql.Tx) error {
		k, err := json.Marshal(kdf)
		if err != nil {
			return err
		}
		if err := errors.Join(setMeta(tx, metaKDF, k), setMeta(tx, metaWrapped, wrapped), setMeta(tx, metaRecovery, recovery), setMeta(tx, metaSwept, []byte{1})); err != nil {
			return err
		}
		if acc != nil {
			return saveAccount(tx, crypt.NewBox(key), acc)
		}
		return nil
	})
	if err = errors.Join(err, db.Close()); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}
	if db, err = openDB(path); err != nil {
		return nil, err
	}
	return load(db, key)
}

func removeDB(path string) error {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Create makes a new vault at path and returns it with the recovery key, which is shown once and kept nowhere.
func Create(path, password string) (*Vault, string, error) {
	if err := checkPassword(password); err != nil {
		return nil, "", err
	}
	kdf := crypt.NewKDF()
	keys, err := crypt.PasswordKeys(password, kdf)
	if err != nil {
		return nil, "", err
	}
	recovery := crypt.NewRecoveryKey()
	rkeys, err := crypt.RecoveryKeys(recovery)
	if err != nil {
		return nil, "", err
	}
	key := crypt.NewVaultKey()
	v, err := create(path, kdf, crypt.WrapVaultKey(keys.Wrap, key), crypt.WrapVaultKey(rkeys.Wrap, key), key, nil)
	return v, recovery, err
}

func checkPassword(p string) error {
	if len([]rune(p)) < MinPassword {
		return ErrShortPassword
	}
	return nil
}

// Unlock opens the vault at path with its password.
func Unlock(path, password string) (*Vault, error) {
	db, err := openDB(path)
	if err != nil {
		return nil, err
	}
	keys, err := passwordKeys(db, password)
	if err == nil {
		var key []byte
		if key, err = unwrap(db, metaWrapped, keys.Wrap); err == nil {
			return load(db, key)
		}
		if errors.Is(err, crypt.ErrOpen) {
			err = ErrWrongPassword
		}
	}
	db.Close()
	return nil, err
}

func passwordKeys(db *sql.DB, password string) (crypt.Keys, error) {
	raw, err := getMeta(db, metaKDF)
	if err != nil {
		return crypt.Keys{}, err
	}
	var kdf crypt.KDF
	if err := json.Unmarshal(raw, &kdf); err != nil {
		return crypt.Keys{}, fmt.Errorf("vault: read settings: %w", err)
	}
	return crypt.PasswordKeys(password, kdf)
}

func unwrap(db *sql.DB, name string, wrap []byte) ([]byte, error) {
	wrapped, err := getMeta(db, name)
	if err != nil {
		return nil, err
	}
	return crypt.UnwrapVaultKey(wrap, wrapped)
}

// Recover opens the vault at path with its recovery key and gives it a new password, on the server too when it is connected to one.
//
// When the server refuses the key, as after the account was deleted or got another recovery key on another device, the password changes here alone: the notes must not stay shut over that. The device is then signed out, and Reconnect asks for the password of the account.
func Recover(ctx context.Context, path, recovery, password string) (*Vault, error) {
	if err := checkPassword(password); err != nil {
		return nil, err
	}
	v, rkeys, err := openRecovery(path, recovery)
	if err != nil {
		return nil, err
	}
	err = v.setPassword(password, func(c *remote.Client, p remote.NewPassword) (remote.Session, error) {
		p.Email, p.RecoveryAuth = v.account.Email, rkeys.Auth
		s, err := c.Recover(ctx, p)
		if remote.IsUnauthorized(err) {
			return remote.Session{}, nil
		}
		return s, err
	})
	if err != nil {
		v.Close()
		return nil, err
	}
	return v, nil
}

// openRecovery opens the vault at path with its recovery key.
func openRecovery(path, recovery string) (*Vault, crypt.Keys, error) {
	keys, err := crypt.RecoveryKeys(recovery)
	if err != nil {
		return nil, keys, ErrWrongRecovery
	}
	db, err := openDB(path)
	if err != nil {
		return nil, keys, err
	}
	key, err := unwrap(db, metaRecovery, keys.Wrap)
	if err != nil {
		db.Close()
		if errors.Is(err, crypt.ErrOpen) {
			err = ErrWrongRecovery
		}
		return nil, keys, err
	}
	v, err := load(db, key)
	return v, keys, err
}

// SignIn makes a vault at path from an account that exists on a server. Its notes come with the first Sync.
func SignIn(ctx context.Context, path, server, email, password string) (*Vault, error) {
	if Exists(path) {
		return nil, ErrExists
	}
	base, err := remote.NormalizeURL(server)
	if err != nil {
		return nil, err
	}
	kdf, s, key, err := login(ctx, base, email, password)
	if err != nil {
		return nil, err
	}
	return create(path, kdf, s.WrappedKey, s.RecoveryWrappedKey, key, &account{Server: base, Email: email, Token: s.Token})
}

func login(ctx context.Context, base, email, password string) (crypt.KDF, remote.Session, []byte, error) {
	fail := func(err error) (crypt.KDF, remote.Session, []byte, error) {
		return crypt.KDF{}, remote.Session{}, nil, err
	}
	c := remote.New(base, "")
	kdf, err := c.Prelogin(ctx, email)
	if err != nil {
		return fail(err)
	}
	keys, err := crypt.PasswordKeys(password, kdf)
	if err != nil {
		return fail(err)
	}
	s, err := c.Login(ctx, email, keys.Auth)
	if err != nil {
		if remote.IsUnauthorized(err) {
			err = ErrWrongPassword
		}
		return fail(err)
	}
	key, err := crypt.UnwrapVaultKey(keys.Wrap, s.WrappedKey)
	if err != nil {
		return fail(ErrTampered)
	}
	return kdf, s, key, nil
}

// load reads the notes of an opened vault. It closes db when it fails.
func load(db *sql.DB, key []byte) (_ *Vault, err error) {
	defer func() {
		if err != nil {
			db.Close()
		}
	}()
	v := &Vault{db: db, key: key, device: deviceName(), box: crypt.NewBox(key), notes: map[string]*entry{}, now: time.Now, last: map[string]time.Time{}, stale: true, locks: map[string]*openLock{}, freed: map[string]string{}}
	if raw, err := getMeta(db, metaAccount); err != nil {
		return nil, err
	} else if raw != nil {
		plain, err := v.box.OpenLocal(metaAccount, raw)
		if err != nil {
			return nil, err
		}
		v.account = &account{}
		if err := json.Unmarshal(plain, v.account); err != nil {
			return nil, err
		}
	}
	rows, err := db.Query(`SELECT id, base_rev, dirty, blob FROM notes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var e entry
		var blob []byte
		if err := rows.Scan(&id, &e.base, &e.edits, &blob); err != nil {
			return nil, err
		}
		n, err := v.open(id, e.rev(), blob)
		if err != nil {
			return nil, fmt.Errorf("vault: a saved note cannot be read: %w", err)
		}
		e.set(n)
		v.notes[id] = &e
	}
	return v, rows.Err()
}

// Close locks the vault and forgets its key. Closing the file also empties SQLite's log beside it, which holds blobs that were replaced since.
func (v *Vault) Close() error {
	v.syncing.Lock()
	defer v.syncing.Unlock()
	v.mu.Lock()
	defer v.mu.Unlock()
	v.shut = true
	err := v.closeLocks()
	clear(v.key)
	clear(v.notes)
	sweep(v.db)
	return errors.Join(err, v.db.Close())
}

// sweep writes the file anew, once, if a version of Selenote that left replaced blobs in it has used it. One that fails changes nothing and is tried again the next time.
func sweep(db *sql.DB) {
	if done, err := getMeta(db, metaSwept); err != nil || done != nil {
		return
	}
	if _, err := db.Exec(`VACUUM`); err == nil {
		_ = setMeta(db, metaSwept, []byte{1})
	}
}

func (e *entry) set(n Note) {
	e.note = n
	e.low = strings.ToLower(n.Title + "\n" + n.Text)
	e.files = fileRefs(n.Doc)
	e.lock, _, _ = Sealed(n.Doc)
}

func (v *Vault) open(id string, rev int64, blob []byte) (Note, error) {
	plain, err := v.box.OpenNote(id, rev, blob)
	if err != nil {
		return Note{}, err
	}
	n := Note{ID: id}
	return n, json.Unmarshal(plain, &n)
}

// put writes e's note as it stands, sealed. The caller holds mu.
func (v *Vault) put(x execer, e *entry) error {
	if e.note.Open {
		return errOpenNote
	}
	plain, err := json.Marshal(e.note)
	if err != nil {
		return err
	}
	blob := v.box.SealNote(e.note.ID, e.rev(), plain)
	if len(blob) > maxBlob {
		return ErrTooLarge
	}
	return putBlob(x, e, blob)
}

func putBlob(x execer, e *entry, blob []byte) error {
	_, err := x.Exec(`INSERT INTO notes (id, base_rev, dirty, blob) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET base_rev = excluded.base_rev, dirty = excluded.dirty, blob = excluded.blob`,
		e.note.ID, e.base, min(e.edits, 1), blob)
	return err
}

// NewID returns a random ID for a note, a notebook or a file.
func NewID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// NewNote returns an empty note, which the first Save of it keeps.
func (v *Vault) NewNote() Note {
	now := v.now().UTC()
	return Note{ID: NewID(), Created: now, Updated: now}
}

// Save keeps n and returns it as saved. When a sync replaced the note since n was read, n is kept beside it as a conflict copy, whose ID the returned note has.
func (v *Vault) Save(n Note) (Note, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.saveAs(n, false)
}

// SaveKeeping is Save that always keeps the text n replaces as a version, for a change of much at once.
func (v *Vault) SaveKeeping(n Note) (Note, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.saveAs(n, true)
}

// saveAs saves a note as the app has it. The caller holds mu.
func (v *Vault) saveAs(n Note, keep bool) (Note, error) {
	if n.Open {
		return v.saveOpen(n, keep)
	}
	if old := v.notes[n.ID]; n.Kind == "" && (old == nil || old.note.Doc != n.Doc) {
		if _, _, sealed := Sealed(n.Doc); !sealed {
			doc, err := v.freeFiles(n.Doc)
			if err != nil {
				return n, err
			}
			n.Doc = doc
		}
	}
	n, err := v.save(n, keep)
	return v.whole(n), err
}

// save is Save for a caller that holds mu. keep keeps the replaced text as a version however new it is.
func (v *Vault) save(n Note, keep bool) (Note, error) {
	old := v.notes[n.ID]
	if old != nil {
		if n.sameContent(old.note) {
			return old.note, nil
		}
		if n.gen != old.note.gen {
			c := v.conflictCopy(n)
			e := &entry{edits: 1}
			e.set(c)
			if err := v.put(v.db, e); err != nil {
				return n, err
			}
			v.hold(e)
			return c, nil
		}
	}
	if old == nil || !n.sameWords(old.note) {
		n.Updated = v.now().UTC() // a tag or a pin leaves the note its place in the list
	}
	e := &entry{edits: 1}
	if old != nil {
		e.base, e.edits = old.base, old.edits+1
	}
	e.set(n)
	keep = old != nil && !n.Deleted && !n.sameWords(old.note) && (keep || v.versionDue(old.note, n))
	var err error
	if keep || n.Deleted {
		err = inTx(v.db, func(tx *sql.Tx) error {
			if keep {
				err = v.keepVersion(tx, old)
			} else {
				err = dropVersions(tx, n.ID)
			}
			return errors.Join(err, v.put(tx, e))
		})
	} else {
		err = v.put(v.db, e)
	}
	if err != nil {
		return n, err
	}
	if len(e.files) > 0 && (old == nil || !slices.Equal(e.files, old.files)) {
		v.stale = true
	}
	v.hold(e)
	return n, nil
}

// Delete removes the note, leaving an empty marker that tells the other devices.
func (v *Vault) Delete(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	e := v.notes[id]
	if e == nil {
		return nil
	}
	n := e.note
	if _, err := v.save(Note{ID: id, Kind: n.Kind, Created: n.Created, Deleted: true, gen: n.gen}, false); err != nil {
		return err
	}
	return v.dropFlags(id)
}

// Duplicate keeps a copy of a note and returns it. It has the same tags, color, notebooks and attachments, but is no favorite, has no pin, is neither archived nor read-only, has no reminder and never expires, and starts a history of its own.
func (v *Vault) Duplicate(id string) (Note, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	e := v.notes[id]
	if e == nil || e.note.Deleted || e.note.Kind != "" {
		return Note{}, errors.New("vault: the note is gone")
	}
	n := e.note
	n.ID, n.gen, n.Created = NewID(), 0, v.now().UTC()
	n.Pinned, n.Starred = false, false
	n.Tags, n.Notebooks = slices.Clone(n.Tags), slices.Clone(n.Notebooks)
	if n.Title != "" {
		n.Title += " (copy)"
	}
	n, err := v.save(n, false)
	return v.whole(n), err
}

func (v *Vault) conflictCopy(n Note) Note {
	n.ID, n.gen, n.Updated = NewID(), 0, v.now().UTC()
	n.Title = strings.TrimSpace(n.Title + " (conflict copy)")
	return n
}

// Get returns the note id names, and false when there is none.
func (v *Vault) Get(id string) (Note, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	e := v.notes[id]
	if e == nil || e.note.Deleted || e.note.Kind != "" {
		return Note{}, false
	}
	return v.whole(e.note), true
}

// Notes returns the notes that hold every word of query, the last changed first. Those in the trash are among them.
func (v *Vault) Notes(query string) []Note {
	words := strings.Fields(strings.ToLower(query))
	v.mu.Lock()
	defer v.mu.Unlock()
	out := make([]Note, 0, len(v.notes))
next:
	for _, e := range v.notes {
		if e.note.Deleted || e.note.Kind != "" {
			continue
		}
		for _, w := range words {
			if !strings.Contains(e.low, w) {
				continue next
			}
		}
		out = append(out, v.whole(e.note))
	}
	slices.SortFunc(out, func(a, b Note) int { return cmp.Or(b.Updated.Compare(a.Updated), cmp.Compare(a.ID, b.ID)) })
	return out
}
