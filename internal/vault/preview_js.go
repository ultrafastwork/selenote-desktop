// Browsers have no SQLite here. This file lets the interface be drawn in a headless one for screenshots, with notes that live in memory; the app is not built for the web.
package vault

import (
	"database/sql"
	"database/sql/driver"
	"io"

	"sealnote.local/desktop/internal/crypt"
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
	for _, n := range notes {
		n.ID = newID()
		e := &entry{edits: 1}
		e.set(n)
		v.notes[n.ID] = e
	}
	return v, nil
}

// noDB is a database that takes every write and holds nothing.
type noDB struct{}

func (noDB) Open(string) (driver.Conn, error)           { return noDB{}, nil }
func (noDB) Prepare(string) (driver.Stmt, error)        { return noDB{}, nil }
func (noDB) Begin() (driver.Tx, error)                  { return noDB{}, nil }
func (noDB) Commit() error                              { return nil }
func (noDB) Rollback() error                            { return nil }
func (noDB) Close() error                               { return nil }
func (noDB) NumInput() int                              { return -1 }
func (noDB) Exec([]driver.Value) (driver.Result, error) { return driver.RowsAffected(1), nil }
func (noDB) Query([]driver.Value) (driver.Rows, error)  { return noDB{}, nil }
func (noDB) Columns() []string                          { return []string{"value"} }
func (noDB) Next([]driver.Value) error                  { return io.EOF }
