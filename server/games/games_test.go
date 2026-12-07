package games

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var tstUsers = map[string]string{"tok-a": "111", "tok-b": "222", "tok-c": "333"}

func tstReset() {
	tttMu.Lock()
	if tttTimer != nil {
		tttTimer.Stop()
		tttTimer = nil
	}
	tttDirty = false
	tttGames = map[string]*tttGame{}
	tttMu.Unlock()
	rpsMu.Lock()
	if rpsTimer != nil {
		rpsTimer.Stop()
		rpsTimer = nil
	}
	rpsDirty = false
	rpsGames = map[string]*rpsGame{}
	rpsMu.Unlock()
	hangMu.Lock()
	if hangTimer != nil {
		hangTimer.Stop()
		hangTimer = nil
	}
	hangDirty = false
	hangGames = map[string]*hangGame{}
	hangMu.Unlock()
	memMu.Lock()
	if memTimer != nil {
		memTimer.Stop()
		memTimer = nil
	}
	memDirty = false
	memGames = map[string]*memoryGame{}
	memMu.Unlock()
	wrMu.Lock()
	if wrTimer != nil {
		wrTimer.Stop()
		wrTimer = nil
	}
	wrDirty = false
	wrGames = map[string]*wrGame{}
	wrMu.Unlock()
	wyrMu.Lock()
	if wyrTimer != nil {
		wyrTimer.Stop()
		wyrTimer = nil
	}
	wyrDirty = false
	wyrGames = map[string]*wyrGame{}
	wyrMu.Unlock()
}

func tstSetup(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GAMES_FILE", filepath.Join(dir, "games.json"))
	t.Setenv("RPS_FILE", filepath.Join(dir, "rps.json"))
	t.Setenv("HANGMAN_FILE", filepath.Join(dir, "hangman.json"))
	t.Setenv("MEMORY_FILE", filepath.Join(dir, "memory.json"))
	t.Setenv("WORDRACE_FILE", filepath.Join(dir, "wordrace.json"))
	t.Setenv("WYR_FILE", filepath.Join(dir, "wyr.json"))
	tstReset()
	orig := discordMe
	discordMe = func(_ context.Context, token string) (string, error) {
		if id, ok := tstUsers[token]; ok {
			return id, nil
		}
		return "", errors.New("bad token")
	}
	meMu.Lock()
	mePos = map[string]meCacheEntry{}
	meNeg = map[string]time.Time{}
	meMu.Unlock()
	t.Cleanup(func() {
		discordMe = orig
		tstReset()
	})
}

func tstCall(t *testing.T, h http.HandlerFunc, method, url, token string, body P) (*httptest.ResponseRecorder, P) {
	t.Helper()
	var bodyStr string
	if body != nil {
		b, _ := json.Marshal(body)
		bodyStr = string(b)
	}
	req := httptest.NewRequest(method, url, strings.NewReader(bodyStr))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	out := P{}
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec, out
}

func tstCode(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("code=%d want %d body=%s", rec.Code, want, rec.Body.String())
	}
}

func tstNP(out P) int {
	ps, _ := out["players"].([]any)
	return len(ps)
}

func tstJoin(t *testing.T, h http.HandlerFunc, url, token, inst, name string) P {
	t.Helper()
	rec, out := tstCall(t, h, "POST", url, token, P{"instance": inst, "name": name, "id": "999"})
	tstCode(t, rec, http.StatusOK)
	return out
}

func TestAuthRequired(t *testing.T) {
	tstSetup(t)
	rec, _ := tstCall(t, Join, "POST", "/activity/join", "", P{"instance": "x", "name": "A"})
	tstCode(t, rec, http.StatusUnauthorized)
	rec, _ = tstCall(t, Join, "POST", "/activity/join", "bad", P{"instance": "x", "name": "A"})
	tstCode(t, rec, http.StatusUnauthorized)
	rec, _ = tstCall(t, State, "GET", "/activity/state?instance=x", "", nil)
	tstCode(t, rec, http.StatusUnauthorized)
	rec, _ = tstCall(t, State, "GET", "/activity/state?instance=x", "bad", nil)
	tstCode(t, rec, http.StatusUnauthorized)
	out := tstJoin(t, Join, "/activity/join", "tok-a", "x", "A")
	ps, _ := out["players"].([]any)
	if len(ps) != 1 {
		t.Fatalf("players=%v", out["players"])
	}
	p0, _ := ps[0].(map[string]any)
	if p0["id"] != "111" {
		t.Fatalf("player id=%v want 111", p0["id"])
	}
}

