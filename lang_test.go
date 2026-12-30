//go:build !js

package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// texts are all that the app says, by where it does.
func texts(t *testing.T) map[string]string {
	out := map[string]string{"Plain text": "notedoc", "word": "plural"}
	for _, name := range slices.Concat(vault.Colors, notedoc.Styles[notedoc.Ink]) {
		out[strings.ToUpper(name[:1])+name[1:]] = "colors"
	}
	var files []string
	for _, dir := range []string{".", "internal/archive", "internal/notesnook"} {
		found, err := filepath.Glob(dir + "/*.go")
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	constants := map[string]string{}
	text := func(e ast.Expr) (string, bool) {
		switch e := e.(type) {
		case *ast.BasicLit:
			s, err := strconv.Unquote(e.Value)
			return s, err == nil && e.Kind == token.STRING
		case *ast.Ident:
			s, ok := constants[e.Name]
			return s, ok
		}
		return "", false
	}
	var parsed []*ast.File
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, f)
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, spec := range g.Specs {
				if v := spec.(*ast.ValueSpec); len(v.Values) == 1 {
					if s, ok := text(v.Values[0]); ok {
						constants[v.Names[0].Name] = s
					}
				}
			}
		}
	}
	// What is given a group's name says it later.
	for _, group := range []string{quickOpen, quickTitles, quickActions, quickPlaces, quickTexts} {
		out[group] = "quick.go"
	}
	for _, f := range parsed {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name, at := "", 0
			switch f := call.Fun.(type) {
			case *ast.Ident:
				name = f.Name
			case *ast.SelectorExpr:
				name = f.Sel.Name
			}
			switch name {
			case "say", "sayf", "later", "problem", "Say":
			case "plural":
				at = 1
			case "sayAs":
				meaning, _ := text(call.Args[0])
				word, _ := text(call.Args[1])
				out[meaning+"|"+word] = fset.Position(call.Pos()).String()
				return true
			default:
				return true
			}
			if s, ok := text(call.Args[at]); ok {
				out[s] = fset.Position(call.Pos()).String()
			}
			return true
		})
	}
	return out
}

var place = regexp.MustCompile(`%(\[\d\])?[a-z.0-9]*[a-z]`)

// TestLanguage wants every text of the app in Indonesian, with the same values in it, and none that is not used.
func TestLanguage(t *testing.T) {
	var in map[string]string
	if err := json.Unmarshal(indonesian, &in); err != nil {
		t.Fatal(err)
	}
	all := texts(t)
	if len(all) < 500 {
		t.Fatalf("only %d texts are found", len(all))
	}
	var missing []string
	for _, s := range slices.Sorted(maps.Keys(all)) {
		if in[s] == "" {
			missing = append(missing, s)
			t.Errorf("%s: no Indonesian for %q", all[s], s)
			continue
		}
		if strings.Contains(s, "%") {
			a, b := place.FindAllString(s, -1), place.FindAllString(regexp.MustCompile(`\[\d\]`).ReplaceAllString(in[s], ""), -1)
			slices.Sort(a)
			slices.Sort(b)
			if !slices.Equal(a, b) {
				t.Errorf("%q has other values in %q", s, in[s])
			}
		}
		if strings.HasSuffix(s, "…") != strings.HasSuffix(in[s], "…") || strings.HasSuffix(s, ".") != strings.HasSuffix(in[s], ".") {
			t.Errorf("%q ends in another way than %q", in[s], s)
		}
	}
	for s := range in {
		if all[s] == "" {
			t.Errorf("%q is translated and nowhere used", s)
		}
	}
	if to := os.Getenv("SELENOTE_MISSING"); to != "" {
		text, _ := json.MarshalIndent(missing, "", " ")
		os.WriteFile(to, text, 0o600)
	}
}

func TestDated(t *testing.T) {
	defer useLanguage("en")
	at := time.Date(2026, time.May, 7, 15, 4, 0, 0, time.UTC)
	for _, c := range []struct{ tag, layout, want string }{
		{"en", "2 January 2006 15:04", "7 May 2026 15:04"},
		{"id", "2 January 2006 15:04", "7 Mei 2026 15:04"},
		{"id", "Jan 2, 2006", "Mei 7, 2026"},
		{"id", "02/01/2006", "07/05/2026"},
	} {
		useLanguage(c.tag)
		if got := dated(at, c.layout); got != c.want {
			t.Errorf("%s, %s: %q, not %q", c.tag, c.layout, got, c.want)
		}
	}
	if got := dated(at.AddDate(0, 3, 0), "2 Jan"); got != "7 Agu" {
		t.Errorf("August is %q", got)
	}
}

// TestSwitchLanguage changes the language around a note that is not saved yet, and keeps the note.
func TestSwitchLanguage(t *testing.T) {
	defer useLanguage("en")
	var s *state
	app, path := openVaultState(t, &s, func(v *vault.Vault) {
		n := v.NewNote()
		n.Title, n.Text, n.Doc = "Settings", "the text", paragraph("the text")
		save(t, v, n)
	})
	app.Press("text:Settings")
	app.WaitFor("id:editor", patience)
	app.Post(func() {
		e := s.draft.session
		e.Dispatch(e.State().Tr().InsertText("New: ", 1, 1))
	})
	app.WaitUntil(patience, func() bool { return s.draft.dirty })
	openPage(app, pageAppearance)
	choosePref(app, "language", "2")
	for _, want := range []string{"Penyesuaian", "Tampilan", "Bahasa"} {
		if !hasText(app, want) {
			t.Errorf("%q is not on the screen", want)
		}
	}
	if got := s.status.GetUntracked(); got != "Hanya di perangkat ini" {
		t.Errorf("the status is %q", got)
	}
	closeSettings(app)
	if s.draft.dirty || s.draft.session.Text() != "New: the text" {
		t.Errorf("the note says %q, unsaved %v", s.draft.session.Text(), s.draft.dirty)
	}
	if !hasText(app, "Settings") {
		t.Error("the title of the note changed")
	}
	if m := s.menu(); m[0].Label == "File" && m[1].Label == "Edit" && m[2].Label == "View" {
		t.Error("the menus are in English")
	}
	openPage(app, pageAppearance)
	choosePref(app, "language", "1")
	if !hasText(app, "Appearance") {
		t.Error("the app does not go back to English")
	}
	closeSettings(app)
	v := reopen(t, app, path)
	defer v.Close()
	if all := v.Notes(""); len(all) != 1 || all[0].Title != "Settings" || all[0].Text != "New: the text" {
		t.Errorf("the vault has %+v", all)
	}
}

func TestTongue(t *testing.T) {
	for _, c := range []struct{ chosen, windows, want string }{{"", "en-US", "en"}, {"", "id-ID", "id"}, {"en", "id-ID", "en"}, {"id", "en-US", "id"}, {"", "nl-NL", "en"}} {
		if got := (prefs{Language: c.chosen}).tongue(c.windows); got != c.want {
			t.Errorf("%q on %s makes %s", c.chosen, c.windows, got)
		}
	}
}
