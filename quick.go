package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

const (
	keyQuick = "mod+p"
	// quickRecent is how many notes the quick search offers before anything is typed, and quickNotes how many of each kind it finds.
	quickRecent = 6
	quickNotes  = 20
)

// The groups of the quick search, in the order they show.
const (
	quickOpen    = "Recent notes"
	quickTitles  = "Notes"
	quickActions = "Actions"
	quickPlaces  = "Go to"
	quickTexts   = "Found in the text"
)

// quick is a row of the quick search and what it does.
type quick struct {
	base.CommandItem
	do func()
}

func (s *state) openQuick() {
	if s.vault != nil && s.screen.GetUntracked() == screenNotes && s.panel.GetUntracked() == panelNone {
		s.openPanel(panelQuick)
	}
}

// quickActions are what can be done now, first to the open note.
func (s *state) quickActions() []quick {
	var out []quick
	add := func(label string, icon func() *core.SVG, shortcut, keywords string, do func()) {
		out = append(out, quick{base.CommandItem{Label: label, Leading: quietIcon(icon), Shortcut: shortcut, Keywords: strings.Split(keywords, ",")}, do})
	}
	add("New note", lucide.Plus, keyNew, "create,add,write", s.newNote)
	if d := s.draft; d != nil && d.session != nil {
		n, id := d.note, []string{d.note.ID}
		if !n.Trashed.IsZero() {
			add("Restore this note", lucide.RotateCcw, "", "trash,undelete", func() { s.restore(id...) })
		} else {
			add("Find in this note", lucide.Search, keyFind, "search", func() { s.openFind(false) })
			if !locked(n) {
				add("Replace in this note", lucide.Replace, keyReplace, "find", func() { s.openFind(true) })
				add("Attach files to this note", lucide.Paperclip, "", "picture,image,insert", s.chooseFiles)
			}
			if d.toc != nil && len(d.toc.headings()) > 0 {
				add("Table of contents", lucide.TableOfContents, "", "outline,headings", func() { s.toggleOutline(d.toc) })
			}
			add(either(n.Pinned, "Unpin this note", "Pin this note"), lucide.Pin, "", "top", func() { s.mark(n.ID, togglePin) })
			add(either(n.Starred, "Remove this note from favorites", "Add this note to favorites"), lucide.Star, "", "star", func() { s.mark(n.ID, toggleStar) })
			add("Add a tag to this note", lucide.Hash, "", "label", func() {
				s.tagging = id
				s.openPanel(panelTag)
			})
			add("Duplicate this note", lucide.Copy, "", "copy", func() { s.duplicate(id...) })
			add(either(n.ReadOnly, "Allow editing this note", "Make this note read-only"), either(n.ReadOnly, lucide.Pencil, lucide.PencilOff), "", "lock,protect,read-only", func() { s.protect(!n.ReadOnly, id...) })
			add(either(n.Archived, "Take this note out of the archive", "Archive this note"), either(n.Archived, lucide.ArchiveRestore, lucide.Archive), "", "hide", func() { s.archive(!n.Archived, id...) })
			if d.kept {
				add("Version history of this note", lucide.ClockArrowLeft, "", "earlier,undo,restore", func() { s.openHistory(n.ID) })
			}
			add("Move this note to the trash", lucide.Trash, "", "delete,remove", func() { s.trashOpen(d) })
		}
		add("Export this note", lucide.Upload, "", "save,file,markdown,html,web page,share", s.shareOpen(panelExportNote))
		add("Print this note", lucide.Printer, "", "pdf,paper", s.shareOpen(panelPrint))
		add("Close this tab", lucide.X, "", "note", func() { s.closeTab(n.ID) })
	}
	add("New notebook", lucide.Notebook, "", "create,add", func() { s.nameNotebook(naming{}) })
	add("New color", lucide.Palette, "", "create,add", func() { s.openColor(coloring{}) })
	switch {
	case s.server.Get() == "":
		add("Turn on sync", lucide.RefreshCw, "", "account,server,sign in", func() { s.openPanel(panelConnect) })
	case s.signedOut.Get():
		add("Sign in to sync again", lucide.RefreshCw, "", "account,server", func() { s.openPanel(panelReconnect) })
	default:
		add("Sync now", lucide.RefreshCw, keySync, "refresh,server", s.sync)
	}
	add("Attachments", lucide.Paperclip, "", "files,pictures,images,size", s.openAttached)
	add("Import notes", lucide.Download, "", "notesnook,file", s.openImport)
	add("Export notes", lucide.Upload, "", "save,file", s.openExport)
	add("Backups", lucide.DatabaseBackup, "", "copy,restore,safe", s.openBackups)
	for i, l := range looks {
		if i != look(s.app) {
			add("Colors: "+l.label, l.icon, "", "theme,appearance,dark mode", func() { setLook(s.app, i) })
		}
	}
	add("Check for updates", lucide.CloudDownload, "", "version,upgrade,newer", s.openUpdate)
	add("What's new", lucide.Sparkles, "", "changes,changelog,version,release notes", s.openNews)
	add("Settings", lucide.Settings, keySettings, "preferences,options,font,password,recovery key", s.openSettings)
	add("Lock Selenote", lucide.Lock, keyLock, "close,sign out,password", s.lock)
	return out
}

