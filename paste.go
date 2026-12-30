package main

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// pasteFiles takes a paste the editor leaves to the app: files copied in a file manager, by their URLs, or a picture, of which it says only the name. The picture is read from the clipboard into memory, and never into a plain file.
func (s *state) pasteFiles(paths []string) {
	var uris []string
	for _, p := range paths {
		if strings.HasPrefix(p, "file:") {
			uris = append(uris, p)
		}
	}
	if len(uris) > 0 {
		s.dropFiles(uris)
		return
	}
	d := s.draft
	if d == nil || d.session == nil || !d.session.Editable() {
		return
	}
	here := func() bool { return s.draft == d && d.session.Editable() }
	s.app.ReadClipboard(func(text string) {
		if !here() {
			return
		}
		if strings.TrimSpace(text) == "" {
			s.pastePicture(here)
			return
		}
		// Office programs add a picture of the text they copy. The text is what was meant.
		s.app.ReadClipboardItems(func(items []core.ClipboardItem, err error) {
			if !here() {
				return
			}
			html := ""
			if err == nil {
				html = wholeTable(clipboardHTML(items))
			}
			if html == "" {
				text = strings.TrimRight(text, "\r\n") // Excel ends even a single cell with a line break
			}
			d.session.Paste(text, html)
		})
	})
}

func (s *state) pastePicture(here func() bool) {
	s.app.ReadClipboardImage(func(img core.ClipboardImage, ok bool, err error) {
		switch {
		case !here():
		case core.ErrorCode(err) == core.CodeQuotaExceeded:
			s.notice.Set(say("The picture is too large to paste."))
		case err != nil || !ok:
			s.notice.Set(say("The picture on the clipboard cannot be read. Save it as a file and attach that."))
		default:
			name := "Picture " + time.Now().Format("2006-01-02 150405") + ".png"
			s.add([]attachment{{name, func() ([]byte, error) { return img.PNG, nil }}})
		}
	})
}

// clipboardHTML finds the formatted text in what Windows keeps as "HTML Format": a page after a header that says at which bytes the copied part starts and ends.
func clipboardHTML(items []core.ClipboardItem) string {
	for _, item := range items {
		for _, r := range item.Representations {
			if r.Type != "HTML Format" {
				continue
			}
			from, to := htmlOffset(r.Data, "StartFragment:"), htmlOffset(r.Data, "EndFragment:")
			if from > 0 && from < to && to <= len(r.Data) {
				return string(r.Data[from:to])
			}
		}
	}
	return ""
}

// wholeTable puts the table back around cells from Excel, which leaves it out of the copied part: without it they would become one line. A single cell is no table, and gives "" for its text to be pasted.
func wholeTable(html string) string {
	if !tableParts.MatchString(html) {
		return html
	}
	if len(tableCell.FindAllStringIndex(html, 2)) < 2 {
		return ""
	}
	return "<table>" + html + "</table>"
}

var (
	tableParts = regexp.MustCompile(`(?i)^\s*<(col|colgroup|thead|tbody|tr)\b`)
	tableCell  = regexp.MustCompile(`(?i)<t[dh]\b`)
)

func htmlOffset(data []byte, name string) int {
	_, after, ok := bytes.Cut(data, []byte(name))
	if !ok {
		return -1
	}
	line, _, _ := bytes.Cut(after, []byte("\n"))
	n, err := strconv.Atoi(string(bytes.TrimSpace(line)))
	if err != nil {
		return -1
	}
	return n
}
