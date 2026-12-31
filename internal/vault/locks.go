package vault

import (
	"bytes"
	"cmp"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/crypt"
)

var (
	ErrLockClosed   = errors.New("vault: the lock of the note is closed")
	ErrNoLock       = errors.New("vault: the lock is not on this device")
	ErrLockPassword = errors.New("vault: wrong lock password")
	ErrLockRecovery = errors.New("vault: wrong lock recovery key")
	ErrSamePassword = errors.New("vault: a lock and the vault cannot have the same password")
	ErrFileAway     = errors.New("vault: an attachment of the note is not on this device")
	ErrLockNewer    = errors.New("vault: a newer version made the lock")
	errOpenNote     = errors.New("vault: an open note was about to be written without its lock")
)

// A lock is an item of its own. Its Doc is a lockParts, whose copies of the lock's key say nothing without the password or the recovery key. Two devices can each make one, so every locked note names its own.
const (
	kindLock    = "lock"
	lockVersion = 1
	// lockedNode is the only node of a locked note's document. Versions that know no locks refuse to show an unknown node, and so never write over it.
	lockedNode = "lockedText"
)

type lockParts struct {
	Version  int       `json:"v"`
	KDF      crypt.KDF `json:"kdf"`
	Password []byte    `json:"password"` // the key, under the password
	Recovery []byte    `json:"recovery"` // the key, for the recovery key
	Public   []byte    `json:"public"`   // the recovery key's public half, under the key
}

// envelope is what a locked note's document holds. Files are the attachments, where every version looks for them; the text names them by their place in the list, as an import gives them new IDs.
type envelope struct {
	Lock  string   `json:"lock"`
	Seal  string   `json:"seal"`
	Files []string `json:"files"`
	Data  []byte   `json:"data"`
}

type envelopeNode struct {
	Type  string   `json:"type"`
	Attrs envelope `json:"attrs"`
}

type envelopeDoc struct {
	Type    string         `json:"type"`
	Content []envelopeNode `json:"content"`
}

type lockedText struct {
	Doc  string `json:"doc"`
	Text string `json:"text"`
}

func readEnvelope(doc string) (envelope, bool) {
	if !strings.Contains(doc, `"`+lockedNode+`"`) {
		return envelope{}, false
	}
	var d envelopeDoc
	if json.Unmarshal([]byte(doc), &d) != nil || len(d.Content) != 1 || d.Content[0].Type != lockedNode || d.Content[0].Attrs.Lock == "" {
		return envelope{}, false
	}
	return d.Content[0].Attrs, true
}

func (e envelope) doc() string {
	raw, err := json.Marshal(envelopeDoc{"doc", []envelopeNode{{lockedNode, e}}})
	if err != nil {
		panic(err) // it has only strings and bytes
	}
	return string(raw)
}

// Sealed says which lock a document is under and tells one sealing of it from another, or gives false for one in the clear.
func Sealed(doc string) (lock, seal string, ok bool) {
	e, ok := readEnvelope(doc)
	return e.Lock, e.Seal, ok
}

// openLock is a lock whose key is in memory.
type openLock struct {
	id     string
	key    []byte
	box    *crypt.LockBox
	copies map[string]string // the attachments sealed under it, by the ones they were made from, and by themselves
}

func newOpenLock(id string, key []byte) *openLock {
	return &openLock{id: id, key: key, box: crypt.NewLockBox(key, id), copies: map[string]string{}}
}

// Lock is a lock as the app shows it.
type Lock struct {
	ID      string
	Created time.Time
	Open    bool
}

// Locks returns the locks, the one for newly locked notes first.
func (v *Vault) Locks() []Lock {
	v.mu.Lock()
	defer v.mu.Unlock()
	var out []Lock
	for id, e := range v.notes {
		if e.note.Kind == kindLock && !e.note.Deleted {
			out = append(out, Lock{id, e.note.Created, v.locks[id] != nil})
		}
	}
	slices.SortFunc(out, func(a, b Lock) int { return cmp.Or(a.Created.Compare(b.Created), cmp.Compare(a.ID, b.ID)) })
	return out
}

