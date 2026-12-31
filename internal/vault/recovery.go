package vault

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"

	"github.com/ultrafastwork/selenote-desktop/internal/crypt"
	"github.com/ultrafastwork/selenote-desktop/internal/remote"
)

// CheckPassword returns ErrWrongPassword when password is not the vault's.
func (v *Vault) CheckPassword(password string) error {
	_, err := v.unlockKeys(password)
	return err
}

// ReplaceRecovery gives the vault a new recovery key and returns it. The old one no longer opens the vault, on the server either when it is connected to one.
//
// Another device opens its own copy of the vault with a recovery key, so it needs the vault key as the new one wraps it. That travels as an item: unlike an answer of the server, it is sealed, so the server cannot break a device's recovery by making one up.
func (v *Vault) ReplaceRecovery(ctx context.Context, password string) (string, error) {
	v.syncing.Lock()
	defer v.syncing.Unlock()
	keys, err := v.unlockKeys(password)
	if err != nil {
		return "", err
	}
	c, err := v.asked()
	if err != nil && !errors.Is(err, ErrNoAccount) {
		return "", err // or signing in again could undo this, with nobody told
	}
	if c != nil {
		// What another device replaced comes first, or it would arrive later and undo this.
		if _, err := v.pull(ctx, c); err != nil {
			return "", v.ended(c, err)
		}
	}
	recovery := crypt.NewRecoveryKey()
	rkeys, err := crypt.RecoveryKeys(recovery)
	if err != nil {
		return "", err
	}
	v.mu.Lock()
	wrapped := crypt.WrapVaultKey(rkeys.Wrap, v.key)
	v.mu.Unlock()
	if c != nil {
		// The server is first: if saving here then fails, doing it again mends both.
		if err := c.ReplaceRecovery(ctx, remote.NewRecovery{AuthKey: keys.Auth, Auth: rkeys.Auth, WrappedKey: wrapped}); err != nil {
			return "", v.ended(c, err)
		}
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	n := v.NewNote()
	e := &entry{edits: 1}
	for _, old := range v.notes {
		if old.note.Kind == kindRecovery && !old.note.Deleted {
			n, e.base, e.edits = old.note, old.base, old.edits+1
			break
		}
	}
	n.Kind, n.Doc, n.Updated = kindRecovery, base64.StdEncoding.EncodeToString(wrapped), v.now().UTC()
	e.set(n)
	err = inTx(v.db, func(tx *sql.Tx) error {
		if err := setMeta(tx, metaRecovery, wrapped); err != nil {
			return err
		}
		return v.put(tx, e)
	})
	if err != nil {
		return "", err
	}
	v.hold(e)
	return recovery, nil
}

// takeRecovery keeps how the recovery key opens the vault, as another device replaced it.
func takeRecovery(x execer, n Note) error {
	if n.Kind != kindRecovery || n.Deleted {
		return nil
	}
	wrapped, err := base64.StdEncoding.DecodeString(n.Doc)
	if err != nil || len(wrapped) == 0 {
		return ErrTampered
	}
	return setMeta(x, metaRecovery, wrapped)
}