func TestHangmanSecretHidden(t *testing.T) {
	tstSetup(t)
	tstJoin(t, HangmanJoin, "/activity/hangman/join", "tok-a", "h1", "Setter")
	tstJoin(t, HangmanJoin, "/activity/hangman/join", "tok-b", "h1", "Guesser")
	rec, _ := tstCall(t, HangmanWord, "POST", "/activity/hangman/word", "tok-a", P{"instance": "h1", "word": "apple"})
	tstCode(t, rec, http.StatusOK)
	_, gout := tstCall(t, HangmanState, "GET", "/activity/hangman/state?instance=h1", "tok-b", nil)
	if gout["word"] != "" {
		t.Fatalf("guesser word=%v want empty", gout["word"])
	}
	_, sout := tstCall(t, HangmanState, "GET", "/activity/hangman/state?instance=h1", "tok-a", nil)
	if sout["word"] != "apple" {
		t.Fatalf("setter word=%v want apple", sout["word"])
	}
}

func TestRpsPickHidden(t *testing.T) {
	tstSetup(t)
	tstJoin(t, RpsJoin, "/activity/rps/join", "tok-a", "r1", "A")
	tstJoin(t, RpsJoin, "/activity/rps/join", "tok-b", "r1", "B")
	rec, out := tstCall(t, RpsPick, "POST", "/activity/rps/pick", "tok-a", P{"instance": "r1", "choice": "rock"})
	tstCode(t, rec, http.StatusOK)
	if out["your_pick"] != "rock" {
		t.Fatalf("your_pick=%v", out["your_pick"])
	}
	_, bout := tstCall(t, RpsState, "GET", "/activity/rps/state?instance=r1", "tok-b", nil)
	picks, _ := bout["picks"].(map[string]any)
	if len(picks) != 0 {
		t.Fatalf("opponent picks=%v want hidden", picks)
	}
	if bout["opp_chosen"] != true {
		t.Fatalf("opp_chosen=%v want true", bout["opp_chosen"])
	}
	rec, _ = tstCall(t, RpsPick, "POST", "/activity/rps/pick", "tok-b", P{"instance": "r1", "choice": "scissors"})
	tstCode(t, rec, http.StatusOK)
	_, aout := tstCall(t, RpsState, "GET", "/activity/rps/state?instance=r1", "tok-a", nil)
	picks, _ = aout["picks"].(map[string]any)
	if len(picks) != 2 {
		t.Fatalf("revealed picks=%v want 2", picks)
	}
}

func TestStateMissingNoCreate(t *testing.T) {
	tstSetup(t)
	rec, _ := tstCall(t, State, "GET", "/activity/state?instance=nope", "tok-a", nil)
	tstCode(t, rec, http.StatusNotFound)
	if len(tttGames) != 0 {
		t.Fatalf("state created game, games=%d", len(tttGames))
	}
	rec, _ = tstCall(t, State, "GET", "/activity/state?instance=nope", "tok-a", nil)
	tstCode(t, rec, http.StatusNotFound)
	rec, _ = tstCall(t, Move, "POST", "/activity/move", "tok-a", P{"instance": "nope", "cell": 0})
	tstCode(t, rec, http.StatusNotFound)
	if len(tttGames) != 0 {
		t.Fatalf("move created game, games=%d", len(tttGames))
	}
}