// LockOpen says whether the notes under a lock can be read now.
func (v *Vault) LockOpen(id string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.locks[id] != nil
}

func (v *Vault) lockParts(id string) (p lockParts, err error) {
	v.mu.Lock()
	e := v.notes[id]
	v.mu.Unlock()
	if e == nil || e.note.Kind != kindLock || e.note.Deleted {
		return p, ErrNoLock
	}
	if err := json.Unmarshal([]byte(e.note.Doc), &p); err != nil {
		return p, err
	}
	if p.Version != lockVersion {
		return p, ErrLockNewer
	}
	return p, nil
}

func (v *Vault) checkLockPassword(password string) error {
	if err := checkPassword(password); err != nil {
		return err
	}
	switch _, err := v.unlockKeys(password); {
	case err == nil:
		return ErrSamePassword
	case !errors.Is(err, ErrWrongPassword):
		return err
	}
	return nil
}

// setPassword has a password open the lock.
func (p *lockParts) setPassword(password, id string, key []byte) error {
	p.KDF = crypt.NewKDF()
	wrap, err := crypt.LockPasswordKey(password, p.KDF)
	if err != nil {
		return err
	}
	p.Password = crypt.WrapLockKey(wrap, key, id)
	return nil
}

// setRecovery makes a new recovery key for the lock and returns it.
func (p *lockParts) setRecovery(id string, key []byte) (string, error) {
	recovery := crypt.NewRecoveryKey()
	public, err := crypt.LockRecoveryPublic(recovery)
	if err != nil {
		return "", err
	}
	if p.Recovery, err = crypt.SealLockKey(public, key, id); err != nil {
		return "", err
	}
	p.Public = crypt.NewLockBox(key, id).SealPublic(public)
	return recovery, nil
}

func (p lockParts) open(password, id string) ([]byte, error) {
	wrap, err := crypt.LockPasswordKey(password, p.KDF)
	if err != nil {
		return nil, err
	}
	key, err := crypt.UnwrapLockKey(wrap, p.Password, id)
	if errors.Is(err, crypt.ErrOpen) {
		err = ErrLockPassword
	}
	return key, err
}

func (v *Vault) saveLock(id string, p lockParts) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	n := Note{ID: id, Kind: kindLock, Created: v.now().UTC()}
	if e := v.notes[id]; e != nil {
		n = e.note
	}
	n.Doc = string(raw)
	_, err = v.save(n, false)
	return err
}

// CreateLock makes a lock, leaves it open, and returns its recovery key, which is kept nowhere.
func (v *Vault) CreateLock(password string) (recovery string, err error) {
	if err := v.checkLockPassword(password); err != nil {
		return "", err
	}
	id, key := NewID(), crypt.NewLockKey()
	p := lockParts{Version: lockVersion}
	if err := p.setPassword(password, id, key); err != nil {
		return "", err
	}
	if recovery, err = p.setRecovery(id, key); err != nil {
		return "", err
	}
	if err := v.saveLock(id, p); err != nil {
		return "", err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.locks[id] = newOpenLock(id, key)
	return recovery, nil
}

// OpenLock opens a lock with its password, until CloseLocks or Close.
func (v *Vault) OpenLock(id, password string) error {
	p, err := v.lockParts(id)
	if err != nil {
		return err
	}
	key, err := p.open(password, id)
	if err != nil {
		return err
	}
	return v.holdLock(id, key)
}

func (v *Vault) holdLock(id string, key []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.key) == 0 || v.shut {
		clear(key)
		return ErrLockClosed // the vault was locked meanwhile
	}
	if v.locks[id] == nil {
		v.locks[id] = newOpenLock(id, key)
	}
	return v.sealVersions()
}

