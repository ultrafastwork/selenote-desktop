// Browsers have no SQLite here. This file lets the interface be drawn in a headless one for screenshots, with notes that live in memory; the app is not built for the web.
package vault

import (
	"cmp"
	"database/sql"
	"database/sql/driver"
	"io"
	"strings"

	"github.com/ultrafastwork/selenote-desktop/internal/crypt"
)

func init() { sql.Register("sqlite", noDB{}) }

// NewPreview returns a vault of notes that nothing keeps.
func NewPreview(notes ...Note) (*Vault, error) {
	db, err := openDB("preview")
	if err != nil {
		return nil, err
	}
	v, err := load(db, crypt.NewVaultKey())
	if err != nil {
		return nil, err
	}
	for i := 0; i < len(notes); i++ { // it grows
		n := notes[i]
		n.ID = cmp.Or(n.ID, NewID())
		e := &entry{edits: 1}
		e.set(n)
		v.hold(e)
		notes = append(notes, v.newFlags(n)...)
	}
	return v, nil
}

// PreviewLock puts notes under a new lock with a name and a password, and leaves it open. CreateLock and AddLock would look for the vault's own password, which a preview has none of.
func (v *Vault) PreviewLock(name, password string, notes ...string) error {
	id, key := NewID(), crypt.NewLockKey()
	p := lockParts{Version: lockVersion}
	if err := p.setPassword(password, id, key); err != nil {
		return err
	}
	_, public, err := newLockRecovery()
	for _, open := range v.locks { // one recovery key opens them all
		public, err = v.lockPublic(open)
	}
	if err != nil {
		return err
	}
	if err := p.setRecovery(public, id, key); err != nil {
		return err
	}
	if err := v.addLock(id, name, p, false); err != nil {
		return err
	}
	v.locks[id] = newOpenLock(id, key)
	for _, n := range notes {
		if err := v.LockNote(n, id); err != nil {
			return err
		}
	}
	return nil
}

// noDB is a database that takes every write and holds only attachments.
type noDB struct{}

func (noDB) Open(string) (driver.Conn, error)           { return noDB{}, nil }
func (noDB) Prepare(q string) (driver.Stmt, error)      { return fileStmt{query: q}, nil }
func (noDB) Begin() (driver.Tx, error)                  { return noDB{}, nil }
func (noDB) Commit() error                              { return nil }
func (noDB) Rollback() error                            { return nil }
func (noDB) Close() error                               { return nil }
func (noDB) NumInput() int                              { return -1 }
func (noDB) Exec([]driver.Value) (driver.Result, error) { return driver.RowsAffected(1), nil }
func (noDB) Query([]driver.Value) (driver.Rows, error)  { return noDB{}, nil }
func (noDB) Columns() []string                          { return []string{"value"} }
func (noDB) Next([]driver.Value) error                  { return io.EOF }

var previewFiles = map[string][]byte{}

type fileStmt struct {
	noDB
	query string
}

func (s fileStmt) Exec(args []driver.Value) (driver.Result, error) {
	if strings.HasPrefix(s.query, "INSERT INTO files") {
		previewFiles[args[0].(string)] = args[2].([]byte)
	}
	return driver.RowsAffected(1), nil
}

func (s fileStmt) Query(args []driver.Value) (driver.Rows, error) {
	if len(args) == 1 && strings.Contains(s.query, "FROM files WHERE id") {
		if blob, ok := previewFiles[args[0].(string)]; ok {
			if strings.Contains(s.query, "length(blob)") {
				return &oneRow{value: int64(len(blob))}, nil
			}
			return &oneRow{value: blob}, nil
		}
	}
	if strings.HasPrefix(s.query, "SELECT id, length(blob)") {
		out := &fileSizes{}
		for id, blob := range previewFiles {
			out.left = append(out.left, [2]driver.Value{id, int64(len(blob))})
		}
		return out, nil
	}
	return noDB{}, nil
}

type fileSizes struct {
	noDB
	left [][2]driver.Value
}

func (*fileSizes) Columns() []string { return []string{"id", "size"} }

func (r *fileSizes) Next(dest []driver.Value) error {
	if len(r.left) == 0 {
		return io.EOF
	}
	copy(dest, r.left[0][:])
	r.left = r.left[1:]
	return nil
}

type oneRow struct {
	noDB
	value driver.Value
}

func (r *oneRow) Next(dest []driver.Value) error {
	if r.value == nil {
		return io.EOF
	}
	dest[0], r.value = r.value, nil
	return nil
}
