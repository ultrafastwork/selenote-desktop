package archive

import (
	"archive/zip"
	"bytes"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newVault(t *testing.T) *vault.Vault {
	t.Helper()
	v, _, err := vault.Create(filepath.Join(t.TempDir(), "vault.db"), "correct horse")
	must(t, err)
	t.Cleanup(func() { v.Close() })
	return v
}

func export(t *testing.T, v *vault.Vault) (*zip.Reader, Report) {
	t.Helper()
	var b bytes.Buffer
	rep, err := Export(t.Context(), v, &b, false, nil)
	must(t, err)
	r, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	must(t, err)
	return r, rep
}

func content(t *testing.T, r *zip.Reader, name string) string {
	t.Helper()
	f, err := r.Open(name)
	must(t, err)
	defer f.Close()
	b, err := io.ReadAll(f)
	must(t, err)
	return string(b)
}

const rich = `{"type":"doc","content":[
{"type":"heading","attrs":{"level":2,"textAlign":"center"},"content":[{"type":"text","text":"Plan <b>"}]},
{"type":"paragraph","content":[{"type":"text","marks":[{"type":"bold"}],"text":"one"},{"type":"text","text":" "},{"type":"text","marks":[{"type":"italic"}],"text":"two"},{"type":"text","marks":[{"type":"size-large"},{"type":"italic"},{"type":"color-red"}],"text":"three"},{"type":"formula","attrs":{"tex":"x^2"}}]},
{"type":"formulaBlock","attrs":{"tex":"a < b"}},
{"type":"embed","attrs":{"href":"https://example.com/film?a=1&b=2","title":"A <film>"}},
{"type":"paragraph"},
{"type":"codeBlock","attrs":{"language":"go"},"content":[{"type":"text","text":"a := 1\nb := 2"}]},
{"type":"taskList","content":[{"type":"taskItem","attrs":{"checked":true},"content":[{"type":"paragraph","content":[{"type":"text","text":"done"}]}]}]},
{"type":"image","attrs":{"src":"selenote-image:PIC","alt":"beach photo.png"}},
{"type":"image","attrs":{"src":"selenote-file:PDF","alt":"bill #1.pdf"}},
{"type":"image","attrs":{"src":"selenote-file:GONE","alt":"gone.zip"}},
{"type":"image","attrs":{"src":"https://example.com/track.png","alt":"far"}}]}`

// TestColorsTravel exports a color of the user's own and brings it into a vault without it, and one that has it.
func TestColorsTravel(t *testing.T) {
	v := newVault(t)
	teal, err := v.AddColor("Teal", "#00897b")
	must(t, err)
	n := v.NewNote()
	n.Title, n.Color, n.Doc = "Plain", "red", `{"type":"doc","content":[{"type":"paragraph"}]}`
	_, err = v.Save(n)
	must(t, err)
	if r, _ := export(t, v); !strings.HasPrefix(content(t, r, "data.json"), `{"selenote":1,`) {
		t.Error("an unused color keeps older versions from reading the notes")
	}
	n = v.NewNote()
	n.Title, n.Color, n.Doc = "Sea", teal.ID, `{"type":"doc","content":[{"type":"paragraph"}]}`
	_, err = v.Save(n)
	must(t, err)
	r, _ := export(t, v)
	if !strings.HasPrefix(content(t, r, "data.json"), `{"selenote":3,`) || !strings.Contains(content(t, r, "Sea.html"), "Color: Teal") {
		t.Errorf("the page is %s", content(t, r, "Sea.html"))
	}
	to := newVault(t)
	for range 2 { // the second finds all of it there
		_, err = Import(t.Context(), to, r, nil)
		must(t, err)
		all := to.Palette()
		if len(all) != 1 || all[0].Name != "Teal" || all[0].Value != "#00897b" || all[0].ID == teal.ID {
			t.Fatalf("the colors are %+v", all)
		}
		if got := to.Notes("Sea"); len(got) != 1 || got[0].Color != all[0].ID {
			t.Fatalf("the note is %+v", got)
		}
	}
	must(t, v.DeleteColor(teal.ID))
	r, _ = export(t, v)
	to = newVault(t)
	_, err = Import(t.Context(), to, r, nil)
	must(t, err)
	if got := to.Notes("Sea"); len(got) != 1 || got[0].Color != "" || len(to.Palette()) != 0 {
		t.Errorf("a deleted color came along: %+v", got)
	}
}

func TestExportAndBack(t *testing.T) {
	v := newVault(t)
	work, err := v.AddNotebook("Work/Life", "", "")
	must(t, err)
	clients, err := v.AddNotebook("Clients", "Who pays", work.ID)
	must(t, err)
	home, err := v.AddNotebook("attachments", "", "")
	must(t, err)
	must(t, v.PinNotebook(clients.ID, true))
	must(t, v.PinTag("tax", true))
	pic, err := v.AddFile([]byte("PNG"))
	must(t, err)
	pdf, err := v.AddFile([]byte("PDF"))
	must(t, err)
	gone := vault.NewID()
	doc := strings.NewReplacer("PIC", pic, "PDF", pdf, "GONE", gone).Replace(rich)
	old := time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC)
	add := func(n vault.Note) {
		n.ID, n.Created, n.Updated = vault.NewID(), old, old.Add(time.Hour)
		if _, err := v.Import(nil, []vault.Note{n}); err != nil {
			t.Fatal(err)
		}
	}
	add(vault.Note{Title: "Bill: <May>", Doc: doc, Text: "Plan", Tags: []string{"tax"}, Color: "blue", Pinned: true, Starred: true, Notebooks: []string{clients.ID, home.ID, "gone"}})
	add(vault.Note{Title: "same", Text: "1"})
	add(vault.Note{Title: "Same", Text: "2"})
	add(vault.Note{Title: "con", Text: "a <script>x</script>"})
	add(vault.Note{Title: "Index", Text: "4"})
	add(vault.Note{Text: "Thrown away", Trashed: old})

	r, rep := export(t, v)
	if rep.Notes != 6 || rep.Notebooks != 3 || rep.Files != 2 || len(rep.Problems) != 1 || !strings.Contains(rep.Problems[0], "gone.zip") {
		t.Fatalf("report %+v", rep)
	}
	var got []string
	seen := map[string]bool{}
	for _, f := range r.File {
		if low := strings.ToLower(f.Name); seen[low] {
			t.Errorf("two files are named %s", f.Name)
		} else {
			seen[low] = true
		}
		got = append(got, f.Name)
	}
	for _, want := range []string{"index.html", "data.json", "attachments/beach photo.png", "attachments/bill #1.pdf", "Work-Life/Clients/Bill- -May-.html", "_con.html", "Trash/Untitled.html"} {
		if !slices.Contains(got, want) {
			t.Errorf("the zip lacks %q: %q", want, got)
		}
	}
	page := content(t, r, "Work-Life/Clients/Bill- -May-.html")
	for _, want := range []string{"<h1>Bill: &lt;May&gt;</h1>", `text-align: center`, "Plan &lt;b&gt;", "<strong>one</strong> <em>two</em><em><span class=\"size-large color-red\">three</span></em><math", "<msup>", `title="x^2"`, `display="block"`, `title="a &lt; b"`, `<a href="https://example.com/film?a=1&amp;b=2">A &lt;film&gt;</a>`, `class="language-go"`, "a := 1\nb := 2", `data-checked="true"`,
		`src="./../../attachments/beach%20photo.png"`, `href="./../../attachments/bill%20%231.pdf"`, "[Missing attachment: gone.zip]", `<a href="https://example.com/track.png">far</a>`, "Work/Life / Clients, attachments", "Tags: tax"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %s:\n%s", want, page)
		}
	}
	if strings.Contains(page, `src="http`) {
		t.Error("the page loads a picture from the web")
	}
	if p := content(t, r, "_con.html"); strings.Contains(p, "<script>") {
		t.Error("a note's text became a script")
	}
	if p := content(t, r, "index.html"); !strings.Contains(p, `href="./Work-Life/Clients/Bill-%20-May-.html"`) || strings.Count(p, "<li>") != 6 {
		t.Errorf("the index is %s", p)
	}

	// Another vault gets every note as it was.
	to := newVault(t)
	if _, err := to.AddNotebook("Work/Life", "", ""); err != nil {
		t.Fatal(err)
	}
	if !Is(r) {
		t.Fatal("the zip is not recognized")
	}
	rep, err = Import(t.Context(), to, r, nil)
	must(t, err)
	if rep.Notes != 6 || rep.Notebooks != 2 || rep.Files != 2 || len(rep.Problems) != 1 {
		t.Fatalf("report %+v", rep)
	}
	byText := map[string]vault.Note{}
	for _, n := range to.Notes("") {
		byText[n.Text] = n
	}
	paths := newShelf(to.Notebooks())
	for _, was := range v.Notes("") {
		n := byText[was.Text]
		if n.Title != was.Title || !n.Created.Equal(was.Created) || !n.Updated.Equal(was.Updated) || !n.Trashed.Equal(was.Trashed) || n.Pinned != was.Pinned || n.Starred != was.Starred || n.Color != was.Color || !slices.Equal(n.Tags, was.Tags) {
			t.Errorf("%q came back as %+v", was.Title, n)
		}
		blank := func(string) string { return "" }
		if vault.MapFiles(n.Doc, blank) != vault.MapFiles(was.Doc, blank) {
			t.Errorf("%q says %s, want %s", was.Title, n.Doc, was.Doc)
		}
	}
	bill := byText["Plan"]
	if got := paths.paths(bill.Notebooks); !slices.Equal(got, []string{"Work/Life / Clients", "attachments"}) {
		t.Errorf("the bill is in %q", got)
	}
	var files []string
	vault.MapFiles(bill.Doc, func(id string) string {
		if b, err := to.File(id); err == nil {
			files = append(files, string(b))
		}
		return id
	})
	if !slices.Equal(files, []string{"PNG", "PDF"}) {
		t.Errorf("the bill's attachments are %q", files)
	}
	pinned := slices.IndexFunc(to.Notebooks(), func(b vault.Notebook) bool { return b.Name == "Clients" && b.Description == "Who pays" && b.Pinned })
	if pinned < 0 || !slices.Equal(to.PinnedTags(), []string{"tax"}) {
		t.Error("the shortcuts or a description are gone")
	}

	// Importing it again adds nothing.
	rep, err = Import(t.Context(), to, r, nil)
	must(t, err)
	if rep.Notes != 0 || rep.Known != 6 || rep.Notebooks != 0 || rep.Files != 0 || len(to.Notes("")) != 6 || len(to.Notebooks()) != 3 {
		t.Errorf("a second import gives %+v", rep)
	}
}