// ChangeLockPassword replaces the password of a lock. Its notes and its recovery key stay as they are.
func (v *Vault) ChangeLockPassword(id, current, password string) error {
	if err := v.checkLockPassword(password); err != nil {
		return err
	}
	p, err := v.lockParts(id)
	if err != nil {
		return err
	}
	key, err := p.open(current, id)
	if err != nil {
		return err
	}
	defer clear(key)
	if err := p.setPassword(password, id, key); err != nil {
		return err
	}
	return v.saveLock(id, p)
}

// RecoverLock opens a lock with its recovery key and gives it a new password.
func (v *Vault) RecoverLock(id, recovery, password string) error {
	if err := v.checkLockPassword(password); err != nil {
		return err
	}
	p, err := v.lockParts(id)
	if err != nil {
		return err
	}
	key, err := crypt.OpenLockKey(recovery, p.Recovery, id)
	if err != nil {
		return ErrLockRecovery
	}
	if _, err := crypt.NewLockBox(key, id).OpenPublic(p.Public); err != nil {
		return ErrLockRecovery
	}
	if err := p.setPassword(password, id, key); err != nil {
		return err
	}
	if err := v.saveLock(id, p); err != nil {
		return err
	}
	return v.holdLock(id, key)
}

// ReplaceLockRecovery makes a new recovery key for a lock. The one before opens it no more.
func (v *Vault) ReplaceLockRecovery(id, password string) (recovery string, err error) {
	p, err := v.lockParts(id)
	if err != nil {
		return "", err
	}
	key, err := p.open(password, id)
	if err != nil {
		return "", err
	}
	defer clear(key)
	if recovery, err = p.setRecovery(id, key); err != nil {
		return "", err
	}
	return recovery, v.saveLock(id, p)
}

// LockFor returns the first lock that a password opens, or ErrLockPassword.
func (v *Vault) LockFor(password string) (id string, err error) {
	for _, l := range v.Locks() {
		p, err := v.lockParts(l.ID)
		if errors.Is(err, ErrLockNewer) {
			continue
		}
		if err != nil {
			return "", err
		}
		switch key, err := p.open(password, l.ID); {
		case err == nil:
			clear(key)
			return l.ID, nil
		case !errors.Is(err, ErrLockPassword):
			return "", err
		}
	}
	return "", ErrLockPassword
}

// CloseLocks forgets the keys of all locks. What the app still shows of their notes is for it to forget.
func (v *Vault) CloseLocks() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.closeLocks()
}

func (v *Vault) closeLocks() error {
	if len(v.locks) == 0 {
		return nil
	}
	err := v.sealVersions()
	var plain []string
	for _, l := range v.locks {
		for from, to := range l.copies {
			if from != to { // what was attached while the lock was open
				plain = append(plain, from)
			}
		}
		clear(l.key)
	}
	clear(v.locks)
	return errors.Join(err, v.dropFiles(plain))
}

// Reveal returns a locked note as it reads, for as long as its lock is open. Save seals such a note again. One in the clear comes back as it is.
func (v *Vault) Reveal(n Note) (Note, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.reveal(n)
}

func (v *Vault) reveal(n Note) (Note, error) {
	if n.Open || n.Locked == "" {
		return n, nil
	}
	doc, text, err := v.openDoc(n.Doc)
	if err != nil {
		return n, err
	}
	n.Doc, n.Text, n.Open = doc, text, true
	return n, nil
}

func (v *Vault) openDoc(sealed string) (doc, text string, err error) {
	e, ok := readEnvelope(sealed)
	if !ok {
		return "", "", errors.New("vault: the note is not locked")
	}
	l := v.locks[e.Lock]
	if l == nil {
		return "", "", ErrLockClosed
	}
	plain, err := l.box.OpenText(e.Seal, e.Data)
	if err != nil {
		return "", "", err
	}
	var t lockedText
	if err := json.Unmarshal(plain, &t); err != nil {
		return "", "", err
	}
	files := make([]string, len(e.Files))
	for i, ref := range e.Files {
		if ids := fileRefs(ref); len(ids) == 1 {
			files[i] = ids[0]
			l.copies[ids[0]] = ids[0]
		}
	}
	return MapFiles(t.Doc, func(place string) string {
		if i, err := strconv.ParseUint(place, 16, 31); err == nil && int(i) < len(files) && files[i] != "" {
			return files[i]
		}
		return place
	}), t.Text, nil
}

