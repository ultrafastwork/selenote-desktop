package vault

import (
	"database/sql"
	"errors"
	"slices"
	"strconv"

	"github.com/ultrafastwork/selenote-desktop/internal/remote"
)

// When the server was put back to a backup, it lacks changes that the devices have. Once the user of a device agrees, the device compares all its notes with the server's and sends what was lost under the revisions it has. An item that was changed since the restore names the last revision that all devices share; one with a later revision here says something that the other device had not seen, and then both are kept.
//
// Until all is compared and sent, each sync starts over. So whatever is decided here must come out the same the second time.

// errAgain has a sync start over.
var errAgain = errors.New("vault: sync again")

// maxRounds is how often in one sync a push is tried again while other devices push too.
const maxRounds = 5

// Compared is what a device found as it compared its notes with those of a restored server.
type Compared struct {
	Copies   int      // the notes that differed and now have a conflict copy
	Locks    []string // the locks that were changed on another device too, where what this device has counts
	Recovery bool     // the server does not know the recovery key that the vault has
}

func (c *Compared) add(o Compared) {
	c.Copies += o.Copies
	for _, id := range o.Locks {
		if !slices.Contains(c.Locks, id) {
			c.Locks = append(c.Locks, id)
		}
	}
	c.Recovery = c.Recovery || o.Recovery
}

// Compared returns what was found, once after the comparison ended, and then false.
func (v *Vault) Compared() (Compared, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.done {
		return Compared{}, false
	}
	out := v.found
	v.found, v.done = Compared{}, false
	return out, true
}

// heed looks whether err says that the server was put back to a backup. A device that has nothing from the server yet goes on with c at once, and gets errAgain.
func (v *Vault) heed(c *remote.Client, err error) error {
	history, ok := remote.Restored(err)
	if !ok {
		return err
	}
	if history == "" {
		return ErrWentBack // a database from before the last restore, copied back by hand
	}
	cursor, err := v.cursor()
	if err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	fresh := c != nil && c.History == "" && cursor == 0
	for _, e := range v.notes {
		fresh = fresh && e.base == 0
	}
	if !fresh {
		v.offered = history
		return ErrRestored
	}
	a := *v.account
	a.History = history
	if err := saveAccount(v.db, v.box, &a); err != nil {
		return err
	}
	v.account, c.History = &a, history
	return errAgain
}

// AcceptRestore is the user's yes to go on with the restored server that the last sync met. The next sync compares all notes.
func (v *Vault) AcceptRestore() error {
	v.syncing.Lock()
	defer v.syncing.Unlock()
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.offered == "" || v.account == nil {
		return nil
	}
	a := *v.account
	a.History, a.Comparing, a.Again = v.offered, true, a.History != ""
	if err := v.saveCursor(&a, 0); err != nil {
		return err
	}
	v.account, v.offered, v.stale = &a, "", true
	v.found, v.done = Compared{}, false
	return nil
}

// compared ends the comparison. What other devices sent meanwhile comes with the next sync.
func (v *Vault) compared() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	a := *v.account
	a.Comparing, a.Again = false, false
	if err := v.saveCursor(&a, v.upTo); err != nil {
		return err
	}
	v.account, v.there, v.done = &a, nil, true
	return nil
}

func (v *Vault) saveCursor(a *account, cursor int64) error {
	return inTx(v.db, func(tx *sql.Tx) error {
		if err := saveAccount(tx, v.box, a); err != nil {
			return err
		}
		return setMeta(tx, metaCursor, strconv.AppendInt(nil, cursor, 10))
	})
}

// says reports whether a note has a text to keep.
func (n Note) says() bool { return n.Kind == "" && !n.Deleted && (n.Title != "" || n.Doc != "") }

// keepBeside keeps a note that gives way as a conflict copy. With once it makes none that is there already, as when a comparison was cut short. The caller holds mu.
func (v *Vault) keepBeside(tx *sql.Tx, n Note, next map[string]*entry, once bool, found *Compared) error {
	n = v.conflictCopy(n)
	if once {
		for id, e := range v.notes {
			if now := next[id]; now != nil {
				e = now
			}
			if n.sameContent(e.note) {
				return nil
			}
		}
		for _, e := range next {
			if n.sameContent(e.note) {
				return nil
			}
		}
	}
	e := &entry{edits: 1}
	e.set(n)
	if err := v.put(tx, e); err != nil {
		return err
	}
	next[n.ID] = e
	found.Copies++
	return nil
}

// outrank decides about an item of which this device has the same revision as the server or a later one, and reports whether what is here stays. If not, theirs is taken like any. apart says that theirs was changed by a device that did not know the revision here, and unsure that it may have been. The caller holds mu.
//
// What is here never goes back to a lower revision, whatever the server says of it.
func (v *Vault) outrank(tx *sql.Tx, old *entry, rev int64, theirs Note, apart, unsure bool, next map[string]*entry, found *Compared) (stays bool, err error) {
	if same := theirs.sameContent(old.note); same && (rev < old.base || old.edits == 0) {
		return true, nil
	} else if same {
		return false, nil // the edit here is what the server has
	}
	tie := rev == old.base
	if tie && (old.edits > 0 && (apart || unsure && old.note.Deleted) || old.edits == 0 && old.note.Deleted) {
		return false, nil // a deletion never takes an edit
	}
	differ := apart || unsure && old.note.Deleted || tie && old.edits == 0
	switch {
	case theirs.Kind == kindRecovery:
		found.Recovery = true
	case theirs.Kind == kindLock && differ && !theirs.Deleted:
		found.Locks = append(found.Locks, theirs.ID)
	case !theirs.says():
	case differ:
		if err := v.keepBeside(tx, theirs, next, true, found); err != nil {
			return false, err
		}
	case !old.note.Deleted && !theirs.sameWords(old.note):
		// Most likely an earlier text of the note, but after two restores it can be another device's.
		if err := v.keepOnce(tx, theirs); err != nil {
			return false, err
		}
	}
	if tie && old.edits == 0 {
		// Two texts have one number, so ours takes the next.
		e := new(entry)
		*e = *old
		e.base++
		if err := v.put(tx, e); err != nil {
			return false, err
		}
		next[old.note.ID] = e
	}
	return true, nil
}

// keepOnce adds n to its note's versions unless its text is among them.
func (v *Vault) keepOnce(tx *sql.Tx, n Note) error {
	all, err := v.rawVersions(tx, n.ID)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(o Version) bool { return o.Title == n.Title && o.Doc == n.Doc }) {
		return nil
	}
	e := new(entry)
	e.set(n)
	return v.keepVersion(tx, e)
}
