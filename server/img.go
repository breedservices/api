package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	_ "image/gif"
	_ "image/jpeg"
)

func b64enc(b []byte) string {
	return base64.StdEncoding.EncodeToString(b)
}

func b64dec(s string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(s)
}

func toNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok {
		return n
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out
}

func decodeImg(b []byte) *image.NRGBA {
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	return toNRGBA(img)
}

func pngBytes(img *image.NRGBA) []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func resizeImg(img *image.NRGBA, w, h int) *image.NRGBA {
	if w <= 0 {
		w = 1
	}
	if h <= 0 {
		h = 1
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	return out
}

func circleImg(img *image.NRGBA, size int) *image.NRGBA {
	r := resizeImg(img, size, size)
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	circleCopy(out, r, size)
	return out
}

func fontsDir() string {
	if d := os.Getenv("FONTS_DIR"); d != "" {
		return d
	}
	if d := cfgGet("fonts_dir"); d != "" {
		return d
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "fonts")
		if _, err := os.Stat(p); err == nil {
			return p
		}
		p = filepath.Join(filepath.Dir(exe), "..", "fonts")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "fonts"
}

func fontBytes(name string) []byte {
	dir := fontsDir()
	for _, n := range []string{name, "poppins.semibold.ttf", "Banita.ttf", "Qilka-Bold copy.otf"} {
		if b, err := os.ReadFile(filepath.Join(dir, n)); err == nil && len(b) > 0 {
			return b
		}
	}
	return nil
}

var faceCache sync.Map

func fontFace(name string, size float64) font.Face {
	key := fmt.Sprintf("%s|%g", name, size)
	if v, ok := faceCache.Load(key); ok {
		return v.(font.Face)
	}
	b := fontBytes(name)
	if b == nil {
		return basicfont.Face7x13
	}
	f, err := opentype.Parse(b)
	if err != nil {
		f2, err2 := sfnt.Parse(b)
		if err2 != nil {
			return basicfont.Face7x13
		}
		f = f2
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72})
	if err != nil {
		return basicfont.Face7x13
	}
	faceCache.Store(key, face)
	return face
}

func lineH(size float64) int {
	return int(size + 12)
}

func wrapText(name string, size float64, text string, maxW int) []string {
	var lines []string
	cur := ""
	for _, word := range strings.Split(text, " ") {
		t := word
		if cur != "" {
			t = cur + " " + word
		}
		if textW(name, size, t) > maxW && cur != "" {
			lines = append(lines, cur)
			cur = word
		} else {
			cur = t
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

func textW(name string, size float64, text string) int {
	face := fontFace(name, size)
	return int(font.MeasureString(face, text) >> 6)
}

func drawText(img *image.NRGBA, name string, size float64, x, y int, c color.NRGBA, text string) int {
	face := fontFace(name, size)
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(c),
		Face: face,
		Dot:  fixed.P(x, y+int(face.Metrics().Ascent>>6)),
	}
	d.DrawString(text)
	return x + int(font.MeasureString(face, text)>>6)
}
