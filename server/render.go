package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
)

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
	if r := []rune(content); len(r) > 2000 {
		content = string(r[:2000])
	}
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
