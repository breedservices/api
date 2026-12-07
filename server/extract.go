package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

func cred(p P, key, fb string) string {
	for _, v := range []string{os.Getenv(strings.ToUpper(key)), cfgGet(key)} {
		if v == "" {
			continue
		}
		if strings.Contains(v, ";") || strings.IndexFunc(v, unicode.IsSpace) >= 0 {
			return fb
		}
		return v
	}
	return fb
}

func uaFor(url string) string {
	l := strings.ToLower(url)
	if strings.Contains(l, "youtube.com") || strings.Contains(l, "youtu.be") || strings.HasPrefix(l, "ytsearch") {
		return ytUA
	}
	return pickUA()
}

func baseArgs(url string, p P) []string {
	a := []string{
		"--no-warnings",
		"--socket-timeout",
		"15",
		"--force-ipv4",
		"--user-agent",
		uaFor(url),
	}
	if c := cfgGet("cookies"); c != "" {
		if _, err := os.Stat(c); err == nil {
			a = append(a, "--cookies", c)
		}
	}
	var xa []string
	lw := strings.ToLower(url)
	if strings.Contains(lw, "youtube.com") || strings.Contains(lw, "youtu.be") || strings.HasPrefix(lw, "ytsearch") {
		xa = append(xa, fmt.Sprintf("youtube:player_client=%s", cred(p, "player_client", "android")))
	}
	po := cred(p, "po_token", "")
	if po != "" {
		xa = append(xa, fmt.Sprintf("youtube:po_token=%s", po))
		vd := cred(p, "visitor_data", "")
		if vd != "" {
			xa = append(xa, fmt.Sprintf("youtube:visitor_data=%s", vd))
		}
	}
	scid := cred(p, "sc_client_id", "")
	if scid != "" {
		xa = append(xa, fmt.Sprintf("soundcloud:client_id=%s", scid))
	}
	if len(xa) > 0 {
		a = append(a, "--extractor-args", strings.Join(xa, ";"))
	}
	return a
}

func redact(args []string) []string {
	marks := []string{"youtube:po_token=", "youtube:visitor_data=", "soundcloud:client_id="}
	out := make([]string, len(args))
	for i, a := range args {
		s := a
		for _, m := range marks {
			pos := 0
			for {
				j := strings.Index(s[pos:], m)
				if j < 0 {
					break
				}
				j += pos
				start := j + len(m)
				rest := s[start:]
				end := strings.Index(rest, ";")
				if end < 0 {
					end = len(rest)
				}
				s = s[:start] + "<redacted>" + rest[end:]
				pos = start + len("<redacted>")
			}
		}
		out[i] = s
	}
	return out
}

type limitWriter struct {
	w io.Writer
	n int64
}

func (l *limitWriter) Write(p []byte) (int, error) {
	orig := len(p)
	if l.n <= 0 {
		return orig, nil
	}
	if int64(len(p)) > l.n {
		p = p[:l.n]
	}
	n, err := l.w.Write(p)
	l.n -= int64(n)
	if err != nil {
		return n, err
	}
	return orig, nil
}

func runYtdlp(ctx context.Context, args []string) (any, error) {
	rel, ok := acquire(ctx)
	if !ok {
		return nil, fmt.Errorf("yt-dlp failed")
	}
	defer rel()
	start := time.Now()
	target := ""
	for i := len(args) - 1; i >= 0; i-- {
		a := args[i]
		if strings.HasPrefix(a, "http") || strings.HasPrefix(a, "ytsearch") || strings.HasPrefix(a, "scsearch") {
			target = a
			break
		}
	}
	if len(args) > 0 {
		args = append(append([]string{}, args[:len(args)-1]...), "--", args[len(args)-1])
	}
	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &limitWriter{w: &stdout, n: 10 << 20}
	cmd.Stderr = &limitWriter{w: &stderr, n: 64 << 10}
	err := cmd.Run()
	ms := time.Since(start).Milliseconds()
	if err != nil {
		runes := []rune(stderr.String())
		if len(runes) > 160 {
			runes = runes[:160]
		}
		tail := string(runes)
		log.Printf("ytdlp fail %dms %s :: %s", ms, target, tail)
		return nil, fmt.Errorf("yt-dlp failed: %s", tail)
	}
	log.Printf("ytdlp ok %dms %s :: %s", ms, target, strings.Join(redact(args), " "))
	var v any
	if err := json.Unmarshal(stdout.Bytes(), &v); err != nil {
		return nil, fmt.Errorf("bad yt-dlp json: %v", err)
	}
	return v, nil
}

