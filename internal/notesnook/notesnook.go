// Package notesnook brings the notes of a Notesnook export into a vault. An export is a zip of notes as HTML, Markdown or text, in folders for their notebooks, with an attachments folder.
package notesnook

import (
	"archive/zip"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base/richeditor"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// ErrNotExport says that a zip has no notes in it.
var ErrNotExport = errors.New("notesnook: no notes in this file")

const maxNote = 16 << 20

// Report is what became of an export.
type Report struct {
	Notes, Notebooks, Files int
	// Known is how many notes the vault already had from an earlier import.
	Known int
	// Problems name what did not come over whole.
	Problems []string
}

type meta struct {
	title            string
	created, updated time.Time
	pinned, starred  bool
	color            string
	tags             []string
}

type importer struct {
	v       *vault.Vault
	schema  *richeditor.Schema
	entries map[string]*zip.File // by path
	stored  map[string]*zip.File // the attachments folder's, by name
	added   map[string]string    // the vault's ID of an entry it has
	linked  map[string]string    // the ID a link gives a note until all are read, by the note's path
	report  Report
}

var (
	noteName   = regexp.MustCompile(`(?i)\.(html|md|txt)$`)
	attachment = regexp.MustCompile(`^attachments[^/]*/[0-9a-zA-Z]{8,}-[^/]*$`)
)

// Import reads the zip r into v. progress, which may be nil, hears how many of the notes are read.
func Import(ctx context.Context, v *vault.Vault, r *zip.Reader, progress func(done, all int)) (Report, error) {
	schema, err := notedoc.Schema()
	if err != nil {
		return Report{}, err
	}
	im := &importer{v: v, schema: schema, entries: map[string]*zip.File{}, stored: map[string]*zip.File{}, added: map[string]string{}, linked: map[string]string{}}
	var files []*zip.File
	for _, f := range r.File {
		name := path.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		if f.FileInfo().IsDir() {
			continue
		}
		im.entries[name] = f
		switch {
		case attachment.MatchString(name):
			im.stored[path.Base(name)] = f
		case noteName.MatchString(name):
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return Report{}, ErrNotExport
	}

	type key struct {
		title, text string
		created     int64
	}
	keyOf := func(n vault.Note) key { return key{n.Title, n.Text, n.Created.Unix()} }
	known := map[key]string{} // the notes here, by ID
	for _, n := range v.Notes("") {
		known[keyOf(n)] = n.ID
	}
	// Notesnook writes a note once for each notebook it is in.
	at := map[key]int{}
	var notes []vault.Note
	became := map[string]string{} // the vault's ID of a note, by its path
	books := newShelf(v.Notebooks())
	for i, f := range files {
		if err := ctx.Err(); err != nil {
			return im.report, err
		}
		if progress != nil {
			progress(i, len(files))
		}
		name := path.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		n, err := im.note(f, name)
		if err != nil {
			im.problem("%s: %v", name, err)
			continue
		}
		dir := path.Dir(name)
		if dir == "_archive" {
			n.Archived, dir = true, "."
		}
		k := keyOf(n)
		if known[k] != "" {
			became[name] = known[k]
			im.report.Known++
			continue
		}
		var in string
		if dir != "." {
			in = books.find(dir)
		}
		if have, ok := at[k]; ok && in != "" && !slices.Contains(notes[have].Notebooks, in) {
			became[name] = notes[have].ID
			notes[have].Notebooks = append(notes[have].Notebooks, in)
			continue
		}
		if in != "" {
			n.Notebooks = []string{in}
		}
		became[name] = n.ID
		at[k] = len(notes)
		notes = append(notes, n)
	}
	final := map[string]string{}
	for name, id := range im.linked {
		final[id] = became[name]
	}
	for i := range notes {
		notes[i].Doc = vault.MapNotes(notes[i].Doc, func(id string) string { return cmp.Or(final[id], id) })
	}
	tooLarge, err := v.Import(books.added, notes)
	if err != nil {
		return im.report, err
	}
	for _, title := range tooLarge {
		im.problem("%s: too large to import", title)
	}
	im.report.Notes, im.report.Notebooks, im.report.Files = len(notes)-len(tooLarge), len(books.added), len(im.added)
	return im.report, nil
}

// Say writes what people read in the language of the app, which replaces it.
var Say = fmt.Sprintf

func (im *importer) problem(format string, args ...any) {
	im.report.Problems = append(im.report.Problems, Say(format, args...))
}

// shelf finds notebooks by their path, making those that are missing.
type shelf struct {
	ids   map[string]string // by parent ID, a slash and name
	added []vault.Notebook
}

func newShelf(have []vault.Notebook) *shelf {
	s := &shelf{ids: map[string]string{}}
	for _, b := range have {
		s.ids[b.Parent+"/"+b.Name] = b.ID
	}
	return s
}

func (s *shelf) find(dir string) string {
	parent := ""
	for name := range strings.SplitSeq(dir, "/") {
		id, ok := s.ids[parent+"/"+name]
		if !ok {
			id = vault.NewID()
			s.ids[parent+"/"+name] = id
			s.added = append(s.added, vault.Notebook{ID: id, Name: name, Parent: parent})
		}
		parent = id
	}
	return parent
}

func read(f *zip.File, limit int64) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = errors.New("too large to import")
	}
	return b, err
}