// quietIcon is an icon before a row of a search, as gray as those in menus.
func quietIcon(icon func() *core.SVG) core.Node {
	return core.Icon{SVG: icon(), Style: core.Style{Width: core.Pt(18), Height: core.Pt(18), FlexShrink: core.NoShrink, Color: core.ColorTextMuted}}
}

// either is yes or no.
func either[T any](on bool, yes, no T) T {
	if on {
		return yes
	}
	return no
}

// quickPlaces are the sections, notebooks and tags there are.
func (s *state) quickPlaces() []quick {
	var out []quick
	add := func(section, label string, icon func() *core.SVG, keywords ...string) {
		out = append(out, quick{base.CommandItem{Label: label, Leading: quietIcon(icon), Keywords: keywords}, func() { s.choose(section) }})
	}
	for _, p := range places {
		add(p.id, sectionTitle(p.id, nil), p.icon)
	}
	all := s.notebooks.Get()
	for _, b := range shelve(all) {
		add(notebookPrefix+b.ID, notebookPath(b.ID, all), lucide.Notebook, "notebook")
	}
	for _, t := range tagsBy(s.counts.Get().tags, "", "") {
		add(tagPrefix+t.name, "#"+t.name, lucide.Hash, "tag")
	}
	return out
}

// quickRows are the rows for what is typed. Before that they are the last notes changed and the actions.
func (s *state) quickRows(query string) []quick {
	if s.vault == nil {
		return nil
	}
	query = strings.TrimSpace(query)
	var out []quick
	notes := func(group string, limit int, notes []vault.Note) {
		for _, n := range notes[:min(len(notes), limit)] {
			icon := either(n.Archived, lucide.Archive, lucide.StickyNote)
			out = append(out, quick{base.CommandItem{ID: "note:" + n.ID, Group: group, Label: heading(n), Description: s.where(n), Leading: quietIcon(icon)}, func() { s.openNote(n.ID, false) }})
		}
	}
	rows := func(group, prefix string, of []quick) {
		items := make([]base.CommandItem, len(of))
		for i := range of {
			of[i].ID, of[i].Group = prefix+strconv.Itoa(i), group
			items[i] = of[i].CommandItem
		}
		for _, it := range base.FilterCommands(items, query) {
			out = append(out, of[slices.IndexFunc(of, func(q quick) bool { return q.ID == it.ID })])
		}
	}
	if query == "" {
		recent := slices.DeleteFunc(s.vault.Notes(""), func(n vault.Note) bool {
			return !n.Trashed.IsZero() || n.Archived || s.draft != nil && s.draft.note.ID == n.ID
		})
		slices.SortStableFunc(recent, func(a, b vault.Note) int { return b.Updated.Compare(a.Updated) })
		notes(quickOpen, quickRecent, recent)
		rows(quickActions, "do:", s.quickActions())
		return out
	}
	var titled, others []vault.Note
	for _, n := range s.vault.Notes(query) {
		switch {
		case !n.Trashed.IsZero():
		case matches(heading(n), query):
			titled = append(titled, n)
		default:
			others = append(others, n)
		}
	}
	notes(quickTitles, quickNotes, titled)
	rows(quickActions, "do:", s.quickActions())
	rows(quickPlaces, "go:", s.quickPlaces())
	notes(quickTexts, quickNotes, others)
	return out
}

// quickPanel finds notes, places and actions with one field.
func (s *state) quickPanel(cx *core.Scope) core.Node {
	if s.draft != nil && s.draft.dirty {
		s.flush() // so that what was just typed is found
	}
	query := core.NewSignal(cx, "")
	found := core.NewMemoFunc(cx, func() []quick {
		s.rows.Get()
		s.marks.Get()
		return s.quickRows(query.Get())
	}, nil)
	return ui.CommandDialog{Open: func() bool { return true }, TestID: "quick",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				s.openPanel(panelNone)
				if d := s.draft; d != nil && d.session != nil {
					s.app.Post(d.session.Focus)
				}
			}
		},
		Command: ui.Command{TestID: "quick-search", Label: "Quick search", SearchLabel: "Quick search", Placeholder: "Find a note, a place or an action", EmptyText: "Nothing matches.",
			NoFilter: true, OnQueryChange: query.Set,
			Items: func() []base.CommandItem {
				var out []base.CommandItem
				for _, q := range found.Get() {
					out = append(out, q.CommandItem)
				}
				return out
			},
			OnSelect: func(id string) {
				rows := found.GetUntracked()
				i := slices.IndexFunc(rows, func(q quick) bool { return q.ID == id })
				if i < 0 {
					return
				}
				s.openPanel(panelNone)
				s.app.Post(rows[i].do) // once this dialog has given the keyboard back
			}}}
}

func (s *state) quickButton() core.Node {
	return ui.IconButton{Icon: lucide.Zap, Label: "Quick search", Shortcut: keyQuick, TestID: "open-quick", OnPress: s.openQuick}
}