// TestLinkedNotes exports notes that link to each other: the pages do too, and so do the notes that come back, though they have other IDs.
func TestLinkedNotes(t *testing.T) {
	v, to := newVault(t), newVault(t)
	link := func(id string) string {
		return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","marks":[{"type":"link","attrs":{"href":"` + vault.NotePrefix + id + `"}}],"text":"there"}]}]}`
	}
	work, err := v.AddNotebook("Work", "", "")
	must(t, err)
	a, b, c, gone := vault.NewID(), vault.NewID(), vault.NewID(), vault.NewID()
	at := time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC)
	_, err = v.Import(nil, []vault.Note{
		{ID: a, Title: "A", Text: "there", Doc: link(b), Created: at, Notebooks: []string{work.ID}},
		{ID: b, Title: "B b", Text: "there", Doc: link(a), Created: at},
		{ID: c, Title: "C", Text: "there", Doc: link(gone), Created: at}})
	must(t, err)
	r, _ := export(t, v)
	for page, want := range map[string]string{"Work/A.html": `<a href="./../B%20b.html">there</a>`, "B b.html": `<a href="./Work/A.html">there</a>`, "C.html": `<a>there</a>`} {
		if p := content(t, r, page); !strings.Contains(p, want) {
			t.Errorf("%s lacks %s:\n%s", page, want, p)
		}
	}
	// One of them is there already.
	_, err = to.Import(nil, []vault.Note{{ID: vault.NewID(), Title: "B b", Text: "there", Created: at}})
	must(t, err)
	_, err = Import(t.Context(), to, r, nil)
	must(t, err)
	ids := map[string]string{}
	for _, n := range to.Notes("") {
		ids[n.Title] = n.ID
	}
	n, _ := to.Get(ids["A"])
	if len(ids) != 3 || ids["A"] == a || n.Doc != link(ids["B b"]) {
		t.Errorf("the note came back as %+v beside %v", n, ids)
	}
	if n, _ := to.Get(ids["C"]); n.Doc != link(gone) {
		t.Errorf("a link to a lost note became %s", n.Doc)
	}
}

