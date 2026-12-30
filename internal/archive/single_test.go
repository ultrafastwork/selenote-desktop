package archive

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// alone makes a vault with a note that has all a note can hold, among others that must not come along.
func alone(t *testing.T) (*vault.Vault, vault.Note) {
	t.Helper()
	v := newVault(t)
	work, err := v.AddNotebook("Work", "Secret plans", "")
	must(t, err)
	clients, err := v.AddNotebook("Clients", "", work.ID)
	must(t, err)
	_, err = v.AddNotebook("Diary", "", "")
	must(t, err)
	must(t, v.PinTag("health", true))
	_, err = v.AddColor("Private color", "#112233")
	must(t, err)
	other := v.NewNote()
	other.Title, other.Text, other.Doc, other.Tags = "Diary entry", "hush", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"hush"}]}]}`, []string{"health"}
	other, err = v.Save(other)
	must(t, err)
	pic, err := v.AddFile([]byte("\x89PNG\r\n\x1a\nrest"))
	must(t, err)
	pdf, err := v.AddFile([]byte("%PDF-1.7"))
	must(t, err)
	n := v.NewNote()
	n.Title, n.Text, n.Tags, n.Notebooks = "Bill: <May>", "Plan", []string{"tax"}, []string{clients.ID}
	n.Doc = strings.NewReplacer("PIC", pic, "PDF", pdf, "GONE", vault.NewID(), `{"type":"paragraph"},`,
		`{"type":"paragraph","content":[{"type":"text","marks":[{"type":"link","attrs":{"href":"`+vault.NotePrefix+other.ID+`"}}],"text":"see there"},{"type":"text","text":" 5 * 3"}]},
		{"type":"details","attrs":{"open":false},"content":[{"type":"detailsSummary","content":[{"type":"text","text":"More"}]},{"type":"detailsContent","content":[{"type":"paragraph","content":[{"type":"text","text":"folded away"}]}]}]},`).Replace(rich)
	n, err = v.Save(n)
	must(t, err)
	return v, n
}

func has(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("lacks %s:\n%s", want, text)
		}
	}
}

func lacks(t *testing.T, text string, not ...string) {
	t.Helper()
	for _, no := range not {
		if strings.Contains(text, no) {
			t.Errorf("has %s:\n%s", no, text)
		}
	}
}

func TestPage(t *testing.T) {
	v, n := alone(t)
	b, problems, err := Page(v, n, "Bill", false)
	must(t, err)
	page := string(b)
	has(t, page, "default-src 'none'; img-src data:", "<title>Bill</title>", "<h1>Bill: &lt;May&gt;</h1>", `src="data:image/png;base64,iVBORw0KGgpyZXN0"`, "[Attachment: bill #1.pdf]", "[Missing attachment: gone.zip]", "<a>see there</a>", "<math", `<a href="https://example.com/track.png">far</a>`, "prefers-color-scheme: dark")
	lacks(t, page, "selenote-", "Work", "tax", "Created", `src="http`, "<script", "hush", "@page")
	if len(problems) != 1 || !strings.Contains(problems[0], "gone.zip") {
		t.Errorf("the problems are %q", problems)
	}
	b, _, err = Page(v, n, "Bill", true)
	must(t, err)
	has(t, string(b), "@page", "<details open>", "folded away")
	lacks(t, string(b), "prefers-color-scheme", "color-scheme: light dark", "<details>")

	b, _, err = Page(v, vault.Note{Text: "from a later version <b>", Doc: `{"type":"doc","content":[{"type":"hologram"}]}`}, "", false)
	must(t, err)
	has(t, string(b), "<title>Untitled</title>", "from a later version &lt;b&gt;")
	lacks(t, string(b), "<h1>")
}

func TestMarkdown(t *testing.T) {
	_, n := alone(t)
	text, err := Markdown(n)
	must(t, err)
	has(t, text, "# Bill: <May>\n\n## Plan", "**one**", "$x^2$", "$$a < b$$", "](https://example.com/film?a=1&b=2)", "```go\na := 1\nb := 2\n```", "- [x] done", "see there 5 ", "Attachment: beach photo.png", "Attachment: bill #1.pdf", "[far](https://example.com/track.png)", "folded away")
	lacks(t, text, "selenote-", "![", "\ue110", "\ue111", "color-red")
	text, err = Markdown(vault.Note{Text: "later", Doc: `{"type":"doc","content":[{"type":"hologram"}]}`})
	must(t, err)
	if text != "later\n" {
		t.Errorf("a note of a later version became %q", text)
	}
}

// TestExportNote takes one note to another vault, and nothing else.
func TestExportNote(t *testing.T) {
	v, n := alone(t)
	var b bytes.Buffer
	rep, err := ExportNote(t.Context(), v, n, &b)
	must(t, err)
	if rep.Notes != 1 || rep.Notebooks != 2 || rep.Files != 2 || len(rep.Problems) != 1 {
		t.Errorf("report %+v", rep)
	}
	r, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	must(t, err)
	for _, f := range r.File {
		lacks(t, f.Name, "Diary")
		lacks(t, content(t, r, f.Name), "Diary", "hush", "health", "Secret plans", "Private color")
	}
	to := newVault(t)
	_, err = Import(t.Context(), to, r, nil)
	must(t, err)
	all := to.Notes("")
	blank := func(string) string { return "" }
	if len(all) != 1 || all[0].Title != n.Title || vault.MapNotes(vault.MapFiles(all[0].Doc, blank), blank) != vault.MapNotes(vault.MapFiles(n.Doc, blank), blank) || len(all[0].Tags) != 1 {
		t.Fatalf("the note came back as %+v", all)
	}
	if got := newShelf(to.Notebooks()).paths(all[0].Notebooks); len(got) != 1 || got[0] != "Work / Clients" {
		t.Errorf("it is in %q", got)
	}
}