func TestTttMaxPlayersAndWinnerReset(t *testing.T) {
	tstSetup(t)
	tstJoin(t, Join, "/activity/join", "tok-a", "g1", "A")
	tstJoin(t, Join, "/activity/join", "tok-b", "g1", "B")
	out := tstJoin(t, Join, "/activity/join", "tok-c", "g1", "C")
	if tstNP(out) != 2 {
		t.Fatalf("players=%d want 2", tstNP(out))
	}
	if out["you"] != "" {
		t.Fatalf("third joiner you=%v want empty", out["you"])
	}
	moves := []struct {
		token string
		cell  int
	}{
		{"tok-a", 0}, {"tok-b", 3}, {"tok-a", 1}, {"tok-b", 4}, {"tok-a", 2},
	}
	for _, m := range moves {
		rec, mout := tstCall(t, Move, "POST", "/activity/move", m.token, P{"instance": "g1", "cell": m.cell})
		tstCode(t, rec, http.StatusOK)
		out = mout
	}
	if out["winner"] != "111" {
		t.Fatalf("winner=%v want 111", out["winner"])
	}
	rec, _ := tstCall(t, Reset, "POST", "/activity/reset", "tok-b", P{"instance": "g1"})
	tstCode(t, rec, http.StatusBadRequest)
	rec, out = tstCall(t, Reset, "POST", "/activity/reset", "tok-a", P{"instance": "g1"})
	tstCode(t, rec, http.StatusOK)
	if out["winner"] != "" {
		t.Fatalf("winner=%v want empty after winner reset", out["winner"])
	}
}