// TestFlags takes the archive, read-only notes and the default notebook through an export.
func TestFlags(t *testing.T) {
	v, to := newVault(t), newVault(t)
	at := time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC)
	_, err := v.Import(nil, []vault.Note{{ID: vault.NewID(), Title: "Old", Text: "a", Created: at, Archived: true, ReadOnly: true, Reminder: vault.Reminder{At: at, Every: "monthly"}, Expires: at.AddDate(100, 0, 0)}, {ID: vault.NewID(), Title: "New", Text: "b", Created: at}})
	must(t, err)
	work, err := v.AddNotebook("Work", "", "")
	must(t, err)
	must(t, v.SetDefaultNotebook(work.ID))
	r, _ := export(t, v)
	if p := content(t, r, "Archive/Old.html"); !strings.Contains(p, "Archived<br>Read-only") {
		t.Errorf("the page does not say so:\n%s", p)
	}
	_, err = Import(t.Context(), to, r, nil)
	must(t, err)
	for _, n := range to.Notes("") {
		if old := n.Title == "Old"; n.Archived != old || n.ReadOnly != old || (n.Reminder.Every == "monthly" && n.Reminder.At.Equal(at)) != old || n.Expires.Equal(at.AddDate(100, 0, 0)) != old {
			t.Errorf("a note came back as %+v", n)
		}
	}
	if b := to.Notebooks(); len(b) != 1 || to.DefaultNotebook() != b[0].ID {
		t.Errorf("the default is %q of %+v", to.DefaultNotebook(), b)
	}
}

