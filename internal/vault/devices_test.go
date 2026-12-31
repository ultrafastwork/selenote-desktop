package vault

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/remote"
	"github.com/ultrafastwork/selenote-desktop/internal/servertest"
)

// account2 makes an account with a first device called A, and a second one called B.
func account2(t *testing.T, base string) (a, b *Vault, recovery string) {
	t.Helper()
	a, _, recovery = newVault(t)
	a.device = "A"
	must(t, a.Register(t.Context(), base, email, password, recovery))
	b = another(t, base)
	b.device = "B"
	return a, b, recovery
}

// names are the devices in the list, the current one with a star.
func names(t *testing.T, v *Vault) map[string]int {
	t.Helper()
	all, err := v.Devices(t.Context())
	must(t, err)
	out := map[string]int{}
	for _, d := range all {
		if d.ID == "" || time.Since(d.SignedIn) > time.Hour || time.Since(d.LastUsed) > time.Hour {
			t.Errorf("a device is %+v", d)
		}
		if d.Current {
			d.Name += "*"
		}
		out[d.Name]++
	}
	return out
}

func wantNames(t *testing.T, v *Vault, want ...string) {
	t.Helper()
	got := names(t, v)
	n := 0
	for _, c := range got {
		n += c
	}
	for _, w := range want {
		if got[w] != 1 {
			t.Errorf("there is no %q among %v", w, got)
		}
	}
	if n != len(want) {
		t.Errorf("the devices are %v, not %q", got, want)
	}
}

func idOf(t *testing.T, v *Vault, name string) string {
	t.Helper()
	all, err := v.Devices(t.Context())
	must(t, err)
	for _, d := range all {
		if d.Name == name {
			return d.ID
		}
	}
	t.Fatalf("there is no device %q", name)
	return ""
}

func TestDevices(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server := servertest.Run(t)
	a, b, recovery := account2(t, server.Base)
	wantNames(t, a, "A*", "") // the other one has not synced yet, like one with an older Selenote
	syncNow(t, b)
	wantNames(t, a, "A*", "B")
	wantNames(t, b, "A", "B*")

	// The server gets no name that it could read.
	sealed, err := a.client().Devices(ctx)
	must(t, err)
	for _, d := range sealed {
		if len(d.Name) != len(sealed[0].Name) || len(d.Name) < 256 {
			t.Errorf("a name is sent in %d bytes, which tells its length", len(d.Name))
		}
	}

	// Computers get other names.
	b.device = "B 2"
	syncNow(t, b)
	wantNames(t, a, "A*", "B 2")

	// A new password ends the sessions. The names are there again with the new ones.
	must(t, a.ChangePassword(ctx, password, "new password 1"))
	wantNames(t, a, "A*")
	if _, err := b.Devices(ctx); !remote.IsUnauthorized(err) {
		t.Errorf("a device that is signed out gets %v", err)
	}
	must(t, b.Reconnect(ctx, "new password 1"))
	syncNow(t, b)
	wantNames(t, a, "A*", "B 2")

	// So does a recovery.
	path := pathOf(t, a)
	must(t, a.Close())
	a, err = Recover(ctx, path, recovery, "new password 2")
	must(t, err)
	defer a.Close()
	a.device = "A"
	syncNow(t, a)
	wantNames(t, a, "A*")

	// A name that another key sealed, or a server made up, hides no device.
	must(t, a.client().NameDevice(ctx, []byte("made up")))
	wantNames(t, a, "*")
}

