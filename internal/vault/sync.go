package vault

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/crypt"
	"github.com/ultrafastwork/selenote-desktop/internal/remote"
)

func saveAccount(x execer, box *crypt.Box, a *account) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return setMeta(x, metaAccount, box.SealLocal(metaAccount, b))
}

// Account returns the server and email the vault syncs with, and false when it is on this device alone.
func (v *Vault) Account() (server, email string, ok bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.account == nil {
		return "", "", false
	}
	return v.account.Server, v.account.Email, true
}

// unlockKeys returns the password's keys once it is known to be the vault's.
func (v *Vault) unlockKeys(password string) (crypt.Keys, error) {
	keys, err := passwordKeys(v.db, password)
	if err != nil {
		return keys, err
	}
	key, err := unwrap(v.db, metaWrapped, keys.Wrap)
	if errors.Is(err, crypt.ErrOpen) {
		err = ErrWrongPassword
	}
	clear(key)
	return keys, err
}

// Register makes an account for the vault on a server. recovery is the vault's recovery key: the server needs a proof of it for a later recovery, and the vault does not keep the key.
func (v *Vault) Register(ctx context.Context, server, email, password, recovery string) error {
	v.syncing.Lock()
	defer v.syncing.Unlock()
	base, err := remote.NormalizeURL(server)
	if err != nil {
		return err
	}
	keys, err := v.unlockKeys(password)
	if err != nil {
		return err
	}
	rkeys, err := crypt.RecoveryKeys(recovery)
	if err != nil {
		return ErrWrongRecovery
	}
	if _, err := unwrap(v.db, metaRecovery, rkeys.Wrap); err != nil {
		if errors.Is(err, crypt.ErrOpen) {
			err = ErrWrongRecovery
		}
		return err
	}
	reg := remote.Registration{Email: email, AuthKey: keys.Auth, RecoveryAuth: rkeys.Auth}
	raw, err := getMeta(v.db, metaKDF)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &reg.KDF); err != nil {
		return err
	}
	if reg.WrappedKey, err = getMeta(v.db, metaWrapped); err != nil {
		return err
	}
	if reg.RecoveryWrappedKey, err = getMeta(v.db, metaRecovery); err != nil {
		return err
	}
	s, err := remote.New(base, "").Register(ctx, reg)
	if err != nil {
		return err
	}
	return v.setAccount(&account{Server: base, Email: email, Token: s.Token})
}

func (v *Vault) setAccount(a *account) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := saveAccount(v.db, v.box, a); err != nil {
		return err
	}
	v.account = a
	return nil
}

// Reconnect opens a new session with the account's password, which may have been changed on another device: the vault then takes the new one.
func (v *Vault) Reconnect(ctx context.Context, password string) error {
	v.syncing.Lock()
	defer v.syncing.Unlock()
	server, email, ok := v.Account()
	if !ok {
		return ErrNoAccount
	}
	kdf, s, key, err := login(ctx, server, email, password)
	if err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if string(key) != string(v.key) {
		return ErrTampered
	}
	return v.savePassword(kdf, s.WrappedKey, &account{Server: server, Email: email, Token: s.Token})
}

// savePassword keeps how a new password opens the vault. The caller holds mu.
func (v *Vault) savePassword(kdf crypt.KDF, wrapped []byte, a *account) error {
	k, err := json.Marshal(kdf)
	if err != nil {
		return err
	}
	err = inTx(v.db, func(tx *sql.Tx) error {
		if err := errors.Join(setMeta(tx, metaKDF, k), setMeta(tx, metaWrapped, wrapped)); err != nil {
			return err
		}
		if a != nil {
			return saveAccount(tx, v.box, a)
		}
		return nil
	})
	if err == nil {
		v.account = a
	}
	return err
}

// ChangePassword replaces the vault's password, on the server too when it is connected to one.
func (v *Vault) ChangePassword(ctx context.Context, current, password string) error {
	if err := checkPassword(password); err != nil {
		return err
	}
	v.syncing.Lock()
	defer v.syncing.Unlock()
	keys, err := v.unlockKeys(current)
	if err != nil {
		return err
	}
	switch _, err := v.LockFor(password); {
	case err == nil:
		return ErrSamePassword
	case !errors.Is(err, ErrLockPassword):
		return err
	}
	return v.setPassword(password, func(c *remote.Client, p remote.NewPassword) (remote.Session, error) {
		p.AuthKey = keys.Auth
		return c.ChangePassword(ctx, p)
	})
}