func TestExportEmpty(t *testing.T) {
	r, rep := export(t, newVault(t))
	if rep.Notes != 0 || !Is(r) {
		t.Fatalf("report %+v", rep)
	}
	if _, err := Import(t.Context(), newVault(t), r, nil); err != nil {
		t.Fatal(err)
	}
}

func TestSafeNames(t *testing.T) {
	for in, want := range map[string]string{"": "_", "..": "_", "a/b\\c": "a-b-c", "NUL.txt": "_NUL.txt", "com1": "_com1", "comb": "comb", " end. ": "end", "tab\there": "tab-here", strings.Repeat("é", 100): strings.Repeat("é", 80)} {
		if got := safe(in); got != want {
			t.Errorf("safe(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestUnreadableNote exports and imports a note whose document no editor takes: its words stay, and the others are not held back.
func TestUnreadableNote(t *testing.T) {
	v, to := newVault(t), newVault(t)
	_, err := v.Import(nil, []vault.Note{{ID: vault.NewID(), Title: "Odd", Text: "first\n\nlast", Doc: `{"type":"doc","content":[{"type":"hologram"}]}`}, {ID: vault.NewID(), Title: "Fine", Text: "x"}})
	must(t, err)
	r, _ := export(t, v)
	if p := content(t, r, "Odd.html"); !strings.Contains(p, "<p>last</p>") {
		t.Errorf("the page says %s", p)
	}
	rep, err := Import(t.Context(), to, r, nil)
	must(t, err)
	if rep.Notes != 2 || len(rep.Problems) != 1 || len(to.Notes("last")) != 1 || !strings.Contains(to.Notes("last")[0].Doc, `"text":"last"`) {
		t.Fatalf("report %+v", rep)
	}
}
