package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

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
			return nil, "", "extracted read failed", "", false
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
		return rawImg{pngBytes(canvas), "image/png"}
	}
	frames := ffmpegFrames(ctx, data)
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
	return rawImg{gifBytes, "image/gif"}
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
	return rawImg{g, "image/gif"}
}

func hVid2Gif(ctx context.Context, p P) any {
	url := str(p, "url")
	if url == "" {
		return errJ("url is required")
	}
	data, _, msg, _, ok := fetchVideoBytes(ctx, p, url)
	if !ok {
		return errJ(msg)
	}
	out := ffmpegVid2Gif(ctx, data)
	if len(out) == 0 {
		return errJ("conversion failed")
	}
	return rawImg{out, "image/gif"}
}
