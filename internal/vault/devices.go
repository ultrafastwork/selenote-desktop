package vault

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/remote"
)

var (
	// ErrAccountGone says that the account was deleted from the server, perhaps to be made again. The notes are here, and what was not sent too. Nothing is synced until the user signs in again with Reconnect or goes on without an account with Disconnect.
	ErrAccountGone = errors.New("vault: the account was deleted from the server")
	// ErrOldServer is for what the server is too old to do.
	ErrOldServer = errors.New("vault: the server is too old for this")
)

// Device is one that is signed in to the account.
type Device struct {
	ID       string
	Name     string    // empty for one that gave none, as before Selenote 0.11.0
	SignedIn time.Time // zero when the server does not know it
	LastUsed time.Time
	Current  bool // this one
}

// deviceName is what this computer calls itself.
func deviceName() string {
	name, err := os.Hostname()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(name)
}

// Gone reports whether the account was deleted from the server.
func (v *Vault) Gone() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.account != nil && v.account.Gone
}

// ended looks whether err says that the account is gone, and remembers it. c is the client that got err.
func (v *Vault) ended(c *remote.Client, err error) error {
	if !remote.AccountDeleted(err) && !remote.OtherAccount(err) {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.account == nil || !c.Has(v.account.Token) {
		return err // about a session from before
	}
	a := *v.account
	a.Gone = true
	if err := saveAccount(v.db, v.box, &a); err != nil {
		return err
	}
	v.account = &a
	return ErrAccountGone
}

// introduce gives this device's session its name, unless the server has it already.
func (v *Vault) introduce(ctx context.Context, c *remote.Client) error {
	v.mu.Lock()
	if v.device == "" || v.account == nil || v.account.Named == v.device || !c.Has(v.account.Token) {
		v.mu.Unlock()
		return nil
	}
	name := v.device
	sealed := v.box.SealDevice(name)
	v.mu.Unlock()
	if err := c.NameDevice(ctx, sealed); err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.account == nil || !c.Has(v.account.Token) {
		return nil
	}
	a := *v.account
	a.Named = name
	if err := saveAccount(v.db, v.box, &a); err != nil {
		return err
	}
	v.account = &a
	return nil
}

// asked returns the client for something that the user asks of the server.
func (v *Vault) asked() (*remote.Client, error) {
	switch c := v.client(); {
	case c != nil:
		return c, nil
	case v.Gone():
		return nil, ErrAccountGone
	}
	return nil, ErrNoAccount
}

// answer is what an error of the server means to who asked for something.
func (v *Vault) answer(c *remote.Client, err error) error {
	switch {
	case remote.Unsupported(err):
		return ErrOldServer
	case remote.WrongPassword(err):
		return ErrWrongPassword
	}
	return v.ended(c, err)
}

// Devices returns the devices that are signed in, the last used first. It does not wait for a sync.
func (v *Vault) Devices(ctx context.Context) ([]Device, error) {
	c, err := v.asked()
	if err != nil {
		return nil, err
	}
	// Without its name this one is in the list all the same.
	_ = v.introduce(ctx, c)
	all, err := c.Devices(ctx)
	if err != nil {
		return nil, v.answer(c, err)
	}
	out := make([]Device, len(all))
	for i, d := range all {
		out[i] = Device{ID: d.ID, LastUsed: time.Unix(d.LastUsed, 0), Current: d.Current}
		if d.Created > 0 {
			out[i].SignedIn = time.Unix(d.Created, 0)
		}
		// A name that does not open is as good as none: the device must stay in the list, or it could hide that way.
		if name, err := v.box.OpenDevice(d.Name); err == nil {
			out[i].Name = name
		}
	}
	return out, nil
}

// SignOutDevice ends the session of another device. Its notes stay there. One that is signed out already is no error.
func (v *Vault) SignOutDevice(ctx context.Context, id, password string) error {
	keys, err := v.unlockKeys(password)
	if err != nil {
		return err
	}
	c, err := v.asked()
	if err != nil {
		return err
	}
	if err := c.EndSession(ctx, keys.Auth, id); err != nil && !remote.NoSession(err) {
		return v.answer(c, err)
	}
	return nil
}

// DeleteAccount removes the account and all it has from the server. The notes stay on this device, which is then without an account, and on the others.
func (v *Vault) DeleteAccount(ctx context.Context, password string) error {
	v.syncing.Lock()
	defer v.syncing.Unlock()
	keys, err := v.unlockKeys(password)
	if err != nil {
		return err
	}
	c, err := v.asked()
	if err != nil {
		return err
	}
	err = c.DeleteAccount(ctx, keys.Auth)
	var said *remote.Error
	if err != nil && !errors.As(err, &said) && ctx.Err() == nil {
		// The connection broke, and the server may have done it. Asking again tells.
		err = c.DeleteAccount(ctx, keys.Auth)
	}
	if err != nil && !remote.AccountDeleted(err) {
		return v.answer(c, err)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.detach()
}

// anew makes each note one that no server knows, and returns them. The caller holds mu.
func (v *Vault) anew(tx *sql.Tx) (map[string]*entry, error) {
	next := make(map[string]*entry, len(v.notes))
	for id, old := range v.notes {
		e := new(entry)
		*e = *old
		e.base, e.edits = 0, 1
		if err := v.put(tx, e); err != nil {
			return nil, err
		}
		next[id] = e
	}
	_, err := tx.Exec(`DELETE FROM meta WHERE name = ?`, metaCursor)
	return next, err
}

// restart goes on with notes from anew. The caller holds mu.
func (v *Vault) restart(notes map[string]*entry) {
	v.notes, v.flags, v.stale = notes, nil, true
	v.offered, v.found, v.done = "", Compared{}, false
}
