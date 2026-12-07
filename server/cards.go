package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"strings"
)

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

func hLevCard(ctx context.Context, p P) any {
	s := 2
	w := 800 * s
	h := 120 * s
	img := renderSolid(w, h, color.NRGBA{0, 0, 0, 0})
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
	return rawImg{pngBytes(img), "image/png"}
}

func hLevUp(ctx context.Context, p P) any {
	s := 2
	w := 800 * s
	h := 150 * s
	img := renderSolid(w, h, color.NRGBA{0, 0, 0, 0})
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
	return rawImg{pngBytes(img), "image/png"}
}

func hLevBoard(ctx context.Context, p P) any {
	entries := arr(p, "entries")
	if len(entries) > 50 {
		entries = entries[:50]
	}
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
	return rawImg{pngBytes(img), "image/png"}
}

func hStats(ctx context.Context, p P) any {
	w := 1200
	pad := 28
	tables := arr(p, "tables")
	if len(tables) > 10 {
		tables = tables[:10]
	}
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
		rows := arr(t, "rows")
		if len(rows) > 50 {
			rows = rows[:50]
		}
		for _, rAny := range rows {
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
		if n > 50 {
			n = 50
		}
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
		if len(rows) > 50 {
			rows = rows[:50]
		}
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
	return rawImg{pngBytes(img), "image/png"}
}