// setPassword gives the vault a new password. For a connected vault, tell changes it on the server first: if saving it here then fails, Reconnect with the new password mends the vault, while the other order would leave a password the server does not know.
func (v *Vault) setPassword(password string, tell func(*remote.Client, remote.NewPassword) (remote.Session, error)) error {
	kdf := crypt.NewKDF()
	keys, err := crypt.PasswordKeys(password, kdf)
	if err != nil {
		return err
	}
	v.mu.Lock()
	wrapped := crypt.WrapVaultKey(keys.Wrap, v.key)
	var a *account
	if v.account != nil {
		c := *v.account
		a = &c
	}
	v.mu.Unlock()
	if a != nil {
		s, err := tell(remote.New(a.Server, a.Token), remote.NewPassword{KDF: kdf, NewAuthKey: keys.Auth, NewWrappedKey: wrapped})
		if err != nil {
			return err
		}
		a.Token = s.Token
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.savePassword(kdf, wrapped, a)
}

// Sync brings the server's changes in, then sends this device's. It reports whether any note here changed.
func (v *Vault) Sync(ctx context.Context) (changed bool, err error) {
	v.syncing.Lock()
	defer v.syncing.Unlock()
	v.mu.Lock()
	a := v.account
	v.mu.Unlock()
	if a == nil {
		return false, ErrNoAccount
	}
	c := remote.New(a.Server, a.Token)
	if changed, err = v.pull(ctx, c); err != nil {
		return changed, err
	}
	v.mu.Lock()
	files := v.stale || changed
	v.stale = false
	v.mu.Unlock()
	var there map[string]time.Time
	var fileErr error
	if files {
		// Attachments go first, so that no device meets a note without them. The notes do not wait for one that fails.
		there, fileErr = v.sendFiles(ctx, c)
	}
	conflicts, err := v.push(ctx, c)
	if err == nil && conflicts {
		// The conflicts left copies, which go out now rather than with the next sync.
		changed = true
		_, err = v.push(ctx, c)
	}
	if files && err == nil && fileErr == nil {
		var got bool
		got, fileErr = v.fetchFiles(ctx, c, there)
		changed = changed || got
	}
	if conflicts || files && (err != nil || fileErr != nil) {
		v.mu.Lock()
		v.stale = true
		v.mu.Unlock()
	}
	return changed, cmp.Or(err, fileErr)
}

func (v *Vault) cursor() (int64, error) {
	raw, err := getMeta(v.db, metaCursor)
	if err != nil || raw == nil {
		return 0, err
	}
	return strconv.ParseInt(string(raw), 10, 64)
}

func (v *Vault) pull(ctx context.Context, c *remote.Client) (changed bool, err error) {
	since, err := v.cursor()
	if err != nil {
		return false, err
	}
	for {
		items, more, err := c.Pull(ctx, since)
		if err != nil {
			return changed, err
		}
		if len(items) == 0 {
			return changed, nil
		}
		for _, it := range items {
			if it.Seq <= since {
				return changed, ErrTampered // or the loop might never end
			}
			since = it.Seq
		}
		took, err := v.take(items, since)
		changed = changed || took
		if err != nil || !more {
			return changed, err
		}
	}
}

// take applies items from the server in one transaction, with the cursor after them when it is not negative.
func (v *Vault) take(items []remote.Item, cursor int64) (changed bool, err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	next := map[string]*entry{}
	var lost []string
	err = inTx(v.db, func(tx *sql.Tx) error {
		for _, it := range items {
			old := v.notes[it.ID]
			if e := next[it.ID]; e != nil {
				old = e
			}
			if old != nil && it.Rev == old.base {
				continue // what this device sent
			}
			if old != nil && it.Rev < old.base {
				return ErrTampered
			}
			n, err := v.open(it.ID, it.Rev, it.Blob)
			if err != nil {
				return ErrTampered
			}
			if err := takeRecovery(tx, n); err != nil {
				return err
			}
			if old != nil {
				n.gen = old.note.gen
				if !n.sameContent(old.note) {
					n.gen++
					switch {
					case n.Deleted:
						if err := dropVersions(tx, n.ID); err != nil {
							return err
						}
					case old.edits == 0 && !n.sameWords(old.note) && v.versionDue(old.note, n):
						if err := v.keepVersion(tx, old); err != nil {
							return err
						}
					}
					// Of two changes to a notebook the server's stays: a copy of one would help nobody.
					if old.edits > 0 && !old.note.Deleted && old.note.Kind == "" {
						e := &entry{edits: 1}
						e.set(v.conflictCopy(old.note))
						if err := v.put(tx, e); err != nil {
							return err
						}
						next[e.note.ID] = e
					}
					if n.Kind == kindLock && old.edits > 0 && !old.note.Deleted && n.Doc != old.note.Doc {
						lost = append(lost, n.ID)
					}
				}
			}
			e := &entry{base: it.Rev}
			e.set(n)
			if err := putBlob(tx, e, it.Blob); err != nil {
				return err
			}
			next[it.ID] = e
		}
		if cursor < 0 {
			return nil
		}
		return setMeta(tx, metaCursor, strconv.AppendInt(nil, cursor, 10))
	})
	if err != nil {
		return false, err
	}
	for _, e := range next {
		v.hold(e)
	}
	v.lost = append(v.lost, lost...)
	return len(next) > 0, nil
}

// pending is a change on its way to the server and how many edits it holds.
type pending struct {
	change remote.Change
	edits  int
}

// outgoing returns the changes the server has not seen, in batches it accepts.
func (v *Vault) outgoing() ([][]pending, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	rows, err := v.db.Query(`SELECT id, base_rev, blob FROM notes WHERE dirty = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]pending
	size := 0
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.change.ID, &p.change.BaseRev, &p.change.Blob); err != nil {
			return nil, err
		}
		p.edits = v.notes[p.change.ID].edits
		if n := len(out); n == 0 || len(out[n-1]) == pushItems || size+len(p.change.Blob) > pushBytes {
			out = append(out, nil)
			size = 0
		}
		size += len(p.change.Blob)
		out[len(out)-1] = append(out[len(out)-1], p)
	}
	return out, rows.Err()
}

func (v *Vault) push(ctx context.Context, c *remote.Client) (conflicts bool, err error) {
	batches, err := v.outgoing()
	if err != nil {
		return false, err
	}
	for _, batch := range batches {
		changes := make([]remote.Change, len(batch))
		for i, p := range batch {
			changes[i] = p.change
		}
		results, err := c.Push(ctx, changes)
		if err != nil {
			return conflicts, err
		}
		var theirs []remote.Item
		for i, r := range results {
			p := batch[i]
			switch {
			case r.ID != p.change.ID || !r.Conflict && r.Rev != p.change.BaseRev+1:
				return conflicts, ErrTampered
			case !r.Conflict:
				err = v.sent(p, r.Rev)
			case r.Rev == 0:
				// The server lost the note, as after a restored backup: send it as a new one.
				conflicts = true
				err = v.rebase(p.change.ID, 0)
			default:
				conflicts = true
				theirs = append(theirs, r.Item)
			}
			if err != nil {
				return conflicts, err
			}
		}
		if len(theirs) > 0 {
			// The cursor stays: other changes may lie before these.
			if _, err := v.take(theirs, -1); err != nil {
				return conflicts, err
			}
		}
	}
	return conflicts, nil
}

// sent marks the edits in p as the server's revision rev. Edits made meanwhile wait for the next push.
func (v *Vault) sent(p pending, rev int64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	old := v.notes[p.change.ID]
	e := new(entry)
	*e = *old
	e.base, e.edits = rev, old.edits-p.edits
	var err error
	if e.edits == 0 {
		err = putBlob(v.db, e, p.change.Blob)
	} else {
		err = v.put(v.db, e)
	}
	if err == nil {
		v.hold(e)
	}
	return err
}

// rebase makes the note an edit of revision base.
func (v *Vault) rebase(id string, base int64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	old := v.notes[id]
	e := new(entry)
	*e = *old
	e.base, e.edits = base, max(old.edits, 1)
	if err := v.put(v.db, e); err != nil {
		return err
	}
	v.hold(e)
	return nil
}

// Disconnect ends the session and keeps the notes on this device. The account and its notes stay on the server.
func (v *Vault) Disconnect(ctx context.Context) error {
	v.syncing.Lock()
	defer v.syncing.Unlock()
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.account == nil {
		return nil
	}
	a := v.account
	if err := v.detach(); err != nil {
		return err
	}
	// The session expires by itself when the server cannot be told.
	_ = remote.New(a.Server, a.Token).Logout(ctx)
	return nil
}

// detach forgets the account and what its server knows. The caller holds mu.
func (v *Vault) detach() error {
	next := make(map[string]*entry, len(v.notes))
	err := inTx(v.db, func(tx *sql.Tx) error {
		// Another server knows none of these notes, so each becomes a new one.
		for id, old := range v.notes {
			e := new(entry)
			*e = *old
			e.base, e.edits = 0, 1
			if err := v.put(tx, e); err != nil {
				return err
			}
			next[id] = e
		}
		_, err := tx.Exec(`DELETE FROM meta WHERE name IN (?, ?)`, metaAccount, metaCursor)
		return err
	})
	if err != nil {
		return err
	}
	v.account, v.notes, v.flags, v.stale = nil, next, nil, true
	return nil
}