func toP(v any) P {
	switch m := v.(type) {
	case P:
		return m
	case map[string]any:
		return P(m)
	}
	return P{}
}

func strField(d P, key, def string) string {
	if s, ok := d[key].(string); ok {
		return s
	}
	return def
}

func u64Val(v any) (uint64, bool) {
	switch n := v.(type) {
	case float64:
		if n < 0 || n != n {
			return 0, false
		}
		return uint64(n), true
	case float32:
		f := float64(n)
		if f < 0 || f != f {
			return 0, false
		}
		return uint64(f), true
	case int:
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	case int64:
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	case uint:
		return uint64(n), true
	case uint64:
		return n, true
	case json.Number:
		if i, err := n.Int64(); err == nil && i >= 0 {
			return uint64(i), true
		}
	}
	return 0, false
}

func cntVal(d P, key string) float64 {
	if n, ok := u64Val(d[key]); ok {
		return float64(n)
	}
	return 0
}

func idStr(d P) string {
	v, ok := d["id"]
	if !ok {
		return ""
	}
	if v == nil {
		return "null"
	}
	if f, ok := v.(float64); ok && f == float64(int64(f)) && f > -9.007199254740992e15 && f < 9.007199254740992e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strings.Trim(fmt.Sprint(v), "\"")
}

func entriesOf(v any) []any {
	d := toP(v)
	switch e := d["entries"].(type) {
	case []any:
		return e
	case []P:
		out := make([]any, len(e))
		for i, x := range e {
			out[i] = x
		}
		return out
	}
	return nil
}

func entryURLs(v any) []string {
	var urls []string
	for _, e := range entriesOf(v) {
		if s, ok := toP(e)["url"].(string); ok {
			urls = append(urls, s)
		}
	}
	return urls
}

func clampN(n, lo, hi int) int {
	if n < lo {
		return lo
	}
	if n > hi {
		return hi
	}
	return n
}

func normVideo(e any) P {
	d := toP(e)
	id := strField(d, "id", "")
	thumb := strField(d, "thumbnail", "")
	if thumb == "" {
		thumb = fmt.Sprintf("https://i.ytimg.com/vi/%s/hqdefault.jpg", id)
	}
	return P{
		"id":            id,
		"title":         strField(d, "title", "untitled"),
		"description":   strField(d, "description", ""),
		"thumbnail":     thumb,
		"uploader":      strField(d, "uploader", "unknown"),
		"uploader_id":   strField(d, "channel_id", "unknown"),
		"uploader_url":  strField(d, "channel_url", ""),
		"view_count":    cntVal(d, "view_count"),
		"like_count":    cntVal(d, "like_count"),
		"comment_count": cntVal(d, "comment_count"),
		"duration":      cntVal(d, "duration"),
		"upload_date":   strField(d, "upload_date", ""),
		"url":           fmt.Sprintf("https://www.youtube.com/watch?v=%s", id),
	}
}

func normScTrack(e any) P {
	d := toP(e)
	url := strField(d, "webpage_url", "")
	if _, ok := d["webpage_url"].(string); !ok {
		url = strField(d, "url", "")
	}
	return P{
		"id":            idStr(d),
		"title":         strField(d, "title", "unknown track"),
		"description":   strField(d, "description", ""),
		"thumbnail":     strField(d, "thumbnail", ""),
		"uploader":      strField(d, "uploader", "unknown artist"),
		"uploader_id":   strField(d, "uploader_id", ""),
		"uploader_url":  strField(d, "uploader_url", ""),
		"view_count":    cntVal(d, "view_count"),
		"like_count":    cntVal(d, "like_count"),
		"comment_count": cntVal(d, "comment_count"),
		"duration":      cntVal(d, "duration"),
		"upload_date":   strField(d, "upload_date", ""),
		"url":           url,
	}
}

func normScUser(d any, url string) P {
	m := toP(d)
	u := strField(m, "webpage_url", "")
	if _, ok := m["webpage_url"].(string); !ok {
		u = url
	}
	return P{
		"id":              idStr(m),
		"username":        strField(m, "uploader", ""),
		"full_name":       strField(m, "title", ""),
		"description":     strField(m, "description", ""),
		"thumbnail":       strField(m, "thumbnail", ""),
		"follower_count":  cntVal(m, "follower_count"),
		"following_count": cntVal(m, "following_count"),
		"track_count":     cntVal(m, "track_count"),
		"url":             u,
	}
}