func TestSignOutDevice(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	base := servertest.Start(t)
	a, b, _ := account2(t, base)
	id := note(t, a, "Plan")
	syncNow(t, a)
	syncNow(t, b)
	gone := idOf(t, a, "B")
	if err := a.SignOutDevice(ctx, gone, "wrong password"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("a wrong password gives %v", err)
	}
	wantNames(t, a, "A*", "B")
	write(t, b, id, "not sent yet")
	must(t, a.SignOutDevice(ctx, gone, password))
	must(t, a.SignOutDevice(ctx, gone, password)) // is what the user wanted
	wantNames(t, a, "A*")
	for range 2 {
		if _, err := b.Sync(ctx); !remote.SignedOut(err) || b.Gone() {
			t.Errorf("the device that is signed out gets %v", err)
		}
	}
	if err := b.DeleteAccount(ctx, password); !remote.SignedOut(err) {
		t.Errorf("and it deletes with %v", err)
	}
	path := pathOf(t, b)
	must(t, b.Close())
	b, err := Unlock(path, password)
	must(t, err)
	defer b.Close()
	if textOf(b, id) != "not sent yet" {
		t.Errorf("there the note says %q", textOf(b, id))
	}
	b.device = "B"
	must(t, b.Reconnect(ctx, password))
	syncNow(t, b)
	syncNow(t, a)
	alike(t, []*Vault{a, b})
	if textOf(a, id) != "not sent yet" || len(a.Notes("")) != 1 {
		t.Errorf("the note says %q among %v", textOf(a, id), titles(a))
	}
	wantNames(t, a, "A*", "B")
}

// before runs a function once, before the server gets the first request that matches, and can drop its answer.
type before struct {
	*httptest.Server
	mu    sync.Mutex
	match string
	do    func()
	drop  bool
}

func newBefore(t *testing.T, base string) *before {
	target, err := url.Parse(base)
	must(t, err)
	proxy, b := httputil.NewSingleHostReverseProxy(target), &before{}
	b.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		var do func()
		drop := false
		if b.match != "" && r.Method+" "+r.URL.Path == b.match {
			do, drop, b.match = b.do, b.drop, ""
		}
		b.mu.Unlock()
		if do != nil {
			do()
		}
		if drop {
			proxy.ServeHTTP(httptest.NewRecorder(), r)
			panic(http.ErrAbortHandler)
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(b.Close)
	return b
}

func (b *before) on(match string, drop bool, do func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.match, b.drop, b.do = match, drop, do
}

// TestEndedWhileSyncing has another device end the session, or delete the account, at different points of a sync that sends and fetches.
func TestEndedWhileSyncing(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"signed out", "deleted"} {
		for _, at := range []string{"GET /v1/items", "PUT /v1/sessions/current/name", "GET /v1/files", "POST /v1/items"} {
			t.Run(how+" at "+at, func(t *testing.T) {
				t.Parallel()
				ctx := t.Context()
				base := servertest.Start(t)
				a, b, recovery := account2(t, base)
				proxy := newBefore(t, base)
				b.account.Server = proxy.URL
				id := note(t, a, "Plan")
				syncNow(t, a)
				syncNow(t, b)
				write(t, a, id, "first")
				syncNow(t, a)
				bill, err := b.AddFile([]byte("bill"))
				must(t, err)
				edit(t, b, note(t, b, "Bill"), "", bill)
				b.device = "B 2"
				target := idOf(t, a, "B")
				proxy.on(at, false, func() {
					if how == "deleted" {
						if err := a.DeleteAccount(ctx, password); err != nil {
							t.Error(err)
						}
					} else if err := a.SignOutDevice(ctx, target, password); err != nil {
						t.Error(err)
					}
				})
				if _, err := b.Sync(ctx); how == "deleted" && !errors.Is(err, ErrAccountGone) || how != "deleted" && !remote.SignedOut(err) {
					t.Fatalf("the sync ends with %v", err)
				}
				if got, err := b.File(bill); err != nil || string(got) != "bill" || len(b.Notes("")) != 2 {
					t.Errorf("the device has %v, %v", titles(b), err)
				}
				if how == "deleted" {
					must(t, a.Register(ctx, base, email, password, recovery))
					syncNow(t, a)
				}
				must(t, b.Reconnect(ctx, password))
				syncNow(t, b)
				syncNow(t, a)
				syncNow(t, b)
				alike(t, []*Vault{a, b})
				if got, err := a.File(bill); err != nil || string(got) != "bill" || counted(a, "first") != 1 {
					t.Errorf("the other device has %v, %v", titles(a), err)
				}
			})
		}
	}
}