// sealDoc puts a document under a lock, with copies of its attachments that are under it too.
func (v *Vault) sealDoc(l *openLock, doc, text string) (string, error) {
	e := envelope{Lock: l.id, Seal: NewID(), Files: []string{}}
	var failed error
	inner := MapFiles(doc, func(id string) string {
		if failed != nil {
			return id
		}
		id, failed = v.lockFile(l, id)
		ref := FilePrefix + id
		at := slices.Index(e.Files, ref)
		if at < 0 {
			at, e.Files = len(e.Files), append(e.Files, ref)
		}
		return fmt.Sprintf("%032x", at)
	})
	if failed != nil {
		return "", failed
	}
	plain, err := json.Marshal(lockedText{inner, text})
	if err != nil {
		return "", err
	}
	e.Data = l.box.SealText(e.Seal, plain)
	return e.doc(), nil
}

// A locked attachment starts with these, the lock's ID and the name it was sealed with.
var lockedFile = []byte("selenote locked file 1\n")

// lockedExtra is more than sealing adds to a file.
const lockedExtra = 1 << 10

func splitLocked(data []byte) (lock, name string, sealed []byte, ok bool) {
	rest, ok := bytes.CutPrefix(data, lockedFile)
	if !ok || len(rest) < 32 {
		return "", "", nil, false
	}
	return hex.EncodeToString(rest[:16]), hex.EncodeToString(rest[16:32]), rest[32:], true
}

// lockFile returns the attachment's copy under the lock, and makes it the first time. One that is not here stays what it is.
func (v *Vault) lockFile(l *openLock, id string) (string, error) {
	if to := l.copies[id]; to != "" && v.FileSize(to) >= 0 { // it goes when its note leaves the lock
		return to, nil
	}
	data, err := v.RawFile(id)
	if errors.Is(err, ErrNoFile) {
		return id, nil
	}
	if err != nil {
		return "", err
	}
	if lock, name, sealed, ok := splitLocked(data); ok {
		if lock == l.id {
			l.copies[id] = id
			return id, nil
		}
		from := v.locks[lock]
		if from == nil {
			return id, nil // it stays under its own
		}
		if data, err = from.box.OpenFile(name, sealed); err != nil {
			return "", err
		}
	}
	lock, err := hex.DecodeString(l.id)
	if err != nil || len(lock) != 16 {
		return "", ErrNoLock
	}
	name := NewID()
	raw, _ := hex.DecodeString(name)
	to := NewID()
	if err := v.putFile(to, v.box.SealFile(to, slices.Concat(lockedFile, lock, raw, l.box.SealFile(name, data)))); err != nil {
		return "", err
	}
	l.copies[id], l.copies[to] = to, to
	v.stale = true
	return to, nil
}

// freeFiles gives a document that is under no lock attachments that are under none either: a picture copied out of a locked note must not go away with the lock.
func (v *Vault) freeFiles(doc string) (string, error) {
	var failed error
	doc = MapFiles(doc, func(id string) string {
		if to := v.freed[id]; to != "" && v.FileSize(to) >= 0 { // it goes when its note is locked again
			return to
		}
		if failed != nil || len(v.locks) == 0 {
			return id
		}
		data, err := v.RawFile(id)
		if errors.Is(err, ErrNoFile) {
			return id
		}
		if err != nil {
			failed = err
			return id
		}
		lock, name, sealed, ok := splitLocked(data)
		if !ok || v.locks[lock] == nil {
			return id
		}
		if data, failed = v.locks[lock].box.OpenFile(name, sealed); failed != nil {
			return id
		}
		to := NewID()
		if failed = v.putFile(to, v.box.SealFile(to, data)); failed != nil {
			return id
		}
		v.freed[id], v.stale = to, true
		return to
	})
	return doc, failed
}

