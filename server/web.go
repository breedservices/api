package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

func unmunge(href string) string {
	if i := strings.Index(href, "uddg="); i >= 0 {
		rest := href[i+5:]
		end := len(rest)
		if j := strings.Index(rest, "&"); j >= 0 {
			end = j
		}
		return pctDec(rest[:end])
	}
	return href
}

var ddgsOnce sync.Once
var ddgsArgs []string

func ddgsCmd() []string {
	ddgsOnce.Do(func() {
		for _, c := range []string{os.Getenv("DDGS_PY"), cfgGet("ddgs_py")} {
			fields := strings.Fields(c)
			if len(fields) == 0 {
				continue
			}
			base := filepath.Base(fields[0])
			if base == "uv" || base == "uvx" {
				if _, err := exec.LookPath(fields[0]); err == nil {
					args := append([]string{}, fields...)
					if len(args) == 1 {
						if base == "uv" {
							args = append(args, "run", "--with", "ddgs", "python", "-c")
						} else {
							args = append(args, "--with", "ddgs", "python", "-c")
						}
					}
					ddgsArgs = args
					return
				}
				continue
			}
			if base == "ddgs" {
				if _, err := exec.LookPath(fields[0]); err == nil {
					ddgsArgs = []string{fields[0]}
					return
				}
				continue
			}
			if _, err := exec.LookPath(fields[0]); err == nil {
				ddgsArgs = []string{fields[0]}
				return
			}
		}
		if p, err := exec.LookPath("ddgs"); err == nil {
			ddgsArgs = []string{p}
			return
		}
		if p, err := exec.LookPath("uv"); err == nil {
			ddgsArgs = []string{p, "run", "--with", "ddgs", "python", "-c"}
			return
		}
		for _, py := range []string{"python3", "python"} {
			if exec.Command(py, "-c", "import ddgs; print(1)").Run() == nil {
				ddgsArgs = []string{py}
				return
			}
		}
	})
	return ddgsArgs
}

func ddgsRun(ctx context.Context, kind, query string, max int, safe string) (any, bool) {
	h := ddgsCmd()
	if h == nil {
		return nil, false
	}
	script := "import json,os;from ddgs import DDGS;d=DDGS();"
	if kind == "images" {
		script += "print(json.dumps(d.images(query=os.environ['DDGS_Q'],max_results=int(os.environ['DDGS_N']),safesearch=os.environ.get('DDGS_S','moderate'))))"
	} else {
		script += "print(json.dumps(d.text(query=os.environ['DDGS_Q'],max_results=int(os.environ['DDGS_N']))))"
	}
	var args []string
	if len(h) == 1 && filepath.Base(h[0]) == "ddgs" {
		args = []string{kind, "-q", query, "-n", strconv.Itoa(max)}
	} else {
		args = append(args, h[1:]...)
		if len(h) == 1 {
			args = append(args, "-c")
		}
		args = append(args, script)
	}
	cmd := exec.CommandContext(ctx, h[0], args...)
	cmd.Env = append(os.Environ(), "DDGS_Q="+query, "DDGS_N="+strconv.Itoa(max), "DDGS_S="+safe)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	if err != nil {
		tail := errBuf.String()
		if len(tail) > 200 {
			tail = tail[:200]
		}
		log.Printf("ddgs %s failed: %v %s", kind, err, tail)
		return nil, false
	}
	var v any
	if json.Unmarshal(out, &v) != nil {
		return nil, false
	}
	return v, true
}

func ddgText(ctx context.Context, query string, max int) any {
	if query == "" || len(query) > 500 {
		return P{"results": []any{}, "error": "query must be 1-500 characters"}
	}
	n := max
	if n < 1 {
		n = 1
	}
	if n > 20 {
		n = 20
	}
	if v, ok := ddgsRun(ctx, "text", query, n, ""); ok {
		if a, isArr := v.([]any); isArr {
			out := []any{}
			for _, r := range a[:min(n, len(a))] {
				m := obj(r)
				out = append(out, P{"title": str(m, "title"), "body": str(m, "body"), "href": str(m, "href")})
			}
			if len(out) > 0 {
				return P{"results": out}
			}
		}
	}
	st, body, err := getText(ctx, "https://html.duckduckgo.com/html/?q="+pctEnc(query), pickUA())
	if err != nil {
		return P{"results": []any{}, "error": "upstream failed"}
	}
	if st != 200 {
		return P{"results": []any{}, "error": fmt.Sprintf("ddg http %d", st)}
	}
	out := []any{}
	rest := body
	for len(out) < n {
		a := strings.Index(rest, "result__a")
		if a < 0 {
			break
		}
		rest = rest[a:]
		href := ""
		if i := strings.Index(rest, `href="`); i >= 0 {
			s := rest[i+6:]
			if e := strings.Index(s, `"`); e >= 0 {
				href = s[:e]
			}
		}
		title := ""
		if i := strings.Index(rest, ">"); i >= 0 {
			r := rest[i+1:]
			if e := strings.Index(r, "</a>"); e >= 0 {
				title = r[:e]
			}
		}
		snippet := ""
		if i := strings.Index(rest, "result__snippet"); i >= 0 {
			sub := rest[i:]
			if g := strings.Index(sub, ">"); g >= 0 {
				r := sub[g+1:]
				if e := strings.Index(r, "<"); e >= 0 {
					snippet = r[:e]
				}
			}
		}
		link := unmunge(href)
		if link != "" && !strings.Contains(link, "duckduckgo.com/y.js") && !strings.Contains(href, "ad_domain") {
			out = append(out, P{"title": strings.TrimSpace(stripTags(title)), "body": strings.TrimSpace(stripTags(snippet)), "href": link})
		}
		if len(rest) == 0 {
			break
		}
		rest = rest[1:]
	}
	return P{"results": out}
}