// TestDeleteAccount deletes the account on one of four devices, makes it again there, and has the others go on in each way they can.
func TestDeleteAccount(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server := servertest.Run(t)
	a, b, recovery := account2(t, server.Base)
	same, both, dropped := note(t, a, "Same"), note(t, a, "Both"), note(t, a, "Dropped")
	photo, err := a.AddFile([]byte("photo"))
	must(t, err)
	edit(t, a, same, "", photo)
	must(t, a.Delete(dropped))
	c, d := another(t, server.Base), another(t, server.Base)
	for _, v := range []*Vault{a, b, c, d} {
		syncNow(t, v)
	}
	write(t, b, both, "changed on B")
	added := note(t, b, "Made on B")
	must(t, d.Delete(both))

	if err := a.DeleteAccount(ctx, "wrong password"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("a wrong password gives %v", err)
	}
	syncNow(t, a)
	server.Again(noRoom...) // a full disk is no reason to keep it
	must(t, a.DeleteAccount(ctx, password))
	if _, _, ok := a.Account(); ok || len(a.Notes("")) != 2 {
		t.Errorf("after it the device has %v", titles(a))
	}
	if _, err := a.Sync(ctx); !errors.Is(err, ErrNoAccount) {
		t.Errorf("a sync there gives %v", err)
	}
	server.Again()

	gone := func(v *Vault) {
		t.Helper()
		for range 2 {
			if _, err := v.Sync(ctx); !errors.Is(err, ErrAccountGone) || !v.Gone() {
				t.Fatalf("another device gets %v", err)
			}
		}
	}
	gone(b)
	server.Stop() // and from then on it asks nobody
	gone(b)
	if _, err := b.Devices(ctx); !errors.Is(err, ErrAccountGone) {
		t.Errorf("the list of devices gives %v", err)
	}
	if _, err := b.ReplaceRecovery(ctx, password); !errors.Is(err, ErrAccountGone) {
		t.Errorf("a new recovery key gives %v", err)
	}
	server.Start()
	if err := b.Reconnect(ctx, password); !errors.Is(err, ErrWrongPassword) || !b.Gone() {
		t.Errorf("signing in to nothing gives %v", err)
	}
	path := pathOf(t, b)
	must(t, b.Close())
	b, err = Unlock(path, password)
	must(t, err)
	defer b.Close()
	gone(b)
	if textOf(b, both) != "changed on B" || textOf(b, added) != "Made on B" {
		t.Errorf("what was not sent is gone: %v", titles(b))
	}

	// Made again, with changes in the meantime.
	write(t, a, both, "changed on A")
	must(t, a.Register(ctx, server.Base, email, password, recovery))
	syncNow(t, a)
	for i := range 5 {
		write(t, a, both, fmt.Sprint("changed on A ", i))
		syncNow(t, a)
	}
	gone(b) // it does not go on by itself
	must(t, b.Reconnect(ctx, password))
	if b.Gone() {
		t.Error("it still counts as gone")
	}
	syncNow(t, b)
	syncNow(t, a)
	syncNow(t, b)
	alike(t, []*Vault{a, b})
	for _, text := range []string{"changed on A 4", "changed on B", "Made on B"} {
		if counted(a, text) != 1 {
			t.Errorf("%q is there %d times among %v", text, counted(a, text), titles(a))
		}
	}
	if n, _ := a.Get(dropped); len(a.Notes("")) != 4 || n.ID != "" && !n.Deleted {
		t.Errorf("there are %v", titles(a))
	}

	// One that signs in without having heard of it is stopped before it takes the old revisions for the new ones.
	must(t, c.Reconnect(ctx, password))
	write(t, c, both, "changed on C")
	gone(c)
	must(t, c.Reconnect(ctx, password))
	syncNow(t, c)
	syncNow(t, a)
	syncNow(t, b)
	alike(t, []*Vault{a, b, c})
	if counted(a, "changed on C") != 1 || counted(a, "changed on A 4") != 1 || len(a.Notes("")) != 5 {
		t.Errorf("after the third device there are %v", titles(a))
	}

	// The last goes on alone, and then with an account of its own.
	gone(d)
	must(t, d.ChangePassword(ctx, password, "new password 1"))
	must(t, d.CheckPassword("new password 1"))
	must(t, d.Disconnect(ctx))
	if _, _, ok := d.Account(); ok || d.Gone() || len(d.Notes("")) != 1 {
		t.Errorf("it has %v", titles(d))
	}
	must(t, d.Register(ctx, server.Base, "other@example.com", "new password 1", recovery))
	syncNow(t, d)
	if got, err := d.File(photo); err != nil || string(got) != "photo" || len(d.Notes("")) != 1 {
		t.Errorf("it has %v and the photo %q, %v", titles(d), got, err)
	}
	syncNow(t, a)
}

