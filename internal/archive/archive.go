// Package archive writes a vault's notes to a zip that is not encrypted, and reads them back. The zip has a web page for each note, for reading without Selenote, and data.json, from which Import restores every note as it was.
package archive

import (
	"archive/zip"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base/richeditor"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// ErrNewer says that a later version of Selenote wrote an archive.
var ErrNewer = errors.New("archive: made by a newer version")

const (
	dataName = "data.json"
	version  = 4
	// An archive says the first version that can read all of its notes. Selenote up to 0.2.1 reads only firstVersion, and would take notes with later marks or nodes as plain text. Up to 0.3.1 it does not know colors of the user's own, and would drop them. Up to 0.7.0 it knows no locks, and would bring in a locked note empty.
	firstVersion = 1
	markVersion  = 2
	colorVersion = 3
	lockVersion  = 4
	maxData      = 1 << 30
	maxName      = 80 // characters, so that paths stay short enough for Windows
)

// data is data.json.
type data struct {
	Selenote  int        `json:"selenote"` // the version of this format
	Notebooks []notebook `json:"notebooks,omitempty"`
	Tags      []string   `json:"tag_shortcuts,omitempty"`
	Colors    []color    `json:"colors,omitempty"`
	Notes     []note     `json:"notes"`
	// Locks are those of the locked notes, which open with the same password as they did.
	Locks []vault.LockItem `json:"locks,omitempty"`
	// Files are the attachments' names in the zip, by ID.
	Files map[string]string `json:"files,omitempty"`
}

type notebook struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Parent      string    `json:"parent,omitempty"`
	Shortcut    bool      `json:"shortcut,omitempty"`
	Default     bool      `json:"default,omitempty"`
	Updated     time.Time `json:"updated,omitzero"`
}

// color is one the user made, which notes name by its ID.
type color struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

type note struct {
	ID   string `json:"id"`
	Page string `json:"page"` // the note's name in the zip
	vault.Note
	Archived bool           `json:"archived,omitempty"`
	ReadOnly bool           `json:"read_only,omitempty"`
	Reminder vault.Reminder `json:"reminder,omitzero"`
	Expires  time.Time      `json:"expires,omitzero"`
}

// Report is what became of an export or an import.
type Report struct {
	Notes, Notebooks, Files int
	// Known is how many notes the vault already had.
	Known int
	// Problems name what is not whole.
	Problems []string
}

// Say and Dated write what people read in the language of the app, which replaces them.
var (
	Say   = fmt.Sprintf
	Dated = func(at time.Time, layout string) string { return at.Format(layout) }
)

func (r *Report) problem(format string, args ...any) {
	r.Problems = append(r.Problems, Say(format, args...))
}

// names gives out names that differ, whatever the case: Windows takes "a" and "A" for one.
type names map[string]bool

func (u names) pick(dir, name, ext string) string {
	name = safe(name)
	for i := 1; ; i++ {
		try := name + ext
		if i > 1 {
			try = name + " (" + strconv.Itoa(i) + ")" + ext
		}
		if p := path.Join(dir, try); !u[strings.ToLower(p)] {
			u[strings.ToLower(p)] = true
			return p
		}
	}
}

// safe makes a title a name that Windows takes too.
func safe(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '-'
		}
		return r
	}, strings.ToValidUTF8(name, "-"))
	if r := []rune(name); len(r) > maxName {
		name = string(r[:maxName])
	}
	name = strings.Trim(name, ". ")
	stem, _, _ := strings.Cut(strings.ToUpper(name), ".")
	stem = strings.TrimSpace(stem)
	reserved := slices.Contains([]string{"CON", "PRN", "AUX", "NUL"}, stem) ||
		len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '0' && stem[3] <= '9'
	if reserved || name == "" {
		return "_" + name
	}
	return name
}

