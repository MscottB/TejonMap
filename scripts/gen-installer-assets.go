//go:build ignore

// Command gen-installer-assets generates branded 24-bit uncompressed BMP assets
// for TejonMap's NSIS Windows installer from build/appicon.png using Go stdlib only.
package main

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	icon, err := loadPNG(filepath.Join("build", "appicon.png"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "load build/appicon.png: %v\n", err)
		os.Exit(1)
	}

	outDir := filepath.Join("build", "windows", "installer", "assets")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "create %s: %v\n", outDir, err)
		os.Exit(1)
	}

	welcome := buildWelcomeBitmap(icon)
	if err := writeBMP24(filepath.Join(outDir, "welcome.bmp"), welcome); err != nil {
		fmt.Fprintf(os.Stderr, "write welcome.bmp: %v\n", err)
		os.Exit(1)
	}

	header := buildHeaderBitmap(icon)
	if err := writeBMP24(filepath.Join(outDir, "header.bmp"), header); err != nil {
		fmt.Fprintf(os.Stderr, "write header.bmp: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("OK: generated build/windows/installer/assets/welcome.bmp (164x314) and header.bmp (150x57)")
}

func loadPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return img, nil
}

func buildWelcomeBitmap(icon image.Image) *image.RGBA {
	const w, h = 164, 314
	dst := image.NewRGBA(image.Rect(0, 0, w, h))

	// Brand navy vertical gradient (#1E2B3C -> #14202E)
	top := color.RGBA{R: 0x1E, G: 0x2B, B: 0x3C, A: 0xFF}
	bot := color.RGBA{R: 0x14, G: 0x20, B: 0x2E, A: 0xFF}
	emerald := color.RGBA{R: 0x0F, G: 0xA9, B: 0x68, A: 0xFF}
	emeraldDark := color.RGBA{R: 0x09, G: 0x7D, B: 0x4C, A: 0xFF}
	cardFill := color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	subtleLine := color.RGBA{R: 0x2A, G: 0x3D, B: 0x54, A: 0xFF}

	for y := 0; y < h; y++ {
		t := float64(y) / float64(h-1)
		c := lerpColor(top, bot, t)
		for x := 0; x < w; x++ {
			dst.SetRGBA(x, y, c)
		}
	}

	// Subtle geometric grid accent in lower third
	for y := 196; y < h; y += 18 {
		for x := 14; x < w-10; x++ {
			dst.SetRGBA(x, y, subtleLine)
		}
	}
	for x := 24; x < w-10; x += 24 {
		for y := 196; y < h-18; y++ {
			dst.SetRGBA(x, y, subtleLine)
		}
	}

	// Left emerald brand bar (6 px)
	for y := 0; y < h; y++ {
		c := emerald
		if y > h/2 {
			c = lerpColor(emerald, emeraldDark, float64(y-h/2)/float64(h/2))
		}
		for x := 0; x < 6; x++ {
			dst.SetRGBA(x, y, c)
		}
	}

	// Rounded badge card for the TejonMap icon
	const cardSize = 104
	const cardX = (w-cardSize)/2 + 3
	const cardY = 44
	drawRoundedRect(dst, cardX-2, cardY-2, cardSize+4, cardSize+4, 16, emerald)
	drawRoundedRect(dst, cardX, cardY, cardSize, cardSize, 14, cardFill)

	// Composite scaled icon centered inside badge card
	const iconSize = 86
	scaled := scaleBilinear(icon, iconSize, iconSize)
	compositeOver(dst, scaled, cardX+(cardSize-iconSize)/2, cardY+(cardSize-iconSize)/2)

	// Clean emerald accent bars under the badge
	drawRoundedRect(dst, 36, 168, 96, 4, 2, emerald)
	drawRoundedRect(dst, 54, 180, 60, 3, 1, emeraldDark)

	// Bottom subtle emerald strip
	for y := h - 4; y < h; y++ {
		for x := 6; x < w; x++ {
			dst.SetRGBA(x, y, emeraldDark)
		}
	}

	return dst
}

