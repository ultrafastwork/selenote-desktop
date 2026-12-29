package notedoc

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

// Embed is the document's name for a card that stands for a web page or video. It has the address in "href" and the user's name for it in "title".
const Embed = "embed"

var frameSource = regexp.MustCompile(`(?is)<iframe\b[^>]*?\ssrc\s*=\s*(?:"([^"]*)"|'([^']*)')`)

// embeds are the types for cards.
func embeds() richeditor.Extension {
	return richeditor.Extension{Name: "selenoteEmbeds", Nodes: []richeditor.NodeSpec{
		{Name: Embed, Group: "block", Atom: true, Attrs: []richeditor.AttrSpec{{Name: "href", HasDefault: true, Default: ""}, {Name: "title", HasDefault: true, Default: ""}},
			LeafText: func(n *richeditor.Node) string {
				return strings.TrimSpace(n.AttrStr("title") + " " + n.AttrStr("href"))
			}},
	}}
}

// Card is a card in a note, or a new one.
type Card struct {
	Pos         int
	Href, Title string
	// Exists says that it is in the note already.
	Exists bool
}

// CardOn is the card at a position.
func CardOn(s *state, pos int) Card {
	n := s.Doc.NodeAt(pos)
	if n == nil || n.Type.Name != Embed {
		return Card{}
	}
	return Card{Pos: pos, Href: n.AttrStr("href"), Title: n.AttrStr("title"), Exists: true}
}

// CardAt is the selected card, else a new one, for the link the caret is in if there is one.
func CardAt(s *state) Card {
	if sel, ok := s.Selection.(*richeditor.NodeSelection); ok {
		return CardOn(s, sel.From())
	}
	l := LinkAt(s)
	if l.Href == "" || WebAddress(l.Href) == "" {
		return Card{}
	}
	if l.Text == l.Href {
		l.Text = ""
	}
	return Card{Href: l.Href, Title: l.Text}
}

// SetCard writes a card in place of c, or after the block the selection ends in.
func SetCard(c Card, href, title string) command {
	return func(s *state, dispatch func(*transaction)) bool {
		if href = WebAddress(href); href == "" {
			return false
		}
		title = strings.TrimSpace(title)
		if !c.Exists {
			return insertAlone(s.Schema.Nodes[Embed].Create(richeditor.Attrs{"href": href, "title": title}, nil, nil))(s, dispatch)
		}
		if CardOn(s, c.Pos) != c {
			return false
		}
		if dispatch != nil {
			tr := s.Tr()
			tr.SetNodeAttribute(c.Pos, "href", href)
			tr.SetNodeAttribute(c.Pos, "title", title)
			dispatch(tr)
		}
		return true
	}
}

// RemoveCard leaves an empty line in place of a card.
func RemoveCard(c Card) command {
	return func(s *state, dispatch func(*transaction)) bool {
		if !c.Exists || CardOn(s, c.Pos) != c {
			return false
		}
		if dispatch != nil {
			tr := s.Tr().ReplaceWith(c.Pos, c.Pos+1, s.Schema.Nodes["paragraph"].Create(nil, nil, nil))
			dispatch(tr.SetSelection(richeditor.TextSelectionAt(tr.Doc, c.Pos+1, c.Pos+1)).ScrollIntoView())
		}
		return true
	}
}

// WebAddress makes what a user wrote the address of a web page, or "" when it is none. It takes the code that sites give for embedding too, and gives the page of a video in place of its player, which works only inside other pages.
func WebAddress(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "<") {
		m := frameSource.FindStringSubmatch(text)
		if m == nil {
			return ""
		}
		text = strings.ReplaceAll(m[1]+m[2], "&amp;", "&")
	}
	if strings.HasPrefix(text, "//") {
		text = "https:" + text
	}
	text = Address(text)
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return ""
	}
	switch strings.TrimPrefix(u.Hostname(), "www.") {
	case "youtube.com", "youtube-nocookie.com":
		id, ok := strings.CutPrefix(u.Path, "/embed/")
		if !ok || id == "" || id == "videoseries" || id == "live_stream" || strings.Contains(id, "/") {
			break
		}
		to := "https://www.youtube.com/watch?v=" + url.QueryEscape(id)
		if start := u.Query().Get("start"); start != "" {
			to += "&t=" + url.QueryEscape(start)
		}
		return to
	case "player.vimeo.com":
		if id, ok := strings.CutPrefix(u.Path, "/video/"); ok && id != "" && strings.Trim(id, "0123456789") == "" && u.Query().Get("h") == "" {
			return "https://vimeo.com/" + id
		}
	}
	return text
}

// Host is the site of an address, which says where a card leads whatever its title is.
func Host(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return href
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}