// Export writes all notes of v to w, those in the trash too. Old versions stay behind. Locked notes stay locked, but for those under the open locks that readable names, which are written as they read: that another lock is open too must not show its notes. progress, which may be nil, hears how many notes are written.
func Export(ctx context.Context, v *vault.Vault, w io.Writer, readable []string, progress func(done, all int)) (Report, error) {
	all := v.Notes("")
	for i, n := range all {
		if n.Locked == "" || !slices.Contains(readable, n.Locked) {
			continue
		}
		open, err := v.Reveal(n)
		if err != nil { // also if it closed meanwhile: the user would take the file for whole
			return Report{}, err
		}
		all[i] = open
	}
	return writeNotes(ctx, v, all, false, w, progress)
}

// ExportNote writes one note as Export does, as it is given: one from Reveal can be read by anyone. It may be for somebody else, so nothing is in it about the rest of the vault but the names of the note's notebooks.
func ExportNote(ctx context.Context, v *vault.Vault, n vault.Note, w io.Writer) (Report, error) {
	return writeNotes(ctx, v, []vault.Note{n}, true, w, nil)
}

func writeNotes(ctx context.Context, v *vault.Vault, all []vault.Note, alone bool, w io.Writer, progress func(done, all int)) (Report, error) {
	var rep Report
	schema, err := notedoc.Schema()
	if err != nil {
		return rep, err
	}
	z := zip.NewWriter(w)
	now := time.Now()
	create := func(name string, at time.Time, method uint16) (io.Writer, error) {
		return z.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: at})
	}
	taken := names{"index.html": true, dataName: true, "attachments": true}
	out := data{Selenote: firstVersion, Files: map[string]string{}, Notes: []note{}}
	books := newShelf(v.Notebooks())
	if alone {
		seen := map[string]bool{}
		for _, id := range all[0].Notebooks {
			for _, b := range books.up(id) {
				if !seen[b.ID] {
					seen[b.ID] = true
					out.Notebooks = append(out.Notebooks, notebook{ID: b.ID, Name: b.Name, Parent: b.Parent, Updated: b.Updated})
				}
			}
		}
	} else {
		out.Tags = v.PinnedTags()
		usual := v.DefaultNotebook()
		for _, b := range books.all {
			out.Notebooks = append(out.Notebooks, notebook{b.ID, b.Name, b.Description, b.Parent, b.Pinned, b.ID == usual, b.Updated})
		}
	}
	rep.Notebooks = len(out.Notebooks)
	colorNames := map[string]string{}
	for _, c := range v.Palette() {
		if alone && c.ID != all[0].Color {
			continue
		}
		out.Colors = append(out.Colors, color{c.ID, c.Name, c.Value})
		colorNames[c.ID] = c.Name
	}
	for _, c := range vault.Colors {
		colorNames[c] = c
	}

	// file writes an attachment the first time a note names it.
	missing := map[string]bool{}
	file := func(id, name string, sealed bool) (string, error) {
		if p, ok := out.Files[id]; ok || missing[id] {
			return p, nil
		}
		read := v.File
		if sealed {
			read = v.RawFile
		}
		content, err := read(id)
		if errors.Is(err, vault.ErrLockClosed) { // copied out of a locked note on another device
			content, err = v.RawFile(id)
		}
		if errors.Is(err, vault.ErrNoFile) {
			missing[id] = true
			rep.problem("The attachment %q is not on this device yet.", name)
			return "", nil
		}
		if err != nil {
			return "", err
		}
		ext := path.Ext(safe(name))
		if len(ext) > 12 {
			ext = ""
		}
		p := taken.pick("attachments", strings.TrimSuffix(safe(name), ext), ext)
		f, err := create(p, now, zip.Store) // most are compressed already
		if err == nil {
			_, err = f.Write(content)
		}
		out.Files[id] = p
		rep.Files++
		return p, err
	}

	// Every page has its name before the first is written, so that links between notes find theirs.
	pageOf := make(map[string]string, len(all))
	for _, n := range all {
		dir := ""
		switch {
		case !n.Trashed.IsZero():
			dir = books.special(taken, "Trash")
		case n.Archived:
			dir = books.special(taken, "Archive")
		default:
			for _, id := range n.Notebooks {
				if dir = books.dir(taken, id); dir != "" {
					break
				}
			}
		}
		pageOf[n.ID] = taken.pick(dir, cmp.Or(strings.TrimSpace(n.Title), "Untitled"), ".html")
	}
	for i, n := range all {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		if progress != nil {
			progress(i, len(all))
		}
		page := pageOf[n.ID]
		_, _, sealed := vault.Sealed(n.Doc)
		if sealed {
			out.Selenote = lockVersion
			vault.MapFiles(n.Doc, func(id string) string {
				_, fileErr := file(id, Say("Locked attachment"), true)
				err = cmp.Or(err, fileErr)
				return id
			})
			if err != nil {
				return rep, err
			}
		}
		body, later, err := render(schema, n, page, func(id, name string) (string, error) {
			p, err := file(id, name, false)
			if p != "" {
				p = link(page, p)
			}
			return p, err
		}, pageOf)
		if err != nil {
			return rep, err
		}
		if later {
			out.Selenote = max(out.Selenote, markVersion)
		}
		if colorNames[n.Color] != "" && !slices.Contains(vault.Colors, n.Color) {
			out.Selenote = max(out.Selenote, colorVersion)
		}
		f, err := create(page, n.Updated, zip.Deflate)
		if err != nil {
			return rep, err
		}
		if err := writePage(f, n, books.paths(n.Notebooks), colorNames[n.Color], body); err != nil {
			return rep, err
		}
		if alone { // these are for the one who made them
			n.Reminder, n.Expires = vault.Reminder{}, time.Time{}
		}
		out.Notes = append(out.Notes, note{ID: n.ID, Page: page, Note: n, Archived: n.Archived, ReadOnly: n.ReadOnly, Reminder: n.Reminder, Expires: n.Expires})
		rep.Notes++
	}

	if out.Selenote >= lockVersion {
		out.Locks = v.ExportLocks()
	}
	f, err := create("index.html", now, zip.Deflate)
	if err == nil {
		err = writeIndex(f, out.Notes, now)
	}
	if err != nil {
		return rep, err
	}
	if f, err = create(dataName, now, zip.Deflate); err != nil {
		return rep, err
	}
	if err := json.NewEncoder(f).Encode(out); err != nil {
		return rep, err
	}
	return rep, z.Close()
}