func ddgImages(ctx context.Context, query string, max int) any {
	if query == "" || len(query) > 500 {
		return P{"results": []any{}, "error": "query must be 1-500 characters"}
	}
	n := max
	if n < 1 {
		n = 1
	}
	if n > 100 {
		n = 100
	}
	add := func(out []any, m P) []any {
		img := str(m, "image")
		thumb := str(m, "thumbnail")
		if (strings.HasPrefix(img, "http") || strings.HasPrefix(thumb, "http")) && len(img) < 512 && len(thumb) < 512 && (img != "" || thumb != "") {
			out = append(out, P{"title": str(m, "title"), "image": img, "thumbnail": thumb, "url": str(m, "url"), "source": str(m, "source")})
		}
		return out
	}
	if v, ok := ddgsRun(ctx, "images", query, n, "moderate"); ok {
		if a, isArr := v.([]any); isArr {
			out := []any{}
			for _, r := range a[:min(n, len(a))] {
				out = add(out, obj(r))
			}
			if len(out) > 0 {
				return P{"results": out}
			}
		}
	}
	st, html, err := getText(ctx, "https://duckduckgo.com/?q="+pctEnc(query)+"&iax=images&ia=images", pickUA())
	if err != nil {
		return P{"results": []any{}, "error": "upstream failed"}
	}
	if st != 200 {
		return P{"results": []any{}, "error": fmt.Sprintf("ddg http %d", st)}
	}
	vqd := ""
	found := false
	if i := strings.Index(html, `vqd="`); i >= 0 {
		s := html[i+5:]
		if e := strings.Index(s, `"`); e >= 0 {
			vqd = s[:e]
			found = true
		}
	}
	if !found {
		if i := strings.Index(html, `vqd='`); i >= 0 {
			s := html[i+5:]
			if e := strings.Index(s, `'`); e >= 0 {
				vqd = s[:e]
			}
		}
	}
	if vqd == "" {
		return P{"results": []any{}, "error": "ddg token unavailable"}
	}
	url := "https://duckduckgo.com/i.js?l=us-en&o=json&q=" + pctEnc(query) + "&vqd=" + pctEnc(vqd) + "&f=,,,,,&p=1&v7exp=a"
	st, body, err := getText(ctx, url, pickUA())
	if err != nil {
		return P{"results": []any{}, "error": "upstream failed"}
	}
	if st != 200 {
		return P{"results": []any{}, "error": fmt.Sprintf("ddg http %d", st)}
	}
	out := []any{}
	var v any
	_ = json.Unmarshal([]byte(body), &v)
	for _, r := range arr(obj(v), "results")[:min(n, len(arr(obj(v), "results")))] {
		out = add(out, obj(r))
	}
	return P{"results": out}
}

func hSearchWeb(ctx context.Context, p P) any {
	q := str(p, "query")
	if q == "" {
		q = str(p, "q")
	}
	n := num(p, "max_results", 0)
	if n == 0 {
		n = num(p, "count", 3)
	}
	return ddgText(ctx, q, n)
}

func hSearchImages(ctx context.Context, p P) any {
	q := str(p, "query")
	if q == "" {
		q = str(p, "q")
	}
	n := num(p, "max_results", 0)
	if n == 0 {
		n = num(p, "count", 10)
	}
	return ddgImages(ctx, q, n)
}

var spotMu sync.Mutex
var spotTok string
var spotExp int64
var spotOK bool

