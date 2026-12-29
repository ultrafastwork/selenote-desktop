package vault

import (
	"slices"
	"testing"
	"time"
)

func linkTo(id string) string {
	return `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","marks":[{"type":"link","attrs":{"href":"` + NotePrefix + id + `"}}],"text":"there"}]}]}`
}

func TestLinksTo(t *testing.T) {
	t.Parallel()
	v, _, _ := newVault(t)
	add := func(title, doc string) Note {
		t.Helper()
		n := v.NewNote()
		n.Title, n.Doc = title, doc
		n, err := v.Save(n)
		must(t, err)
		return n
	}
	to := add("To", "")
	first := add("First", linkTo(to.ID))
	trashed := add("Trashed", linkTo(to.ID))
	trashed.Trashed = time.Now()
	_, err := v.Save(trashed)
	must(t, err)
	gone := add("Gone", linkTo(to.ID))
	must(t, v.Delete(gone.ID))
	add("Words", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"\"href\":\"`+NotePrefix+to.ID+`\""}]}]}`)
	to.Doc = linkTo(to.ID)
	_, err = v.Save(to)
	must(t, err)
	names := func() (out []string) {
		for _, n := range v.LinksTo(to.ID) {
			out = append(out, n.Title)
		}
		return out
	}
	if got := names(); !slices.Equal(got, []string{"First"}) {
		t.Errorf("linked from %q", got)
	}
	first.Doc = ""
	_, err = v.Save(first)
	must(t, err)
	if got := names(); got != nil {
		t.Errorf("without the link, linked from %q", got)
	}
}

func TestMapNotes(t *testing.T) {
	a, b := NewID(), NewID()
	if got := MapNotes(linkTo(a), func(id string) string {
		if id != a {
			t.Errorf("the link names %q", id)
		}
		return b
	}); got != linkTo(b) {
		t.Errorf("mapped to %s", got)
	}
	if id, ok := LinkedNote(NotePrefix + a); !ok || id != a {
		t.Errorf("read as %q, %v", id, ok)
	}
	for _, href := range []string{"https://example.com", NotePrefix, NotePrefix + "xyz", NotePrefix + a + "0", "x" + NotePrefix + a} {
		if _, ok := LinkedNote(href); ok {
			t.Errorf("%q is taken for a note", href)
		}
	}
}
