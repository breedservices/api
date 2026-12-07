package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"breedapi/server/games"
)

//go:embed ui
var uiFS embed.FS

type P map[string]any

type rawImg struct {
	data []byte
	ct   string
}

var cfg P

var dialer = &net.Dialer{
	Control: func(network, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip := net.ParseIP(host)
		if ip == nil || !publicIP(ip) {
			return fmt.Errorf("blocked address")
		}
		return nil
	},
}

var client = &http.Client{
	Transport: &http.Transport{
		MaxIdleConnsPerHost: 4,
		Proxy:               nil,
		DialContext:         dialer.DialContext,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many redirects")
		}
		return checkPublic(req.Context(), req.URL.String())
	},
}

var execSem = make(chan struct{}, 8)

func acquire(ctx context.Context) (func(), bool) {
	select {
	case execSem <- struct{}{}:
		return func() { <-execSem }, true
	case <-ctx.Done():
		return func() {}, false
	}
}

var uas = [4]string{
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Mobile Safari/537.36",
}

const ytUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36"

var seed atomic.Uint64

func pickUA() string {
	x := seed.Add(0x9E3779B97F4A7C15)
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	return uas[int(x*0x2545F4914F6CDD1D>>32)%4]
}

func findPath(name string) string {
	if _, err := os.Stat(name); err == nil {
		return name
	}
	if exe, err := os.Executable(); err == nil {
		alt := filepath.Join(filepath.Dir(exe), name)
		if _, err := os.Stat(alt); err == nil {
			return alt
		}
	}
	return name
}

func loadCfg() {
	path := os.Getenv("CONFIG")
	if path == "" {
		path = findPath("config.json")
	}
	cfg = P{}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	_ = json.Unmarshal(b, &cfg)
}

type keyEntry struct {
	Limit int `json:"limit"`
}

type keyWin struct {
	start time.Time
	n     int
}

var (
	keysMu   sync.Mutex
	keysMap  = map[string]int{}
	keysMod  time.Time
	keysSize int64
	keysPath string
	rateWins = map[string]*keyWin{}
)

