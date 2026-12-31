package vault

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ultrafastwork/selenote-desktop/internal/remote"
	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

func doc(text string) string {
	return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"` + text + `"}]}]}`
}

func write(t *testing.T, v *Vault, id, text string) {
	t.Helper()
	n, ok := v.Get(id)
	if !ok {
		t.Fatalf("no note to write %q in", text)
	}
	n.Doc, n.Text = doc(text), text
	n, err := v.Save(n)
	must(t, err)
	if n.ID != id {
		t.Fatalf("%q went into a copy", text)
	}
}

func note(t *testing.T, v *Vault, title string) string {
	t.Helper()
	n := v.NewNote()
	n.Title, n.Doc, n.Text = title, doc(title), title
	n, err := v.Save(n)
	must(t, err)
	return n.ID
}

// goOn signs in again after a restore and agrees to it, but does not compare yet.
func goOn(t *testing.T, v *Vault) {
	t.Helper()
	if _, err := v.Sync(t.Context()); !remote.IsUnauthorized(err) {
		t.Fatalf("a session outlives the restore: %v", err)
	}
	must(t, v.Reconnect(t.Context(), password))
	for range 2 {
		if _, err := v.Sync(t.Context()); !errors.Is(err, ErrRestored) {
			t.Fatalf("a sync before the user agrees gives %v", err)
		}
	}
	must(t, v.AcceptRestore())
}

// shown is what a device has: the text of each note by its title, and the other items.
func shown(t *testing.T, v *Vault) map[string]string {
	t.Helper()
	out := map[string]string{}
	v.mu.Lock()
	defer v.mu.Unlock()
	for id, e := range v.notes {
		n := e.note
		if n.Deleted {
			continue
		}
		if n.Kind == "" {
			out[id] = fmt.Sprintf("%s|%s|%v|%v", n.Title, n.Doc, n.Tags, n.Notebooks)
		} else {
			out[id] = fmt.Sprintf("%s: %s|%s|%s|%s|%v", n.Kind, n.Title, n.Text, n.Doc, n.Parent, n.Pinned)
		}
	}
	return out
}

// alike fails unless all devices have the same.
func alike(t *testing.T, all []*Vault) {
	t.Helper()
	first := shown(t, all[0])
	for i, v := range all[1:] {
		other := shown(t, v)
		for id, s := range first {
			if other[id] != s {
				t.Errorf("device %d has %q, the first %q", i+1, other[id], s)
			}
		}
		if len(other) != len(first) {
			t.Errorf("device %d has %d items, the first %d", i+1, len(other), len(first))
		}
	}
}

func textOf(v *Vault, id string) string {
	n, _ := v.Get(id)
	return n.Text
}

func counted(v *Vault, text string) (n int) {
	for _, o := range v.Notes("") {
		if o.Text == text {
			n++
		}
	}
	return n
}

func inVersions(t *testing.T, v *Vault, id, text string) bool {
	t.Helper()
	all, err := v.Versions(id)
	must(t, err)
	return slices.ContainsFunc(all, func(o Version) bool { return o.Text == text })
}

// TestRestored takes three devices, each of which knows another state of the account, through a restore of the server, in every order they can come back in.
func TestRestored(t *testing.T) {
	t.Parallel()
	for _, order := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		t.Run(fmt.Sprint(order), func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			server := servertest.Run(t)
			a, _, recovery := newVault(t)
			same, late, both, mid := note(t, a, "Same"), note(t, a, "Late"), note(t, a, "Both"), note(t, a, "Middle")
			goneBefore, goneAfter, goneLast := note(t, a, "Gone before"), note(t, a, "Gone after"), note(t, a, "Gone last")
			stay := note(t, a, "Offline")
			locked := note(t, a, "Locked")
			book, err := a.AddNotebook("Home", "first", "")
			must(t, err)
			photo, err := a.AddFile([]byte("photo"))
			must(t, err)
			n, _ := a.Get(same)
			n.Doc = `{"type":"doc","content":[{"type":"image","attrs":{"src":"` + ImagePrefix + photo + `"}}]}`
			n.Notebooks = []string{book.ID}
			_, err = a.Save(n)
			must(t, err)
			_, err = a.CreateLock("a second horse")
			must(t, err)
			lock := a.Locks()[0].ID
			must(t, a.LockNote(locked, lock))
			must(t, a.Delete(goneBefore))
			must(t, a.Register(ctx, server.Base, email, password, recovery))
			syncNow(t, a)
			all := []*Vault{a, nil, nil}
			for i := 1; i < 3; i++ {
				all[i], err = SignIn(ctx, filepath.Join(t.TempDir(), "v.db"), server.Base, email, password)
				must(t, err)
				defer all[i].Close()
				syncNow(t, all[i])
			}
			b, c := all[1], all[2]
			server.Backup("copy.db")

			// The last device stops here, the second one step later, and the first knows all that the server will lose.
			write(t, a, late, "late 1")
			write(t, a, mid, "middle 1")
			syncNow(t, a)
			syncNow(t, b)
			write(t, b, mid, "middle 2")
			made := note(t, b, "Made since")
			syncNow(t, b)
			syncNow(t, a)
			write(t, a, late, "late 2")
			write(t, a, both, "both, lost")
			bill, err := a.AddFile([]byte("bill"))
			must(t, err)
			n, _ = a.Get(made)
			n.Doc, n.Text = `{"type":"doc","content":[{"type":"image","attrs":{"src":"`+FilePrefix+bill+`"}}]}`, "with a bill"
			_, err = a.Save(n)
			must(t, err)
			must(t, a.Delete(goneAfter))
			must(t, a.EditNotebook(book.ID, "House", "first"))
			garden, err := a.AddNotebook("Garden", "", "")
			must(t, err)
			must(t, a.Archive(true, late))
			n, _ = a.Get(locked)
			n, err = a.Reveal(n)
			must(t, err)
			n.Doc, n.Text = doc("secret 2"), "secret 2"
			_, err = a.Save(n)
			must(t, err)
			syncNow(t, a)

			server.Restore("copy.db")
			// Each goes on by itself before it hears of it.
			write(t, c, both, "both, offline")
			write(t, c, stay, "written offline")
			write(t, b, late, "late, on the second")

			for _, i := range order {
				goOn(t, all[i])
				syncNow(t, all[i])
				if i == order[0] {
					note(t, all[i], "After")
					must(t, all[i].Delete(goneLast))
					syncNow(t, all[i])
				}
			}
			for range 2 {
				for _, i := range order {
					syncNow(t, all[i])
				}
			}
			alike(t, all)
			for i, v := range all {
				for _, text := range []string{"late 2", "late, on the second", "middle 2", "both, lost", "both, offline", "written offline", "with a bill", "After"} {
					if counted(v, text) != 1 {
						t.Errorf("device %d has %q %d times", i, text, counted(v, text))
					}
				}
				for _, title := range []string{"Gone before", "Gone after", "Gone last"} {
					if titles(v)[title] != 0 || titles(v)[title+" (conflict copy)"] != 0 {
						t.Errorf("device %d has %q again", i, title)
					}
				}
				if got := v.Notes(""); len(got) != 10 {
					t.Errorf("device %d has %d notes: %v", i, len(got), titles(v))
				}
				for id, want := range map[string]string{photo: "photo", bill: "bill"} {
					if got, err := v.File(id); err != nil || string(got) != want {
						t.Errorf("device %d has the file %q, %v", i, got, err)
					}
				}
				books := v.Notebooks()
				if len(books) != 2 || !slices.ContainsFunc(books, func(o Notebook) bool { return o.ID == book.ID && o.Name == "House" }) || !slices.ContainsFunc(books, func(o Notebook) bool { return o.ID == garden.ID }) {
					t.Errorf("device %d has the notebooks %+v", i, books)
				}
				if n, ok := v.Get(late); !ok || !n.Archived {
					t.Errorf("device %d has not archived the note", i)
				}
				must(t, v.OpenLock(lock, "a second horse"))
				n, _ := v.Get(locked)
				if n, err := v.Reveal(n); err != nil || n.Text != "secret 2" {
					t.Errorf("device %d has the locked text %q, %v", i, n.Text, err)
				}
				if v.account.Comparing || v.account.History == "" {
					t.Errorf("device %d is at %q, %v", i, v.account.History, v.account.Comparing)
				}
			}

			// A device that is new asks nobody.
			d, err := SignIn(ctx, filepath.Join(t.TempDir(), "d.db"), server.Base, email, password)
			must(t, err)
			defer d.Close()
			syncNow(t, d)
			alike(t, []*Vault{a, d})
		})
	}
}

// pair makes two devices that know the same, and a backup of the server.
func pair(t *testing.T, base string, server *servertest.Server, fill func(a *Vault)) (a, b *Vault) {
	t.Helper()
	a, _, recovery := newVault(t)
	fill(a)
	must(t, a.Register(t.Context(), base, email, password, recovery))
	syncNow(t, a)
	b, err := SignIn(t.Context(), filepath.Join(t.TempDir(), "b.db"), base, email, password)
	must(t, err)
	t.Cleanup(func() { b.Close() })
	syncNow(t, b)
	server.Backup("copy.db")
	return a, b
}

// TestRestoredSameNumber has two texts of a note under the same revision, one that the server lost and one made since, and then a deletion of what was changed elsewhere.
func TestRestoredSameNumber(t *testing.T) {
	t.Parallel()
	server := servertest.Run(t)
	var id, gone, back, kept string
	a, b := pair(t, server.Base, server, func(v *Vault) {
		id, gone, back, kept = note(t, v, "Plan"), note(t, v, "Dropped"), note(t, v, "Returns"), note(t, v, "Kept")
	})
	write(t, a, id, "lost")
	write(t, a, gone, "changed before it was dropped")
	must(t, a.Delete(back))
	write(t, a, kept, "lost 1")
	syncNow(t, a)
	write(t, a, kept, "lost 2")
	syncNow(t, a)
	server.Restore("copy.db")

	goOn(t, b)
	syncNow(t, b)
	write(t, b, id, "made since")
	must(t, b.Delete(gone))
	write(t, b, back, "still wanted")
	for i := range 4 {
		write(t, b, kept, fmt.Sprint("since ", i))
		syncNow(t, b)
	}
	goOn(t, a)
	syncNow(t, a)
	if got, ok := a.Compared(); !ok || got.Copies != 1 || got.Recovery || len(got.Locks) != 0 {
		t.Errorf("it reports %+v, %v", got, ok)
	}
	if _, ok := a.Compared(); ok {
		t.Error("it reports twice")
	}
	syncNow(t, b)
	syncNow(t, a)
	alike(t, []*Vault{a, b})
	if got := textOf(a, id); got != "lost" || counted(a, "made since") != 1 {
		t.Errorf("the note says %q, beside %v", got, titles(a))
	}
	if textOf(b, gone) != "changed before it was dropped" { // the change outlives a deletion that did not know of it
		t.Errorf("after the deletion there are %v", titles(b))
	}
	if got := textOf(a, back); got != "still wanted" {
		t.Errorf("the note that was deleted before says %q", got)
	}
	if got := textOf(a, kept); got != "since 3" || !inVersions(t, a, kept, "lost 2") {
		t.Errorf("the note with the later number says %q", got)
	}
}

// TestRestoredKeys has the recovery key and the password of a lock changed after the backup, and says so.
func TestRestoredKeys(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server := servertest.Run(t)
	a, b := pair(t, server.Base, server, func(v *Vault) {
		_, err := v.CreateLock("a second horse")
		must(t, err)
	})
	lock := a.Locks()[0].ID
	_, err := a.ReplaceRecovery(ctx, password)
	must(t, err)
	must(t, a.ChangePassword(ctx, password, "new password 1"))
	must(t, a.ChangeLockPassword(lock, "a second horse", "a third horse"))
	syncNow(t, a)
	server.Restore("copy.db")

	goOn(t, b)
	syncNow(t, b)
	must(t, b.ChangeLockPassword(lock, "a second horse", "a fourth horse"))
	syncNow(t, b)

	if err := a.Reconnect(ctx, "new password 1"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("the server knows a password from after the backup: %v", err)
	}
	must(t, a.CheckPassword("new password 1"))
	goOn(t, a) // with the one before, which is the vault's again
	must(t, a.CheckPassword(password))
	syncNow(t, a)
	got, ok := a.Compared()
	if !ok || !got.Recovery || !slices.Equal(got.Locks, []string{lock}) || got.Copies != 0 {
		t.Errorf("it reports %+v, %v", got, ok)
	}
	syncNow(t, b)
	must(t, b.OpenLock(lock, "a third horse"))
	// The advice mends both.
	must(t, a.ChangePassword(ctx, password, "new password 2"))
	key, err := a.ReplaceRecovery(ctx, "new password 2")
	must(t, err)
	syncNow(t, a)
	must(t, b.Reconnect(ctx, "new password 2"))
	syncNow(t, b)
	path := filepath.Join(t.TempDir(), "c.db")
	c, err := SignIn(ctx, path, server.Base, email, "new password 2")
	must(t, err)
	must(t, c.Close())
	c, err = Recover(ctx, path, key, "new password 3")
	must(t, err)
	must(t, c.Close())
}

// TestRestoredNoAccount has the account made after the backup. One device registers again, and the other only signs in.
func TestRestoredNoAccount(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server := servertest.Run(t)
	server.Backup("empty.db")
	a, _, recovery := newVault(t)
	id, gone := note(t, a, "Plan"), note(t, a, "Gone")
	must(t, a.Register(ctx, server.Base, email, password, recovery))
	syncNow(t, a)
	b, err := SignIn(ctx, filepath.Join(t.TempDir(), "b.db"), server.Base, email, password)
	must(t, err)
	defer b.Close()
	syncNow(t, b)
	write(t, b, id, "second")
	must(t, b.Delete(gone))
	syncNow(t, b)
	server.Restore("empty.db")
	if err := a.Reconnect(ctx, password); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("signing in gives %v", err)
	}
	must(t, a.Disconnect(ctx))
	must(t, a.Register(ctx, server.Base, email, password, recovery))
	syncNow(t, a)
	goOn(t, b)
	syncNow(t, b)
	syncNow(t, a)
	syncNow(t, b)
	alike(t, []*Vault{a, b})
	if textOf(a, id) != "second" {
		t.Errorf("the note says %q", textOf(a, id))
	}
}

// TestWentBack puts a database back without the command, and expects a sync that stops and changes nothing.
func TestWentBack(t *testing.T) {
	t.Parallel()
	server := servertest.Run(t)
	var id string
	a, b := pair(t, server.Base, server, func(v *Vault) { id = note(t, v, "Plan") })
	write(t, a, id, "lost")
	syncNow(t, a)
	server.CopyBack("copy.db")
	write(t, a, id, "newer")
	for range 2 {
		if _, err := a.Sync(t.Context()); !errors.Is(err, ErrWentBack) {
			t.Fatalf("a sync gives %v", err)
		}
	}
	if textOf(a, id) != "newer" {
		t.Error("the note changed")
	}
	// The device that knew no more goes on, and can hide it from the first by its own changes.
	for i := range 3 {
		note(t, b, fmt.Sprint("More ", i))
	}
	syncNow(t, b)
	if _, err := a.Sync(t.Context()); !errors.Is(err, ErrWentBack) {
		t.Fatalf("a conflict with an older revision gives %v", err)
	}

	// The command mends it.
	server.Backup("now.db")
	server.Restore("now.db")
	for _, v := range []*Vault{a, b, a} {
		if v.account.History == "" {
			goOn(t, v)
		}
		syncNow(t, v)
	}
	syncNow(t, b)
	alike(t, []*Vault{a, b})
	if textOf(b, id) != "newer" || len(b.Notes("")) != 4 {
		t.Errorf("the note says %q among %v", textOf(b, id), titles(b))
	}

	// So does a copy from before the last restore.
	server.CopyBack("copy.db")
	must(t, a.Reconnect(t.Context(), password))
	if _, err := a.Sync(t.Context()); !errors.Is(err, ErrWentBack) {
		t.Fatalf("a database from before the restore gives %v", err)
	}
}

// flaky is a proxy that can cut requests off, before the server gets them or after it answered.
type flaky struct {
	*httptest.Server
	left atomic.Int64 // how many requests pass before one is cut off, negative for all
}

func newFlaky(t *testing.T, base string) *flaky {
	target, err := url.Parse(base)
	must(t, err)
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.Out.Header.Set("X-Forwarded-For", fmt.Sprintf("10.%d.%d.%d", rand.IntN(256), rand.IntN(256), rand.IntN(256))) // or the server takes all for one that guesses
	}}
	f := &flaky{}
	f.left.Store(-1)
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := f.left.Load()
		if n < 0 || f.left.Add(-1) >= 1 {
			proxy.ServeHTTP(w, r)
			return
		}
		f.left.Store(0)
		if n == 1 {
			proxy.ServeHTTP(httptest.NewRecorder(), r) // it arrives, and its answer does not
		}
		panic(http.ErrAbortHandler)
	}))
	f.Config.ErrorLog = nil
	t.Cleanup(f.Close)
	return f
}

// TestRestoredCutShort ends the app at each request of a comparison, and expects the same in the end as without that.
func TestRestoredCutShort(t *testing.T) {
	t.Parallel()
	for cut := range 9 {
		t.Run(fmt.Sprint(cut), func(t *testing.T) {
			t.Parallel()
			server := servertest.Run(t, "-trust-proxy")
			proxy := newFlaky(t, server.Base)
			var tied, behind string
			a, b := pair(t, proxy.URL, server, func(v *Vault) {
				tied, behind = note(t, v, "Tied"), note(t, v, "Behind")
				for i := range 230 { // more than a page and two batches
					note(t, v, fmt.Sprint("Note ", i))
				}
			})
			write(t, b, tied, "tied, lost")
			write(t, b, behind, "behind 1")
			syncNow(t, b)
			write(t, b, behind, "behind 2")
			for i, n := range b.Notes("Note") {
				if i%2 == 0 {
					write(t, b, n.ID, "changed "+n.Title)
				}
			}
			photo, err := b.AddFile([]byte("photo"))
			must(t, err)
			n := b.NewNote()
			n.Title, n.Doc = "Photo", `{"type":"doc","content":[{"type":"image","attrs":{"src":"`+ImagePrefix+photo+`"}}]}`
			_, err = b.Save(n)
			must(t, err)
			syncNow(t, b)
			server.Restore("copy.db")
			goOn(t, a)
			syncNow(t, a)
			write(t, a, tied, "tied, since")
			write(t, a, behind, "behind, since")
			syncNow(t, a)

			goOn(t, b)
			write(t, b, tied, "tied, lost") // the same again is no edit
			path := pathOf(t, b)
			proxy.left.Store(int64(cut))
			for {
				b.Sync(t.Context())
				proxy.left.Store(-1)
				must(t, b.Close())
				b, err = Unlock(path, password)
				must(t, err)
				if !b.account.Comparing {
					break
				}
			}
			defer b.Close()
			syncNow(t, b)
			syncNow(t, a)
			syncNow(t, b)
			alike(t, []*Vault{a, b})
			for _, text := range []string{"tied, lost", "tied, since", "behind 2", "behind, since"} {
				if counted(a, text) != 1 {
					t.Errorf("%q is there %d times", text, counted(a, text))
				}
			}
			if got := len(a.Notes("")); got != 235 {
				t.Errorf("there are %d notes", got)
			}
			if got, err := a.File(photo); err != nil || string(got) != "photo" {
				t.Errorf("the file is %q, %v", got, err)
			}
		})
	}
}

func pathOf(t *testing.T, v *Vault) (path string) {
	t.Helper()
	must(t, v.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path))
	return path
}

// world is an account in TestRestoredRandom, with what was written in it. A text that something was made of counts as replaced.
type world struct {
	rng      *rand.Rand
	devices  []*Vault
	proxy    *flaky
	replaced map[string]bool
	texts    []string
	log      []string
	deletes  bool
	err      error
}

func (w *world) say(format string, a ...any) { w.log = append(w.log, fmt.Sprintf(format, a...)) }

func (w *world) sync(t *testing.T, i int, mayFail bool) error {
	v := w.devices[i]
	for range 40 {
		if mayFail && w.rng.IntN(3) == 0 {
			w.proxy.left.Store(int64(w.rng.IntN(6)))
		}
		_, err := v.Sync(t.Context())
		w.proxy.left.Store(-1)
		w.say("sync %d: %v", i, err)
		switch {
		case err == nil:
			return nil
		case remote.IsUnauthorized(err):
			if err := v.Reconnect(t.Context(), password); err != nil {
				return err
			}
		case errors.Is(err, ErrRestored):
			if err := v.AcceptRestore(); err != nil {
				return err
			}
		case errors.Is(err, ErrWentBack), errors.Is(err, ErrTampered):
			return err
		case mayFail && w.rng.IntN(2) == 0:
			return nil // later
		}
	}
	return errors.New("the sync never ends")
}

func (w *world) act(t *testing.T, steps int, offline map[int]bool) error {
	for range steps {
		i := w.rng.IntN(len(w.devices))
		v := w.devices[i]
		notes := v.Notes("")
		slices.SortFunc(notes, func(a, b Note) int { return strings.Compare(a.Text+a.ID, b.Text+b.ID) })
		switch p := w.rng.IntN(10); {
		case p < 1 || len(notes) == 0:
			n := v.NewNote()
			n.Text = fmt.Sprint("text ", len(w.texts))
			n.Doc = doc(n.Text)
			w.texts = append(w.texts, n.Text)
			w.say("device %d makes %q", i, n.Text)
			if _, err := v.Save(n); err != nil {
				return err
			}
		case p < 6:
			n := notes[w.rng.IntN(len(notes))]
			w.replaced[n.Text] = true
			was := n.Text
			n.Text = fmt.Sprint("text ", len(w.texts))
			n.Doc = doc(n.Text)
			w.texts = append(w.texts, n.Text)
			w.say("device %d turns %q into %q", i, was, n.Text)
			if _, err := v.Save(n); err != nil {
				return err
			}
		case p < 7 && w.deletes:
			n := notes[w.rng.IntN(len(notes))]
			w.replaced[n.Text] = true
			w.say("device %d deletes %q", i, n.Text)
			if err := v.Delete(n.ID); err != nil {
				return err
			}
		case !offline[i]:
			if err := w.sync(t, i, true); err != nil {
				return err
			}
		}
	}
	return nil
}

// TestRestoredRandom lets three devices write, delete and sync as chance has it, with requests that fail, around one restore or two. In the end all must have the same, and each text that nothing was made of must be there still.
func TestRestoredRandom(t *testing.T) {
	t.Parallel()
	const worlds = 60
	for _, twice := range []bool{false, true} {
		t.Run(fmt.Sprint("twice=", twice), func(t *testing.T) {
			t.Parallel()
			server := servertest.Run(t, "-trust-proxy")
			all := make([]*world, worlds)
			each := func(f func(w *world) error) {
				t.Helper()
				var wg sync.WaitGroup
				room := make(chan struct{}, 6)
				for _, w := range all {
					wg.Go(func() {
						room <- struct{}{}
						defer func() { <-room }()
						if w.err == nil {
							w.err = f(w)
						}
					})
				}
				wg.Wait()
			}
			for i := range all {
				all[i] = &world{rng: rand.New(rand.NewPCG(uint64(i), 7)), replaced: map[string]bool{}, proxy: newFlaky(t, server.Base), deletes: true}
			}
			dir := t.TempDir()
			each(func(w *world) error {
				i := slices.Index(all, w)
				mail := fmt.Sprintf("user%d@example.com", i)
				a, recovery, err := Create(filepath.Join(dir, fmt.Sprint(i, "a.db")), password)
				if err != nil {
					return err
				}
				w.devices = append(w.devices, a)
				if err := w.act(t, 6, map[int]bool{0: true}); err != nil {
					return err
				}
				if err := a.Register(t.Context(), w.proxy.URL, mail, password, recovery); err != nil {
					return err
				}
				if err := w.sync(t, 0, false); err != nil {
					return err
				}
				for _, name := range []string{"b.db", "c.db"} {
					v, err := SignIn(t.Context(), filepath.Join(dir, fmt.Sprint(i, name)), w.proxy.URL, mail, password)
					if err != nil {
						return err
					}
					w.devices = append(w.devices, v)
				}
				return w.act(t, 15, nil)
			})
			defer func() {
				for _, w := range all {
					for _, v := range w.devices {
						v.Close()
					}
				}
			}()
			away := func(w *world) map[int]bool { return map[int]bool{w.rng.IntN(3): true} }
			server.Backup("one.db")
			each(func(w *world) error { return w.act(t, 15, away(w)) })
			server.Backup("two.db")
			each(func(w *world) error { return w.act(t, 10, away(w)) })
			server.Restore("one.db")
			each(func(w *world) error { w.say("restored"); return w.act(t, 20, away(w)) })
			if twice {
				server.Restore("two.db")
				each(func(w *world) error { w.say("restored again"); return w.act(t, 20, away(w)) })
			}
			each(func(w *world) error {
				for range 4 {
					for _, i := range w.rng.Perm(3) {
						if err := w.sync(t, i, false); err != nil {
							return err
						}
					}
				}
				return nil
			})
			bad := 0
			for i, w := range all {
				var wrong []string
				if w.err != nil {
					wrong = append(wrong, w.err.Error())
				} else {
					first := shown(t, w.devices[0])
					for d, v := range w.devices[1:] {
						other := shown(t, v)
						for id, s := range first {
							if other[id] != s {
								wrong = append(wrong, fmt.Sprintf("device %d has %q, the first %q", d+1, other[id], s))
							}
						}
						if len(other) != len(first) {
							wrong = append(wrong, fmt.Sprintf("device %d has %d items, the first %d", d+1, len(other), len(first)))
						}
					}
					there := map[string]bool{}
					for _, v := range w.devices {
						for _, n := range v.Notes("") {
							there[n.Text] = true
							vs, err := v.Versions(n.ID)
							must(t, err)
							for _, o := range vs {
								there[o.Text] = true
							}
						}
					}
					for _, text := range w.texts {
						if !w.replaced[text] && !there[text] {
							wrong = append(wrong, fmt.Sprintf("%q is lost", text))
						}
					}
				}
				if len(wrong) > 0 {
					if bad++; bad < 3 {
						t.Errorf("world %d:\n%s\n--\n%s", i, strings.Join(wrong, "\n"), strings.Join(w.log, "\n"))
					}
				}
			}
			if bad > 0 {
				t.Errorf("%d of %d worlds are wrong", bad, worlds)
			}
		})
	}
}
