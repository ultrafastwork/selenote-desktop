package vault

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/ultrafastwork/selenote-desktop/internal/remote"
	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

// noRoom has a server take its disk for almost full, whatever there is.
var noRoom = []string{"-min-free-mb", "1000000000"}

func edit(t *testing.T, v *Vault, id, text, file string) {
	t.Helper()
	n, ok := v.Get(id)
	if !ok {
		t.Fatalf("there is no note for %q", text)
	}
	n.Text, n.Doc = text, `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"`+text+`"}]}]}`
	if file != "" {
		n.Doc = `{"type":"doc","content":[{"type":"image","attrs":{"src":"` + ImagePrefix + file + `"}}]}`
	}
	_, err := v.Save(n)
	must(t, err)
}

func another(t *testing.T, base string) *Vault {
	t.Helper()
	v, err := SignIn(t.Context(), filepath.Join(t.TempDir(), "another.db"), base, email, password)
	must(t, err)
	t.Cleanup(func() { v.Close() })
	return v
}

// TestServerDiskFull syncs with a server that takes nothing new for a while. Everything waits on the device, and goes out later.
func TestServerDiskFull(t *testing.T) {
	t.Parallel()
	server := servertest.Run(t)
	a, _, recovery := newVault(t)
	plan, photos, gone := add(t, a, "Plan").ID, add(t, a, "Photos").ID, add(t, a, "Gone").ID
	photo, err := a.AddFile(bytes.Repeat([]byte("photo"), 1<<20))
	must(t, err)
	edit(t, a, photos, "photos", photo)
	must(t, a.Register(t.Context(), server.Base, email, password, recovery))
	syncNow(t, a)
	b := another(t, server.Base)
	syncNow(t, b)

	server.Again(noRoom...)
	long := string(bytes.Repeat([]byte("a longer plan "), 100))
	bill, err := a.AddFile(bytes.Repeat([]byte("bill"), 10<<20))
	must(t, err)
	edit(t, a, plan, long, "")
	edit(t, a, add(t, a, "Bills").ID, "bills", bill)
	for range 3 {
		_, err := a.Sync(t.Context())
		var said *remote.Error
		if !errors.As(err, &said) || said.Status != 507 || said.Code != "disk_full" || said.Message == "" {
			t.Fatalf("a sync gives %v", err)
		}
	}
	if n, _ := a.Get(plan); n.Text != long || len(a.Notes("")) != 4 {
		t.Errorf("the device has %v", titles(a))
	}
	// Reading and deleting go on, and so does a new device.
	must(t, b.Delete(gone))
	syncNow(t, b)
	c := another(t, server.Base)
	syncNow(t, c)
	if got, err := c.File(photo); err != nil || len(got) != 5<<20 || len(c.Notes("")) != 2 {
		t.Errorf("a new device has %v and a photo of %d bytes, %v", titles(c), len(got), err)
	}

	server.Again()
	for _, v := range []*Vault{a, b, c, a} {
		syncNow(t, v)
	}
	for i, v := range []*Vault{a, b, c} {
		n, _ := v.Get(plan)
		got, err := v.File(bill)
		if n.Text != long || len(v.Notes("")) != 3 || titles(v)["Gone"] != 0 || err != nil || len(got) != 40<<20 {
			t.Errorf("device %d has %v, a plan of %d and a bill of %d bytes, %v", i, titles(v), len(n.Text), len(got), err)
		}
	}
}

// TestLargeFirstSync has one device send many notes and attachments, and several fetch them all at once from a server with as little memory as it takes.
func TestLargeFirstSync(t *testing.T) {
	t.Parallel()
	server := servertest.Run(t, "-transfer-mb", "102")
	a, _, recovery := newVault(t)
	for i := range 1500 {
		add(t, a, fmt.Sprint("Note ", i))
	}
	files := map[string]int{}
	for i := range 304 {
		size := 2000 + i
		if i >= 300 {
			size = 20 << 20
		}
		id, err := a.AddFile(bytes.Repeat([]byte{byte(i)}, size))
		must(t, err)
		files[id] = size
		edit(t, a, add(t, a, fmt.Sprint("With a file ", i)).ID, "file", id)
	}
	must(t, a.Register(t.Context(), server.Base, email, password, recovery))
	syncNow(t, a)
	var all sync.WaitGroup
	for range 3 {
		v := another(t, server.Base)
		all.Go(func() {
			if _, err := v.Sync(t.Context()); err != nil {
				t.Errorf("a first sync gives %v", err)
				return
			}
			if n := len(v.Notes("")); n != 1804 {
				t.Errorf("a device has %d notes", n)
			}
			for id, size := range files {
				if got, err := v.File(id); err != nil || len(got) != size {
					t.Errorf("a file has %d bytes, not %d: %v", len(got), size, err)
				}
			}
		})
	}
	all.Wait()
}
