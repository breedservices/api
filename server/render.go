package main

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	xdraw "golang.org/x/image/draw"
)

type tok struct {
	kind int
	text string
	anim bool
	img  *image.NRGBA
}

type tok2 struct {
	w    int
	text string
	img  *image.NRGBA
}

type encFrame struct {
	img *image.NRGBA
	ms  int
}

func renderSolid(w, h int, c color.NRGBA) *image.NRGBA {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i] = c.R
		img.Pix[i+1] = c.G
		img.Pix[i+2] = c.B
		img.Pix[i+3] = c.A
	}
	return img
}

func renderP(v any) P {
	switch m := v.(type) {
	case P:
		return m
	case map[string]any:
		return P(m)
	}
	return P{}
}

func isEmoji(r rune) bool {
	return r >= 0x1F300 && r <= 0x1FAFF ||
		r >= 0x2600 && r <= 0x27BF ||
		r >= 0x2B00 && r <= 0x2BFF ||
		r >= 0x2300 && r <= 0x23FF ||
		r >= 0x25A0 && r <= 0x25FF ||
		r >= 0x2190 && r <= 0x21FF
}

func emojiPngDiscord(ctx context.Context, id string, animated bool) *image.NRGBA {
	ext := "png"
	if animated {
		ext = "gif"
	}
	url := fmt.Sprintf("https://cdn.discordapp.com/emojis/%s.%s?size=128", id, ext)
	_, b, _, err := fetch(ctx, url)
	if err != nil {
		return nil
	}
	return decodeImg(b)
}

func emojiPngUnicode(ctx context.Context, s string) *image.NRGBA {
	var cp []string
	for _, r := range s {
		if r == '\uFE0F' {
			continue
		}
		cp = append(cp, fmt.Sprintf("%x", r))
	}
	if len(cp) == 0 {
		return nil
	}
	url := fmt.Sprintf("https://cdnjs.cloudflare.com/ajax/libs/twemoji/14.0.2/72x72/%s.png", strings.Join(cp, "-"))
	_, b, _, err := fetch(ctx, url)
	if err != nil {
		return nil
	}
	return decodeImg(b)
}

func tokenize(ctx context.Context, text string, emojiSize int) []tok {
	chars := []rune(text)
	var raw []tok
	i := 0
	for i < len(chars) {
		rest := string(chars[i:])
		if strings.HasPrefix(rest, "<a:") || strings.HasPrefix(rest, "<:") {
			if end := strings.Index(rest, ">"); end >= 0 {
				inner := rest[:end+1]
				parts := strings.Split(inner[1:len(inner)-1], ":")
				if len(parts) == 3 && parts[2] != "" {
					raw = append(raw, tok{kind: 1, text: parts[2], anim: parts[0] == "a"})
					i += len([]rune(inner))
					continue
				}
			}
		}
		if isEmoji(chars[i]) {
			raw = append(raw, tok{kind: 2, text: string(chars[i])})
		} else {
			raw = append(raw, tok{kind: 0, text: string(chars[i])})
		}
		i++
	}
	var merged []tok
	for _, t := range raw {
		if t.kind == 0 && len(merged) > 0 && merged[len(merged)-1].kind == 0 {
			merged[len(merged)-1].text += t.text
			continue
		}
		merged = append(merged, t)
	}
	var out []tok
	for _, t := range merged {
		if t.kind == 0 {
			out = append(out, tok{kind: 0, text: t.text})
			continue
		}
		var img *image.NRGBA
		if t.kind == 1 {
			img = emojiPngDiscord(ctx, t.text, t.anim)
		} else {
			img = emojiPngUnicode(ctx, t.text)
		}
		if img != nil {
			out = append(out, tok{kind: 2, img: resizeImg(img, emojiSize, emojiSize)})
		}
	}
	return out
}

func wrapTokens(toks []tok, fontName string, fontSize int, maxW int) [][]tok2 {
	var lines [][]tok2
	var cur []tok2
	cx := 0
	for _, t := range toks {
		if t.kind == 2 {
			w := fontSize + 2
			if cx+w > maxW && len(cur) > 0 {
				lines = append(lines, cur)
				cur = nil
				cx = 0
			}
			cur = append(cur, tok2{w: w, img: t.img})
			cx += w
			continue
		}
		words := strings.Split(t.text, " ")
		for j, word := range words {
			ww := word
			if j+1 < len(words) {
				ww = word + " "
			}
			w := textW(fontName, float64(fontSize), ww)
			if cx+w > maxW && len(cur) > 0 {
				lines = append(lines, cur)
				cur = nil
				cx = 0
			}
			cur = append(cur, tok2{w: w, text: ww})
			cx += w
		}
	}
	if len(cur) > 0 {
		lines = append(lines, cur)
	}
	return lines
}