// TestDeleteAccountCutOff breaks the connection before and after the server deletes, and kills the server.
func TestDeleteAccountCutOff(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	server := servertest.Run(t)
	a, _, recovery := newVault(t)
	id := note(t, a, "Plan")
	proxy := newBefore(t, server.Base)
	register := func() {
		t.Helper()
		must(t, a.Register(ctx, proxy.URL, email, password, recovery))
		syncNow(t, a)
	}

	// One answer is lost, and the second request finds it done.
	register()
	proxy.on("POST /v1/accounts/delete", true, nil)
	must(t, a.DeleteAccount(ctx, password))
	if _, _, ok := a.Account(); ok {
		t.Error("it still has an account")
	}

	// Without a server nothing changes.
	register()
	server.Stop()
	if err := a.DeleteAccount(ctx, password); err == nil || errors.Is(err, ErrAccountGone) {
		t.Errorf("without a server it gives %v", err)
	}
	server.Start()
	write(t, a, id, "after")
	syncNow(t, a)

	// The answer is lost and the server with it. The next sync tells.
	flaky := newFlaky(t, server.Base)
	a.account.Server = flaky.URL
	flaky.left.Store(1)
	if err := a.DeleteAccount(ctx, password); err == nil {
		t.Error("it is told as done without an answer")
	}
	flaky.left.Store(-1)
	if _, err := a.Sync(ctx); !errors.Is(err, ErrAccountGone) {
		t.Errorf("the next sync gives %v", err)
	}
	must(t, a.Disconnect(ctx))
	if textOf(a, id) != "after" {
		t.Errorf("the note says %q", textOf(a, id))
	}
}

// TestDeletedByTwo has two devices delete the account at one moment while a third one syncs.
func TestDeletedByTwo(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	base := servertest.Start(t)
	a, b, _ := account2(t, base)
	for i := range 50 {
		note(t, a, fmt.Sprint("Note ", i))
	}
	syncNow(t, a)
	syncNow(t, b)
	c := another(t, base)
	syncNow(t, c)
	var all sync.WaitGroup
	for _, v := range []*Vault{a, b} {
		all.Go(func() {
			if err := v.DeleteAccount(ctx, password); err != nil && !errors.Is(err, ErrAccountGone) {
				t.Errorf("one of two gives %v", err)
			}
		})
	}
	all.Go(func() {
		for i := 0; ; i++ {
			n := c.NewNote()
			n.Title = fmt.Sprint("Meanwhile ", i)
			if _, err := c.Save(n); err != nil {
				t.Error(err)
			}
			if _, err := c.Sync(ctx); err != nil {
				if !errors.Is(err, ErrAccountGone) {
					t.Errorf("the third gives %v", err)
				}
				if got := len(c.Notes("")); got != 51+i {
					t.Errorf("the third has %d notes, not %d", got, 51+i)
				}
				return
			}
		}
	})
	all.Wait()
	for _, v := range []*Vault{a, b} {
		if _, _, ok := v.Account(); ok || len(v.Notes("")) < 50 {
			t.Errorf("a device has %d notes and an account: %v", len(v.Notes("")), ok)
		}
	}
}