func buildHeaderBitmap(icon image.Image) *image.RGBA {
	const w, h = 150, 57
	dst := image.NewRGBA(image.Rect(0, 0, w, h))

	white := color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	navy := color.RGBA{R: 0x1E, G: 0x2B, B: 0x3C, A: 0xFF}
	emerald := color.RGBA{R: 0x0F, G: 0xA9, B: 0x68, A: 0xFF}
	emeraldDark := color.RGBA{R: 0x09, G: 0x7D, B: 0x4C, A: 0xFF}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.SetRGBA(x, y, white)
		}
	}

	// Right-aligned navy panel with emerald vertical accent
	const panelX = 86
	for y := 0; y < h; y++ {
		for x := panelX; x < w; x++ {
			dst.SetRGBA(x, y, navy)
		}
		for x := panelX; x < panelX+4; x++ {
			dst.SetRGBA(x, y, emerald)
		}
	}

	// Bottom subtle emerald border across header
	for y := h - 2; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.SetRGBA(x, y, emeraldDark)
		}
	}

	// Small crisp white badge + icon inside right panel
	const badgeSize = 40
	const badgeX = panelX + 4 + (w-(panelX+4)-badgeSize)/2
	const badgeY = (h - 2 - badgeSize) / 2
	drawRoundedRect(dst, badgeX, badgeY, badgeSize, badgeSize, 8, white)

	const iconSize = 32
	scaled := scaleBilinear(icon, iconSize, iconSize)
	compositeOver(dst, scaled, badgeX+(badgeSize-iconSize)/2, badgeY+(badgeSize-iconSize)/2)

	return dst
}

func lerpColor(a, b color.RGBA, t float64) color.RGBA {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return color.RGBA{
		R: uint8(math.Round(float64(a.R)*(1-t) + float64(b.R)*t)),
		G: uint8(math.Round(float64(a.G)*(1-t) + float64(b.G)*t)),
		B: uint8(math.Round(float64(a.B)*(1-t) + float64(b.B)*t)),
		A: 0xFF,
	}
}

func drawRoundedRect(dst *image.RGBA, x0, y0, w, h, radius int, c color.RGBA) {
	r := float64(radius)
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			if !image.Pt(x, y).In(dst.Bounds()) {
				continue
			}
			dx := 0.0
			if x < x0+radius {
				dx = float64(x0+radius-x) - 0.5
			} else if x >= x0+w-radius {
				dx = float64(x-(x0+w-radius)) + 0.5
			}
			dy := 0.0
			if y < y0+radius {
				dy = float64(y0+radius-y) - 0.5
			} else if y >= y0+h-radius {
				dy = float64(y-(y0+h-radius)) + 0.5
			}
			if dx*dx+dy*dy <= r*r {
				dst.SetRGBA(x, y, c)
			}
		}
	}
}

func scaleBilinear(src image.Image, dstW, dstH int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	out := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for dy := 0; dy < dstH; dy++ {
		fy := (float64(dy)+0.5)*float64(sh)/float64(dstH) - 0.5
		y0 := int(math.Floor(fy))
		y1 := y0 + 1
		wy := fy - float64(y0)
		y0 = clampInt(y0, 0, sh-1)
		y1 = clampInt(y1, 0, sh-1)

		for dx := 0; dx < dstW; dx++ {
			fx := (float64(dx)+0.5)*float64(sw)/float64(dstW) - 0.5
			x0 := int(math.Floor(fx))
			x1 := x0 + 1
			wx := fx - float64(x0)
			x0 = clampInt(x0, 0, sw-1)
			x1 = clampInt(x1, 0, sw-1)

			c00 := rgbaAt(src, sb.Min.X+x0, sb.Min.Y+y0)
			c10 := rgbaAt(src, sb.Min.X+x1, sb.Min.Y+y0)
			c01 := rgbaAt(src, sb.Min.X+x0, sb.Min.Y+y1)
			c11 := rgbaAt(src, sb.Min.X+x1, sb.Min.Y+y1)

			blend := func(v00, v10, v01, v11 uint8) uint8 {
				top := float64(v00)*(1-wx) + float64(v10)*wx
				bot := float64(v01)*(1-wx) + float64(v11)*wx
				return uint8(clampInt(int(math.Round(top*(1-wy)+bot*wy)), 0, 255))
			}

			out.SetRGBA(dx, dy, color.RGBA{
				R: blend(c00.R, c10.R, c01.R, c11.R),
				G: blend(c00.G, c10.G, c01.G, c11.G),
				B: blend(c00.B, c10.B, c01.B, c11.B),
				A: blend(c00.A, c10.A, c01.A, c11.A),
			})
		}
	}
	return out
}