// saveOpen is save for a note as Reveal gave it, and returns it so.
func (v *Vault) saveOpen(n Note, keep bool) (Note, error) {
	l := v.locks[n.Locked]
	if l == nil {
		return n, ErrLockClosed
	}
	clear := n
	old := v.notes[n.ID]
	sealed := ""
	if old != nil && old.lock == l.id {
		doc, text, err := v.openDoc(old.note.Doc)
		if err != nil {
			return clear, err
		}
		// Each sealing differs, so what says the same is not sealed again: a sync would take it for a change.
		if doc == MapFiles(n.Doc, func(id string) string { return cmp.Or(l.copies[id], id) }) {
			sealed = old.note.Doc
		}
		keep = keep || len(text) >= shortText && len(n.Text) < len(text)/2
	}
	if sealed == "" {
		var err error
		if sealed, err = v.sealDoc(l, n.Doc, n.Text); err != nil {
			return clear, err
		}
	}
	n.Doc, n.Text, n.Open = sealed, "", false
	n, err := v.save(n, keep)
	if err != nil {
		return clear, err
	}
	return v.reveal(v.whole(n))
}

// LockNote puts a note under an open lock, with its attachments and its earlier versions. It changes all of it or nothing. Its place in the list stays.
func (v *Vault) LockNote(note, lock string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	e, l := v.notes[note], v.locks[lock]
	switch {
	case e == nil || e.note.Deleted || e.note.Kind != "":
		return errors.New("vault: the note is gone")
	case l == nil:
		return ErrLockClosed
	case e.lock != "":
		return nil
	}
	here, err := v.localFiles("")
	if err != nil {
		return err
	}
	if slices.ContainsFunc(e.files, func(id string) bool { return !here[id] }) {
		return ErrFileAway // it would come later, without the lock
	}
	n := e.note
	if n.Doc, err = v.sealDoc(l, n.Doc, n.Text); err != nil {
		return err
	}
	n.Text = ""
	return v.recast(e, n, func(ver Version) (Version, bool, error) { return v.sealVersion(l, ver) })
}

// UnlockNote takes a note out from under its lock, which must be open, with its attachments and its earlier versions.
func (v *Vault) UnlockNote(note string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	e := v.notes[note]
	if e == nil || e.note.Deleted || e.note.Kind != "" {
		return errors.New("vault: the note is gone")
	}
	if e.lock == "" {
		return nil
	}
	n, err := v.reveal(v.whole(e.note))
	if err != nil {
		return err
	}
	if n.Doc, err = v.freeFiles(n.Doc); err != nil {
		return err
	}
	n.Open = false
	return v.recast(e, n, func(ver Version) (Version, bool, error) {
		from, _, ok := Sealed(ver.Doc)
		if !ok || v.locks[from] == nil {
			return ver, false, nil
		}
		doc, text, err := v.openDoc(ver.Doc)
		if err == nil {
			doc, err = v.freeFiles(doc)
		}
		ver.Doc, ver.Text = doc, text
		return ver, true, err
	})
}