func TestDrawResetAnyMember(t *testing.T) {
	tstSetup(t)
	tstJoin(t, Join, "/activity/join", "tok-a", "d1", "A")
	tstJoin(t, Join, "/activity/join", "tok-b", "d1", "B")
	tttMu.Lock()
	tttGames["d1"].winner = "draw"
	tttGames["d1"].finishedAt = time.Now()
	tttMu.Unlock()
	rec, out := tstCall(t, Reset, "POST", "/activity/reset", "tok-b", P{"instance": "d1"})
	tstCode(t, rec, http.StatusOK)
	if out["winner"] != "" {
		t.Fatalf("winner=%v want empty after draw reset", out["winner"])
	}
	tstJoin(t, WordRaceJoin, "/activity/wordrace/join", "tok-a", "w1", "A")
	tstJoin(t, WordRaceJoin, "/activity/wordrace/join", "tok-b", "w1", "B")
	wrMu.Lock()
	wrGames["w1"].winner = "none"
	wrGames["w1"].finishedAt = time.Now()
	wrMu.Unlock()
	rec, out = tstCall(t, WordRaceReset, "POST", "/activity/wordrace/reset", "tok-b", P{"instance": "w1"})
	tstCode(t, rec, http.StatusOK)
	if out["winner"] != "" {
		t.Fatalf("winner=%v want empty after none reset", out["winner"])
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	tstSetup(t)
	tstJoin(t, Join, "/activity/join", "tok-a", "s1", "A")
	tstJoin(t, Join, "/activity/join", "tok-b", "s1", "B")
	tttMu.Lock()
	saveGamesLocked()
	tttMu.Unlock()
	if _, err := os.Stat(gamesPath()); err != nil {
		t.Fatalf("save file: %v", err)
	}
	tttMu.Lock()
	tttGames = map[string]*tttGame{}
	tttMu.Unlock()
	Load()
	if len(tttGames) != 1 {
		t.Fatalf("loaded games=%d want 1", len(tttGames))
	}
	rec, out := tstCall(t, State, "GET", "/activity/state?instance=s1", "tok-a", nil)
	tstCode(t, rec, http.StatusOK)
	if tstNP(out) != 2 {
		t.Fatalf("players=%d want 2 after load", tstNP(out))
	}
}

func TestLoadNormalization(t *testing.T) {
	tstSetup(t)
	rpsJSON := `{"r1":{"players":[{"id":"111","name":"A","avatar":""},{"id":"222","name":"B","avatar":""}],` +
		`"picks":{"111":"banana","222":"rock"},"scores":null,"round":1,"winner":"",` +
		`"finished_at":"0001-01-01T00:00:00Z"},"r2":{"players":[{"id":"111","name":"A","avatar":""}],` +
		`"picks":null,"scores":null,"round":1,"winner":"","finished_at":"0001-01-01T00:00:00Z"}}`
	if err := os.WriteFile(rpsPath(), []byte(rpsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	RpsLoad()
	g := rpsGames["r1"]
	if g == nil || g.picks["111"] != "" || g.picks["222"] != "rock" {
		t.Fatalf("r1 picks=%v", g.picks)
	}
	if rpsGames["r2"] == nil || rpsGames["r2"].picks == nil || rpsGames["r2"].scores == nil {
		t.Fatalf("r2 maps=%v %v", rpsGames["r2"].picks, rpsGames["r2"].scores)
	}
	rec, out := tstCall(t, RpsState, "GET", "/activity/rps/state?instance=r1", "tok-a", nil)
	tstCode(t, rec, http.StatusOK)
	if tstNP(out) != 2 {
		t.Fatalf("players=%d want 2", tstNP(out))
	}
	memJSON := `{"m1":{"players":[{"id":"111","name":"A","avatar":""}],"deck":["x"],` +
		`"matched":[true,true,false],"flipped":[99],"scores":null,"turn":"111","winner":"",` +
		`"lock_until":"0001-01-01T00:00:00Z","finished_at":"0001-01-01T00:00:00Z"}}`
	if err := os.WriteFile(memPath(), []byte(memJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	MemoryLoad()
	if _, ok := memGames["m1"]; ok {
		t.Fatalf("corrupt memory game kept")
	}
	rec, _ = tstCall(t, MemoryState, "GET", "/activity/memory/state?instance=m1", "tok-a", nil)
	tstCode(t, rec, http.StatusNotFound)
	wrJSON := `{"w1":{"players":[{"id":"111","name":"A","avatar":""}],"secret":"abc",` +
		`"guesses":null,"solved":null,"scores":null,"round":1,"winner":"",` +
		`"finished_at":"0001-01-01T00:00:00Z"}}`
	if err := os.WriteFile(wrPath(), []byte(wrJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	WordRaceLoad()
	rec, _ = tstCall(t, WordRaceState, "GET", "/activity/wordrace/state?instance=w1", "tok-a", nil)
	tstCode(t, rec, http.StatusNotFound)
	wyrJSON := `{"y1":{"players":[{"id":"111","name":"A","avatar":""},{"id":"222","name":"B","avatar":""}],` +
		`"prompt":9999,"used":null,"votes":{"111":0,"222":7},"round":1,"revealed":false,` +
		`"finished_at":"0001-01-01T00:00:00Z"}}`
	if err := os.WriteFile(wyrPath(), []byte(wyrJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	WyrLoad()
	yg := wyrGames["y1"]
	if yg == nil || yg.prompt != 0 || len(yg.votes) != 1 || yg.votes["111"] != 0 {
		t.Fatalf("wyr normalized=%+v votes=%v", yg, yg.votes)
	}
	rec, out = tstCall(t, WyrState, "GET", "/activity/wyr/state?instance=y1", "tok-a", nil)
	tstCode(t, rec, http.StatusOK)
	if tstNP(out) != 2 {
		t.Fatalf("players=%d want 2", tstNP(out))
	}
}

func TestJoinValidation(t *testing.T) {
	tstSetup(t)
	rec, _ := tstCall(t, Join, "POST", "/activity/join", "tok-a",
		P{"instance": strings.Repeat("x", 129), "name": "A"})
	tstCode(t, rec, http.StatusBadRequest)
	if got := avatarURL("111", "https://evil.example/x.png"); got != "" {
		t.Fatalf("avatar url=%q want empty", got)
	}
	if got := avatarURL("111", "abc/def"); got != "" {
		t.Fatalf("avatar slash=%q want empty", got)
	}
	want := "https://cdn.discordapp.com/avatars/111/good_hash-1.png?size=128"
	if got := avatarURL("111", "good_hash-1"); got != want {
		t.Fatalf("avatar=%q want %q", got, want)
	}
	if got := avatarURL("111", strings.Repeat("a", 129)); got != "" {
		t.Fatalf("long avatar=%q want empty", got)
	}
	if got := cleanName(strings.Repeat("a", 70)); len([]rune(got)) != 64 {
		t.Fatalf("name runes=%d want 64", len([]rune(got)))
	}
	if got := cleanName("a\tb\nc"); got != "abc" {
		t.Fatalf("clean name=%q want abc", got)
	}
}
