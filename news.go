package main

import (
	"embed"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// newsFiles are the notes of each version, by its number. They come with the app, so showing them asks nobody on the web. The release script publishes the same files.
//
//go:embed news/*.md news/id/*.md
var newsFiles embed.FS

// newsKey is where NSGo's storage has the version whose news the user has seen. It is not encrypted.
const newsKey = "news-seen"

// runningVersion is the version of an installed copy, "" for any other. Tests replace it.
var runningVersion = func() string {
	if info := core.App(); !info.Development {
		return info.Version
	}
	return ""
}

// release is a version and what is new in it, in Markdown.
type release struct{ version, notes string }

// versionParts makes versions comparable, as 0.10.0 comes after 0.9.0.
func versionParts(version string) []int {
	var out []int
	for p := range strings.SplitSeq(version, ".") {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	return out
}

// releases are the versions with notes, the newest first, in the language of the app where they are written in it.
func releases(files fs.FS) []release {
	names, _ := fs.Glob(files, "news/*.md")
	var out []release
	for _, name := range names {
		if text, err := fs.ReadFile(files, name); err == nil {
			if own, err := fs.ReadFile(files, strings.Replace(name, "news/", "news/"+speaking()+"/", 1)); speaking() != "" && err == nil {
				text = own
			}
			out = append(out, release{strings.TrimSuffix(strings.TrimPrefix(name, "news/"), ".md"), string(text)})
		}
	}
	slices.SortFunc(out, func(a, b release) int { return slices.Compare(versionParts(b.version), versionParts(a.version)) })
	return out
}

// newsSince are the releases after seen up to now. Without a version seen, as from before Selenote kept it, only now's.
func newsSince(all []release, seen, now string) []release {
	return slices.DeleteFunc(slices.Clone(all), func(r release) bool {
		if seen == "" {
			return r.version != now
		}
		at := versionParts(r.version)
		return slices.Compare(at, versionParts(seen)) <= 0 || slices.Compare(at, versionParts(now)) > 0
	})
}

// findNews finds out, as the app starts, whether it was updated since the last time. A copy without a vault is new, and has no news to tell.
func (s *state) findNews() {
	now := runningVersion()
	seen, _ := s.app.Storage().GetItem(newsKey)
	if now == "" || seen == now {
		return
	}
	if vault.Exists(s.path) {
		s.unread = newsSince(releases(newsFiles), seen, now)
	}
	if len(s.unread) == 0 {
		s.sawNews()
	}
}

// sawNews keeps the news from showing by themselves again.
func (s *state) sawNews() {
	s.unread = nil
	if now := runningVersion(); now != "" {
		s.app.Storage().SetItem(newsKey, now) // if that fails, they show once more
	}
}

// tellNews shows, once, what an update brought.
func (s *state) tellNews() {
	if len(s.unread) == 0 {
		return
	}
	s.news = s.unread
	s.updated = true
	s.sawNews()
	s.openPanel(panelNews)
}

// openNews shows what is new in all versions.
func (s *state) openNews() {
	if s.vault == nil || s.screen.GetUntracked() != screenNotes {
		return
	}
	s.news, s.updated = releases(newsFiles), false
	s.openPanel(panelNews)
}

func (s *state) newsPanel(cx *core.Scope) core.Node {
	title, about := say("What's new"), ""
	if s.updated {
		title, about = say("Selenote was updated"), sayf("You now have version %s.", runningVersion())
	}
	var items []core.Node
	for _, r := range s.news {
		items = append(items, core.View{TestID: "release", Style: core.Style{Gap: 8, FlexShrink: core.NoShrink}, Children: []core.Node{
			core.Text{Content: sayf("Version %s", r.version), Role: core.RoleHeader, Style: ui.TypeBody.Merge(core.Style{FontWeight: core.FontWeightSemibold, Color: core.ColorAccent})},
			releaseNotes("", func() string { return r.notes }),
		}})
	}
	return s.dialog(title, about, []core.Node{ui.Button{Text: say("Done"), TestID: "close-news", OnPress: func() { s.openPanel(panelNone) }}},
		core.Scroll{TestID: "news", Style: core.Style{MaxHeight: core.Pt(400)}, Children: []core.Node{core.View{Style: core.Style{Gap: 20, Padding: core.Edges{Right: 14}}, Children: items}}})
}

// releaseNotes draws Markdown of a release. A picture in it would load from the web, so none is shown.
func releaseNotes(id string, text func() string) core.Node {
	return ui.TextView{TestID: id, MarkdownFunc: text, Options: textview.Options{NoHTML: true, NoMath: true}, Selectable: true,
		RenderImage: func(*core.Scope, textview.Image) core.Node { return core.View{} }}
}
