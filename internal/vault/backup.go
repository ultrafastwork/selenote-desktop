package vault

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Backups is how the user wants copies of the vault made, and the last one. It is sealed in the vault, since a folder's name can say something about its owner.
type Backups struct {
	Every string `json:"every,omitempty"` // "" for never, or "day", "week" or "month"
	Dir   string `json:"dir,omitempty"`
	Keep  int    `json:"keep,omitempty"`
	// Tag is in the names of this device's backups, so that it never removes another's from the same folder.
	Tag string `json:"tag,omitempty"`
	// Last is when the newest backup was made, and State what the vault held then.
	Last  time.Time `json:"last,omitzero"`
	State string    `json:"state,omitempty"`
}

// Backups returns what SetBackups kept.
func (v *Vault) Backups() (b Backups, err error) {
	raw, err := getMeta(v.db, metaBackups)
	if err != nil || raw == nil {
		return b, err
	}
	plain, err := v.box.OpenLocal(metaBackups, raw)
	if err != nil {
		return b, err
	}
	return b, json.Unmarshal(plain, &b)
}

func (v *Vault) SetBackups(b Backups) error {
	plain, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return setMeta(v.db, metaBackups, v.box.SealLocal(metaBackups, plain))
}

// reader opens the vault at path beside whoever uses it. Reading holds up no writer.
func reader(path string) (*sql.DB, error) {
	return sql.Open("sqlite", source(path, url.Values{"mode": {"ro"}}))
}

// State tells one content of the vault at path from another. It is made of nonces, which are random and new at each change, so it says nothing about the notes.
func State(ctx context.Context, path string) (string, error) {
	db, err := reader(path)
	if err != nil {
		return "", err
	}
	defer db.Close()
	h := fnv.New128a()
	for _, q := range []string{
		`SELECT name, substr(value, 1, 256) FROM meta WHERE name IN ('kdf', 'wrapped_key', 'recovery_wrapped_key') ORDER BY name`,
		`SELECT id, substr(blob, 1, 24) FROM notes ORDER BY id`,
		`SELECT note_id, substr(blob, 1, 24) FROM versions ORDER BY seq`,
		`SELECT id, '' FROM files ORDER BY id`,
	} {
		rows, err := db.QueryContext(ctx, q)
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var id string
			var nonce []byte
			if err := rows.Scan(&id, &nonce); err != nil {
				rows.Close()
				return "", err
			}
			fmt.Fprintf(h, "%s %x\n", id, nonce)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return "", err
		}
		io.WriteString(h, "\n")
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// Backup writes a copy of the vault, whose file is path, to the new file to, as encrypted as the vault is. The vault can be in use meanwhile, or be locked. A copy that fails leaves no file behind.
//
// The copy has no session of the account: whoever opens it later must not reach the server with it.
func (v *Vault) Backup(ctx context.Context, path, to string) error {
	if Exists(to) {
		return os.ErrExist
	}
	db, err := reader(path)
	if err != nil {
		return err
	}
	defer db.Close()
	part := to + ".part"
	if err := removeDB(part); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `VACUUM INTO ?`, part)
	if err == nil {
		err = v.dropSession(part)
	}
	if err == nil {
		err = flushFile(part)
	}
	if err == nil {
		err = os.Rename(part, to)
	}
	if err != nil {
		return errors.Join(err, removeDB(part))
	}
	return nil
}

// dropSession takes the session out of a copy of the vault. The account itself stays, as it tells a restore, also one by an older version, that the notes have to be freed from their server.
func (v *Vault) dropSession(copied string) (err error) {
	db, err := sql.Open("sqlite", source(copied, url.Values{"_pragma": {"journal_mode(OFF)", "secure_delete(ON)"}}))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	raw, err := getMeta(db, metaAccount)
	if err != nil || raw == nil {
		return err
	}
	plain, err := v.box.OpenLocal(metaAccount, raw)
	if err != nil {
		return err
	}
	var a account
	if err := json.Unmarshal(plain, &a); err != nil {
		return err
	}
	a.Token = ""
	return saveAccount(db, v.box, &a)
}

// flushFile returns once the file is on the disk.
func flushFile(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

// Secret opens a backup: its password as it was then, or its recovery key.
type Secret struct {
	Password, Recovery string
}

// openBackup copies a backup to tmp and opens the copy, so that nothing is written beside the backup or in it. The caller closes the vault and removes tmp.
func openBackup(backup, tmp string, sec Secret) (*Vault, error) {
	if err := removeDB(tmp); err != nil { // left by a restore that was cut short
		return nil, err
	}
	in, err := os.Open(backup)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	magic := []byte("SQLite format 3\x00")
	head := make([]byte, len(magic))
	if _, err := io.ReadFull(in, head); err != nil || !bytes.Equal(head, magic) {
		return nil, ErrNotBackup
	}
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		return nil, err
	}
	db, err := openDB(tmp)
	if err != nil {
		return nil, ErrNotBackup
	}
	kdf, err := getMeta(db, metaKDF)
	if err = errors.Join(err, db.Close()); err != nil || kdf == nil {
		return nil, ErrNotBackup
	}
	if sec.Recovery != "" {
		v, _, err := openRecovery(tmp, sec.Recovery)
		return v, err
	}
	return Unlock(tmp, sec.Password)
}

