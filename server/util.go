package main

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

func domColor(img *image.NRGBA) uint32 {
	if img == nil {
		return 0x2B2D31
	}
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return 0x2B2D31
	}
	var bins [4096]uint32
	total := int64(w) * int64(h)
	step := int64(1)
	if total > 4096 {
		step = total / 4096
	}
	var rs, gs, bs, n uint64
	var best uint32
	for i := int64(0); i < total; i += step {
		x := int(i % int64(w))
		y := int(i / int64(w))
		idx := img.PixOffset(img.Rect.Min.X+x, img.Rect.Min.Y+y)
		r := img.Pix[idx]
		g := img.Pix[idx+1]
		b := img.Pix[idx+2]
		a := img.Pix[idx+3]
		if a < 128 {
			continue
		}
		bin := uint32(r>>4)<<8 | uint32(g>>4)<<4 | uint32(b>>4)
		bins[bin]++
		if bins[bin] > bins[best] {
			best = bin
		}
		rs += uint64(r)
		gs += uint64(g)
		bs += uint64(b)
		n++
	}
	if n == 0 {
		return 0x2B2D31
	}
	br := uint64((best >> 8) & 0xF)
	bg := uint64((best >> 4) & 0xF)
	bb := uint64(best & 0xF)
	mr := rs / n
	mg := gs / n
	mb := bs / n
	r := (mr + br*17) / 2
	g := (mg + bg*17) / 2
	b := (mb + bb*17) / 2
	return uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

func ocrText(ctx context.Context, b []byte) string {
	if len(b) == 0 {
		return ""
	}
	ext := ".png"
	switch {
	case bytes.HasPrefix(b, []byte{0x89, 'P', 'N', 'G'}):
		ext = ".png"
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		ext = ".jpg"
	case bytes.HasPrefix(b, []byte("GIF8")):
		ext = ".gif"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		ext = ".webp"
	case bytes.HasPrefix(b, []byte("BM")):
		ext = ".bmp"
	case bytes.HasPrefix(b, []byte("II*\x00")) || bytes.HasPrefix(b, []byte("MM\x00*")):
		ext = ".tiff"
	}
	f, err := os.CreateTemp("", "ocr-*"+ext)
	if err != nil {
		return ""
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return ""
	}
	if err := f.Close(); err != nil {
		return ""
	}
	args := []string{f.Name(), "stdout"}
	if dir := os.Getenv("TESSDATA_DIR"); dir != "" {
		args = append(args, "--tessdata-dir", dir)
	}
	out, err := exec.CommandContext(ctx, "tesseract", args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func hZip(ctx context.Context, p P) any {
	assets := arr(p, "assets")
	if len(assets) > 100 {
		assets = assets[:100]
	}
	type zipRes struct {
		fname string
		data  []byte
		ok    bool
	}
	results := make([]zipRes, len(assets))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, aAny := range assets {
		a := renderP(aAny)
		url := str(a, "url")
		fname := "file"
		if v, ok := a["filename"].(string); ok {
			fname = v
		}
		wg.Add(1)
		go func(idx int, u string, fn string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			_, b, _, err := fetch(ctx, u)
			if err != nil {
				return
			}
			results[idx] = zipRes{fname: fn, data: b, ok: true}
		}(i, url, fname)
	}
	wg.Wait()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, r := range results {
		if !r.ok {
			continue
		}
		w, err := zw.Create(r.fname)
		if err != nil {
			continue
		}
		_, _ = w.Write(r.data)
	}
	_ = zw.Close()
	return rawImg{buf.Bytes(), "application/zip"}
}

func hDominant(ctx context.Context, p P) any {
	url := str(p, "url")
	col := uint32(0x2B2D31)
	status, b, _, err := fetch(ctx, url)
	if err == nil && status == 200 {
		if img := decodeImg(b); img != nil {
			if len(b) > 1000000 {
				iw := img.Bounds().Dx()
				ih := img.Bounds().Dy()
				if iw > 0 {
					th := int(int64(ih) * 512 / int64(iw))
					if th < 1 {
						th = 1
					}
					img = resizeImg(img, 512, th)
				}
			}
			col = domColor(img)
		}
	}
	return P{"color": col, "hex": fmt.Sprintf("#%06x", col)}
}

func hOcr(ctx context.Context, p P) any {
	url := str(p, "url")
	var data []byte
	if url != "" {
		status, b, _, err := fetch(ctx, url)
		if err != nil || status != 200 {
			return errJ("download failed")
		}
		data = b
	} else if v, ok := p["data_b64"].(string); ok {
		b, err := b64dec(v)
		if err != nil {
			return errJ("bad base64")
		}
		data = b
	} else {
		return errJ("url or data_b64 is required")
	}
	return P{"text": ocrText(ctx, data)}
}

func hSvg(ctx context.Context, p P) any {
	code := str(p, "code")
	if !strings.Contains(strings.ToLower(code), "<svg") || !strings.Contains(code, "<svg") {
		return errJ("bad svg")
	}
	if !strings.Contains(code, "xmlns") {
		code = strings.Replace(code, "<svg", `<svg xmlns="http://www.w3.org/2000/svg"`, 1)
	}
	icon, err := oksvg.ReadIconStream(strings.NewReader(code))
	if err != nil || icon == nil || !strings.Contains(code, "<svg") {
		return errJ("bad svg")
	}
	w := int(icon.ViewBox.W)
	if w < 1 {
		w = 1
	}
	h := int(icon.ViewBox.H)
	if h < 1 {
		h = 1
	}
	if int64(w)*int64(h) > 16<<20 {
		return errJ("pixmap failed")
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if icon.ViewBox.W > 0 && icon.ViewBox.H > 0 {
		icon.SetTarget(0, 0, float64(w), float64(h))
	}
	raster := rasterx.NewDasher(w, h, rasterx.NewScannerGV(w, h, img, img.Bounds()))
	icon.Draw(raster, 1.0)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return errJ("encode failed")
	}
	return rawImg{buf.Bytes(), "image/png"}
}