// shelf knows where in the zip each notebook is.
type shelf struct {
	all  []vault.Notebook
	byID map[string]vault.Notebook
	dirs map[string]string
}

func newShelf(all []vault.Notebook) *shelf {
	s := &shelf{all: all, byID: map[string]vault.Notebook{}, dirs: map[string]string{}}
	for _, b := range all {
		s.byID[b.ID] = b
	}
	return s
}

// up returns a notebook and those it is in, the outermost first. Two devices can put two notebooks into each other, which must not go on forever.
func (s *shelf) up(id string) []vault.Notebook {
	var out []vault.Notebook
	seen := map[string]bool{}
	for !seen[id] {
		b, ok := s.byID[id]
		if !ok {
			break
		}
		seen[id] = true
		out = append(out, b)
		id = b.Parent
	}
	slices.Reverse(out)
	return out
}

// dir is a notebook's folder, "" for a notebook that no longer exists.
func (s *shelf) dir(taken names, id string) string {
	dir := ""
	for _, b := range s.up(id) {
		if s.dirs[b.ID] == "" {
			s.dirs[b.ID] = taken.pick(dir, b.Name, "")
		}
		dir = s.dirs[b.ID]
	}
	return dir
}

// special is a folder that is no notebook's.
func (s *shelf) special(taken names, name string) string {
	key := "/" + name
	if s.dirs[key] == "" {
		s.dirs[key] = taken.pick("", name, "")
	}
	return s.dirs[key]
}

func (s *shelf) paths(ids []string) []string {
	var out []string
	for _, id := range ids {
		var parts []string
		for _, b := range s.up(id) {
			parts = append(parts, b.Name)
		}
		if len(parts) > 0 {
			out = append(out, strings.Join(parts, " / "))
		}
	}
	return out
}

func find(r *zip.Reader, name string) *zip.File {
	for _, f := range r.File {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func read(f *zip.File, limit int64) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = vault.ErrFileTooLarge
	}
	return b, err
}

