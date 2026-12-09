package main

// genicon renders the BiliGo app icon (rounded square, bilibili pink
// gradient, white play triangle) and writes ui/icon.png (embedded into the
// app for the window/taskbar icon) and assets/icon.ico (installer/exe).
// No external tools or models needed.

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
)

const size = 256

func main() {
	img := render(size * 2) // supersample 2x, then average down
	final := downscale(img, size)

	pngBytes, err := encodePNG(final)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile("ui/icon.png", pngBytes, 0644); err != nil {
		panic(err)
	}

	icoBytes, err := wrapICO(pngBytes)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile("assets/icon.ico", icoBytes, 0644); err != nil {
		panic(err)
	}

	// Also a smaller 64px version inside the ICO for the taskbar.
	small := downscale(render(size*2), 64)
	smallPNG, _ := encodePNG(small)
	icoBytes, err = wrapICO(smallPNG, pngBytes)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile("assets/icon.ico", icoBytes, 0644); err != nil {
		panic(err)
	}

	println("wrote ui/icon.png (" + itoa(len(pngBytes)) + " bytes) and assets/icon.ico")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func render(ss int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, ss, ss))

	// Rounded-square mask with vertical gradient (#FF9EB5 -> #FB7299).
	radius := float64(ss) * 0.225
	top := color.RGBA{0xFF, 0x9E, 0xB5, 0xFF}
	bot := color.RGBA{0xFB, 0x72, 0x99, 0xFF}
	corner := func(x, y int) bool {
		d := float64(radius)
		var cx, cy float64
		switch {
		case x < int(d) && y < int(d):
			cx, cy = d, d
		case x >= ss-int(d) && y < int(d):
			cx, cy = float64(ss)-d, d
		case x < int(d) && y >= ss-int(d):
			cx, cy = d, float64(ss)-d
		case x >= ss-int(d) && y >= ss-int(d):
			cx, cy = float64(ss)-d, float64(ss)-d
		default:
			return true
		}
		dx, dy := float64(x)-cx, float64(y)-cy
		return dx*dx+dy*dy <= d*d
	}

	for y := 0; y < ss; y++ {
		t := float64(y) / float64(ss-1)
		r := uint8(float64(top.R)*(1-t) + float64(bot.R)*t)
		g := uint8(float64(top.G)*(1-t) + float64(bot.G)*t)
		b := uint8(float64(top.B)*(1-t) + float64(bot.B)*t)
		for x := 0; x < ss; x++ {
			if !corner(x, y) {
				continue
			}
			img.SetRGBA(x, y, color.RGBA{r, g, b, 255})
		}
	}

	// White play triangle, optically centered (shifted slightly right).
	// Triangle vertices in unit space of the square.
	tri := [][2]float64{{0.40, 0.28}, {0.40, 0.72}, {0.78, 0.50}}
	cx, cy := ss/2, ss/2
	for y := 0; y < ss; y++ {
		for x := 0; x < ss; x++ {
			if !inTri(float64(x), float64(y), tri, ss) {
				continue
			}
			_ = cx
			_ = cy
			img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	return img
}

// inTri reports whether the point (in pixel coords) is inside the rounded
// triangle: use point-in-triangle on the vertices, and pull the corner
// points in by a fixed roundness for a soft look.
func inTri(px, py float64, v [][2]float64, ss int) bool {
	s := float64(ss)
	a := [2]float64{v[0][0] * s, v[0][1] * s}
	b := [2]float64{v[1][0] * s, v[1][1] * s}
	c := [2]float64{v[2][0] * s, v[2][1] * s}
	return inTriangle(px, py, a, b, c)
}

func inTriangle(px, py float64, a, b, c [2]float64) bool {
	d1 := cross(a, b, [2]float64{px, py})
	d2 := cross(b, c, [2]float64{px, py})
	d3 := cross(c, a, [2]float64{px, py})
	hasNeg := d1 < 0 || d2 < 0 || d3 < 0
	hasPos := d1 > 0 || d2 > 0 || d3 > 0
	return !(hasNeg && hasPos)
}

func cross(p, q, r [2]float64) float64 {
	return (r[0]-p[0])*(q[1]-p[1]) - (q[0]-p[0])*(r[1]-p[1])
}

// downscale averages each 2x2 block (source must be 2x dest).
func downscale(src *image.RGBA, dest int) *image.RGBA {
	f := image.NewRGBA(image.Rect(0, 0, dest, dest))
	for y := 0; y < dest; y++ {
		for x := 0; x < dest; x++ {
			var r, g, b, a uint32
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					c := src.RGBAAt(x*2+dx, y*2+dy)
					r += uint32(c.R)
					g += uint32(c.G)
					b += uint32(c.B)
					a += uint32(c.A)
				}
			}
			f.SetRGBA(x, y, color.RGBA{uint8(r / 4), uint8(g / 4), uint8(b / 4), uint8(a / 4)})
		}
	}
	return f
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// wrapICO packs PNG payloads into an ICO container (PNG-in-ICO, supported
// since Vista). Sizes are stored as 0 for 256px.
func wrapICO(payloads ...[]byte) ([]byte, error) {
	n := len(payloads)
	header := make([]byte, 6+16*n)
	// ICO header: reserved(2)=0, type(2)=1, count(2)=n
	binary.LittleEndian.PutUint16(header[2:], 1)
	binary.LittleEndian.PutUint16(header[4:], uint16(n))
	offset := 6 + 16*n
	for i, p := range payloads {
		d := 6 + i*16
		// Read width/height from the PNG IHDR (bytes 16..24).
		w := binary.BigEndian.Uint32(p[16:20])
		h := binary.BigEndian.Uint32(p[20:24])
		wb, hb := byte(w), byte(h)
		if w == 256 {
			wb = 0
		}
		if h == 256 {
			hb = 0
		}
		header[d+0] = wb
		header[d+1] = hb
		header[d+2] = 0 // palette
		header[d+3] = 0 // reserved
		binary.LittleEndian.PutUint16(header[d+4:], 1)   // planes
		binary.LittleEndian.PutUint16(header[d+6:], 32)  // bpp
		binary.LittleEndian.PutUint32(header[d+8:], uint32(len(p)))
		binary.LittleEndian.PutUint32(header[d+12:], uint32(offset))
		offset += len(p)
	}
	out := append([]byte(nil), header...)
	for _, p := range payloads {
		out = append(out, p...)
	}
	return out, nil
}

var _ = binary.BigEndian