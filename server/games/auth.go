package games

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
)

func fetchDiscordMe(ctx context.Context, token string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://discord.com/api/users/@me", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := meHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("discord me failed")
	}
	var me struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&me); err != nil {
		return "", err
	}
	if me.ID == "" {
		return "", errors.New("discord me failed")
	}
	return me.ID, nil
}

var (
	discordMe = fetchDiscordMe
	meHTTP    = &http.Client{Timeout: 10 * time.Second}
	meMu      sync.Mutex
	mePos     = map[string]meCacheEntry{}
	meNeg     = map[string]time.Time{}
)

type meCacheEntry struct {
	id  string
	exp time.Time
}

func authID(w http.ResponseWriter, r *http.Request) (string, bool) {
	token := ""
	if parts := strings.Fields(r.Header.Get("Authorization")); len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		token = parts[1]
	}
	if token == "" {
		writeErr(w, http.StatusUnauthorized, "missing token")
		return "", false
	}
	now := time.Now()
	meMu.Lock()
	if e, ok := mePos[token]; ok {
		if now.Before(e.exp) {
			id := e.id
			meMu.Unlock()
			return id, true
		}
		delete(mePos, token)
	}
	if exp, ok := meNeg[token]; ok {
		if now.Before(exp) {
			meMu.Unlock()
			writeErr(w, http.StatusUnauthorized, "invalid token")
			return "", false
		}
		delete(meNeg, token)
	}
	meMu.Unlock()
	id, err := discordMe(r.Context(), token)
	meMu.Lock()
	defer meMu.Unlock()
	if err != nil || id == "" {
		if len(meNeg) >= 1024 {
			meNeg = map[string]time.Time{}
		}
		meNeg[token] = time.Now().Add(30 * time.Second)
		writeErr(w, http.StatusUnauthorized, "invalid token")
		return "", false
	}
	if len(mePos) >= 1024 {
		mePos = map[string]meCacheEntry{}
	}
	mePos[token] = meCacheEntry{id: id, exp: time.Now().Add(10 * time.Minute)}
	return id, true
}

func validInstance(inst string) bool {
	return len(inst) <= 128
}

func cleanName(s string) string {
	out := make([]rune, 0, 64)
	for _, c := range s {
		if unicode.IsControl(c) {
			continue
		}
		out = append(out, c)
		if len(out) == 64 {
			break
		}
	}
	return strings.TrimSpace(string(out))
}