func hSpotify(ctx context.Context, p P) any {
	spotMu.Lock()
	defer spotMu.Unlock()
	if spotOK && spotExp > time.Now().UnixMilli()+60000 && spotTok != "" {
		return P{"accessToken": spotTok, "accessTokenExpirationTimestampMs": spotExp}
	}
	st, body, err := getText(ctx, "https://open.spotify.com/get_access_token?reason=transport&productType=web_player", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")
	if err != nil {
		st = 0
		body = ""
	}
	if st != 200 {
		return errJ(fmt.Sprintf("spotify http %d", st))
	}
	var v any
	_ = json.Unmarshal([]byte(body), &v)
	m := obj(v)
	at, ok1 := m["accessToken"].(string)
	var exp int64
	ok2 := false
	switch e := m["accessTokenExpirationTimestampMs"].(type) {
	case float64:
		exp = int64(e)
		ok2 = true
	case string:
		if nn, err := strconv.ParseInt(e, 10, 64); err == nil {
			exp = nn
			ok2 = true
		}
	}
	if !ok1 || !ok2 {
		return errJ("bad spotify payload")
	}
	spotTok, spotExp, spotOK = at, exp, true
	return P{"accessToken": at, "accessTokenExpirationTimestampMs": exp}
}

func hBible(ctx context.Context, p P) any {
	book := str(p, "book")
	chapter := num(p, "chapter", 1)
	verse := str(p, "verse")
	version := str(p, "version")
	if version == "" {
		version = "kjv"
	}
	url := fmt.Sprintf("https://scriptura-api.com/api/verse?book=%s&chapter=%d&verse=%s&version=%s", pctEnc(book), chapter, pctEnc(verse), pctEnc(version))
	st, t, err := getText(ctx, url, pickUA())
	if err != nil {
		return errJ("upstream failed")
	}
	if st != 200 {
		return errJ(fmt.Sprintf("verse not found (%d)", st))
	}
	var v any
	if err := json.Unmarshal([]byte(t), &v); err != nil {
		v = t
	}
	text, _ := v.(string)
	if text == "" {
		if tv, ok := obj(v)["text"].(string); ok {
			text = tv
		} else {
			text = t
		}
	}
	return P{"reference": fmt.Sprintf("%s %d:%s", book, chapter, verse), "text": strings.TrimSpace(text), "translation": strings.ToUpper(version)}
}

func hBibleRandom(ctx context.Context, p P) any {
	version := str(p, "version")
	if version == "" {
		version = "kjv"
	}
	st, t, err := getText(ctx, "https://scriptura-api.com/api/random?version="+pctEnc(version), pickUA())
	if err != nil {
		return errJ("upstream failed")
	}
	if st != 200 {
		return errJ(fmt.Sprintf("verse not found (%d)", st))
	}
	var v any
	if err := json.Unmarshal([]byte(t), &v); err != nil {
		v = t
	}
	text, isStr := v.(string)
	if !isStr {
		text = str(obj(v), "text")
	}
	return P{"reference": "Random Verse", "text": strings.TrimSpace(text), "translation": strings.ToUpper(version)}
}

func hQuran(ctx context.Context, p P) any {
	surah := num(p, "surah", 1)
	ayah := num(p, "ayah", 1)
	st, t, err := getText(ctx, fmt.Sprintf("https://api.alquran.cloud/v1/ayah/%d:%d/en.pickthall", surah, ayah), pickUA())
	if err != nil {
		return errJ("upstream failed")
	}
	if st != 200 {
		return errJ(fmt.Sprintf("ayah not found (%d)", st))
	}
	var v any
	_ = json.Unmarshal([]byte(t), &v)
	d := obj(obj(v)["data"])
	return P{"reference": fmt.Sprintf("Surah %s (%d:%d)", str(obj(d["surah"]), "englishName"), surah, ayah), "text": str(d, "text"), "translation": "English (Pickthall)"}
}

func hQuranRandom(ctx context.Context, p P) any {
	st, t, err := getText(ctx, "https://api.alquran.cloud/v1/ayah/random/editions/quran-uthmani,en.asad", pickUA())
	if err != nil {
		return errJ("upstream failed")
	}
	if st != 200 {
		return errJ(fmt.Sprintf("ayah not found (%d)", st))
	}
	var v any
	_ = json.Unmarshal([]byte(t), &v)
	a := arr(obj(v), "data")
	if len(a) < 2 {
		return errJ("ayah data incomplete")
	}
	ar, en := obj(a[0]), obj(a[1])
	sname, ok := obj(ar["surah"])["englishName"].(string)
	if !ok {
		sname = "Unknown"
	}
	var snum int64
	if fv, ok := obj(ar["surah"])["number"].(float64); ok {
		snum = int64(fv)
	}
	var anum int64
	if fv, ok := ar["numberInSurah"].(float64); ok {
		anum = int64(fv)
	}
	return P{"reference": fmt.Sprintf("Surah %s (%d:%d)", sname, snum, anum), "text": fmt.Sprintf("%s\n\n%s", str(ar, "text"), str(en, "text")), "translation": "English (Asad)"}
}