func captionBar(ctx context.Context, width int, text string, fontSize int) *image.NRGBA {
	fontName := "impact.ttf"
	pad := 6
	maxW := width - pad*2
	if maxW < 0 {
		maxW = 0
	}
	lines := wrapTokens(tokenize(ctx, text, fontSize), fontName, fontSize, maxW)
	lh := fontSize + 6
	h := len(lines)*lh + pad*2
	if h < 10 {
		h = 10
	}
	bar := renderSolid(width, h, color.NRGBA{255, 255, 255, 255})
	y := pad
	for _, line := range lines {
		lw := 0
		for _, t := range line {
			lw += t.w
		}
		x := width - lw
		if x < 0 {
			x = 0
		}
		x /= 2
		for _, t := range line {
			if t.img != nil {
				pasteImg(bar, t.img, x, y+(lh-fontSize)/2)
			} else {
				drawText(bar, fontName, float64(fontSize), x, y, color.NRGBA{0, 0, 0, 255}, t.text)
			}
		}
		y += lh
	}
	return bar
}

func encodeGif(frames []encFrame) []byte {
	if len(frames) == 0 {
		return nil
	}
	g := &gif.GIF{LoopCount: 0}
	for _, f := range frames {
		if f.img == nil {
			return nil
		}
		ms := f.ms
		if ms < 20 {
			ms = 20
		}
		pal := image.NewPaletted(f.img.Bounds(), palette.Plan9)
		xdraw.FloydSteinberg.Draw(pal, pal.Bounds(), f.img, image.Point{})
		g.Image = append(g.Image, pal)
		g.Delay = append(g.Delay, ms/10)
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		return nil
	}
	if buf.Len() == 0 {
		return nil
	}
	return buf.Bytes()
}

func ffmpegBin() string {
	var cands []string
	if e := os.Getenv("IMAGEIO_FFMPEG_EXE"); e != "" {
		cands = append(cands, e)
	}
	cands = append(cands, "ffmpeg")
	for _, c := range cands {
		if err := exec.Command(c, "-version").Run(); err == nil {
			return c
		}
	}
	return ""
}

func ffmpegFrames(ctx context.Context, input []byte) []encFrame {
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("cap_%d", time.Now().UnixNano()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	defer os.RemoveAll(dir)
	inp := filepath.Join(dir, "in.mp4")
	if err := os.WriteFile(inp, input, 0o644); err != nil {
		return nil
	}
	ff := ffmpegBin()
	if ff == "" {
		return nil
	}
	pat := filepath.Join(dir, "f%03d.png")
	cmd := exec.CommandContext(ctx, ff, "-y", "-i", inp, "-t", "30", "-vf", "fps=10,scale=480:-1", pat)
	if err := cmd.Run(); err != nil {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var paths []string
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".png" {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(paths)
	if len(paths) > 300 {
		paths = paths[:300]
	}
	var out []encFrame
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if img := decodeImg(b); img != nil {
			out = append(out, encFrame{img: img, ms: 100})
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func ffmpegVid2Gif(ctx context.Context, data []byte) []byte {
	ff := ffmpegBin()
	if ff == "" {
		return nil
	}
	cmd := exec.CommandContext(ctx, ff, "-i", "pipe:0", "-t", "30", "-vf", "fps=12,scale=480:-1:flags=lanczos,split[s0][s1];[s0]palettegen[p];[s1][p]paletteuse", "-f", "gif", "pipe:1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil
	}
	var outBuf bytes.Buffer
	var errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		return nil
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = stdin.Write(data)
		_ = stdin.Close()
	}()
	runErr := cmd.Wait()
	<-done
	if runErr != nil {
		return nil
	}
	if outBuf.Len() == 0 {
		return nil
	}
	return outBuf.Bytes()
}

func isGIF(b []byte) bool {
	return len(b) > 3 && b[0] == 'G' && b[1] == 'I' && b[2] == 'F'
}

func isMP4(b []byte) bool {
	return len(b) > 12 && string(b[4:8]) == "ftyp"
}

func looksLikeVideo(data []byte, contentType string) bool {
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		return true
	}
	if len(data) >= 4 && (string(data[:4]) == "\x1a\x45\xdf\xa3" || string(data[:4]) == "RIFF") {
		return true
	}
	if len(data) >= 4 && string(data[:4]) == "OggS" {
		return true
	}
	return strings.Contains(contentType, "video/") || strings.Contains(contentType, "application/mp4") || strings.Contains(contentType, "video/mp4")
}

func fetchVideoBytes(ctx context.Context, p P, url string) ([]byte, string, string, string, bool) {
	status, first, ct, err := fetch(ctx, url)
	if err != nil || status != 200 {
		return nil, "", "download failed", "", false
	}
	if looksLikeVideo(first, ct) {
		return first, ct, "", "", true
	}
	prefix := dlPrefix("vid2gif_in")
	dl := renderP(downloadVideo(ctx, p, prefix, false))
	if path, ok := dl["path"].(string); ok {
		b, err := os.ReadFile(path)
		_ = os.Remove(path)
		if err != nil {
			return nil, "", "extracted read failed", err.Error(), false
		}
		if len(b) == 0 {
			return nil, "", "extracted video is empty", "", false
		}
		return b, "video/mp4", "", "", true
	}
	msg := str(dl, "error")
	if msg == "" {
		msg = "video extraction failed"
	}
	return nil, "", "unsupported video source", msg, false
}

func fetchAvatar(ctx context.Context, url string) *image.NRGBA {
	hi := url
	if strings.Contains(url, "discordapp.com") {
		if idx := strings.Index(url, "size="); idx >= 0 {
			hi = url[:idx] + "size=512"
		} else {
			hi = url + "?size=512"
		}
	}
	_, b, _, err := fetch(ctx, hi)
	if err != nil || len(b) == 0 {
		return nil
	}
	return decodeImg(b)
}

func levFontName(bold bool) string {
	if bold {
		return "Qilka-Bold copy.otf"
	}
	return "poppins.semibold.ttf"
}

func boxBlurImg(img *image.NRGBA, radius int) *image.NRGBA {
	if img == nil || radius <= 0 {
		return img
	}
	blurAxis := func(src *image.NRGBA, horiz bool) *image.NRGBA {
		w := src.Bounds().Dx()
		h := src.Bounds().Dy()
		out := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				var s [4]int
				cnt := 0
				for d := -radius; d <= radius; d++ {
					xx, yy := x, y
					if horiz {
						xx += d
						if xx < 0 || xx >= w {
							continue
						}
					} else {
						yy += d
						if yy < 0 || yy >= h {
							continue
						}
					}
					idx := src.PixOffset(src.Rect.Min.X+xx, src.Rect.Min.Y+yy)
					s[0] += int(src.Pix[idx])
					s[1] += int(src.Pix[idx+1])
					s[2] += int(src.Pix[idx+2])
					s[3] += int(src.Pix[idx+3])
					cnt++
				}
				idx := out.PixOffset(x, y)
				for c := 0; c < 4; c++ {
					out.Pix[idx+c] = uint8(s[c] / cnt)
				}
			}
		}
		return out
	}
	cur := img
	for pass := 0; pass < 3; pass++ {
		cur = blurAxis(cur, true)
		cur = blurAxis(cur, false)
	}
	return cur
}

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

func grayImg(img *image.NRGBA) {
	if img == nil {
		return
	}
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := img.PixOffset(img.Rect.Min.X+x, img.Rect.Min.Y+y)
			v := uint8((int(img.Pix[idx])*77 + int(img.Pix[idx+1])*150 + int(img.Pix[idx+2])*29) >> 8)
			img.Pix[idx] = v
			img.Pix[idx+1] = v
			img.Pix[idx+2] = v
		}
	}
}