// NewFromBackup makes the vault at path from a backup, whole or not at all. With a recovery key, sec's password is the vault's new one.
//
// The new vault is on this device alone: its account's server may be gone, or have newer notes that would undo the restore.
func NewFromBackup(path, backup string, sec Secret) (*Vault, error) {
	if Exists(path) {
		return nil, ErrExists
	}
	if sec.Recovery != "" {
		if err := checkPassword(sec.Password); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	tmp := path + ".restore"
	defer removeDB(tmp)
	v, err := openBackup(backup, tmp, sec)
	if err != nil {
		return nil, err
	}
	v.mu.Lock()
	if v.account != nil {
		err = v.detach()
	}
	v.mu.Unlock()
	if err == nil && sec.Recovery != "" {
		err = v.setPassword(sec.Password, nil)
	}
	key := slices.Clone(v.key)
	if err = errors.Join(err, v.Close()); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}
	db, err := openDB(path)
	if err != nil {
		return nil, err
	}
	return load(db, key)
}

// Restored counts what came back from a backup.
type Restored struct {
	Notes, Notebooks, Files int
	// Changed are the notes that say something else now. They stay as they are, and what the backup has is among their versions.
	Changed int
	// Same are the notes that are here as the backup has them.
	Same int
}

// RestoreFrom brings back what a backup has and this vault, whose file is path, has not. It takes nothing away and changes no note that is here.
func (v *Vault) RestoreFrom(ctx context.Context, path, backup string, sec Secret) (r Restored, err error) {
	tmp := path + ".restore"
	defer removeDB(tmp)
	b, err := openBackup(backup, tmp, sec)
	if err != nil {
		return r, err
	}
	defer b.Close()
	v.syncing.Lock()
	defer v.syncing.Unlock()

	// Attachments first, so that no note is without its own. Tidy removes those that turn out to be of no use.
	theirs, err := b.localFiles("")
	if err != nil {
		return r, err
	}
	here, err := v.localFiles("")
	if err != nil {
		return r, err
	}
	came := map[string]bool{}
	for id := range theirs {
		if here[id] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return r, err
		}
		data, err := b.RawFile(id)
		if err != nil {
			return r, err
		}
		if err := v.putFile(id, v.box.SealFile(id, data)); err != nil {
			return r, err
		}
		came[id] = true
	}

	old := map[string][]Version{} // the versions of the notes, there and here
	mine := map[string][]Version{}
	for id, e := range b.notes {
		if e.note.Kind != "" || e.note.Deleted {
			continue
		}
		if old[id], err = b.rawVersions(b.db, id); err != nil {
			return r, err
		}
		if mine[id], err = v.rawVersions(v.db, id); err != nil {
			return r, err
		}
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	tags, words := map[string]bool{}, map[string]bool{}
	for _, e := range v.notes {
		if e.note.Kind == kindWord && !e.note.Deleted {
			words[strings.ToLower(e.note.Title)] = true
		}
		if e.note.Kind == kindTag {
			tags[e.note.Title] = tags[e.note.Title] || !e.note.Deleted
		}
	}
	chosen := len(v.defaultItems()) > 0
	next := map[string]*entry{}
	var n Restored
	err = inTx(v.db, func(tx *sql.Tx) error {
		for id, e := range b.notes {
			if err := ctx.Err(); err != nil {
				return err
			}
			note, cur := e.note, v.notes[id]
			if note.Deleted || note.Kind == kindRecovery || note.Kind == kindTag && tags[note.Title] || note.Kind == kindDefault && chosen || note.Kind == kindWord && words[strings.ToLower(note.Title)] {
				continue
			}
			if about := v.notes[note.Parent]; isFlag(note) && about != nil && !about.note.Deleted {
				continue // a note that is here stays as it is
			}
			if cur != nil && !cur.note.Deleted {
				if note.Kind != "" {
					continue
				}
				said := Version{Title: note.Title, Doc: note.Doc, Text: note.Text}
				if note.sameWords(cur.note) {
					n.Same++
					continue
				}
				n.Changed++
				if slices.ContainsFunc(mine[id], func(o Version) bool { return o.Title == said.Title && o.Doc == said.Doc }) {
					continue
				}
				if err := v.keepVersion(tx, e); err != nil {
					return err
				}
				continue
			}
			back := &entry{edits: 1}
			if cur != nil {
				back.base, back.edits, note.gen = cur.base, cur.edits+1, cur.note.gen
			}
			if !note.Trashed.IsZero() {
				note.Trashed = v.now().UTC() // or it would be too old for the trash at once
			}
			if note.Kind == kindExpires && !readReminder(note.Title).At.After(v.now()) {
				note.Pinned = false // the note comes back to stay
			}
			back.set(note)
			if err := v.put(tx, back); err != nil {
				return err
			}
			for _, ver := range slices.Backward(old[id]) {
				o := &entry{}
				o.set(Note{ID: id, Title: ver.Title, Doc: ver.Doc, Text: ver.Text, Updated: ver.Saved})
				if err := v.keepVersion(tx, o); err != nil {
					return err
				}
			}
			next[id] = back
			switch note.Kind {
			case "":
				n.Notes++
				for _, f := range back.files {
					if came[f] {
						n.Files++
						delete(came, f)
					}
				}
			case kindNotebook:
				n.Notebooks++
			}
		}
		return nil
	})
	if err != nil {
		return r, err
	}
	for _, e := range next {
		v.hold(e)
	}
	v.stale = true
	return n, v.sealVersions() // the backup may be from before a note was locked
}
