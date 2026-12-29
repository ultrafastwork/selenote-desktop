package notedoc

import (
	"testing"

	"github.com/nsgo-dev/nsgo/base/richeditor"
)

func TestWebAddress(t *testing.T) {
	for text, address := range map[string]string{
		"https://example.com/a?b=c":                                             "https://example.com/a?b=c",
		" example.com ":                                                         "https://example.com",
		"//example.com/x":                                                       "https://example.com/x",
		"https://www.youtube.com/embed/abc_-1?rel=0":                            "https://www.youtube.com/watch?v=abc_-1",
		"https://www.youtube-nocookie.com/embed/a?start=9":                      "https://www.youtube.com/watch?v=a&t=9",
		"https://www.youtube.com/embed/videoseries?list=x":                      "https://www.youtube.com/embed/videoseries?list=x",
		"https://player.vimeo.com/video/123":                                    "https://vimeo.com/123",
		"https://player.vimeo.com/video/123?h=secret":                           "https://player.vimeo.com/video/123?h=secret",
		`<iframe width="5" src="https://a.b/c?d=1&amp;e=2" title="x"></iframe>`: "https://a.b/c?d=1&e=2",
		`<iframe src='https://a.b/c'></iframe>`:                                 "https://a.b/c",
		`<iframe data-src="https://a.b/c"></iframe>`:                            "",
		`<iframe src="javascript:alert(1)"></iframe>`:                           "",
		"javascript:alert(1)":                                                   "",
		"file:///C:/a.exe":                                                      "",
		"mailto:ada@example.com":                                                "",
		"ada@example.com":                                                       "",
		"selenote-note:abc":                                                     "",
		"two words":                                                             "",
		"":                                                                      "",
		"https://":                                                              "",
	} {
		want(t, text, WebAddress(text), address)
	}
	want(t, "host", Host("https://www.example.com:8080/a"), "example.com")
}

func TestCard(t *testing.T) {
	doc := func(s *richeditor.Session) string { return richeditor.WriteHTML(WrapLooks(s.State().Doc)) }
	s := open(t, `<p>a</p>`)
	if s.Run(SetCard(Card{}, "javascript:alert(1)", "x")) {
		t.Error("a card can start a program")
	}
	s.Run(SetCard(CardAt(s.State()), "example.com", " Example "))
	n := s.State().Doc.Child(1)
	if n.Type.Name != Embed || n.AttrStr("href") != "https://example.com" || n.AttrStr("title") != "Example" || s.State().Doc.ChildCount() != 3 {
		t.Fatalf("the note is %s", doc(s))
	}
	want(t, "as text", richeditor.PlainText(s.State().Doc), "a\n\nExample https://example.com\n\n")
	if !Later(s.State().Doc) {
		t.Error("earlier versions are said to know cards")
	}
	c := CardOn(s.State(), 3)
	if !c.Exists || !s.Run(SetCard(c, "https://a.b", "")) || s.Run(SetCard(c, "https://c.d", "")) || s.Run(RemoveCard(c)) {
		t.Errorf("changing the card went wrong: %+v in %s", c, doc(s))
	}
	back, err := richeditor.ParseHTML(s.State().Schema, doc(s))
	if err != nil || !UnwrapLooks(back).Eq(s.State().Doc) {
		t.Errorf("%v: came back as %s", err, richeditor.WriteHTML(UnwrapLooks(back)))
	}
	if !s.Run(RemoveCard(CardOn(s.State(), 3))) {
		t.Error("the card stays")
	}
	want(t, "removed", shape(s), `<p>a</p><p></p><p></p>`)

	s = open(t, `<p>see <a href="https://a.b">this</a></p>`)
	if c := CardAt(s.State()); c.Exists || c.Href != "https://a.b" || c.Title != "this" {
		t.Errorf("a card for the link starts as %+v", c)
	}
	// Amid text there is no place for a card, so it is a link.
	mixed, err := richeditor.ParseHTML(s.State().Schema, `<p>a `+WrapNode(Embed, map[string]string{"href": "https://a.b", "title": "T"})+`</p>`)
	if err != nil {
		t.Fatal(err)
	}
	want(t, "amid text", richeditor.WriteHTML(UnwrapLooks(mixed)), `<p>a <a href="https://a.b">T</a></p>`)
}