func (im *importer) note(f *zip.File, name string) (vault.Note, error) {
	raw, err := read(f, maxNote)
	if err != nil {
		return vault.Note{}, err
	}
	source := strings.TrimPrefix(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\ufeff")
	stem := strings.TrimSuffix(path.Base(name), path.Ext(name))
	p := &page{im: im, name: name}
	var m meta
	var doc *richeditor.Node
	switch strings.ToLower(path.Ext(name)) {
	case ".html":
		m, doc, err = p.html(source)
	case ".md":
		m, doc, err = p.markdown(source)
	default:
		title, text, _ := strings.Cut(source, "\n")
		m.title = title
		doc = im.plain(strings.TrimSpace(text))
	}
	if err != nil {
		return vault.Note{}, err
	}
	if err := im.check(doc); err != nil {
		// The words matter more than their look, and the attachments must not be lost with it.
		im.problem("%s: imported as plain text", name)
		doc = im.plain(richeditor.PlainText(doc))
		for _, a := range p.files {
			doc = im.schema.TopNode.Create(nil, richeditor.FragmentFrom(append(slices.Clone(doc.Content.Content), im.schema.Nodes["image"].Create(a, nil, nil))...), nil)
		}
	}
	n := im.v.NewNote()
	modified := f.Modified
	if modified.IsZero() || modified.Year() < 1990 {
		modified = n.Created
	}
	n.Title = cmp.Or(strings.TrimSpace(m.title), stem)
	n.Doc, n.Text = richeditor.DocJSONString(doc), richeditor.PlainText(doc)
	n.Created, n.Updated = m.created, m.updated
	if n.Updated.IsZero() {
		n.Updated = modified
	}
	if n.Created.IsZero() {
		n.Created = n.Updated
	}
	n.Created, n.Updated = n.Created.UTC(), n.Updated.UTC()
	n.Pinned, n.Starred = m.pinned, m.starred
	for _, t := range m.tags {
		n.Tags = addTag(n.Tags, t)
	}
	if color := strings.ToLower(strings.TrimSpace(m.color)); slices.Contains(vault.Colors, color) {
		n.Color = color
	} else if color == "grey" {
		n.Color = "gray"
	} else {
		n.Tags = addTag(n.Tags, color) // one the user made: its name is worth keeping
	}
	return n, nil
}

func addTag(tags []string, tag string) []string {
	tag = strings.ToLower(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(tag), "#")))
	if tag == "" || slices.Contains(tags, tag) {
		return tags
	}
	return append(tags, tag)
}

// check makes sure that the editor will take doc.
func (im *importer) check(doc *richeditor.Node) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("notesnook: %v", r)
		}
	}()
	if doc == nil {
		return errors.New("notesnook: no document")
	}
	_, err = richeditor.DocFromJSONString(im.schema, richeditor.DocJSONString(doc))
	return err
}