// Is reports whether Export made the zip r.
func Is(r *zip.Reader) bool {
	f := find(r, dataName)
	if f == nil {
		return false
	}
	in, err := f.Open()
	if err != nil {
		return false
	}
	defer in.Close()
	start, _ := io.ReadAll(io.LimitReader(in, 16))
	return strings.HasPrefix(string(start), `{"selenote":`)
}

// Import brings the notes of an archive into v, beside what is there. A note that v has as it is in the archive is left out, and a notebook of the same name in the same place is used again.
func Import(ctx context.Context, v *vault.Vault, r *zip.Reader, progress func(done, all int)) (Report, error) {
	var rep Report
	f := find(r, dataName)
	if f == nil {
		return rep, zip.ErrFormat
	}
	raw, err := read(f, maxData)
	if err != nil {
		return rep, err
	}
	var in data
	if err := json.Unmarshal(raw, &in); err != nil {
		return rep, zip.ErrFormat
	}
	if in.Selenote > version {
		return rep, ErrNewer
	}
	schema, err := notedoc.Schema()
	if err != nil {
		return rep, err
	}

	type key struct {
		title, text string
		created     int64
	}
	keyOf := func(n vault.Note) key {
		_, seal, _ := vault.Sealed(n.Doc) // in place of the text of a locked one
		return key{n.Title, n.Text + seal, n.Created.Unix()}
	}
	known := map[key]string{} // the notes here, by ID
	for _, n := range v.Notes("") {
		known[keyOf(n)] = n.ID
	}
	ids, added, shortcuts := placeNotebooks(in.Notebooks, v.Notebooks())
	colors, err := placeColors(v, in.Colors)
	if err != nil {
		return rep, err
	}
	locks := map[string]bool{}
	for _, l := range in.Locks {
		if err := v.ImportLock(l); err != nil && !errors.Is(err, vault.ErrNoLock) {
			return rep, err
		}
	}
	for _, l := range v.Locks() {
		locks[l.ID] = true
	}
	files := map[string]string{} // the IDs here, by those in the archive
	entries := map[string]*zip.File{}
	for _, f := range r.File {
		entries[f.Name] = f
	}
	var notes []vault.Note
	noteIDs := map[string]string{} // as files, for the links between notes
	for i, from := range in.Notes {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		if progress != nil {
			progress(i, len(in.Notes))
		}
		// Only what a note is made of is taken, not a notebook or a marker passed off as one.
		n := v.NewNote()
		n.Title, n.Doc, n.Text, n.Tags, n.Color = from.Title, from.Doc, from.Text, from.Tags, from.Color
		n.Pinned, n.Starred, n.Trashed = from.Pinned, from.Starred, from.Trashed
		n.Archived, n.ReadOnly, n.Reminder, n.Expires = from.Archived, from.ReadOnly, from.Reminder, from.Expires
		if !from.Created.IsZero() {
			n.Created = from.Created.UTC()
		}
		if !from.Updated.IsZero() {
			n.Updated = from.Updated.UTC()
		}
		if have := known[keyOf(n)]; have != "" {
			noteIDs[from.ID] = have
			rep.Known++
			continue
		}
		noteIDs[from.ID] = n.ID
		if !slices.Contains(vault.Colors, n.Color) {
			n.Color = colors[n.Color]
		}
		if lock, _, sealed := vault.Sealed(n.Doc); sealed {
			if !locks[lock] {
				rep.problem("%s: its lock is not in the file, so it cannot be opened here", n.Title)
			}
		} else if n.Doc != "" {
			if _, err := richeditor.DocFromJSONString(schema, n.Doc); err != nil {
				rep.problem("%s: imported as plain text", n.Title)
				n.Doc = plain(schema, n.Text)
			}
		}
		for _, id := range from.Notebooks {
			if id = ids[id]; id != "" && !slices.Contains(n.Notebooks, id) {
				n.Notebooks = append(n.Notebooks, id)
			}
		}
		var fileErr error
		n.Doc = vault.MapFiles(n.Doc, func(id string) string {
			if have, ok := files[id]; ok || fileErr != nil {
				return cmp.Or(have, id)
			}
			f := entries[in.Files[id]]
			if f == nil {
				rep.problem("%s: an attachment is not in the file", n.Title)
				files[id] = ""
				return id
			}
			content, err := read(f, vault.MaxFile+1<<12) // a locked one is a little larger, and AddFile knows
			if err == nil {
				files[id], err = v.AddFile(content)
			}
			if err != nil {
				fileErr = err
				return id
			}
			rep.Files++
			return files[id]
		})
		if fileErr != nil {
			return rep, fileErr
		}
		notes = append(notes, n)
	}
	for i := range notes {
		notes[i].Doc = vault.MapNotes(notes[i].Doc, func(id string) string { return cmp.Or(noteIDs[id], id) })
	}
	tooLarge, err := v.Import(added, notes)
	if err != nil {
		return rep, err
	}
	for _, title := range tooLarge {
		rep.problem("%s: too large to import", title)
	}
	rep.Notes, rep.Notebooks = len(notes)-len(tooLarge), len(added)
	for _, id := range shortcuts {
		if err := v.PinNotebook(id, true); err != nil {
			return rep, err
		}
	}
	for _, b := range in.Notebooks {
		if b.Default && ids[b.ID] != "" && v.DefaultNotebook() == "" {
			if err := v.SetDefaultNotebook(ids[b.ID]); err != nil {
				return rep, err
			}
		}
	}
	for _, t := range in.Tags {
		if err := v.PinTag(t, true); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// placeColors finds the colors of an archive among those here, by name and value, and adds those that are missing.
func placeColors(v *vault.Vault, from []color) (ids map[string]string, err error) {
	have := v.Palette()
	ids = map[string]string{}
	for _, c := range from {
		at := slices.IndexFunc(have, func(h vault.Color) bool { return h.Name == c.Name && h.Value == c.Value })
		if at < 0 {
			added, err := v.AddColor(c.Name, c.Value)
			if errors.Is(err, vault.ErrNotColor) {
				continue // its notes come without it
			}
			if err != nil {
				return nil, err
			}
			at, have = len(have), append(have, added)
		}
		ids[c.ID] = have[at].ID
	}
	return ids, nil
}

// placeNotebooks finds the notebooks of an archive among those here, by their place and name, and makes those that are missing.
func placeNotebooks(from []notebook, have []vault.Notebook) (ids map[string]string, added []vault.Notebook, shortcuts []string) {
	type place struct{ parent, name string }
	here := map[place]string{}
	for _, b := range have {
		here[place{b.Parent, b.Name}] = b.ID
	}
	byID := map[string]notebook{}
	for _, b := range from {
		byID[b.ID] = b
	}
	ids = map[string]string{}
	var put func(id string, depth int) string
	put = func(id string, depth int) string {
		b, ok := byID[id]
		if !ok || depth > len(from) { // two that are in each other
			return ""
		}
		if ids[id] != "" {
			return ids[id]
		}
		parent := put(b.Parent, depth+1)
		if ids[id] != "" {
			return ids[id]
		}
		at := place{parent, b.Name}
		if here[at] == "" {
			here[at] = vault.NewID()
			added = append(added, vault.Notebook{ID: here[at], Name: b.Name, Description: b.Description, Parent: parent, Updated: b.Updated})
		}
		ids[id] = here[at]
		return ids[id]
	}
	for _, b := range from {
		if id := put(b.ID, 0); b.Shortcut && id != "" {
			shortcuts = append(shortcuts, id)
		}
	}
	return ids, added, shortcuts
}

// plain is a document that has only text.
func plain(schema *richeditor.Schema, text string) string {
	var lines []*richeditor.Node
	for line := range strings.SplitSeq(text, "\n") {
		var kids []*richeditor.Node
		if line != "" {
			kids = append(kids, schema.Text(line))
		}
		lines = append(lines, schema.Nodes["paragraph"].Create(nil, richeditor.FragmentFrom(kids...), nil))
	}
	return richeditor.DocJSONString(schema.TopNode.Create(nil, richeditor.FragmentFrom(lines...), nil))
}
