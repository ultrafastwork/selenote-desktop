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

// Reconnect opens a new session with the account's password, which may have been changed on another device: the vault then takes the new one. After the account was deleted this is for one that another device made again: all notes here then go to it as new ones, so that what differs is kept beside what it has.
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
	a := *v.account
	a.Token, a.Named = s.Token, ""
	if !a.Gone {
		return v.savePassword(kdf, s.WrappedKey, &a)
	}
	var notes map[string]*entry
	err = v.savePassword(kdf, s.WrappedKey, &account{Server: a.Server, Email: a.Email, Token: a.Token}, func(tx *sql.Tx) (err error) {
		notes, err = v.anew(tx)
		return err
	})
	if err == nil {
		v.restart(notes)
	}
	return err
}

// savePassword keeps how a new password opens the vault, together with what more does. The caller holds mu.
func (v *Vault) savePassword(kdf crypt.KDF, wrapped []byte, a *account, more ...func(*sql.Tx) error) error {
	k, err := json.Marshal(kdf)
	if err != nil {
		return err
	}
	err = inTx(v.db, func(tx *sql.Tx) error {
		if err := errors.Join(setMeta(tx, metaKDF, k), setMeta(tx, metaWrapped, wrapped)); err != nil {
			return err
		}
		for _, f := range more {
			if err := f(tx); err != nil {
				return err
			}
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
	err = v.setPassword(password, func(c *remote.Client, p remote.NewPassword) (remote.Session, error) {
		p.AuthKey = keys.Auth
		return c.ChangePassword(ctx, p)
	})
	if c := v.client(); err == nil && c != nil {
		// The new session has no name yet. If this fails, the next sync does it.
		_ = v.introduce(ctx, c)
	}
	return err
}

// setPassword gives the vault a new password. For a connected vault, tell changes it on the server first: if saving it here then fails, Reconnect with the new password mends the vault, while the other order would leave a password the server does not know. Without the account on the server it changes here alone.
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
	if a != nil && !a.Gone {
		s, err := tell(remote.New(a.Server, a.Token), remote.NewPassword{KDF: kdf, NewAuthKey: keys.Auth, NewWrappedKey: wrapped})
		switch {
		case remote.AccountDeleted(err):
			a.Gone = true
		case err != nil:
			return err
		default:
			a.Token, a.Named = s.Token, ""
		}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.savePassword(kdf, wrapped, a)
}

// client returns one for the account, or nil without one or when it is gone.
func (v *Vault) client() *remote.Client {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.account == nil || v.account.Gone {
		return nil
	}
	c := remote.New(v.account.Server, v.account.Token)
	c.History = v.account.History
	return c
}

// Sync brings the server's changes in, then sends this device's. It reports whether any note here changed.
func (v *Vault) Sync(ctx context.Context) (changed bool, err error) {
	v.syncing.Lock()
	defer v.syncing.Unlock()
	c, err := v.asked()
	if err != nil {
		return false, err
	}
	changed, err = v.sync(ctx, c)
	return changed, v.ended(c, err)
}

func (v *Vault) sync(ctx context.Context, c *remote.Client) (changed bool, err error) {
	if changed, err = v.pull(ctx, c); err != nil {
		return changed, err
	}
	if !v.unnamed {
		// Nothing depends on it, and the next sync tries again.
		v.unnamed = remote.Unsupported(v.introduce(ctx, c))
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
	more := conflicts
	for round := 0; err == nil && more && (round == 0 || v.there != nil && round < maxRounds); round++ {
		// The conflicts left copies, which go out now rather than with the next sync.
		changed = true
		more, err = v.push(ctx, c)
	}
	if err == nil && !more && v.there != nil {
		err = v.compared()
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
	v.mu.Lock()
	comparing := v.account.Comparing
	v.mu.Unlock()
	var since int64
	var there map[string]int64
	if v.there = nil; comparing {
		there = map[string]int64{} // from the start, each time until it is done
	} else if since, err = v.cursor(); err != nil {
		return false, err
	}
	for {
		page, err := c.Pull(ctx, since)
		if err != nil {
			if err = v.heed(c, err); errors.Is(err, errAgain) {
				continue
			}
			return changed, err
		}
		if page.Seq != nil && *page.Seq < since {
			return changed, ErrWentBack
		}
		items := page.Items
		if len(items) == 0 {
			v.there, v.upTo = there, since
			return changed, nil
		}
		for _, it := range items {
			if it.Seq <= since {
				return changed, ErrTampered // or the loop might never end
			}
			since = it.Seq
		}
		cursor := since
		if comparing {
			cursor = -1 // it moves once all is compared
		}
		took, err := v.take(items, cursor)
		changed = changed || took
		if err != nil {
			return changed, err
		}
		if comparing {
			for _, it := range items {
				there[it.ID] = it.Rev
			}
		}
		if !page.More {
			v.there, v.upTo = there, since
			return changed, nil
		}
	}
}

// take applies items from the server in one transaction, with the cursor after them when it is not negative.
func (v *Vault) take(items []remote.Item, cursor int64) (changed bool, err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	next := map[string]*entry{}
	comparing, found := v.account != nil && v.account.Comparing, Compared{}
	again := comparing && v.account.Again
	var lost []string
	err = inTx(v.db, func(tx *sql.Tx) error {
		for _, it := range items {
			old := v.notes[it.ID]
			if e := next[it.ID]; e != nil {
				old = e
			}
			if old != nil && it.Rev == old.base && !comparing {
				continue // what this device sent
			}
			if old != nil && it.Rev < old.base && !comparing {
				return ErrWentBack
			}
			n, err := v.open(it.ID, it.Rev, it.Blob)
			if err != nil {
				return ErrTampered
			}
			apart := comparing && old != nil && it.After != nil && *it.After > 0 && old.base > *it.After
			unsure := again || comparing && it.After != nil && *it.After == 0
			if comparing && old != nil && it.Rev <= old.base {
				if stays, err := v.outrank(tx, old, it.Rev, n, apart, unsure, next, &found); err != nil {
					return err
				} else if stays {
					continue
				}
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
					case old.edits == 0 && !n.sameWords(old.note) && (v.versionDue(old.note, n) || comparing && old.note.says()):
						if err := v.keepVersion(tx, old); err != nil {
							return err
						}
					}
					// Of two changes to a notebook the server's stays: a copy of one would help nobody.
					if (old.edits > 0 || (apart || unsure) && n.Deleted) && !old.note.Deleted && old.note.Kind == "" {
						if err := v.keepBeside(tx, old.note, next, comparing, &found); err != nil {
							return err
						}
					}
					if n.Kind == kindLock && (old.edits > 0 || apart) && !old.note.Deleted && n.Doc != old.note.Doc {
						lost = append(lost, n.ID)
					}
					found.Recovery = found.Recovery || apart && n.Kind == kindRecovery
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
	if comparing {
		v.found.add(found)
	}
	return len(next) > 0, nil
}

// pending is a change on its way to the server and how many edits it holds.
type pending struct {
	change remote.Change
	edits  int
}

// outgoing returns the changes the server has not seen, in batches it accepts. While the notes are compared, those that it has only in an older revision are among them, under the revision they have here.
func (v *Vault) outgoing() ([][]pending, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	var out [][]pending
	size := 0
	for id, e := range v.notes {
		p := pending{remote.Change{ID: id, BaseRev: e.base}, e.edits}
		if rev := v.there[id]; v.there != nil && e.base > rev {
			p.change.BaseRev, p.change.Rev = rev, e.rev()
			if v.account.Again && (e.edits == 0 || e.note.Deleted) {
				p.change.After = new(int64)
			} else if e.edits > 0 {
				p.change.After = &e.base // only that was ever on the server
			}
			v.found.Recovery = v.found.Recovery || e.note.Kind == kindRecovery && !e.note.Deleted
		} else if e.edits == 0 {
			continue
		}
		if err := v.db.QueryRow(`SELECT blob FROM notes WHERE id = ?`, id).Scan(&p.change.Blob); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || len(out[n-1]) == pushItems || size+len(p.change.Blob) > pushBytes {
			out = append(out, nil)
			size = 0
		}
		size += len(p.change.Blob)
		out[len(out)-1] = append(out[len(out)-1], p)
	}
	return out, nil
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
			return conflicts, v.heed(nil, err)
		}
		var theirs []remote.Item
		for i, r := range results {
			p := batch[i]
			switch {
			case r.ID != p.change.ID || !r.Conflict && r.Rev != cmp.Or(p.change.Rev, p.change.BaseRev+1):
				return conflicts, ErrTampered
			case !r.Conflict:
				err = v.sent(p, r.Rev)
			case r.Rev == 0:
				return conflicts, ErrWentBack // no server forgets a note
			default:
				conflicts = true
				theirs = append(theirs, r.Item)
			}
			if err != nil {
				return conflicts, err
			}
			if v.there != nil {
				v.there[r.ID] = r.Rev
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
	if !a.Gone {
		// The session expires by itself when the server cannot be told.
		_ = remote.New(a.Server, a.Token).Logout(ctx)
	}
	return nil
}

// detach forgets the account and what its server knows. The caller holds mu.
func (v *Vault) detach() error {
	var notes map[string]*entry
	err := inTx(v.db, func(tx *sql.Tx) (err error) {
		if notes, err = v.anew(tx); err != nil {
			return err
		}
		_, err = tx.Exec(`DELETE FROM meta WHERE name = ?`, metaAccount)
		return err
	})
	if err != nil {
		return err
	}
	v.account, v.unnamed = nil, false
	v.restart(notes)
	return nil
}
