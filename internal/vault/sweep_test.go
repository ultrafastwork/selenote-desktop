package vault

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// holds says whether the vault's files have the bytes in them.
func holds(t *testing.T, path string, what []byte) bool {
	t.Helper()
	files, err := filepath.Glob(path + "*")
	must(t, err)
	for _, f := range files {
		raw, err := os.ReadFile(f)
		must(t, err)
		if bytes.Contains(raw, what) {
			return true
		}
	}
	return false
}

// TestReplacedBlobsGo looks for the old blobs of changed and deleted notes in the closed file, also in one that an older version wrote.
func TestReplacedBlobsGo(t *testing.T) {
	t.Parallel()
	for _, old := range []bool{false, true} {
		v, path, _ := newVault(t)
		piece := func(id string) []byte {
			t.Helper()
			var blob []byte
			must(t, v.db.QueryRow(`SELECT blob FROM notes WHERE id = ?`, id).Scan(&blob))
			return blob[24:72]
		}
		changed, gone, kept := add(t, v, "Changed"), add(t, v, "Gone"), add(t, v, "Kept")
		was, deleted, stays := piece(changed.ID), piece(gone.ID), piece(kept.ID)
		if old {
			_, err := v.db.Exec(`PRAGMA secure_delete = OFF`)
			must(t, err)
			_, err = v.db.Exec(`DELETE FROM meta WHERE name = ?`, metaSwept)
			must(t, err)
		}
		changed.Title = "Other"
		_, err := v.Save(changed)
		must(t, err)
		must(t, v.Delete(gone.ID))
		must(t, v.Close())
		if holds(t, path, was) || holds(t, path, deleted) || !holds(t, path, stays) {
			t.Fatalf("written by an older version: %v, the file still has a changed note's old blob: %v, a deleted one's: %v, a kept one's: %v",
				old, holds(t, path, was), holds(t, path, deleted), holds(t, path, stays))
		}
		v, err = Unlock(path, password)
		must(t, err)
		if got := titles(v); got["Other"] != 1 || got["Kept"] != 1 || len(got) != 2 {
			t.Fatalf("the vault has %v", got)
		}
		must(t, v.Close())
	}
}
