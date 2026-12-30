package archive

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const lockPassword = "a second horse"

// TestLockedNotes takes a locked note with a picture to another vault, where its password opens it and nothing before that shows what it says.
func TestLockedNotes(t *testing.T) {
	v, to := newVault(t), newVault(t)
	pic, err := v.AddFile([]byte("the secret picture"))
	must(t, err)
	doc := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"the secret text"}]},{"type":"image","attrs":{"src":"` + vault.ImagePrefix + pic + `","alt":"secret.png"}}]}`
	n := v.NewNote()
	n.Title, n.Doc, n.Text = "Bank", doc, "the secret text"
	n, err = v.Save(n)
	must(t, err)
	if r, _ := export(t, v); !strings.HasPrefix(content(t, r, dataName), `{"selenote":1,`) {
		t.Error("a vault without locked notes writes what older versions cannot read")
	}
	_, err = v.CreateLock(lockPassword)
	must(t, err)
	must(t, v.LockNote(n.ID, v.Locks()[0].ID))

	r, rep := export(t, v) // with the lock open, which alone must not show anything
	if rep.Files != 1 || len(rep.Problems) != 0 || !strings.HasPrefix(content(t, r, dataName), `{"selenote":4,`) {
		t.Fatalf("report %+v", rep)
	}
	for _, f := range r.File {
		if s := content(t, r, f.Name); strings.Contains(f.Name+s, "secret") {
			t.Errorf("%s shows it:\n%s", f.Name, s)
		}
	}
	if p := content(t, r, "Bank.html"); !strings.Contains(p, "This note is locked.") || !strings.Contains(p, "<br>Locked") {
		t.Errorf("the page does not say so:\n%s", p)
	}

	for i := range 2 { // the second finds it there
		rep, err = Import(t.Context(), to, r, nil)
		must(t, err)
		if rep.Notes != 1-i || rep.Known != i || len(rep.Problems) != 0 || len(to.Notes("")) != 1 || len(to.Locks()) != 1 {
			t.Fatalf("import %d: %+v", i, rep)
		}
	}
	got := to.Notes("")[0]
	if _, err := to.Reveal(got); !errors.Is(err, vault.ErrLockClosed) {
		t.Fatalf("it opens without its password: %v", err)
	}
	must(t, to.OpenLock(got.Locked, lockPassword))
	got, err = to.Reveal(got)
	must(t, err)
	if got.Text != "the secret text" || !strings.Contains(got.Doc, "secret.png") {
		t.Fatalf("it came as %+v", got)
	}
	all, err := to.Attachments()
	must(t, err)
	if len(all) != 1 || all[0].Name != "secret.png" || all[0].Locked {
		t.Fatalf("the attachments are %+v", all)
	}
	if data, err := to.File(all[0].ID); err != nil || string(data) != "the secret picture" {
		t.Fatalf("its picture is %q, %v", data, err)
	}
	must(t, to.CloseLocks())
	if all, err = to.Attachments(); err != nil || len(all) != 1 || all[0].Name != "" || !all[0].Locked {
		t.Fatalf("with its lock closed the attachments are %+v, %v", all, err)
	}

	// Written as it reads, for whoever gave the password.
	plain := func(write func(*bytes.Buffer) (Report, error)) {
		t.Helper()
		var b bytes.Buffer
		_, err := write(&b)
		must(t, err)
		r, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
		must(t, err)
		if p := content(t, r, "Bank.html"); !strings.Contains(p, "the secret text") || strings.Contains(p, "Locked") {
			t.Errorf("the page is\n%s", p)
		}
		if d := content(t, r, dataName); strings.Contains(d, "lockedText") || strings.Contains(d, `"locks"`) || content(t, r, "attachments/secret.png") != "the secret picture" {
			t.Errorf("the data is %s", d)
		}
		into := newVault(t)
		_, err = Import(t.Context(), into, r, nil)
		must(t, err)
		if n := into.Notes("secret"); len(n) != 1 || n[0].Locked != "" {
			t.Errorf("it came as %+v", n)
		}
	}
	plain(func(b *bytes.Buffer) (Report, error) { return Export(t.Context(), v, b, true, nil) })
	locked, _ := v.Get(n.ID)
	open, err := v.Reveal(locked)
	must(t, err)
	plain(func(b *bytes.Buffer) (Report, error) { return ExportNote(t.Context(), v, open, b) })
}

// TestLockLeftOut imports a locked note whose lock somebody took out of the file.
func TestLockLeftOut(t *testing.T) {
	v := newVault(t)
	n := v.NewNote()
	n.Title, n.Text, n.Doc = "Bank", "x", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"x"}]}]}`
	n, err := v.Save(n)
	must(t, err)
	_, err = v.CreateLock(lockPassword)
	must(t, err)
	must(t, v.LockNote(n.ID, v.Locks()[0].ID))
	r, _ := export(t, v)
	raw := content(t, r, dataName)
	at := strings.Index(raw, `"locks":`)
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.Create(dataName)
	must(t, err)
	_, err = w.Write([]byte(strings.TrimSuffix(raw[:at], ",") + "}"))
	must(t, err)
	must(t, z.Close())
	r, err = zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	must(t, err)
	to := newVault(t)
	rep, err := Import(t.Context(), to, r, nil)
	must(t, err)
	if got := to.Notes(""); rep.Notes != 1 || len(rep.Problems) != 1 || len(got) != 1 || got[0].Locked == "" {
		t.Fatalf("report %+v", rep)
	}
}