func loadKeysLocked() {
	if keysPath == "" {
		keysPath = os.Getenv("KEYS_FILE")
		if keysPath == "" {
			keysPath = findPath("keys.json")
		}
	}
	fi, err := os.Stat(keysPath)
	if err != nil {
		return
	}
	if fi.ModTime().Equal(keysMod) && fi.Size() == keysSize {
		return
	}
	keysMod = fi.ModTime()
	keysSize = fi.Size()
	b, err := os.ReadFile(keysPath)
	if err != nil {
		return
	}
	var f struct {
		Keys map[string]keyEntry `json:"keys"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return
	}
	keysMap = map[string]int{}
	for k, v := range f.Keys {
		lim := v.Limit
		if lim <= 0 {
			lim = 60
		}
		keysMap[k] = lim
	}
	rateWins = map[string]*keyWin{}
}

var openPaths = map[string]bool{
	"/": true, "/health": true, "/api/token": true,
	"/docs": true, "/ui/style.css": true, "/ui/app.js": true,
	"/activity/join": true, "/activity/state": true, "/activity/move": true, "/activity/reset": true,
	"/activity/rps/join": true, "/activity/rps/state": true, "/activity/rps/pick": true, "/activity/rps/reset": true,
	"/activity/hangman/join": true, "/activity/hangman/state": true, "/activity/hangman/word": true, "/activity/hangman/guess": true, "/activity/hangman/reset": true,
	"/activity/memory/join": true, "/activity/memory/state": true, "/activity/memory/flip": true, "/activity/memory/reset": true,
	"/activity/wyr/join": true, "/activity/wyr/state": true, "/activity/wyr/vote": true, "/activity/wyr/next": true,
	"/activity/wordrace/join": true, "/activity/wordrace/state": true, "/activity/wordrace/guess": true, "/activity/wordrace/reset": true,
}

var ipWins = map[string]*keyWin{}

type logRW struct {
	http.ResponseWriter
	status int
}

func (l *logRW) WriteHeader(code int) {
	l.status = code
	l.ResponseWriter.WriteHeader(code)
}

func logHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		lr := &logRW{ResponseWriter: w, status: 200}
		next.ServeHTTP(lr, r)
		log.Printf("%s %s %d %dms %s", r.Method, r.URL.Path, lr.status, time.Since(start).Milliseconds(), r.RemoteAddr)
	})
}

func sweepWins(m map[string]*keyWin, cur time.Time) {
	if len(m) <= 1024 {
		return
	}
	for k, w := range m {
		if !w.start.Equal(cur) {
			delete(m, k)
		}
	}
}

func ipOK(r *http.Request, limit int) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	keysMu.Lock()
	defer keysMu.Unlock()
	now := time.Now()
	winStart := now.Truncate(time.Minute)
	sweepWins(ipWins, winStart)
	win := ipWins[host]
	if win == nil || !win.start.Equal(winStart) {
		win = &keyWin{start: winStart}
		ipWins[host] = win
	}
	win.n++
	return win.n <= limit
}

func authHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if openPaths[r.URL.Path] || strings.HasPrefix(r.URL.Path, "/ui/") {
			if r.URL.Path == "/api/token" && !ipOK(r, 30) {
				writeErr(w, 429, "rate limited")
				return
			}
			if r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/activity/") && !ipOK(r, 600) {
				writeErr(w, 429, "rate limited")
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		key := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if key == "" {
			key = strings.TrimSpace(r.Header.Get("X-API-Key"))
		}
		keysMu.Lock()
		loadKeysLocked()
		lim, ok := keysMap[key]
		if !ok || key == "" {
			keysMu.Unlock()
			writeErr(w, 401, "unauthorized")
			return
		}
		now := time.Now()
		winStart := now.Truncate(time.Minute)
		sweepWins(rateWins, winStart)
		win := rateWins[key]
		if win == nil || !win.start.Equal(winStart) {
			win = &keyWin{start: winStart}
			rateWins[key] = win
		}
		win.n++
		if win.n > lim {
			wait := int(time.Until(winStart.Add(time.Minute)).Seconds()) + 1
			keysMu.Unlock()
			w.Header().Set("Retry-After", strconv.Itoa(wait))
			writeErr(w, 429, "rate limited")
			return
		}
		keysMu.Unlock()
		next.ServeHTTP(w, r)
	})
}

func cfgGet(key string) string {
	if v, ok := cfg[key].(string); ok {
		return v
	}
	return ""
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func str(p P, key string) string {
	switch v := p[key].(type) {
	case string:
		return v
	case float64:
		if v == float64(int64(v)) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		if v {
			return "true"
		}
		return "false"
	}
	return ""
}

func num(p P, key string, def int) int {
	switch v := p[key].(type) {
	case float64:
		return int(v)
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return int(f)
		}
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return int(n)
		}
	}
	return def
}

func numF(p P, key string) float64 {
	switch v := p[key].(type) {
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	}
	return 0
}

func flag(p P, key string) bool {
	if v, ok := p[key].(bool); ok {
		return v
	}
	s := str(p, key)
	return s == "true" || s == "1"
}

func arr(p P, key string) []any {
	if v, ok := p[key].([]any); ok {
		return v
	}
	return nil
}

func obj(v any) P {
	if m, ok := v.(map[string]any); ok {
		return P(m)
	}
	return P{}
}

func errJ(msg string) P {
	return P{"error": msg}
}

func publicIP(ip net.IP) bool {
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	return a.IsGlobalUnicast() && !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() && !a.IsLinkLocalMulticast()
}

func checkPublic(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("blocked scheme")
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("blocked address")
	}
	if ip := net.ParseIP(host); ip != nil {
		if !publicIP(ip) {
			return fmt.Errorf("blocked address")
		}
		return nil
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return err
	}
	if len(ips) == 0 {
		return fmt.Errorf("blocked address")
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return fmt.Errorf("blocked address")
		}
	}
	return nil
}

func getText(ctx context.Context, url, ua string) (int, string, error) {
	if err := checkPublic(ctx, url); err != nil {
		return 0, "", err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("User-Agent", ua)
	r, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 5<<20))
	if err != nil {
		return r.StatusCode, "", err
	}
	return r.StatusCode, string(b), nil
}

func fetch(ctx context.Context, url string) (int, []byte, string, error) {
	if err := checkPublic(ctx, url); err != nil {
		return 0, nil, "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return 0, nil, "", err
	}
	req.Header.Set("User-Agent", pickUA())
	r, err := client.Do(req)
	if err != nil {
		return 0, nil, "", err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 25<<20))
	if err != nil {
		return r.StatusCode, nil, "", err
	}
	return r.StatusCode, b, r.Header.Get("Content-Type"), nil
}

func pctEnc(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func pctDec(s string) string {
	var out []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				out = append(out, byte(n))
				i += 2
				continue
			}
		}
		if s[i] == '+' {
			out = append(out, ' ')
		} else {
			out = append(out, s[i])
		}
	}
	return string(out)
}

func stripTags(s string) string {
	repls := []struct{ a, b string }{
		{"&amp;", "&"}, {"&quot;", "\""}, {"&#34;", "\""}, {"&#39;", "'"}, {"&apos;", "'"},
		{"&lt;", "<"}, {"&gt;", ">"}, {"&nbsp;", " "}, {"&#160;", " "},
	}
	for _, r := range repls {
		s = strings.ReplaceAll(s, r.a, r.b)
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '<' {
			if j := strings.IndexByte(s[i:], '>'); j >= 0 {
				i += j + 1
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func dlPrefix(tag string) string {
	dir := os.Getenv("TMP_DIR")
	if dir == "" {
		dir = cfgGet("dl_dir")
	}
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%d_%d", tag, time.Now().UnixNano(), seed.Add(1)))
}

var routeTimeouts = map[string]int{
	"tiktok/latest": 25,
	"search/web":    30, "search/images": 30,
	"spotify/token":  30,
	"religion/bible": 30, "religion/bible/random": 30, "religion/quran": 30, "religion/quran/random": 30,
	"util/dominant-color": 30,
	"youtube/search":      60, "youtube/video": 60,
	"soundcloud/search": 60, "soundcloud/track": 60, "soundcloud/user": 60, "soundcloud/playlist": 60,
	"soundcloud/usertracks": 60, "soundcloud/related": 60,
	"fun/quote":   60,
	"fun/caption": 120, "fun/vid2gif": 120, "util/ocr": 120,
	"youtube/download": 320, "soundcloud/download/audio": 320,
}

func normalize(p P) {
	bools := []string{"shorts", "flip", "blur", "grayscale"}
	for _, k := range bools {
		if s, ok := p[k].(string); ok {
			p[k] = s == "true" || s == "1"
		}
	}
	ints := []string{"count", "max_results", "chapter", "surah", "ayah", "page", "max_pages", "xp", "level", "rank", "progress_xp", "needed_xp", "total_messages", "old_level", "new_level"}
	for _, k := range ints {
		if s, ok := p[k].(string); ok {
			if n, err := strconv.ParseInt(s, 10, 64); err == nil {
				p[k] = float64(n)
			} else if f, err := strconv.ParseFloat(s, 64); err == nil {
				p[k] = f
			}
		}
	}
}

type handler func(ctx context.Context, p P) any

var routes map[string]handler

func runDispatch(ctx context.Context, route string, p P) any {
	secs := routeTimeouts[route]
	if secs == 0 {
		secs = 60
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(secs)*time.Second)
	defer cancel()
	normalize(p)
	start := time.Now()
	h := routes[route]
	var v any
	if h == nil {
		v = errJ("unknown route: " + route)
	} else {
		v = h(ctx, p)
	}
	ms := time.Since(start).Milliseconds()
	outcome := "ok"
	if m, ok := v.(P); ok {
		if e, has := m["error"]; has {
			outcome = fmt.Sprintf("err %v", e)
		}
	} else if a, ok := v.([]any); ok {
		outcome = fmt.Sprintf("ok:%d", len(a))
	}
	log.Printf("[%d] api: %s %dms %s", time.Now().Unix(), route, ms, outcome)
	return v
}

func download(ctx context.Context, p P, prefix string, audio bool) any {
	return downloadVideo(ctx, p, dlPrefix(prefix), audio)
}

func writeJSON(w http.ResponseWriter, v any) {
	b, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	b, _ := json.Marshal(errJ(msg))
	_, _ = w.Write(b)
}

func readP(w http.ResponseWriter, r *http.Request) (P, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32*1024*1024))
	if err != nil {
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			writeErr(w, 413, "request too large")
		} else {
			writeErr(w, 400, "bad json")
		}
		return nil, false
	}
	var p P
	if err := json.Unmarshal(b, &p); err != nil || p == nil {
		writeErr(w, 400, "bad json")
		return nil, false
	}
	return p, true
}

func qval(s string) any {
	switch s {
	case "true":
		return true
	case "false":
		return false
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return float64(n)
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f
	}
	return s
}

func qParams(r *http.Request) P {
	p := P{}
	for k, vs := range r.URL.Query() {
		if len(vs) > 0 {
			p[k] = qval(vs[0])
		}
	}
	return p
}

var notFoundErrs = map[string]bool{
	"not found": true, "track not found": true, "user not found": true,
	"playlist not found": true, "no media found": true, "no video found": true,
}

func handleP(route string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := readP(w, r)
		if !ok {
			return
		}
		writeJSON(w, runDispatch(r.Context(), route, p))
	}
}

func handlePImg(route string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := readP(w, r)
		if !ok {
			return
		}
		v := runDispatch(r.Context(), route, p)
		if ri, ok := v.(rawImg); ok {
			ct := ri.ct
			if ct == "" {
				ct = "image/png"
			}
			w.Header().Set("Content-Type", ct)
			_, _ = w.Write(ri.data)
			return
		}
		if m, ok := v.(P); ok {
			if d, has := m["data_b64"].(string); has {
				b, err := b64dec(d)
				if err == nil {
					ct, _ := m["media_type"].(string)
					if ct == "" {
						ct = "image/png"
					}
					w.Header().Set("Content-Type", ct)
					_, _ = w.Write(b)
					return
				}
			}
			if e, has := m["error"].(string); has {
				writeErr(w, 500, e)
				return
			}
		}
		writeJSON(w, v)
	}
}

func handleG(route string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v := runDispatch(r.Context(), route, qParams(r))
		if m, ok := v.(P); ok {
			if e, has := m["error"].(string); has && notFoundErrs[e] {
				writeErr(w, 404, e)
				return
			}
		}
		writeJSON(w, v)
	}
}

func handleGFile(route string, audio bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := qParams(r)
		v := runDispatch(r.Context(), route, p)
		m, ok := v.(P)
		path := ""
		if ok {
			path, _ = m["path"].(string)
		}
		if path == "" {
			msg := "download failed"
			if ok {
				if e, has := m["error"].(string); has {
					msg = e
				}
			}
			writeErr(w, 500, msg)
			return
		}
		f, err := os.Open(path)
		if err != nil {
			_ = os.Remove(path)
			writeErr(w, 500, "download failed")
			return
		}
		defer f.Close()
		defer os.Remove(path)
		if info, err := f.Stat(); err == nil {
			w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		}
		ct := "video/mp4"
		if audio {
			ct = "audio/mpeg"
		}
		w.Header().Set("Content-Type", ct)
		_, _ = io.Copy(w, f)
	}
}

func tokenExchange(ctx context.Context, code, redirectURI string) any {
	if code == "" {
		return errJ("code is required")
	}
	id := envOr("DISCORD_CLIENT_ID", cfgGet("discord_client_id"))
	secret := envOr("DISCORD_CLIENT_SECRET", cfgGet("discord_client_secret"))
	if id == "" || secret == "" {
		return errJ("discord oauth not configured")
	}
	body := "client_id=" + pctEnc(id) + "&client_secret=" + pctEnc(secret) +
		"&grant_type=authorization_code&code=" + pctEnc(code)
	if redirectURI != "" {
		body += "&redirect_uri=" + pctEnc(redirectURI)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", "https://discord.com/api/oauth2/token", strings.NewReader(body))
	if err != nil {
		return errJ("discord token exchange failed")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r, err := client.Do(req)
	if err != nil {
		return errJ("discord token exchange failed")
	}
	defer r.Body.Close()
	var v P
	_ = json.NewDecoder(r.Body).Decode(&v)
	if r.StatusCode != 200 {
		return errJ(fmt.Sprintf("discord token exchange failed (%d)", r.StatusCode))
	}
	return P{
		"access_token": str(v, "access_token"),
		"token_type":   str(v, "token_type"),
		"scope":        str(v, "scope"),
	}
}

func main() {
	loadCfg()
	games.Load()
	games.RpsLoad()
	games.HangmanLoad()
	games.MemoryLoad()
	games.WyrLoad()
	games.WordRaceLoad()
	if ddgsCmd() == nil {
		log.Printf("warning: ddgs not found, search falls back to duckduckgo scraping")
	}
	routes = map[string]handler{
		"search/web":            hSearchWeb,
		"search/images":         hSearchImages,
		"spotify/token":         hSpotify,
		"religion/bible":        hBible,
		"religion/bible/random": hBibleRandom,
		"religion/quran":        hQuran,
		"religion/quran/random": hQuranRandom,
		"youtube/search":        hYtSearch,
		"youtube/video":         hYtVideo,
		"youtube/download": func(ctx context.Context, p P) any {
			return download(ctx, p, "yt", false)
		},
		"soundcloud/search":     hScSearch,
		"soundcloud/track":      hScTrack,
		"soundcloud/user":       hScUser,
		"soundcloud/playlist":   hScPlaylist,
		"soundcloud/usertracks": hScUsertracks,
		"soundcloud/related":    hScRelated,
		"soundcloud/download/audio": func(ctx context.Context, p P) any {
			return download(ctx, p, "sca", true)
		},
		"tiktok/latest":       hTikTok,
		"util/dominant-color": hDominant,
		"util/ocr":            hOcr,
		"util/svg":            hSvg,
		"util/zip":            hZip,
		"fun/caption":         hCaption,
		"fun/img2gif":         hImg2Gif,
		"fun/vid2gif":         hVid2Gif,
		"fun/quote":           hQuote,
		"fun/quote/fonts": func(ctx context.Context, p P) any {
			return P{"fonts": []string{"poppins.semibold.ttf", "Banita.ttf", "Qilka-Bold copy.otf", "impact.ttf", "DancingScript.ttf"}}
		},
		"levelling/card":        hLevCard,
		"levelling/levelup":     hLevUp,
		"levelling/leaderboard": hLevBoard,
		"stats/dashboard":       hStats,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, P{"status": "ok"})
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		id := envOr("DISCORD_CLIENT_ID", cfgGet("discord_client_id"))
		b, _ := uiFS.ReadFile("ui/activity.html")
		html := strings.ReplaceAll(string(b), "__CLIENT_ID__", id)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, html)
	})
	mux.HandleFunc("POST /api/token", func(w http.ResponseWriter, r *http.Request) {
		p, ok := readP(w, r)
		if !ok {
			return
		}
		writeJSON(w, tokenExchange(r.Context(), str(p, "code"), str(p, "redirect_uri")))
	})
	mux.HandleFunc("POST /activity/join", games.Join)
	mux.HandleFunc("GET /activity/state", games.State)
	mux.HandleFunc("POST /activity/move", games.Move)
	mux.HandleFunc("POST /activity/reset", games.Reset)
	mux.HandleFunc("POST /activity/rps/join", games.RpsJoin)
	mux.HandleFunc("GET /activity/rps/state", games.RpsState)
	mux.HandleFunc("POST /activity/rps/pick", games.RpsPick)
	mux.HandleFunc("POST /activity/rps/reset", games.RpsReset)
	mux.HandleFunc("POST /activity/hangman/join", games.HangmanJoin)
	mux.HandleFunc("GET /activity/hangman/state", games.HangmanState)
	mux.HandleFunc("POST /activity/hangman/word", games.HangmanWord)
	mux.HandleFunc("POST /activity/hangman/guess", games.HangmanGuess)
	mux.HandleFunc("POST /activity/hangman/reset", games.HangmanReset)
	mux.HandleFunc("POST /activity/memory/join", games.MemoryJoin)
	mux.HandleFunc("GET /activity/memory/state", games.MemoryState)
	mux.HandleFunc("POST /activity/memory/flip", games.MemoryFlip)
	mux.HandleFunc("POST /activity/memory/reset", games.MemoryReset)
	mux.HandleFunc("POST /activity/wyr/join", games.WyrJoin)
	mux.HandleFunc("GET /activity/wyr/state", games.WyrState)
	mux.HandleFunc("POST /activity/wyr/vote", games.WyrVote)
	mux.HandleFunc("POST /activity/wyr/next", games.WyrNext)
	mux.HandleFunc("POST /activity/wordrace/join", games.WordRaceJoin)
	mux.HandleFunc("GET /activity/wordrace/state", games.WordRaceState)
	mux.HandleFunc("POST /activity/wordrace/guess", games.WordRaceGuess)
	mux.HandleFunc("POST /activity/wordrace/reset", games.WordRaceReset)
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		b, _ := uiFS.ReadFile("ui/index.html")
		_, _ = w.Write(b)
	})
	uiSub, _ := fs.Sub(uiFS, "ui")
	mux.Handle("GET /ui/", http.StripPrefix("/ui/", http.FileServerFS(uiSub)))
	mux.HandleFunc("POST /search/web", handleP("search/web"))
	mux.HandleFunc("POST /search/images", handleP("search/images"))
	mux.HandleFunc("GET /spotify/token", handleG("spotify/token"))
	mux.HandleFunc("GET /religion/bible", handleG("religion/bible"))
	mux.HandleFunc("GET /religion/bible/random", handleG("religion/bible/random"))
	mux.HandleFunc("GET /religion/quran", handleG("religion/quran"))
	mux.HandleFunc("GET /religion/quran/random", handleG("religion/quran/random"))
	mux.HandleFunc("GET /youtube/search", handleG("youtube/search"))
	mux.HandleFunc("GET /youtube/video", handleG("youtube/video"))
	mux.HandleFunc("GET /youtube/download", handleGFile("youtube/download", false))
	mux.HandleFunc("GET /soundcloud/search", handleG("soundcloud/search"))
	mux.HandleFunc("GET /soundcloud/track", handleG("soundcloud/track"))
	mux.HandleFunc("GET /soundcloud/user", handleG("soundcloud/user"))
	mux.HandleFunc("GET /soundcloud/playlist", handleG("soundcloud/playlist"))
	mux.HandleFunc("GET /soundcloud/usertracks", handleG("soundcloud/usertracks"))
	mux.HandleFunc("GET /soundcloud/related", handleG("soundcloud/related"))
	mux.HandleFunc("GET /soundcloud/download/audio", handleGFile("soundcloud/download/audio", true))
	mux.HandleFunc("GET /tiktok/latest", handleG("tiktok/latest"))
	mux.HandleFunc("GET /utility/dominant-color", handleG("util/dominant-color"))
	mux.HandleFunc("POST /utility/ocr", handleP("util/ocr"))
	mux.HandleFunc("POST /utility/svg", handlePImg("util/svg"))
	mux.HandleFunc("POST /utility/zip", handlePImg("util/zip"))
	mux.HandleFunc("POST /fun/caption", handlePImg("fun/caption"))
	mux.HandleFunc("POST /fun/img2gif", handlePImg("fun/img2gif"))
	mux.HandleFunc("POST /fun/vid2gif", handlePImg("fun/vid2gif"))
	mux.HandleFunc("POST /fun/quote", handlePImg("fun/quote"))
	mux.HandleFunc("GET /fun/quote/fonts", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, runDispatch(r.Context(), "fun/quote/fonts", P{}))
	})
	mux.HandleFunc("POST /levelling/card", handlePImg("levelling/card"))
	mux.HandleFunc("POST /levelling/levelup", handlePImg("levelling/levelup"))
	mux.HandleFunc("POST /levelling/leaderboard", handlePImg("levelling/leaderboard"))
	mux.HandleFunc("POST /stats/dashboard", handlePImg("stats/dashboard"))

	port := 5461
	if v := os.Getenv("PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			port = n
		}
	} else if fv := cfg["port"]; fv != nil {
		port = num(cfg, "port", 5461)
	}
	addr := fmt.Sprintf(":%d", port)
	log.Printf("listening on %s", addr)
	srv := &http.Server{
		Addr:              addr,
		Handler:           logHandler(authHandler(mux)),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(sctx); err != nil {
			log.Printf("shutdown: %v", err)
		} else {
			log.Printf("shutdown ok")
		}
	}()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