// TestDeletedUnheard has a device learn of the deletion from something else than a sync. None of it may lock its user out.
func TestDeletedUnheard(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	base := servertest.Start(t)
	a, b, recovery := account2(t, base)
	note(t, a, "Plan")
	c, d := another(t, base), another(t, base)
	for _, v := range []*Vault{a, b, c, d} {
		syncNow(t, v)
	}
	must(t, a.DeleteAccount(ctx, password))

	must(t, b.ChangePassword(ctx, password, "new password 1"))
	must(t, b.CheckPassword("new password 1"))
	if !b.Gone() {
		t.Error("the change did not notice")
	}
	must(t, d.DeleteAccount(ctx, password)) // it is
	if _, _, ok := d.Account(); ok {
		t.Error("it still has an account")
	}

	// The recovery key opens the notes, whatever the server says.
	path := pathOf(t, c)
	must(t, c.Close())
	if _, err := Recover(ctx, path, "AAAA-AAAA-AAAA-AAAA-AAAA-AAAA-AAAA-AAAA", "new password 2"); !errors.Is(err, ErrWrongRecovery) {
		t.Errorf("another key gives %v", err)
	}
	c, err := Recover(ctx, path, recovery, "new password 2")
	must(t, err)
	if len(c.Notes("")) != 1 {
		t.Errorf("it has %v", titles(c))
	}
	if _, err := c.Sync(ctx); !remote.IsUnauthorized(err) {
		t.Errorf("a sync then gives %v", err)
	}
	must(t, c.Close())
	c, err = Unlock(path, "new password 2")
	must(t, err)
	defer c.Close()
	must(t, a.Register(ctx, base, email, password, recovery))
	syncNow(t, a)
	write(t, c, c.Notes("")[0].ID, "changed on C")
	must(t, c.Reconnect(ctx, password))
	if _, err := c.Sync(ctx); !errors.Is(err, ErrAccountGone) {
		t.Errorf("with the account made again it gives %v", err)
	}
	must(t, c.Reconnect(ctx, password))
	syncNow(t, c)
	syncNow(t, a)
	alike(t, []*Vault{a, c})
	if counted(a, "changed on C") != 1 || counted(a, "Plan") != 1 {
		t.Errorf("there are %v", titles(a))
	}
}

// TestOldServer goes on with a server that knows nothing of devices, and says so when it is asked.
func TestOldServer(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"pretended", "real"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			var base string
			if kind == "real" {
				base = servertest.RunOld(t).Base
			} else {
				target, err := url.Parse(servertest.Start(t))
				must(t, err)
				proxy := httputil.NewSingleHostReverseProxy(target)
				front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch r.Method + " " + r.URL.Path {
					case "GET /v1/sessions":
						http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
					case "PUT /v1/sessions/current/name", "POST /v1/sessions/end", "POST /v1/accounts/delete":
						http.NotFound(w, r)
					default:
						proxy.ServeHTTP(w, r)
					}
				}))
				t.Cleanup(front.Close)
				base = front.URL
			}
			a, b, recovery := account2(t, base)
			id := note(t, a, "Plan")
			for _, v := range []*Vault{a, b, a} {
				syncNow(t, v)
			}
			write(t, b, id, "changed")
			_, err := b.Devices(ctx)
			for what, err := range map[string]error{"the list": err, "signing out": a.SignOutDevice(ctx, "x", password), "deleting": a.DeleteAccount(ctx, password)} {
				if !errors.Is(err, ErrOldServer) {
					t.Errorf("%s gives %v", what, err)
				}
			}
			must(t, a.ChangePassword(ctx, password, "new password 1"))
			must(t, b.Reconnect(ctx, "new password 1"))
			syncNow(t, b)
			syncNow(t, a)
			alike(t, []*Vault{a, b})
			if textOf(a, id) != "changed" {
				t.Errorf("the note says %q", textOf(a, id))
			}
			path := filepath.Join(pathOf(t, a))
			must(t, a.Close())
			a, err = Recover(ctx, path, recovery, "new password 2")
			must(t, err)
			defer a.Close()
			syncNow(t, a)
		})
	}
}
