// Package shrink makes pictures smaller. It works on the device and asks nobody.
package shrink

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
)

const (
	// Edge is the longer side that a picture is made to fit in.
	Edge = 2000
	// quality is that of a JPEG that hardly shows what was left out.
	quality = 82
	// maxPixels keeps a small file that says it is huge from filling the memory.
	maxPixels = 80_000_000
	// worth is the part of its size that a picture must fall to for a loss of detail to pay.
	worth = 0.8
)

// Picture returns a smaller copy of a picture and the ending of its name, or false if it is to stay as it is: because it is small enough already, moves, or could change its colors.
//
// The copy leaves out what a camera writes into a file, such as the place, but is turned the way that says.
func Picture(data []byte) (small []byte, ending string, ok bool) {
	size, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || size.Width <= 0 || size.Height <= 0 || size.Width > maxPixels/size.Height {
		return nil, "", false
	}
	var profile []byte
	turn := 1
	switch kind {
	case "jpeg":
		if size.ColorModel == color.CMYKModel {
			return nil, "", false
		}
		turn, profile = camera(data)
	case "png":
		if chunk(data, "acTL") || chunk(data, "iCCP") {
			return nil, "", false
		}
	default:
		return nil, "", false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", false
	}
	img = fit(img)
	img = upright(img, turn)

	var out bytes.Buffer
	if kind == "png" && (!opaque(img) || drawn(len(data), size)) {
		ending = ".png"
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, img)
	} else {
		ending = ".jpg"
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: quality})
	}
	if err != nil {
		return nil, "", false
	}
	small = out.Bytes()
	if len(profile) > 0 {
		small = append(append(append([]byte{}, small[:2]...), profile...), small[2:]...)
	}
	if float64(len(small)) > worth*float64(len(data)) {
		return nil, "", false
	}
	return small, ending, true
}

// drawn tells a screenshot or a drawing, whose letters a JPEG would blur, from a photo by how well PNG packed it.
func drawn(size int, of image.Config) bool { return size < of.Width*of.Height }

func opaque(img image.Image) bool {
	o, ok := img.(interface{ Opaque() bool })
	return ok && o.Opaque()
}

func fit(img image.Image) image.Image {
	b := img.Bounds()
	longer := max(b.Dx(), b.Dy())
	if longer <= Edge {
		return img
	}
	to := image.Rect(0, 0, max(1, b.Dx()*Edge/longer), max(1, b.Dy()*Edge/longer))
	out := image.NewNRGBA(to)
	draw.CatmullRom.Scale(out, to, img, b, draw.Src, nil)
	return out
}

// upright turns a picture as the camera was held. The numbers are those of EXIF.
func upright(img image.Image, turn int) image.Image {
	if turn < 2 || turn > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	size := image.Rect(0, 0, w, h)
	if turn >= 5 {
		size = image.Rect(0, 0, h, w)
	}
	out := image.NewNRGBA(size)
	for y := range h {
		for x := range w {
			var tx, ty int
			switch turn {
			case 2:
				tx, ty = w-1-x, y
			case 3:
				tx, ty = w-1-x, h-1-y
			case 4:
				tx, ty = x, h-1-y
			case 5:
				tx, ty = y, x
			case 6:
				tx, ty = h-1-y, x
			case 7:
				tx, ty = h-1-y, w-1-x
			case 8:
				tx, ty = y, w-1-x
			}
			out.Set(tx, ty, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}

// camera reads from a JPEG how the camera was held, 1 for upright, and the segments with its color profile.
func camera(data []byte) (turn int, profile []byte) {
	turn = 1
	for at := 2; at+4 <= len(data) && data[at] == 0xff; {
		kind, size := data[at+1], int(binary.BigEndian.Uint16(data[at+2:]))
		if kind == 0xda || size < 2 || at+2+size > len(data) {
			break
		}
		body := data[at+4 : at+2+size]
		switch {
		case kind == 0xe1 && bytes.HasPrefix(body, []byte("Exif\x00\x00")):
			turn = orientation(body[6:])
		case kind == 0xe2 && bytes.HasPrefix(body, []byte("ICC_PROFILE\x00")):
			profile = append(profile, data[at:at+2+size]...)
		}
		at += 2 + size
	}
	return turn, profile
}

func orientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.LittleEndian
	if tiff[0] == 'M' {
		order = binary.BigEndian
	}
	at := int64(order.Uint32(tiff[4:]))
	if at+2 > int64(len(tiff)) {
		return 1
	}
	for i := range int64(order.Uint16(tiff[at:])) {
		entry := at + 2 + i*12
		if entry+12 > int64(len(tiff)) {
			break
		}
		if order.Uint16(tiff[entry:]) == 0x0112 {
			if n := int(order.Uint16(tiff[entry+8:])); n >= 1 && n <= 8 {
				return n
			}
			break
		}
	}
	return 1
}

// chunk reports whether a PNG has a chunk of a kind before its pixels.
func chunk(data []byte, name string) bool {
	for at := int64(8); at+8 <= int64(len(data)); {
		size, kind := int64(binary.BigEndian.Uint32(data[at:])), string(data[at+4:at+8])
		if kind == name {
			return true
		}
		if kind == "IDAT" {
			return false
		}
		at += 12 + size
	}
	return false
}