func gradAvatar(dst, av *image.NRGBA, r, g, b uint8, transp int, flip bool) {
	if dst == nil || av == nil {
		return
	}
	if transp < 0 {
		transp = 0
	}
	if transp > 280 {
		transp = 280
	}
	aw := av.Bounds().Dx()
	ah := av.Bounds().Dy()
	dw := dst.Bounds().Dx()
	dh := dst.Bounds().Dy()
	w := min(aw, dw)
	h := min(ah, dh)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			alpha := 0
			if flip {
				alpha = transp - x
			} else {
				alpha = transp - (aw - 1 - x)
			}
			if alpha < 0 {
				alpha = 0
			}
			if alpha > 255 {
				alpha = 255
			}
			sidx := av.PixOffset(av.Rect.Min.X+x, av.Rect.Min.Y+y)
			didx := dst.PixOffset(dst.Rect.Min.X+x, dst.Rect.Min.Y+y)
			dst.Pix[didx] = uint8((int(av.Pix[sidx])*(255-alpha) + int(r)*alpha) / 255)
			dst.Pix[didx+1] = uint8((int(av.Pix[sidx+1])*(255-alpha) + int(g)*alpha) / 255)
			dst.Pix[didx+2] = uint8((int(av.Pix[sidx+2])*(255-alpha) + int(b)*alpha) / 255)
			dst.Pix[didx+3] = av.Pix[sidx+3]
		}
	}
}