func normScPlaylist(d any, url string) P {
	m := toP(d)
	u := strField(m, "webpage_url", "")
	if _, ok := m["webpage_url"].(string); !ok {
		u = url
	}
	tc := 0
	switch e := m["entries"].(type) {
	case []any:
		tc = len(e)
	case []P:
		tc = len(e)
	}
	return P{
		"id":          idStr(m),
		"title":       strField(m, "title", ""),
		"uploader":    strField(m, "uploader", ""),
		"track_count": float64(tc),
		"url":         u,
		"thumbnail":   strField(m, "thumbnail", ""),
	}
}

func scExtract(ctx context.Context, url string, p P, flat bool) any {
	args := baseArgs(url, p)
	args = append(args, "-J")
	if flat {
		args = append(args, "--flat-playlist")
	} else {
		args = append(args, "--no-playlist")
	}
	args = append(args, url)
	v, err := runYtdlp(ctx, args)
	if err != nil {
		return nil
	}
	return v
}

func scFullEach(ctx context.Context, urls []string, p P) any {
	results := make([]any, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func(i int, u string) {
			defer wg.Done()
			results[i] = scExtract(ctx, u, p, false)
		}(i, u)
	}
	wg.Wait()
	out := []any{}
	for _, v := range results {
		if v != nil {
			out = append(out, normScTrack(v))
		}
	}
	return out
}

func hYtSearch(ctx context.Context, p P) any {
	q := str(p, "q")
	count := clampN(num(p, "count", 10), 1, 10)
	shorts := flag(p, "shorts")
	target := fmt.Sprintf("ytsearch%d:%s", count, q)
	if shorts {
		target += " shorts"
	}
	args := baseArgs(target, p)
	args = append(args, "--flat-playlist", "-J", target)
	res, err := runYtdlp(ctx, args)
	if err != nil {
		return []any{}
	}
	entries := entriesOf(res)
	if len(entries) > count {
		entries = entries[:count]
	}
	var urls []string
	for _, e := range entries {
		u := strField(toP(e), "url", "")
		if u == "" {
			continue
		}
		urls = append(urls, u)
	}
	results := make([]any, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func(i int, u string) {
			defer wg.Done()
			a := baseArgs(u, p)
			a = append(a, "-J", "--no-playlist", u)
			v, _ := runYtdlp(ctx, a)
			results[i] = v
		}(i, u)
	}
	wg.Wait()
	out := []any{}
	for _, v := range results {
		if v != nil {
			out = append(out, normVideo(v))
		}
	}
	return out
}

func hYtVideo(ctx context.Context, p P) any {
	url := str(p, "url")
	if err := checkPublic(ctx, url); err != nil {
		return errJ("bad url")
	}
	args := baseArgs(url, p)
	args = append(args, "-J", "--no-playlist", url)
	v, err := runYtdlp(ctx, args)
	if err == nil && v != nil {
		return normVideo(v)
	}
	return errJ("not found")
}

func downloadVideo(ctx context.Context, p P, prefix string, audio bool) P {
	url := str(p, "url")
	if err := checkPublic(ctx, url); err != nil {
		return errJ("bad url")
	}
	rel, ok := acquire(ctx)
	if !ok {
		return errJ("download failed")
	}
	defer rel()
	outtmpl := fmt.Sprintf("%s.%%(ext)s", prefix)
	args := baseArgs(url, p)
	args = append(args, "-o", outtmpl, "--no-playlist")
	if audio {
		args = append(args, "-f", "bestaudio/best", "--extract-audio", "--audio-format", "mp3", "--audio-quality", "192K")
	} else {
		args = append(args, "-f", "bestvideo[ext=mp4]+bestaudio[ext=m4a]/best[ext=mp4]/best", "--merge-output-format", "mp4")
	}
	args = append(args, "--", url)
	dir := filepath.Dir(prefix)
	base := filepath.Base(prefix)
	cleanup := func() {
		if rd, err := os.ReadDir(dir); err == nil {
			for _, e := range rd {
				if strings.HasPrefix(e.Name(), base) {
					_ = os.Remove(filepath.Join(dir, e.Name()))
				}
			}
		}
	}
	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	if err := cmd.Run(); err == nil {
		if rd, err := os.ReadDir(dir); err == nil {
			for _, e := range rd {
				name := e.Name()
				if !strings.HasPrefix(name, base) || strings.HasSuffix(name, ".part") {
					continue
				}
				full := filepath.Join(dir, name)
				info, err := e.Info()
				if err != nil || info.Size() > 195*1024*1024 {
					cleanup()
					return errJ("file too large")
				}
				return P{"path": full}
			}
		}
	}
	cleanup()
	return errJ("download failed")
}

