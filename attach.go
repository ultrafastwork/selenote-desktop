package main

import (
	"context"
	"fmt"
	"image"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/ultrafastwork/selenote-desktop/internal/notedoc"
	"github.com/ultrafastwork/selenote-desktop/internal/shrink"
	"github.com/ultrafastwork/selenote-desktop/internal/vault"
)

// pictureEdge is the longer side pictures are decoded at, which keeps a note full of photos from filling the memory.
const pictureEdge = 1200

// decoding lets two pictures be decoded at a time.
var decoding = make(chan struct{}, 2)

// decodeImage is the system's decoder. Browsers have none here, so the pictures of the interface use another.
var decodeImage = core.DecodeImage

// toNote gives the keyboard to the open note, once what had it is gone.
func (s *state) toNote() {
	if d := s.draft; d != nil && d.session != nil && s.panel.GetUntracked() == panelNone {
		s.app.Post(d.session.Focus)
	}
}

func (s *state) chooseFiles() {
	s.window.PickFiles(core.PickFilesOptions{Multiple: true, Title: say("Attach files"), Button: say("Attach")}, func(files []core.File, err error) {
		s.toNote()
		if err != nil {
			s.notice.Set(explain(err))
			return
		}
		s.attach(files)
	})
}

func (s *state) dropFiles(uris []string) {
	var files []core.File
	for _, u := range uris {
		f, err := core.FileFromURL(u)
		if err != nil {
			s.notice.Set(explain(err))
			return
		}
		files = append(files, f)
	}
	s.attach(files)
}

// attachment is something to attach: its name, and where its bytes come from.
type attachment struct {
	name string
	read func() ([]byte, error)
}

func (s *state) attach(files []core.File) {
	var from []attachment
	for _, f := range files {
		from = append(from, attachment{f.Name, func() ([]byte, error) { return readFile(f) }})
	}
	s.add(from)
}

// add encrypts attachments into the vault and puts them in the open note, where the caret is.
func (s *state) add(files []attachment) {
	d, v := s.draft, s.vault
	if d == nil || d.session == nil || !d.session.Editable() || len(files) == 0 {
		return
	}
	if s.attaching.GetUntracked() {
		s.notice.Set(say("Not attached, because other files are still being attached. Try again in a moment."))
		return
	}
	s.attaching.Set(true)
	s.notice.Set("")
	smaller := s.prefs.GetUntracked().SmallPictures
	go func() {
		var added []richeditor.Attrs
		var failed []string
		for _, f := range files {
			prefix, id, name, err := addFile(v, f, smaller)
			if err != nil {
				failed = append(failed, f.name+": "+explain(err))
				continue
			}
			added = append(added, richeditor.Attrs{"src": prefix + id, "alt": name})
		}
		s.app.Post(func() {
			s.attaching.Set(false)
			if s.vault != v {
				return
			}
			if s.draft != d {
				s.notice.Set(say("The files were not attached, because another note was opened meanwhile. Attach them again."))
				return
			}
			if len(added) > 0 && !d.session.Run(notedoc.InsertFiles(added...)) {
				s.notice.Set(say("The files cannot be put here. Move the caret and attach them again."))
				return
			}
			if len(failed) > 0 {
				s.notice.Set(sayf("Not attached. %s", strings.Join(failed, " ")))
			}
		})
	}()
}

func readFile(f core.File) ([]byte, error) {
	if f.Size > vault.MaxFile {
		return nil, vault.ErrFileTooLarge
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, vault.MaxFile+1))
}

// addFile encrypts a file into the vault. A picture may be made smaller first, and then what it was is not kept.
func addFile(v *vault.Vault, f attachment, smaller bool) (prefix, id, name string, err error) {
	data, err := f.read()
	if err != nil {
		return "", "", "", err
	}
	name = f.name
	if smaller {
		if small, ending, ok := shrink.Picture(data); ok {
			data, name = small, strings.TrimSuffix(name, filepath.Ext(name))+ending
		}
	}
	prefix = vault.FilePrefix
	if slices.Contains([]string{"image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp"}, http.DetectContentType(data)) {
		prefix = vault.ImagePrefix
	}
	id, err = v.AddFile(data)
	return prefix, id, name, err
}

// saveCopy writes an attachment, no longer encrypted, where the user says.
func (s *state) saveCopy(id, name string) {
	v := s.vault
	go func() {
		data, err := v.File(id)
		s.app.Post(func() {
			if s.vault != v {
				return
			}
			tell := s.notice.Set
			if s.panel.GetUntracked() != panelNone { // it would cover the notice
				tell = s.problem.Set
			}
			if err != nil {
				tell(explain(err))
				return
			}
			s.window.SaveFile(core.SaveOptions{Name: fileName(name), Data: data}, func(_ bool, _ string, err error) {
				s.toNote()
				if err != nil {
					tell(sayf("The copy was not saved: %s", err.Error()))
				}
			})
		})
	}()
}

// fileName makes a name from a note, which another device may have written, safe to suggest.
func fileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '-'
		}
		return r
	}, name)
	if name = strings.Trim(name, ". "); name == "" {
		return "attachment"
	}
	return name
}

