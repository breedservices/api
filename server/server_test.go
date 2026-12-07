package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNormalize(t *testing.T) {
	p := P{"flip": "true", "count": "7", "blur": "0"}
	normalize(p)
	if p["flip"] != true || p["count"] != float64(7) || p["blur"] != false {
		t.Fatalf("normalize bad: %v", p)
	}
}

func TestPctRoundTrip(t *testing.T) {
	s := "a b&c=d+e"
	if got := pctDec(pctEnc(s)); got != s {
		t.Fatalf("roundtrip %q != %q", got, s)
	}
	if got := stripTags("<b>x</b>&amp;y"); got != "x&y" {
		t.Fatalf("stripTags: %q", got)
	}
}

func TestRedactJoined(t *testing.T) {
	args := []string{"--extractor-args", "youtube:player_client=android;youtube:po_token=sekrit;soundcloud:client_id=abc"}
	got := redact(args)[1]
	if contains(got, "sekrit") || contains(got, "abc") {
		t.Fatalf("leaked: %s", got)
	}
	if !contains(got, "player_client=android") {
		t.Fatalf("kept part lost: %s", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestCheckPublic(t *testing.T) {
	ctx := context.Background()
	if err := checkPublic(ctx, "http://127.0.0.1/x"); err == nil {
		t.Fatal("loopback allowed")
	}
	if err := checkPublic(ctx, "http://169.254.169.254/x"); err == nil {
		t.Fatal("link-local allowed")
	}
	if err := checkPublic(ctx, "http://8.8.8.8/x"); err != nil {
		t.Fatalf("public blocked: %v", err)
	}
	for _, u := range []string{"ftp://8.8.8.8/x", "file:///etc/passwd", "http:///x", "https://"} {
		if err := checkPublic(ctx, u); err == nil {
			t.Fatalf("bad url allowed: %s", u)
		}
	}
}

func TestReadPBadJSON(t *testing.T) {
	req := httptest.NewRequest("POST", "/x", strings.NewReader("{bad"))
	rec := httptest.NewRecorder()
	if _, ok := readP(rec, req); ok {
		t.Fatal("bad json accepted")
	}
	if rec.Code != 400 {
		t.Fatalf("code %d want 400", rec.Code)
	}
	req = httptest.NewRequest("POST", "/x", strings.NewReader(`{"a":1}`))
	rec = httptest.NewRecorder()
	p, ok := readP(rec, req)
	if !ok || str(p, "a") != "1" {
		t.Fatalf("good json rejected: %v %v", ok, p)
	}
}

func TestCredRejectsBadValue(t *testing.T) {
	oldCfg := cfg
	defer func() { cfg = oldCfg }()
	oldEnv, hadEnv := os.LookupEnv("PO_TOKEN")
	defer func() {
		if hadEnv {
			_ = os.Setenv("PO_TOKEN", oldEnv)
		} else {
			_ = os.Unsetenv("PO_TOKEN")
		}
	}()
	_ = os.Unsetenv("PO_TOKEN")
	cfg = P{"po_token": "a;b"}
	if got := cred(P{"po_token": "fromreq"}, "po_token", "fb"); got != "fb" {
		t.Fatalf("semicolon cred %q", got)
	}
	cfg = P{}
	if got := cred(P{"po_token": "fromreq"}, "po_token", "fb"); got != "fb" {
		t.Fatalf("request cred %q", got)
	}
	_ = os.Setenv("PO_TOKEN", "a b")
	if got := cred(P{}, "po_token", "fb"); got != "fb" {
		t.Fatalf("space cred %q", got)
	}
}

func TestSvgCaps(t *testing.T) {
	ctx := context.Background()
	v := hSvg(ctx, P{"code": `<SVG viewBox="0 0 10 10"><rect width="10" height="10"/></SVG>`})
	if m, ok := v.(P); !ok || m["error"] != "bad svg" {
		t.Fatalf("uppercase svg accepted: %v", v)
	}
	v = hSvg(ctx, P{"code": `<svg xmlns="http://www.w3.org/2000/svg" width="10000" height="10000"` +
		` viewBox="0 0 10000 10000"></svg>`})
	if m, ok := v.(P); !ok || m["error"] != "pixmap failed" {
		t.Fatalf("huge svg not capped: %v", v)
	}
}

func TestAuthAndLimit(t *testing.T) {
	dir := t.TempDir()
	kf := filepath.Join(dir, "keys.json")
	if err := os.WriteFile(kf, []byte(`{"keys":{"k1":{"limit":2}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	keysMu.Lock()
	keysPath = kf
	keysMod = time.Time{}
	keysSize = 0
	keysMap = map[string]int{}
	rateWins = map[string]*keyWin{}
	keysMu.Unlock()

	h := authHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	mk := func(key string) int {
		req := httptest.NewRequest("GET", "/search/web", nil)
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if c := mk(""); c != 401 {
		t.Fatalf("no key: %d", c)
	}
	if c := mk("k1"); c != 200 {
		t.Fatalf("first: %d", c)
	}
	if c := mk("k1"); c != 200 {
		t.Fatalf("second: %d", c)
	}
	if c := mk("k1"); c != 429 {
		t.Fatalf("third over limit: %d", c)
	}
}