// recast writes a note as n, and each of its versions as change makes it.
func (v *Vault) recast(old *entry, n Note, change func(Version) (Version, bool, error)) error {
	next := &entry{base: old.base, edits: old.edits + 1}
	n.gen++ // an editor that still has it the other way must not write over this
	next.set(n)
	from := slices.Clone(old.files)
	write, err := v.changeVersions(n.ID, func(ver Version) (Version, bool, error) {
		from = append(from, fileRefs(ver.Doc)...)
		return change(ver)
	})
	if err != nil {
		return err
	}
	err = inTx(v.db, func(tx *sql.Tx) error { return errors.Join(v.put(tx, next), write(tx)) })
	if err != nil {
		return err
	}
	v.hold(next)
	v.stale = true
	err = v.dropFiles(from)
	_, _ = v.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`) // a backup being made can put it off until the vault closes
	return err
}

func (v *Vault) sealVersion(l *openLock, ver Version) (Version, bool, error) {
	if _, _, ok := Sealed(ver.Doc); ok {
		return ver, false, nil
	}
	doc, err := v.sealDoc(l, ver.Doc, ver.Text)
	ver.Doc, ver.Text = doc, ""
	return ver, true, err
}

// changeVersions reads a note's versions and returns what writes those that change.
func (v *Vault) changeVersions(note string, change func(Version) (Version, bool, error)) (write func(*sql.Tx) error, err error) {
	type row struct {
		seq         int64
		files, blob any
	}
	var out []row
	rows, err := v.db.Query(`SELECT seq, blob FROM versions WHERE note_id = ?`, note)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	old := map[int64][]byte{}
	for rows.Next() {
		var seq int64
		var blob []byte
		if err := rows.Scan(&seq, &blob); err != nil {
			return nil, err
		}
		old[seq] = blob
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for _, seq := range slices.Sorted(maps.Keys(old)) {
		ver, err := v.openVersion(note, old[seq])
		if err != nil {
			return nil, err
		}
		ver, changed, err := change(ver)
		if err != nil {
			return nil, err
		}
		if !changed {
			continue
		}
		plain, err := json.Marshal(ver)
		if err != nil {
			return nil, err
		}
		out = append(out, row{seq, strings.Join(fileRefs(ver.Doc), " "), v.box.SealLocal(versionName(note), plain)})
	}
	return func(tx *sql.Tx) error {
		for _, r := range out {
			if _, err := tx.Exec(`UPDATE versions SET files = ?, blob = ? WHERE seq = ?`, r.files, r.blob, r.seq); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// sealVersions puts under the open locks what versions of their notes still say without one: those kept here before another device locked the note, and those from a backup.
func (v *Vault) sealVersions() error {
	var errs []error
	for id, e := range v.notes {
		l := v.locks[e.lock]
		if l == nil || e.note.Deleted {
			continue
		}
		write, err := v.changeVersions(id, func(ver Version) (Version, bool, error) { return v.sealVersion(l, ver) })
		if err == nil {
			err = inTx(v.db, write)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// dropFiles removes those of a note's former attachments that nothing names any more. On the server they stay as long as any other.
func (v *Vault) dropFiles(ids []string) error {
	used, err := v.usedAnywhere()
	if err != nil {
		return err
	}
	return inTx(v.db, func(tx *sql.Tx) error {
		for _, id := range ids {
			if used[id] {
				continue
			}
			if _, err := tx.Exec(`DELETE FROM files WHERE id = ?`, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// LockItem is a lock as an export has it. It opens nothing without the password or the recovery key.
type LockItem struct {
	ID    string          `json:"id"`
	Parts json.RawMessage `json:"parts"`
}

// ExportLocks returns the locks that notes in an export need.
func (v *Vault) ExportLocks() []LockItem {
	var out []LockItem
	for _, l := range v.Locks() {
		v.mu.Lock()
		out = append(out, LockItem{l.ID, json.RawMessage(v.notes[l.ID].note.Doc)})
		v.mu.Unlock()
	}
	return out
}

// ImportLock adds the lock of an export unless it is here. It comes after those that are.
func (v *Vault) ImportLock(l LockItem) error {
	var p lockParts
	if raw, err := hex.DecodeString(l.ID); err != nil || len(raw) != 16 || json.Unmarshal(l.Parts, &p) != nil || p.Version == 0 {
		return ErrNoLock
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if e := v.notes[l.ID]; e != nil && (e.note.Kind != kindLock || !e.note.Deleted) {
		return nil
	}
	n := v.NewNote()
	n.ID, n.Kind, n.Doc = l.ID, kindLock, string(l.Parts)
	if e := v.notes[l.ID]; e != nil {
		n.gen = e.note.gen
	}
	_, err := v.save(n, false)
	return err
}
