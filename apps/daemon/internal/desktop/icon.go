package desktop

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

var (
	ink    = color.RGBA{0x14, 0x26, 0x1d, 0xff}
	signal = color.RGBA{0xf4, 0xc2, 0x0d, 0xff}
	paper  = color.RGBA{0xfa, 0xfb, 0xf8, 0xff}
)

// markPNG draws the RCAgentX mark: an ink square holding a smaller square
// that is solid yellow when the laptop is reachable and hollow when it is not.
func markPNG(size int, on bool) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), &image.Uniform{ink}, image.Point{}, draw.Src)
	inset := size * 9 / 32
	inner := image.Rect(inset, inset, size-inset, size-inset)
	if on {
		draw.Draw(img, inner, &image.Uniform{signal}, image.Point{}, draw.Src)
	} else {
		stroke := max(size/14, 2)
		draw.Draw(img, inner, &image.Uniform{paper}, image.Point{}, draw.Src)
		draw.Draw(img, inner.Inset(stroke), &image.Uniform{ink}, image.Point{}, draw.Src)
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// ico wraps one PNG in the Windows icon format, which the tray needs.
func ico(pngData []byte, size int) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, []uint16{0, 1, 1}) // reserved, type icon, one image
	buf.Write([]byte{byte(size), byte(size), 0, 0})                // width, height, palette, reserved
	_ = binary.Write(&buf, binary.LittleEndian, []uint16{1, 32})   // planes, bits per pixel
	_ = binary.Write(&buf, binary.LittleEndian, []uint32{uint32(len(pngData)), 22})
	buf.Write(pngData)
	return buf.Bytes()
}