func (s *state) nodeViews() map[string]richeditor.NodeView {
	return map[string]richeditor.NodeView{"image": s.imageNode, "inlineImage": s.imageNode, "codeBlock": s.codeNode, notedoc.Formula: s.formulaNode, notedoc.FormulaBlock: s.formulaNode, notedoc.Embed: s.cardNode}
}

// imageNode draws an attachment, which the document keeps as an image whose source names it.
func (s *state) imageNode(cx *core.Scope, p richeditor.NodeProps) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		src, name := p.Node().AttrStr("src"), p.Node().AttrStr("alt")
		if id, ok := strings.CutPrefix(src, vault.ImagePrefix); ok {
			return s.picture(cx, p, id, name)
		}
		if id, ok := strings.CutPrefix(src, vault.FilePrefix); ok {
			return s.fileCard(cx, p, id, name)
		}
		return remoteImage(cx, p)
	})
}

func outline(colors ui.Colors, p richeditor.NodeProps, st core.Style) core.Style {
	if p.Selected() {
		st.OutlineWidth, st.OutlineColor = 2, colors.Accent()
	}
	return st
}

func (s *state) picture(cx *core.Scope, p richeditor.NodeProps, id, name string) core.Node {
	colors := ui.ColorsOf(cx)
	shown := core.NewSignal[*image.RGBA](cx, nil)
	failed := core.NewSignal(cx, false)
	ctx, stop := context.WithCancel(context.Background())
	cx.Cleanup(stop)
	cx.Effect(func() {
		s.files.Get() // it may have arrived
		v := s.vault
		if v == nil || core.Untracked(cx, shown.Get) != nil {
			return
		}
		go func() {
			decoding <- struct{}{}
			defer func() { <-decoding }()
			if ctx.Err() != nil {
				return
			}
			var decoded core.DecodedImage
			data, err := v.File(id)
			if err == nil {
				decoded, err = decodeImage(ctx, data, core.DecodeImageOptions{MaxEdge: pictureEdge})
			}
			s.app.Post(func() {
				if ctx.Err() != nil {
					return
				}
				failed.Set(err != nil)
				if err == nil {
					shown.Set(decoded.Image)
				}
			})
		}()
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		img := shown.Get()
		if img == nil {
			if failed.Get() {
				return s.fileCard(cx, p, id, name)
			}
			return core.View{Style: core.Style{Height: core.Pt(120), CornerRadius: ui.RadiusControl}, StyleFunc: func() core.Style { return core.Style{Background: colors.Inset()} }}
		}
		size := img.Bounds().Size()
		return ui.ContextMenu{Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(core.Points(size.X))}, Trigger: core.Image{
			Source: core.ImageSource{Pixels: img, Frozen: true}, ResizeMode: core.Contain, Label: name, TestID: "picture",
			Style:     core.Style{Width: core.Pct(100), AspectRatio: float32(size.X) / float32(size.Y), CornerRadius: ui.RadiusControl},
			StyleFunc: func() core.Style { return outline(colors, p, core.Style{}) },
		}, Children: solid([]core.Node{ui.MenuItem{Text: say("Save a copy…"), Icon: lucide.Download, OnSelect: func() { s.saveCopy(id, name) }}})}
	})
}

func (s *state) fileCard(cx *core.Scope, p richeditor.NodeProps, id, name string) core.Node {
	colors := ui.ColorsOf(cx)
	size := func() int {
		s.files.Get()
		if s.vault == nil {
			return -1
		}
		return s.vault.FileSize(id)
	}
	return core.View{TestID: "file", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Padding: core.Symmetric(8, 12), BorderWidth: 1, CornerRadius: ui.RadiusControl, AlignSelf: core.AlignStart, MaxWidth: core.Pct(100), Width: core.Pt(360)},
		StyleFunc: func() core.Style {
			return outline(colors, p, core.Style{BorderColor: colors.Line(), Background: colors.Surface()})
		}, Children: []core.Node{
			core.Icon{SVG: lucide.Paperclip(), Style: core.Style{Width: core.Pt(18), Height: core.Pt(18), FlexShrink: core.NoShrink, Color: core.ColorAccent}},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
				core.Text{Content: name, MaxLines: 1, Style: ui.TypeBody},
				core.Text{ContentFunc: func() string {
					if n := size(); n >= 0 {
						return sizeText(n)
					}
					return say("Not on this device yet")
				}, Style: ui.TypeCaption.Merge(core.Style{Color: core.ColorTextMuted})},
			}},
			ui.IconButton{Icon: lucide.Download, Label: say("Save a copy"), TestID: "save-copy", Disabled: func() bool { return size() < 0 }, OnPress: func() { s.saveCopy(id, name) }},
		}}
}

func sizeText(n int) string {
	switch {
	case n < 1<<20:
		return fmt.Sprintf("%d KB", (n+1023)>>10)
	default:
		return sayf("%.1f MB", float64(n)/(1<<20))
	}
}