func hScSearch(ctx context.Context, p P) any {
	q := str(p, "q")
	count := clampN(num(p, "count", 10), 1, 10)
	target := fmt.Sprintf("scsearch%d:%s", count, q)
	args := baseArgs(target, p)
	args = append(args, "--flat-playlist", "-J", target)
	var urls []string
	if v, err := runYtdlp(ctx, args); err == nil {
		urls = entryURLs(v)
	}
	if len(urls) > count {
		urls = urls[:count]
	}
	return scFullEach(ctx, urls, p)
}

func hScTrack(ctx context.Context, p P) any {
	url := str(p, "url")
	if err := checkPublic(ctx, url); err != nil {
		return errJ("bad url")
	}
	v := scExtract(ctx, url, p, false)
	if v == nil {
		return errJ("track not found")
	}
	return normScTrack(v)
}

func hScUser(ctx context.Context, p P) any {
	url := str(p, "url")
	if err := checkPublic(ctx, url); err != nil {
		return errJ("bad url")
	}
	args := baseArgs(url, p)
	args = append(args, "-J", "--flat-playlist", "--playlist-end", "1", url)
	v, err := runYtdlp(ctx, args)
	if err != nil || v == nil {
		return errJ("user not found")
	}
	return normScUser(v, url)
}

func hScPlaylist(ctx context.Context, p P) any {
	url := str(p, "url")
	if err := checkPublic(ctx, url); err != nil {
		return errJ("bad url")
	}
	v := scExtract(ctx, url, p, true)
	if v == nil {
		return errJ("playlist not found")
	}
	return normScPlaylist(v, url)
}

func hScUsertracks(ctx context.Context, p P) any {
	url := str(p, "url")
	if err := checkPublic(ctx, url); err != nil {
		return errJ("bad url")
	}
	count := clampN(num(p, "count", 5), 1, 50)
	target := url
	if !strings.Contains(url, "/tracks") {
		target = fmt.Sprintf("%s/tracks", strings.TrimRight(url, "/"))
	}
	args := baseArgs(target, p)
	args = append(args, "--flat-playlist", "--playlist-end", fmt.Sprint(count), "-J", target)
	var urls []string
	if v, err := runYtdlp(ctx, args); err == nil {
		urls = entryURLs(v)
	}
	return scFullEach(ctx, urls, p)
}

func hScRelated(ctx context.Context, p P) any {
	url := str(p, "url")
	if err := checkPublic(ctx, url); err != nil {
		return errJ("bad url")
	}
	count := clampN(num(p, "count", 5), 1, 50)
	target := fmt.Sprintf("scsearch%d:related:%s", count, url)
	args := baseArgs(target, p)
	args = append(args, "--flat-playlist", "-J", target)
	var urls []string
	if v, err := runYtdlp(ctx, args); err == nil {
		urls = entryURLs(v)
	}
	return scFullEach(ctx, urls, p)
}

func hTikTok(ctx context.Context, p P) any {
	uid := strings.TrimLeft(str(p, "user_id"), "@")
	if uid == "" {
		return errJ("bad url")
	}
	for _, c := range uid {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return errJ("bad url")
		}
	}
	url := fmt.Sprintf("https://www.tiktok.com/@%s", uid)
	args := baseArgs(url, p)
	args = append(args, "-J", "--flat-playlist", "--playlist-items", "1", "--lazy-playlist", url)
	v, err := runYtdlp(ctx, args)
	if err != nil {
		return errJ("tiktok lookup failed")
	}
	entries := entriesOf(v)
	if len(entries) > 0 && entries[0] != nil {
		e := toP(entries[0])
		var ts any
		if n, ok := u64Val(e["timestamp"]); ok {
			ts = float64(n)
		}
		var thumb any
		if s, ok := e["thumbnail"].(string); ok {
			thumb = s
		}
		var pfp any
		if s, ok := toP(v)["thumbnail"].(string); ok {
			pfp = s
		}
		return P{
			"id":           strField(e, "id", ""),
			"timestamp":    ts,
			"thumbnail":    thumb,
			"uploader_pfp": pfp,
		}
	}
	return errJ("no video found")
}