func (im *importer) plain(text string) *richeditor.Node {
	var blocks []*richeditor.Node
	for line := range strings.SplitSeq(text, "\n") {
		var kids []*richeditor.Node
		if line = strings.TrimRight(line, " \t"); line != "" {
			kids = append(kids, im.schema.Text(line))
		}
		blocks = append(blocks, im.schema.Nodes["paragraph"].Create(nil, richeditor.FragmentFrom(kids...), nil))
	}
	return im.schema.TopNode.Create(nil, richeditor.FragmentFrom(blocks...), nil)
}

// file puts what href names into the vault, once, and returns its ID and name. ok is false when the export has no such file.
func (im *importer) file(note, href string) (id, name string, ok bool) {
	href = strings.TrimSpace(href)
	var f *zip.File
	for _, h := range []string{href, unescape(href)} {
		if h == "" || strings.HasPrefix(h, "#") || strings.Contains(h, "://") {
			continue
		}
		// The links of notes in notebooks point beside the note, not at the folder the attachments are in: their names find them, which begin with a hash.
		if f = im.stored[path.Base(h)]; f == nil {
			f = im.entries[path.Join(path.Dir(note), h)]
		}
		if f != nil {
			break
		}
	}
	if f == nil || noteName.MatchString(f.Name) && im.stored[path.Base(f.Name)] != f {
		return "", "", false
	}
	name = path.Base(f.Name)
	if im.stored[name] == f {
		_, name, _ = strings.Cut(name, "-")
	}
	if id, ok := im.added[f.Name]; ok {
		return id, name, id != ""
	}
	data, err := read(f, vault.MaxFile)
	if err == nil {
		id, err = im.v.AddFile(data)
	}
	if err != nil {
		im.problem("%s: %v", name, err)
		return "", name, false
	}
	im.added[f.Name] = id
	return id, name, true
}

// linkedNote is the address of the note that href names from another, or "" when the export has no such note. All links to one note get the same.
func (im *importer) linkedNote(note, href string) string {
	href, _, _ = strings.Cut(strings.TrimSpace(href), "#")
	for _, h := range []string{href, unescape(href)} {
		if h == "" || strings.Contains(h, ":") || !noteName.MatchString(h) {
			continue
		}
		// As with attachments, the link of a note in a notebook may be written as if from the top.
		for _, name := range []string{path.Join(path.Dir(note), h), path.Join(".", h)} {
			if f := im.entries[name]; f == nil || attachment.MatchString(name) {
				continue
			}
			if im.linked[name] == "" {
				im.linked[name] = vault.NewID()
			}
			return vault.NotePrefix + im.linked[name]
		}
	}
	return ""
}

func unescape(s string) string {
	if u, err := url.PathUnescape(s); err == nil {
		return u
	}
	return s
}

// date reads how Notesnook writes a time, in the time zone of the computer.
func date(s string) time.Time {
	t, err := time.ParseInLocation("02-01-2006 03:04 PM", strings.TrimSpace(s), time.Local)
	if err != nil {
		return time.Time{}
	}
	return t
}

func tags(s string) []string {
	var out []string
	for t := range strings.SplitSeq(s, ",") {
		out = addTag(out, t)
	}
	return out
}

// set takes a setting of a note by its name, which HTML and Markdown write with other dashes.
func (m *meta) set(name, value string) {
	switch strings.ReplaceAll(strings.ToLower(name), "_", "-") {
	case "title":
		m.title = value
	case "created-at":
		m.created = date(value)
	case "updated-at":
		m.updated = date(value)
	case "pinned":
		m.pinned = value == "true"
	case "favorite":
		m.starred = value == "true"
	case "color":
		m.color = value
	case "tags":
		m.tags = tags(value)
	}
}

// frontmatter splits the settings from the start of a Markdown note.
func frontmatter(source string) (m meta, body string) {
	rest, ok := strings.CutPrefix(source, "---\n")
	if !ok {
		return m, source
	}
	head, body, ok := strings.Cut(rest, "\n---\n")
	if !ok || !strings.Contains(head, "created_at:") {
		return m, source // a line across the page, not settings
	}
	for line := range strings.SplitSeq(head, "\n") {
		name, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		var s string
		if json.Unmarshal([]byte(value), &s) == nil {
			value = s
		}
		m.set(strings.TrimSpace(name), value)
	}
	return m, body
}
