package archive

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// One note by itself is often for somebody else to read. So it has its title and text, and nothing of its tags, notebooks or dates.

// printed is what a page needs on paper: no line cut off at the edge, and no heading alone at the foot. Its page numbers replace what the browser would print around a page: the date and an address.
const printed = `
@page { margin: 18mm 16mm; @top-left { content: "" } @top-center { content: "" } @top-right { content: "" } @bottom-left { content: "" } @bottom-right { content: "" } @bottom-center { content: counter(page) " / " counter(pages); font: 9pt "Segoe UI", sans-serif; color: #666 } }
pre, code { white-space: pre-wrap; overflow-wrap: anywhere }
pre, math[display="block"] { overflow: visible }
p, li, td, th, h1, h2, h3, h4, h5, h6, a { overflow-wrap: anywhere }
h1, h2, h3, h4, h5, h6, summary { break-after: avoid }
img, tr, math { break-inside: avoid }
@media print { body { max-width: none; margin: 0; padding: 0 } * { print-color-adjust: exact } }
`

// The page has all it needs in itself, and may load nothing else.
var single = template.Must(template.New("").Parse(`<!DOCTYPE html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'"><meta name="referrer" content="no-referrer">
<title>{{.Name}}</title><style>{{.Look}}</style></head>
<body>
{{with .Title}}<h1>{{.}}</h1>
{{end}}{{.Body}}
</body></html>
`))

// Page is a note as a web page in one file, with its pictures inside. Other files are only named. onPaper makes it one to print: light, and with its folded sections open. name is what the page is called. problems name what is not whole.
func Page(v *vault.Vault, n vault.Note, name string, onPaper bool) (page []byte, problems []string, err error) {
	schema, err := notedoc.Schema()
	if err != nil {
		return nil, nil, err
	}
	file := func(id, name string) (string, error) {
		data, err := v.File(id)
		if errors.Is(err, vault.ErrNoFile) {
			problems = append(problems, fmt.Sprintf("The attachment %q is not on this device yet.", name))
			return "", nil
		}
		if err != nil {
			return "", err
		}
		kind := http.DetectContentType(data)
		if !strings.HasPrefix(kind, "image/") {
			return "", errLeftOut
		}
		return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data), nil
	}
	body, _, err := render(schema, n, "", file, nil)
	if err != nil {
		return nil, nil, err
	}
	css := look
	if onPaper {
		css = ":root { color-scheme: light }\n" + paper + printed
		body = strings.ReplaceAll(body, "<details>", "<details open>")
	}
	var b bytes.Buffer
	err = single.Execute(&b, struct {
		Name, Title string
		Look        template.CSS
		Body        template.HTML
	}{cmp.Or(name, "Untitled"), strings.TrimSpace(n.Title), template.CSS(css), template.HTML(body)})
	return b.Bytes(), problems, err
}

// Markdown is a note as Markdown. Pictures and files are only named.
func Markdown(n vault.Note) (string, error) {
	schema, err := notedoc.Schema()
	if err != nil {
		return "", err
	}
	text := n.Text + "\n" // it may be from a later version
	if doc, err := richeditor.DocFromJSONString(schema, n.Doc); err == nil && doc != nil {
		text = notedoc.Markdown(doc)
	}
	if title := strings.Join(strings.Fields(n.Title), " "); title != "" {
		text = "# " + title + "\n\n" + text
	}
	return text, nil
}

// FileName makes a title a file's name that Windows takes too.
func FileName(title string) string { return safe(title) }
