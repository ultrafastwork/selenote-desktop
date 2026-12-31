package vault

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

const (
	// versionGap is how long a note is written in, or left alone, before what it said is worth keeping.
	versionGap  = 5 * time.Minute
	maxVersions = 50
	// shortText is a text too short to keep only because most of it was deleted.
	shortText = 40
)

// Version is what a note said before it changed. Versions stay on this device.
type Version struct {
	Title string    `json:"title,omitempty"`
	Doc   string    `json:"doc,omitempty"`
	Text  string    `json:"text,omitempty"`
	Saved time.Time `json:"saved"` // when it was last edited
	// Hidden says that the lock of the note is closed, so that only the title is here.
	Hidden bool `json:"-"`
}

func versionName(note string) string { return "version/" + note }

// versionDue reports whether old should be kept as n replaces it. The caller holds mu.
func (v *Vault) versionDue(old, n Note) bool {
	if old.Kind != "" || old.Deleted || old.Title == "" && old.Doc == "" {
		return false
	}
	if v.now().Sub(old.Updated) >= versionGap || len(old.Text) >= shortText && len(n.Text) < len(old.Text)/2 {
		return true
	}
	last, ok := v.last[old.ID]
	if !ok {
		last = old.Created
	}
	return v.now().Sub(last) >= versionGap
}

func (v *Vault) openVersion(note string, blob []byte) (ver Version, err error) {
	plain, err := v.box.OpenLocal(versionName(note), blob)
	if err != nil {
		return ver, err
	}
	return ver, json.Unmarshal(plain, &ver)
}

// keepVersion adds what e says to its note's versions and drops the oldest over the limit. The caller holds mu.
func (v *Vault) keepVersion(x execer, e *entry) error {
	n := e.note
	plain, err := json.Marshal(Version{Title: n.Title, Doc: n.Doc, Text: n.Text, Saved: n.Updated})
	if err != nil {
		return err
	}
	v.last[n.ID] = v.now()
	if _, err := x.Exec(`INSERT INTO versions (note_id, files, blob) VALUES (?, ?, ?)`, n.ID, strings.Join(e.files, " "), v.box.SealLocal(versionName(n.ID), plain)); err != nil {
		return err
	}
	_, err = x.Exec(`DELETE FROM versions WHERE note_id = ?1 AND seq NOT IN (SELECT seq FROM versions WHERE note_id = ?1 ORDER BY seq DESC LIMIT ?2)`, n.ID, maxVersions)
	return err
}

func dropVersions(x execer, note string) error {
	_, err := x.Exec(`DELETE FROM versions WHERE note_id = ?`, note)
	return err
}

// Versions returns what a note said before, the last edited first.
func (v *Vault) Versions(note string) ([]Version, error) {
	all, err := v.rawVersions(v.db, note)
	v.mu.Lock()
	defer v.mu.Unlock()
	now := ""
	if e := v.notes[note]; e != nil {
		now = e.lock
	}
	for i := range all {
		ver := &all[i]
		if _, _, sealed := Sealed(ver.Doc); sealed {
			doc, text, err := v.openDoc(ver.Doc)
			if err != nil && !errors.Is(err, ErrLockClosed) {
				return nil, err
			}
			ver.Doc, ver.Text, ver.Hidden = doc, text, err != nil
		} else if now != "" && v.locks[now] == nil { // from before the note was locked on another device
			ver.Doc, ver.Text, ver.Hidden = "", "", true
		}
	}
	return all, err
}

// rawVersions is Versions with what is under a lock left there.
func (v *Vault) rawVersions(x querier, note string) ([]Version, error) {
	rows, err := x.Query(`SELECT blob FROM versions WHERE note_id = ? ORDER BY seq DESC`, note)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Version
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil {
			return nil, err
		}
		ver, err := v.openVersion(note, blob)
		if err != nil {
			return nil, err
		}
		out = append(out, ver)
	}
	// One from a backup was kept later than it was written.
	slices.SortStableFunc(out, func(a, b Version) int { return b.Saved.Compare(a.Saved) })
	return out, rows.Err()
}

// Restore makes a note say what ver does. What it says now becomes a version.
func (v *Vault) Restore(note string, ver Version) (Note, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	e := v.notes[note]
	if e == nil || e.note.Deleted {
		return Note{}, errors.New("vault: the note is gone")
	}
	if ver.Hidden {
		return Note{}, ErrLockClosed
	}
	n := v.whole(e.note)
	n.Title, n.Doc, n.Text = ver.Title, ver.Doc, ver.Text
	n.Open = n.Locked != "" // a note stays under its lock
	return v.saveAs(n, true)
}

// Import adds notes and notebooks in one step, as they are: their times stay. It returns the titles of the notes that were too large to keep.
func (v *Vault) Import(notebooks []Notebook, notes []Note) (tooLarge []string, err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	all := make([]Note, 0, len(notebooks)+len(notes))
	for _, b := range notebooks {
		at := b.Updated.UTC()
		if at.IsZero() {
			at = v.now().UTC()
		}
		all = append(all, Note{ID: b.ID, Kind: kindNotebook, Title: b.Name, Text: b.Description, Parent: b.Parent, Created: at, Updated: at})
	}
	all = append(all, notes...)
	next := make([]*entry, 0, len(all))
	err = inTx(v.db, func(tx *sql.Tx) error {
		for i := 0; i < len(all); i++ { // it grows
			n := all[i]
			e := &entry{edits: 1}
			e.set(n)
			err := v.put(tx, e)
			if errors.Is(err, ErrTooLarge) {
				tooLarge = append(tooLarge, n.Title)
				continue
			}
			if err != nil {
				return err
			}
			next = append(next, e)
			all = append(all, v.newFlags(n)...)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, e := range next {
		v.hold(e)
	}
	v.stale = true
	return slices.Clip(tooLarge), nil
}