func rgbaAt(img image.Image, x, y int) color.RGBA {
	r, g, b, a := img.At(x, y).RGBA()
	return color.RGBA{
		R: uint8(r >> 8),
		G: uint8(g >> 8),
		B: uint8(b >> 8),
		A: uint8(a >> 8),
	}
}

func compositeOver(dst, src *image.RGBA, offX, offY int) {
	sb := src.Bounds()
	for y := sb.Min.Y; y < sb.Max.Y; y++ {
		for x := sb.Min.X; x < sb.Max.X; x++ {
			dx, dy := offX+x-sb.Min.X, offY+y-sb.Min.Y
			if !image.Pt(dx, dy).In(dst.Bounds()) {
				continue
			}
			sc := src.RGBAAt(x, y)
			if sc.A == 0 {
				continue
			}
			if sc.A == 255 {
				dst.SetRGBA(dx, dy, sc)
				continue
			}
			dc := dst.RGBAAt(dx, dy)
			a := float64(sc.A) / 255.0
			inv := 1.0 - a
			dst.SetRGBA(dx, dy, color.RGBA{
				R: uint8(clampInt(int(math.Round(float64(sc.R)*a+float64(dc.R)*inv)), 0, 255)),
				G: uint8(clampInt(int(math.Round(float64(sc.G)*a+float64(dc.G)*inv)), 0, 255)),
				B: uint8(clampInt(int(math.Round(float64(sc.B)*a+float64(dc.B)*inv)), 0, 255)),
				A: 0xFF,
			})
		}
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// writeBMP24 encodes img as an uncompressed 24-bit BI_RGB Windows BMP (bottom-up scanlines, 4-byte row padding).
func writeBMP24(path string, img *image.RGBA) error {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	rowBytes := w * 3
	padding := (4 - (rowBytes % 4)) % 4
	stride := rowBytes + padding
	pixelDataSize := stride * h
	const fileHeaderSize = 14
	const dibHeaderSize = 40
	fileSize := fileHeaderSize + dibHeaderSize + pixelDataSize

	buf := make([]byte, fileSize)
	// BITMAPFILEHEADER
	buf[0] = 'B'
	buf[1] = 'M'
	binary.LittleEndian.PutUint32(buf[2:6], uint32(fileSize))
	binary.LittleEndian.PutUint32(buf[10:14], uint32(fileHeaderSize+dibHeaderSize))

	// BITMAPINFOHEADER
	binary.LittleEndian.PutUint32(buf[14:18], dibHeaderSize)
	binary.LittleEndian.PutUint32(buf[18:22], uint32(w))
	binary.LittleEndian.PutUint32(buf[22:26], uint32(h))
	binary.LittleEndian.PutUint16(buf[26:28], 1)  // planes
	binary.LittleEndian.PutUint16(buf[28:30], 24) // bpp
	binary.LittleEndian.PutUint32(buf[30:34], 0)  // BI_RGB
	binary.LittleEndian.PutUint32(buf[34:38], uint32(pixelDataSize))
	binary.LittleEndian.PutUint32(buf[38:42], 2835) // 72 DPI
	binary.LittleEndian.PutUint32(buf[42:46], 2835)

	offset := fileHeaderSize + dibHeaderSize
	for y := h - 1; y >= 0; y-- {
		rowStart := offset + (h-1-y)*stride
		for x := 0; x < w; x++ {
			c := img.RGBAAt(b.Min.X+x, b.Min.Y+y)
			p := rowStart + x*3
			buf[p+0] = c.B
			buf[p+1] = c.G
			buf[p+2] = c.R
		}
	}

	return os.WriteFile(path, buf, 0o644)
}
