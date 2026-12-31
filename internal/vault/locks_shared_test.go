package vault

import "testing"

// TestSharedAttachment locks and unlocks notes that share an attachment while their lock stays open. What a lock remembers of its copies must not outlive them.
func TestSharedAttachment(t *testing.T) {
	t.Parallel()
	start := func(t *testing.T) (v *Vault, lock, a, b string) {
		t.Helper()
		v, _, _ = newVault(t)
		t.Cleanup(func() { v.Close() })
		lock, _ = newLock(t, v)
		file, err := v.AddFile([]byte("the shared scan"))
		must(t, err)
		n := v.NewNote()
		n.Title, n.Doc = "One", withFile(file)
		n, err = v.Save(n)
		must(t, err)
		d, err := v.Duplicate(n.ID)
		must(t, err)
		return v, lock, n.ID, d.ID
	}
	whole := func(t *testing.T, v *Vault, notes ...string) {
		t.Helper()
		for _, id := range notes {
			n := revealed(t, v, id)
			if data, err := v.File(fileRefs(n.Doc)[0]); err != nil || string(data) != "the shared scan" {
				t.Errorf("the attachment of %q is %q, %v", n.Title, data, err)
			}
		}
	}
	t.Run("lock", func(t *testing.T) {
		v, lock, a, b := start(t)
		must(t, v.LockNote(a, lock))
		must(t, v.UnlockNote(a))
		must(t, v.LockNote(b, lock))
		whole(t, v, a, b)
	})
	t.Run("unlock", func(t *testing.T) {
		v, lock, a, b := start(t)
		must(t, v.LockNote(a, lock))
		must(t, v.LockNote(b, lock))
		must(t, v.UnlockNote(a))
		must(t, v.LockNote(a, lock))
		must(t, v.UnlockNote(b))
		whole(t, v, a, b)
	})
}