func ocrText(b []byte) string {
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
	out, err := exec.Command("tesseract", args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

func pasteImg(dst, src *image.NRGBA, x, y int) {
	if dst == nil || src == nil {
		return
	}
	dw := dst.Bounds().Dx()
	dh := dst.Bounds().Dy()
	sw := src.Bounds().Dx()
	sh := src.Bounds().Dy()
	for sy := 0; sy < sh; sy++ {
		dy := y + sy
		if dy < 0 || dy >= dh {
			continue
		}
		for sx := 0; sx < sw; sx++ {
			dx := x + sx
			if dx < 0 || dx >= dw {
				continue
			}
			sidx := src.PixOffset(src.Rect.Min.X+sx, src.Rect.Min.Y+sy)
			a := uint16(src.Pix[sidx+3])
			if a < 10 {
				continue
			}
			ia := uint16(255) - a
			didx := dst.PixOffset(dst.Rect.Min.X+dx, dst.Rect.Min.Y+dy)
			dst.Pix[didx] = uint8((uint16(dst.Pix[didx])*ia + uint16(src.Pix[sidx])*a) / 255)
			dst.Pix[didx+1] = uint8((uint16(dst.Pix[didx+1])*ia + uint16(src.Pix[sidx+1])*a) / 255)
			dst.Pix[didx+2] = uint8((uint16(dst.Pix[didx+2])*ia + uint16(src.Pix[sidx+2])*a) / 255)
			dst.Pix[didx+3] = 255
		}
	}
}

func fillRect(img *image.NRGBA, x, y, w, h int, c color.NRGBA) {
	if img == nil || w <= 0 || h <= 0 {
		return
	}
	iw := img.Bounds().Dx()
	ih := img.Bounds().Dy()
	x0 := max(0, x)
	y0 := max(0, y)
	x1 := min(iw, x+w)
	y1 := min(ih, y+h)
	for yy := y0; yy < y1; yy++ {
		for xx := x0; xx < x1; xx++ {
			idx := img.PixOffset(img.Rect.Min.X+xx, img.Rect.Min.Y+yy)
			img.Pix[idx] = c.R
			img.Pix[idx+1] = c.G
			img.Pix[idx+2] = c.B
			img.Pix[idx+3] = c.A
		}
	}
}

func roundedRect(img *image.NRGBA, x, y, w, h, r int, c color.NRGBA) {
	if img == nil || w <= 0 || h <= 0 {
		return
	}
	if r < 0 {
		r = 0
	}
	rr := r
	if rr > w/2 {
		rr = w / 2
	}
	if rr > h/2 {
		rr = h / 2
	}
	fillRect(img, x+rr, y, w-2*rr, h, c)
	fillRect(img, x, y+rr, w, h-2*rr, c)
	if rr <= 0 {
		return
	}
	iw := img.Bounds().Dx()
	ih := img.Bounds().Dy()
	disc := func(cx, cy int) {
		for dy := -rr; dy <= rr; dy++ {
			for dx := -rr; dx <= rr; dx++ {
				if dx*dx+dy*dy > rr*rr {
					continue
				}
				px := cx + dx
				py := cy + dy
				if px < 0 || py < 0 || px >= iw || py >= ih {
					continue
				}
				idx := img.PixOffset(img.Rect.Min.X+px, img.Rect.Min.Y+py)
				img.Pix[idx] = c.R
				img.Pix[idx+1] = c.G
				img.Pix[idx+2] = c.B
				img.Pix[idx+3] = c.A
			}
		}
	}
	for _, cx := range []int{x + rr, x + w - rr - 1} {
		for _, cy := range []int{y + rr, y + h - rr - 1} {
			disc(cx, cy)
		}
	}
}

func circleCopy(dst, src *image.NRGBA, size int) {
	if dst == nil || src == nil || size <= 0 {
		return
	}
	dw := dst.Bounds().Dx()
	dh := dst.Bounds().Dy()
	sw := src.Bounds().Dx()
	sh := src.Bounds().Dy()
	center := float32(size) / 2
	c2 := center * center
	limW := min(size, dw)
	limH := min(size, dh)
	for y := 0; y < limH; y++ {
		for x := 0; x < limW; x++ {
			dx := float32(x) - center + 0.5
			dy := float32(y) - center + 0.5
			didx := dst.PixOffset(dst.Rect.Min.X+x, dst.Rect.Min.Y+y)
			if dx*dx+dy*dy <= c2 && x < sw && y < sh {
				sidx := src.PixOffset(src.Rect.Min.X+x, src.Rect.Min.Y+y)
				dst.Pix[didx] = src.Pix[sidx]
				dst.Pix[didx+1] = src.Pix[sidx+1]
				dst.Pix[didx+2] = src.Pix[sidx+2]
				dst.Pix[didx+3] = src.Pix[sidx+3]
			} else {
				dst.Pix[didx] = 0
				dst.Pix[didx+1] = 0
				dst.Pix[didx+2] = 0
				dst.Pix[didx+3] = 0
			}
		}
	}
}

func hCaption(ctx context.Context, p P) any {
	url := str(p, "url")
	text := str(p, "text")
	status, data, ct, err := fetch(ctx, url)
	if err != nil || status != 200 {
		return errJ("download failed")
	}
	animated := isGIF(data) || isMP4(data) || strings.Contains(ct, "gif") || strings.Contains(ct, "video") || strings.Contains(ct, "mp4")
	if !animated {
		pngImg := decodeImg(data)
		if pngImg == nil {
			return errJ("decode failed")
		}
		w := min(pngImg.Bounds().Dx(), 480)
		h := int(int64(pngImg.Bounds().Dy()) * int64(w) / int64(max(1, pngImg.Bounds().Dx())))
		if h < 1 {
			h = 1
		}
		small := resizeImg(pngImg, w, h)
		fs := min(80, small.Bounds().Dx()/12)
		if fs < 20 {
			fs = 20
		}
		bar := captionBar(ctx, small.Bounds().Dx(), text, fs)
		canvas := renderSolid(small.Bounds().Dx(), bar.Bounds().Dy()+8+small.Bounds().Dy(), color.NRGBA{255, 255, 255, 255})
		pasteImg(canvas, bar, 0, 4)
		pasteImg(canvas, small, 0, bar.Bounds().Dy()+8)
		return P{"data_b64": b64enc(pngBytes(canvas)), "media_type": "image/png"}
	}
	var frames []encFrame
	if isGIF(data) {
		if g, derr := gif.DecodeAll(bytes.NewReader(data)); derr == nil && g != nil {
			fw := g.Config.Width
			fh := g.Config.Height
			if fw <= 0 && len(g.Image) > 0 {
				fw = g.Image[0].Bounds().Dx()
			}
			if fh <= 0 && len(g.Image) > 0 {
				fh = g.Image[0].Bounds().Dy()
			}
			if fw < 1 {
				fw = 1
			}
			if fh < 1 {
				fh = 1
			}
			w := min(fw, 480)
			h := int(float64(fh) * float64(w) / float64(fw))
			if h < 1 {
				h = 1
			}
			acc := 0
			for i, fr := range g.Image {
				ms := 100
				if i < len(g.Delay) {
					ms = g.Delay[i] * 10
					if ms < 20 {
						ms = 20
					}
				}
				acc += ms
				if acc > 30000 {
					break
				}
				cnv := image.NewNRGBA(image.Rect(0, 0, fw, fh))
				draw.Draw(cnv, fr.Bounds(), fr, fr.Bounds().Min, draw.Src)
				frames = append(frames, encFrame{img: resizeImg(cnv, w, h), ms: ms})
			}
		}
	} else {
		frames = ffmpegFrames(ctx, data)
	}
	if len(frames) == 0 {
		return errJ("no frames")
	}
	fs := min(80, frames[0].img.Bounds().Dx()/12)
	if fs < 20 {
		fs = 20
	}
	bar := captionBar(ctx, frames[0].img.Bounds().Dx(), text, fs)
	bh := bar.Bounds().Dy() + 8
	var capped []encFrame
	for _, f := range frames {
		c := renderSolid(f.img.Bounds().Dx(), f.img.Bounds().Dy()+bh, color.NRGBA{255, 255, 255, 255})
		pasteImg(c, bar, 0, 4)
		pasteImg(c, f.img, 0, bh)
		capped = append(capped, encFrame{img: c, ms: f.ms})
	}
	gifBytes := encodeGif(capped)
	if gifBytes == nil {
		return errJ("encode failed")
	}
	return P{"data_b64": b64enc(gifBytes), "media_type": "image/gif"}
}

func hImg2Gif(ctx context.Context, p P) any {
	url := str(p, "url")
	status, data, _, err := fetch(ctx, url)
	if err != nil || status != 200 {
		return errJ("download failed")
	}
	img := decodeImg(data)
	if img == nil {
		return errJ("decode failed")
	}
	g := encodeGif([]encFrame{{img: img, ms: 100}})
	if g == nil {
		return errJ("encode failed")
	}
	return P{"data_b64": b64enc(g), "media_type": "image/gif"}
}

func hVid2Gif(ctx context.Context, p P) any {
	url := str(p, "url")
	if url == "" {
		return errJ("url is required")
	}
	data, _, msg, detail, ok := fetchVideoBytes(ctx, p, url)
	if !ok {
		e := msg
		if detail != "" {
			e += ": " + detail
		}
		return errJ(e)
	}
	out := ffmpegVid2Gif(ctx, data)
	if len(out) == 0 {
		return errJ("conversion failed")
	}
	return P{"data_b64": b64enc(out), "media_type": "image/gif"}
}

func hQuote(ctx context.Context, p P) any {
	white := str(p, "color") == "white"
	flip := flag(p, "flip")
	blur := flag(p, "blur")
	gray := flag(p, "grayscale")
	fontName := str(p, "font")
	if fontName == "" {
		fontName = "poppins.semibold.ttf"
	}
	content := str(p, "content")
	avatarURL := str(p, "avatar_url")
	status, adata, _, err := fetch(ctx, avatarURL)
	if err != nil || status != 200 {
		return errJ("avatar download failed")
	}
	avatar := decodeImg(adata)
	if avatar == nil {
		return errJ("avatar decode failed")
	}
	var bgR, bgG, bgB uint8
	var fillc color.NRGBA
	if white {
		bgR, bgG, bgB = 255, 255, 255
		fillc = color.NRGBA{0, 0, 0, 255}
	} else {
		bgR, bgG, bgB = 0, 0, 0
		fillc = color.NRGBA{255, 255, 255, 255}
	}
	if len(fontBytes(fontName)) == 0 {
		return errJ("no font")
	}
	w := 1000
	asz := 450
	taw := w - asz
	wrapW := taw - 40
	size := 48.0
	for {
		if textW(fontName, size, content) <= wrapW || size <= 18.0 {
			break
		}
		size -= 2.0
	}
	lines := wrapText(fontName, size, content, wrapW)
	texth := len(lines) * lineH(size)
	h := max(asz, texth+80+70+120+40)
	av := resizeImg(avatar, asz, h)
	grad := image.NewNRGBA(image.Rect(0, 0, asz, h))
	transp := 255
	if white {
		transp = 280
	}
	gradAvatar(grad, av, bgR, bgG, bgB, transp, flip)
	if gray {
		grayImg(grad)
	}
	img := renderSolid(w, h, color.NRGBA{bgR, bgG, bgB, 255})
	gx := 0
	if flip {
		gx = int(float64(w)/2.0 - 20.0)
	}
	if gx > w-asz {
		gx = w - asz
	}
	pasteImg(img, grad, gx, 0)
	var tx float64
	if flip {
		tx = float64(taw) / 2.0
	} else {
		tx = float64(asz) + float64(taw)/2.0
	}
	sy := float64(h)/2.0 - float64(texth)/2.0
	qf := "poppins.semibold.ttf"
	qx := int(max(0.0, tx-float64(wrapW)/2.0-10.0))
	qy := int(max(0.0, sy-140.0))
	drawText(img, qf, 180.0, qx, qy, color.NRGBA{fillc.R, fillc.G, fillc.B, 40}, "\u201C")
	y := int(sy)
	for _, line := range lines {
		lw := textW(fontName, size, line)
		lx := int(max(0.0, tx-float64(lw)/2.0))
		drawText(img, fontName, size, lx, y, fillc, line)
		y += lineH(size)
	}
	name := fmt.Sprintf("- %s", str(p, "display_name"))
	nw := textW(qf, 32.0, name)
	drawText(img, qf, 32.0, int(max(0.0, tx-float64(nw)/2.0)), y+10, fillc, name)
	uname := fmt.Sprintf("@%s", str(p, "username"))
	uw := textW(qf, 22.0, uname)
	drawText(img, qf, 22.0, int(max(0.0, tx-float64(uw)/2.0)), y+55, color.NRGBA{89, 89, 89, 255}, uname)
	if blur {
		img = boxBlurImg(img, 3)
	}
	return P{"image": b64enc(pngBytes(img))}
}

func hLevCard(ctx context.Context, p P) any {
	s := 2
	w := 800 * s
	h := 120 * s
	img := renderSolid(w, h, color.NRGBA{14, 14, 17, 255})
	roundedRect(img, 5*s, 5*s, w-10*s, h-10*s, 25*s, color.NRGBA{255, 255, 255, 255})
	nf := levFontName(true)
	lf := levFontName(true)
	xf := levFontName(false)
	pf := levFontName(false)
	username := str(p, "username")
	uname := username
	if len(username) > 20 {
		uname = username[:17] + "..."
	}
	level := num(p, "level", 0)
	xp := num(p, "xp", 0)
	pxp := num(p, "progress_xp", 0)
	nxp := num(p, "needed_xp", 1)
	if nxp < 1 {
		nxp = 1
	}
	if av := fetchAvatar(ctx, str(p, "avatar_url")); av != nil {
		pasteImg(img, circleImg(av, 80*s), 25*s, (h-80*s)/2)
	}
	tx := 25*s + 80*s + 25*s
	drawText(img, nf, float64(26*s), tx, 20*s, color.NRGBA{25, 25, 30, 255}, uname)
	drawText(img, lf, float64(32*s), tx, 50*s, color.NRGBA{25, 25, 30, 255}, fmt.Sprintf("Level %d", level))
	drawText(img, xf, float64(18*s), tx, 85*s, color.NRGBA{110, 110, 120, 255}, fmt.Sprintf("%d XP", xp))
	pw, ph, px, py := 250*s, 20*s, w-250*s-30*s, 30*s
	roundedRect(img, px, py, pw, ph, 10*s, color.NRGBA{205, 205, 212, 255})
	pct := float64(pxp) / float64(nxp)
	fw := int(float64(pw) * pct)
	if fw > 0 {
		roundedRect(img, px, py, fw, ph, 10*s, color.NRGBA{25, 25, 30, 255})
	}
	drawText(img, pf, float64(14*s), px, py+ph+8*s, color.NRGBA{110, 110, 120, 255}, fmt.Sprintf("%d / %d XP (%.1f%%)", pxp, nxp, pct*100.0))
	return P{"data_b64": b64enc(pngBytes(img)), "media_type": "image/png"}
}

func hLevUp(ctx context.Context, p P) any {
	s := 2
	w := 800 * s
	h := 150 * s
	img := renderSolid(w, h, color.NRGBA{14, 14, 17, 255})
	roundedRect(img, 5*s, 5*s, w-10*s, h-10*s, 25*s, color.NRGBA{255, 255, 255, 255})
	tf := levFontName(true)
	lf := levFontName(true)
	sf := levFontName(false)
	username := str(p, "username")
	uname := username
	if len(username) > 15 {
		uname = username[:12] + "..."
	}
	ol := num(p, "old_level", 0)
	nl := num(p, "new_level", 0)
	if av := fetchAvatar(ctx, str(p, "avatar_url")); av != nil {
		pasteImg(img, circleImg(av, 100*s), 25*s, (h-100*s)/2)
	}
	tx := 25*s + 100*s + 30*s
	title := fmt.Sprintf("%s LEVELED UP!", uname)
	if v, ok := p["custom_title"].(string); ok {
		title = v
	}
	drawText(img, tf, float64(28*s), tx, 20*s, color.NRGBA{25, 25, 30, 255}, title)
	ex := drawText(img, lf, float64(36*s), tx, 65*s, color.NRGBA{25, 25, 30, 255}, fmt.Sprintf("Level %d", ol))
	ex2 := drawText(img, lf, float64(36*s), ex+15*s, 65*s, color.NRGBA{25, 25, 30, 255}, ">")
	drawText(img, lf, float64(36*s), ex2+15*s, 65*s, color.NRGBA{25, 25, 30, 255}, fmt.Sprintf("Level %d", nl))
	subtitle := "Congratulations on your achievement!"
	if v, ok := p["custom_subtitle"].(string); ok {
		subtitle = v
	}
	drawText(img, sf, float64(18*s), tx, 110*s, color.NRGBA{110, 110, 120, 255}, subtitle)
	return P{"data_b64": b64enc(pngBytes(img)), "media_type": "image/png"}
}

func hLevBoard(ctx context.Context, p P) any {
	entries := arr(p, "entries")
	s := 2
	w := 600 * s
	eh := 50 * s
	pad := 20 * s
	h := len(entries)*(eh+10*s) + pad*2 + 10*s
	img := renderSolid(w, max(1, h), color.NRGBA{0, 0, 0, 0})
	nfr := levFontName(true)
	lfr := levFontName(true)
	rfr := levFontName(true)
	avatars := make([]*image.NRGBA, len(entries))
	for i, eAny := range entries {
		avatars[i] = fetchAvatar(ctx, str(renderP(eAny), "avatar_url"))
	}
	for i, eAny := range entries {
		e := renderP(eAny)
		y := pad + i*(eh+10*s)
		rank := num(e, "rank", 0)
		var c color.NRGBA
		switch rank {
		case 1:
			c = color.NRGBA{25, 25, 30, 255}
		case 2:
			c = color.NRGBA{90, 90, 100, 255}
		case 3:
			c = color.NRGBA{150, 150, 160, 255}
		default:
			c = color.NRGBA{25, 25, 30, 255}
		}
		roundedRect(img, 10*s, y, w-20*s, eh, 8*s, color.NRGBA{255, 255, 255, 255})
		drawText(img, rfr, float64(20*s), 20*s+35*s+15*s, y+5*s, c, fmt.Sprintf("%d", rank))
		username := str(e, "username")
		uname := username
		if len(username) > 20 {
			uname = username[:17] + "..."
		}
		if av := avatars[i]; av != nil {
			pasteImg(img, circleImg(av, 35*s), 20*s, y+(eh-35*s)/2)
		}
		drawText(img, nfr, float64(22*s), 20*s+35*s+15*s, y+25*s, color.NRGBA{25, 25, 30, 255}, uname)
		xp := num(e, "xp", 0)
		lvl := num(e, "level", 0)
		lt := fmt.Sprintf("Level %d", lvl)
		xt := fmt.Sprintf("%d XP", xp)
		if xp >= 1000 {
			xt = fmt.Sprintf("%.1fK XP", float64(xp)/1000.0)
		}
		lw := textW(lfr, float64(18*s), lt)
		xw := textW(lfr, float64(18*s), xt)
		drawText(img, lfr, float64(18*s), w-lw-20*s, y+5*s, c, lt)
		drawText(img, lfr, float64(18*s), w-xw-20*s, y+25*s, color.NRGBA{110, 110, 120, 255}, xt)
	}
	return P{"data_b64": b64enc(pngBytes(img)), "media_type": "image/png"}
}

func hStats(ctx context.Context, p P) any {
	w := 1200
	pad := 28
	tables := arr(p, "tables")
	middle := arr(p, "middle")
	var tiles []P
	for _, cardAny := range middle {
		card := renderP(cardAny)
		for _, rowAny := range arr(card, "rows") {
			if len(tiles) < 6 {
				tiles = append(tiles, renderP(rowAny))
			}
		}
	}
	var avatars []*image.NRGBA
	for _, tAny := range tables {
		t := renderP(tAny)
		for _, rAny := range arr(t, "rows") {
			r := renderP(rAny)
			u := str(r, "avatar_url")
			if u == "" {
				avatars = append(avatars, nil)
			} else if av := fetchAvatar(ctx, u); av != nil {
				avatars = append(avatars, circleImg(av, 40))
			} else {
				avatars = append(avatars, nil)
			}
		}
	}
	var tableHs []int
	for _, tAny := range tables {
		n := len(arr(renderP(tAny), "rows"))
		if n < 1 {
			n = 1
		}
		tableHs = append(tableHs, 110+n*82)
	}
	strip := 0
	if str(p, "lookback_value") != "" || len(tiles) > 0 {
		strip = 170
	}
	h := pad + 118 + 10
	if strip > 0 {
		h += strip + pad
	}
	for _, th := range tableHs {
		h += th + pad
	}
	h += 56 + pad
	img := renderSolid(w, h, color.NRGBA{14, 14, 17, 255})
	rf := levFontName(false)
	titleF := levFontName(true)
	subF := levFontName(false)
	tagF := levFontName(true)
	drawText(img, tagF, 18.0, pad+4+14, pad+6+8, color.NRGBA{60, 60, 68, 255}, "SERVER ACTIVITY")
	title := str(p, "title")
	drawText(img, titleF, 46.0, pad+4, pad+6+18+16+8, color.NRGBA{205, 205, 214, 255}, title[:min(len(title), 30)])
	if sub, ok := p["subtitle"].(string); ok && sub != "" {
		s := sub[:min(len(sub), 50)]
		sw := textW(subF, 22.0, s)
		drawText(img, subF, 22.0, w-pad-4-sw, pad+6+18+16+16, color.NRGBA{175, 175, 185, 255}, s)
	}
	y := pad + 118 + 22
	fillRect(img, pad, pad+118, w-pad*2, 5, color.NRGBA{90, 90, 100, 255})
	if strip > 0 {
		roundedRect(img, pad, y, 300, strip-12, 18, color.NRGBA{255, 255, 255, 255})
		lbLabel := str(p, "lookback_label")
		drawText(img, levFontName(true), 19.0, pad+22, y+14, color.NRGBA{175, 175, 185, 255}, lbLabel[:min(len(lbLabel), 22)])
		drawText(img, levFontName(true), 64.0, pad+22, y+44, color.NRGBA{25, 25, 30, 255}, str(p, "lookback_value"))
		if len(tiles) > 0 {
			gap := 16
			rest := w - pad*2 - 300 - gap
			tw := rest / max(1, len(tiles))
			for i, row := range tiles {
				tx := pad + 300 + gap + i*tw
				roundedRect(img, tx, y, max(0, tw-gap), strip-12, 18, color.NRGBA{255, 255, 255, 255})
				pill := str(row, "pill")
				drawText(img, levFontName(true), 19.0, tx+18, y+14, color.NRGBA{175, 175, 185, 255}, pill[:min(len(pill), 14)])
				value := str(row, "value")
				drawText(img, levFontName(true), 34.0, tx+18, y+42, color.NRGBA{25, 25, 30, 255}, value[:min(len(value), 10)])
				if u, ok := row["unit"].(string); ok && u != "" {
					drawText(img, rf, 20.0, tx+18, y+84, color.NRGBA{145, 145, 155, 255}, u[:min(len(u), 12)])
				}
			}
		}
		y += strip
	}
	ai := 0
	for ti, tableAny := range tables {
		table := renderP(tableAny)
		th := tableHs[ti]
		roundedRect(img, pad, y, w-pad*2, th, 18, color.NRGBA{255, 255, 255, 255})
		tt := str(table, "title")
		drawText(img, levFontName(true), 26.0, pad+22, y+14, color.NRGBA{25, 25, 30, 255}, tt[:min(len(tt), 36)])
		rows := arr(table, "rows")
		tmax := 0.0
		for _, rAny := range rows {
			tmax = max(tmax, numF(renderP(rAny), "raw"))
		}
		if tmax < 1 {
			tmax = 1
		}
		ry := y + 62
		for ri, rAny := range rows {
			row := renderP(rAny)
			roundedRect(img, pad+20, ry+6, 42, 42, 10, color.NRGBA{30, 30, 34, 255})
			rn := fmt.Sprintf("%d", ri+1)
			nw := textW(levFontName(true), 22.0, rn)
			drawText(img, levFontName(true), 22.0, pad+41-nw/2, ry+12, color.NRGBA{222, 222, 230, 255}, rn)
			lx := pad + 74
			if ai < len(avatars) {
				if avatars[ai] != nil {
					pasteImg(img, avatars[ai], lx, ry+8)
					lx += 50
				}
				ai++
			}
			label := str(row, "label")
			drawText(img, levFontName(true), 24.0, lx+6, ry+6, color.NRGBA{25, 25, 30, 255}, label[:min(len(label), 24)])
			if avg, ok := row["avg"].(string); ok && avg != "" {
				drawText(img, rf, 20.0, lx+6, ry+34, color.NRGBA{145, 145, 155, 255}, fmt.Sprintf("avg %s/day", avg))
			}
			frac := numF(row, "raw") / tmax
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			bx, by := lx+6, ry+62
			bw := (w - pad*2) - (bx - pad + 220)
			if bw < 0 {
				bw = 0
			}
			roundedRect(img, bx, by, bw, 10, 5, color.NRGBA{200, 200, 208, 255})
			if frac > 0 {
				fw := int(float64(bw) * frac)
				if fw < 12 {
					fw = 12
				}
				roundedRect(img, bx, by, fw, 10, 5, color.NRGBA{30, 30, 34, 255})
			}
			val := str(row, "value")
			vw := textW(levFontName(true), 28.0, val)
			unit := str(row, "unit")
			uw := textW(rf, 20.0, unit)
			vx := w - pad - 24 - vw
			if unit != "" {
				vx -= uw + 8
			}
			drawText(img, levFontName(true), 28.0, vx, ry+10, color.NRGBA{25, 25, 30, 255}, val)
			if unit != "" {
				drawText(img, rf, 20.0, vx+vw+8, ry+20, color.NRGBA{145, 145, 155, 255}, unit)
			}
			ry += 82
		}
		y += th + pad
	}
	footer := str(p, "footer_left")
	drawText(img, rf, 20.0, pad+4, y+16, color.NRGBA{168, 168, 180, 255}, footer[:min(len(footer), 80)])
	return P{"data_b64": b64enc(pngBytes(img)), "media_type": "image/png"}
}

func hZip(ctx context.Context, p P) any {
	assets := arr(p, "assets")
	if len(assets) > 100 {
		assets = assets[:100]
	}
	name := "assets.zip"
	if v, ok := p["zip_filename"].(string); ok {
		name = v
	}
	type zipRes struct {
		fname string
		data  []byte
		ok    bool
	}
	results := make([]zipRes, len(assets))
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
	return P{"data_b64": b64enc(buf.Bytes()), "filename": name, "media_type": "application/zip"}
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
	return P{"text": ocrText(data)}
}

func hSvg(ctx context.Context, p P) any {
	code := str(p, "code")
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
	if int64(w)*int64(h) > 1<<30 {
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
	return P{"data_b64": b64enc(buf.Bytes()), "media_type": "image/png"}
}
