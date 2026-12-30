package shrink

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"testing"
)

// photo is a picture with the noise of a camera, whose top left quarter is red.
func photo(w, h int, alpha uint8) *image.NRGBA {
	r := rand.New(rand.NewPCG(1, 2))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			n := uint8(r.IntN(40))
			c := color.NRGBA{n, n, 160 + n, alpha}
			if x < w/2 && y < h/2 {
				c = color.NRGBA{200 + n, n, n, alpha}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func asJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 98}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func asPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// with puts segments after the start of a JPEG.
func with(data []byte, segments ...[]byte) []byte {
	out := append([]byte{}, data[:2]...)
	for _, s := range segments {
		out = append(out, s...)
	}
	return append(out, data[2:]...)
}

func segment(kind byte, body string) []byte {
	return append(binary.BigEndian.AppendUint16([]byte{0xff, kind}, uint16(len(body)+2)), body...)
}

func exif(turn byte) []byte {
	return segment(0xe1, "Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00"+string([]byte{turn, 0, 0, 0})+"\x00\x00\x00\x00 the place it was taken")
}

func TestPhoto(t *testing.T) {
	data := with(asJPEG(t, photo(2400, 1200, 255)), exif(6), segment(0xe2, "ICC_PROFILE\x00\x01\x01colors"))
	small, ending, ok := Picture(data)
	if !ok || ending != ".jpg" || len(small) >= len(data) {
		t.Fatalf("%v %q: %d bytes of %d", ok, ending, len(small), len(data))
	}
	img, err := jpeg.Decode(bytes.NewReader(small))
	if err != nil {
		t.Fatal(err)
	}
	if size := img.Bounds().Size(); size != image.Pt(1000, 2000) {
		t.Errorf("the size is %v", size)
	}
	// Held to the right, its top left is at the top right.
	if r, _, b, _ := img.At(900, 100).RGBA(); r < b {
		t.Error("it is not turned as the camera was held")
	}
	if r, _, b, _ := img.At(100, 100).RGBA(); r > b {
		t.Error("it is turned the wrong way")
	}
	if bytes.Contains(small, []byte("the place")) {
		t.Error("what the camera wrote is still in it")
	}
	if !bytes.Contains(small, []byte("ICC_PROFILE")) {
		t.Error("its color profile is gone")
	}
}

func TestTurns(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	for turn, want := range map[int]image.Point{1: {0, 0}, 2: {2, 0}, 3: {2, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 2}, 8: {0, 2}} {
		if r, _, _, _ := upright(img, turn).At(want.X, want.Y).RGBA(); r == 0 {
			t.Errorf("turned by %d, the first pixel is not at %v", turn, want)
		}
	}
}

func TestPNG(t *testing.T) {
	if _, ending, ok := Picture(asPNG(t, photo(1000, 800, 255))); !ok || ending != ".jpg" {
		t.Errorf("a photo becomes %v %q", ok, ending)
	}
	if small, ending, ok := Picture(asPNG(t, photo(3000, 500, 128))); !ok || ending != ".png" {
		t.Errorf("a photo one can see through becomes %v %q", ok, ending)
	} else if img, _ := png.Decode(bytes.NewReader(small)); img.(interface{ Opaque() bool }).Opaque() {
		t.Error("one cannot see through it any more")
	}
	screen := image.NewNRGBA(image.Rect(0, 0, 4000, 2400))
	for y := range 2400 {
		for x := range 4000 {
			c := color.NRGBA{255, 255, 255, 255}
			if x/7%3 == 0 && y/9%4 == 0 {
				c = color.NRGBA{20, 20, 20, 255}
			}
			screen.SetNRGBA(x, y, c)
		}
	}
	if _, ending, ok := Picture(asPNG(t, screen)); ok && ending != ".png" {
		t.Errorf("a screenshot becomes %q", ending)
	}
}

// TestLeftAlone gives what must not be touched.
func TestLeftAlone(t *testing.T) {
	var moving bytes.Buffer
	frame := image.NewPaletted(image.Rect(0, 0, 2500, 10), color.Palette{color.Black, color.White})
	if err := gif.EncodeAll(&moving, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{1, 1}}); err != nil {
		t.Fatal(err)
	}
	plain := asPNG(t, photo(1000, 800, 255))
	insert := func(name string) []byte {
		return append(append(append([]byte{}, plain[:33]...), "\x00\x00\x00\x00"+name+"\x00\x00\x00\x00"...), plain[33:]...)
	}
	huge := append([]byte{}, plain...)
	binary.BigEndian.PutUint32(huge[16:], 1<<30)
	small := asJPEG(t, photo(40, 40, 255))
	for name, data := range map[string][]byte{
		"a moving GIF": moving.Bytes(), "a moving PNG": insert("acTL"), "a PNG with a profile": insert("iCCP"), "a PNG that says it is huge": huge,
		"text": []byte("no picture"), "nothing": nil, "half a photo": asJPEG(t, photo(900, 900, 255))[:900], "broken camera data": with(small, segment(0xe1, "Exif\x00\x00II*\x00\xff\xff\xff\xff")),
	} {
		if _, ending, ok := Picture(data); ok && name != "broken camera data" {
			t.Errorf("%s becomes %q", name, ending)
		}
	}
	once, _, ok := Picture(asJPEG(t, photo(900, 900, 255)))
	if !ok {
		t.Fatal("the photo stayed as it was")
	}
	if _, _, again := Picture(once); again {
		t.Error("a small photo loses more each time")
	}
}
