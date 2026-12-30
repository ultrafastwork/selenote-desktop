package vault

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/remote"
)

// A note's document names its attachments by one of these and the file's ID, as the source of an image node.
const (
	ImagePrefix = "selenote-image:"
	FilePrefix  = "selenote-file:"
)

const (
	// keepUnused is how long an attachment no note has stays here, for an undo.
	keepUnused = 24 * time.Hour
	// keepRemote is how long it stays on the server, where the note that needs it may still be on its way from another device.
	keepRemote = 7 * 24 * time.Hour
)

var fileRef = regexp.MustCompile(`selenote-(?:image|file):([0-9a-f]{32})`)

func fileRefs(doc string) []string {
	if !strings.Contains(doc, ImagePrefix) && !strings.Contains(doc, FilePrefix) {
		return nil
	}
	var out []string
	for _, m := range fileRef.FindAllStringSubmatch(doc, -1) {
		out = append(out, m[1])
	}
	return out
}

// MapFiles returns doc with the ID of each attachment it names replaced by what to says.
func MapFiles(doc string, to func(id string) string) string {
	return fileRef.ReplaceAllStringFunc(doc, func(ref string) string {
		at := len(ref) - 32
		return ref[:at] + to(ref[at:])
	})
}

// AddFile keeps an attachment and returns its ID. One that no note names is removed after a while.
func (v *Vault) AddFile(data []byte) (string, error) {
	if _, _, _, locked := splitLocked(data); len(data) > MaxFile && (!locked || len(data) > MaxFile+lockedExtra) {
		return "", ErrFileTooLarge
	}
	id := NewID()
	if err := v.putFile(id, v.box.SealFile(id, data)); err != nil {
		return "", err
	}
	v.mu.Lock()
	v.stale = true
	v.mu.Unlock()
	return id, nil
}

func (v *Vault) putFile(id string, blob []byte) error {
	_, err := v.db.Exec(`INSERT INTO files (id, added, blob) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, id, v.now().Unix(), blob)
	return err
}

func (v *Vault) sealedFile(id string) ([]byte, error) {
	var blob []byte
	err := v.db.QueryRow(`SELECT blob FROM files WHERE id = ?`, id).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNoFile
	}
	return blob, err
}

// File returns an attachment's content. That of a locked note needs the lock open.
func (v *Vault) File(id string) ([]byte, error) {
	data, err := v.RawFile(id)
	if err != nil {
		return nil, err
	}
	lock, name, sealed, ok := splitLocked(data)
	if !ok {
		return data, nil
	}
	v.mu.Lock()
	l := v.locks[lock]
	v.mu.Unlock()
	if l == nil {
		return nil, ErrLockClosed
	}
	return l.box.OpenFile(name, sealed)
}

// RawFile is File that leaves what is under a lock there.
func (v *Vault) RawFile(id string) ([]byte, error) {
	blob, err := v.sealedFile(id)
	if err != nil {
		return nil, err
	}
	return v.box.OpenFile(id, blob)
}

// FileSize is about how large an attachment is, -1 for one that is not on this device.
func (v *Vault) FileSize(id string) int {
	size := -1
	if v.db.QueryRow(`SELECT length(blob) FROM files WHERE id = ?`, id).Scan(&size) != nil {
		return -1
	}
	return size
}

// used returns the attachments the notes name. The caller holds mu.
func (v *Vault) used() map[string]bool {
	out := map[string]bool{}
	for _, e := range v.notes {
		for _, id := range e.files {
			out[id] = true
		}
	}
	return out
}

// usedAnywhere are those that the notes or their versions name. The caller holds mu.
func (v *Vault) usedAnywhere() (map[string]bool, error) {
	used := v.used()
	rows, err := v.db.Query(`SELECT files FROM versions WHERE files != ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ids string
		if err := rows.Scan(&ids); err != nil {
			return nil, err
		}
		for id := range strings.FieldsSeq(ids) {
			used[id] = true
		}
	}
	return used, errors.Join(rows.Err(), rows.Close())
}

func (v *Vault) localFiles(where string, args ...any) (map[string]bool, error) {
	rows, err := v.db.Query(`SELECT id FROM files `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// Tidy removes the attachments that no note and no version has had for a while.
func (v *Vault) Tidy() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	old, err := v.localFiles(`WHERE added < ?`, v.now().Add(-keepUnused).Unix())
	if err != nil || len(old) == 0 {
		return err
	}
	used, err := v.usedAnywhere()
	if err != nil {
		return err
	}
	return inTx(v.db, func(tx *sql.Tx) error {
		for id := range old {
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

// sendFiles sends the attachments of the notes that the server lacks and returns those it has then.
func (v *Vault) sendFiles(ctx context.Context, c *remote.Client) (map[string]time.Time, error) {
	there, err := c.Files(ctx)
	if err != nil {
		return nil, err
	}
	here, err := v.localFiles("")
	if err != nil {
		return nil, err
	}
	v.mu.Lock()
	used := v.used()
	v.mu.Unlock()
	for id := range used {
		if _, ok := there[id]; ok || !here[id] {
			continue
		}
		blob, err := v.sealedFile(id)
		if err != nil {
			return nil, err
		}
		if err := c.PutFile(ctx, id, blob); err != nil {
			return nil, err
		}
		there[id] = v.now()
	}
	return there, nil
}

// fetchFiles brings in the attachments of the notes that this device lacks, and removes from the server those no note has had for a while. It reports whether any came.
func (v *Vault) fetchFiles(ctx context.Context, c *remote.Client, there map[string]time.Time) (got bool, err error) {
	here, err := v.localFiles("")
	if err != nil {
		return false, err
	}
	v.mu.Lock()
	used := v.used()
	v.mu.Unlock()
	for id, created := range there {
		switch {
		case !used[id]:
			if v.now().Sub(created) > keepRemote {
				if err := c.DeleteFile(ctx, id); err != nil {
					return got, err
				}
			}
			continue
		case here[id]:
			continue
		}
		blob, err := c.File(ctx, id)
		var re *remote.Error
		if errors.As(err, &re) && re.Status == http.StatusNotFound {
			continue // removed since it was listed
		}
		if err != nil {
			return got, err
		}
		if _, err := v.box.OpenFile(id, blob); err != nil {
			return got, ErrTampered
		}
		if err := v.putFile(id, blob); err != nil {
			return got, err
		}
		got = true
	}
	return got, nil
}
