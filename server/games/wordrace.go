package games

import (
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type wrGame struct {
	players    []tttPlayer
	secret     string
	guesses    map[string][]string
	solved     map[string]bool
	winner     string
	scores     map[string]int
	round      int
	finishedAt time.Time
}

var (
	wrMu    sync.Mutex
	wrGames = map[string]*wrGame{}
	wrDirty bool
	wrTimer *time.Timer
	fiveMu  sync.Once
	fiveWs  []string
)

const wrMaxTries = 6

func fiveWords() []string {
	fiveMu.Do(func() {
		for _, w := range strings.Fields(wordList) {
			if len(w) == 5 && w == strings.ToLower(w) {
				ok := true
				for _, c := range w {
					if c < 'a' || c > 'z' {
						ok = false
					}
				}
				if ok {
					fiveWs = append(fiveWs, w)
				}
			}
		}
	})
	return fiveWs
}

func wrPath() string {
	if p := os.Getenv("WORDRACE_FILE"); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "wordrace.json")
	}
	return "wordrace.json"
}

type wrSave struct {
	Players    []tttPlayer         `json:"players"`
	Secret     string              `json:"secret"`
	Guesses    map[string][]string `json:"guesses"`
	Solved     map[string]bool     `json:"solved"`
	Winner     string              `json:"winner"`
	Scores     map[string]int      `json:"scores"`
	Round      int                 `json:"round"`
	FinishedAt time.Time           `json:"finished_at"`
}

func saveWrLocked() {
	p := wrPath()
	out := map[string]wrSave{}
	for id, g := range wrGames {
		out[id] = wrSave{
			Players: g.players, Secret: g.secret, Guesses: g.guesses, Solved: g.solved,
			Winner: g.winner, Scores: g.scores, Round: g.round, FinishedAt: g.finishedAt,
		}
	}
	if err := saveMap(p, out); err != nil {
		log.Printf("games: save %s: %v", p, err)
	}
}

func scheduleWrSave() {
	wrDirty = true
	if wrTimer != nil {
		wrTimer.Reset(500 * time.Millisecond)
		return
	}
	wrTimer = time.AfterFunc(500*time.Millisecond, func() {
		wrMu.Lock()
		defer wrMu.Unlock()
		wrTimer = nil
		if !wrDirty {
			return
		}
		wrDirty = false
		saveWrLocked()
	})
}

func sweepWrLocked() {
	changed := false
	for id, g := range wrGames {
		g.pruneStale()
		old := g.winner != "" && !g.finishedAt.IsZero() && time.Since(g.finishedAt) > 10*time.Minute
		if len(g.players) == 0 || old {
			delete(wrGames, id)
			changed = true
		}
	}
	if changed {
		scheduleWrSave()
	}
}

func WordRaceLoad() {
	p := wrPath()
	acquireSaveLock(p)
	in := loadMap[wrSave](p)
	wrMu.Lock()
	defer wrMu.Unlock()
	for id, s := range in {
		if len(s.Secret) != 5 {
			continue
		}
		if s.Players == nil {
			s.Players = []tttPlayer{}
		}
		if s.Guesses == nil {
			s.Guesses = map[string][]string{}
		}
		if s.Solved == nil {
			s.Solved = map[string]bool{}
		}
		if s.Scores == nil {
			s.Scores = map[string]int{}
		}
		for pid, gs := range s.Guesses {
			keep := make([]string, 0, len(gs))
			for _, gu := range gs {
				if len(gu) == 5 {
					keep = append(keep, gu)
					if len(keep) == wrMaxTries {
						break
					}
				}
			}
			s.Guesses[pid] = keep
		}
		wrGames[id] = &wrGame{
			players: s.Players, secret: s.Secret, guesses: s.Guesses, solved: s.Solved,
			winner: s.Winner, scores: s.Scores, round: s.Round, finishedAt: s.FinishedAt,
		}
	}
	sweepWrLocked()
}

func wrNewSecret() string {
	ws := fiveWords()
	if len(ws) == 0 {
		return "breed"
	}
	return ws[rand.Intn(len(ws))]
}

func (g *wrGame) newRound() {
	g.secret = wrNewSecret()
	g.guesses = map[string][]string{}
	g.solved = map[string]bool{}
	g.winner = ""
	g.finishedAt = time.Time{}
}

func feedback(secret, guess string) []string {
	out := make([]string, 5)
	counts := map[byte]int{}
	for i := 0; i < 5; i++ {
		if guess[i] == secret[i] {
			out[i] = "green"
		} else {
			counts[secret[i]]++
		}
	}
	for i := 0; i < 5; i++ {
		if out[i] == "green" {
			continue
		}
		if counts[guess[i]] > 0 {
			out[i] = "yellow"
			counts[guess[i]]--
		} else {
			out[i] = "gray"
		}
	}
	return out
}

func (g *wrGame) has(id string) bool {
	for _, p := range g.players {
		if p.ID == id {
			return true
		}
	}
	return false
}

func (g *wrGame) snapshot(me string) P {
	players := make([]any, len(g.players))
	for i, p := range g.players {
		players[i] = P{
			"id": p.ID, "name": p.Name, "avatar": p.Avatar,
			"tries": len(g.guesses[p.ID]), "solved": g.solved[p.ID],
		}
	}
	rows := []any{}
	for _, gu := range g.guesses[me] {
		rows = append(rows, P{"word": strings.ToUpper(gu), "marks": feedback(g.secret, gu)})
	}
	scores := P{}
	for k, v := range g.scores {
		scores[k] = v
	}
	secret := ""
	if g.winner != "" {
		secret = strings.ToUpper(g.secret)
	}
	return P{
		"players": players,
		"you":     g.has(me),
		"rows":    rows,
		"tries":   len(g.guesses[me]),
		"max":     wrMaxTries,
		"solved":  g.solved[me],
		"winner":  g.winner,
		"secret":  secret,
		"scores":  scores,
		"round":   g.round,
		"started": len(g.players) >= 2,
	}
}

func (g *wrGame) pruneStale() {
	if g.winner != "" {
		return
	}
	kept, dropped := prunePlayers(g.players, time.Now().UnixNano())
	g.players = kept
	if len(dropped) == 0 {
		return
	}
	if len(kept) < 2 {
		g.newRound()
	}
}

func wrExisting(instance string) (*wrGame, bool) {
	g := wrGames[instance]
	if g == nil {
		return nil, false
	}
	g.pruneStale()
	if len(g.players) == 0 {
		delete(wrGames, instance)
		scheduleWrSave()
		return nil, false
	}
	return g, true
}

func wrGet(instance string) *wrGame {
	if g, ok := wrExisting(instance); ok {
		return g
	}
	g := &wrGame{scores: map[string]int{}, round: 1}
	g.newRound()
	wrGames[instance] = g
	return g
}

func WordRaceJoin(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	p := readP(r)
	inst, name := str(p, "instance"), cleanName(str(p, "name"))
	if inst == "" {
		writeErr(w, 400, "instance required")
		return
	}
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	wrMu.Lock()
	defer wrMu.Unlock()
	sweepWrLocked()
	g := wrGet(inst)
	avatar := avatarURL(id, str(p, "avatar"))
	if !g.has(id) && len(g.players) < 10 {
		g.players = append(g.players, tttPlayer{ID: id, Name: name, Avatar: avatar, Seen: time.Now().UnixNano()})
	} else {
		for i := range g.players {
			if g.players[i].ID == id {
				g.players[i].Seen = time.Now().UnixNano()
				if avatar != "" {
					g.players[i].Avatar = avatar
				}
			}
		}
	}
	scheduleWrSave()
	writeJSON(w, g.snapshot(id))
}

func WordRaceState(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	inst := r.URL.Query().Get("instance")
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	wrMu.Lock()
	defer wrMu.Unlock()
	if g := wrGames[inst]; g != nil {
		for i := range g.players {
			if g.players[i].ID == id {
				g.players[i].Seen = time.Now().UnixNano()
			}
		}
	}
	g, ok := wrExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	writeJSON(w, g.snapshot(id))
}

func WordRaceGuess(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	p := readP(r)
	inst := str(p, "instance")
	guess := strings.ToLower(strings.TrimSpace(str(p, "word")))
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	wrMu.Lock()
	defer wrMu.Unlock()
	g, ok := wrExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	switch {
	case !g.has(id):
		writeErr(w, 400, "not a player")
		return
	case len(g.players) < 2:
		writeErr(w, 400, "waiting for opponent")
		return
	case g.winner != "":
		writeErr(w, 400, "game over")
		return
	case g.solved[id]:
		writeErr(w, 400, "already solved")
		return
	case len(g.guesses[id]) >= wrMaxTries:
		writeErr(w, 400, "out of tries")
		return
	case len(guess) != 5 || !knownWord(guess):
		writeErr(w, 400, "guess must be a real 5 letter word")
		return
	}
	for i := range g.players {
		if g.players[i].ID == id {
			g.players[i].Seen = time.Now().UnixNano()
		}
	}
	g.guesses[id] = append(g.guesses[id], guess)
	if guess == g.secret {
		g.solved[id] = true
		g.winner = id
		g.scores[id]++
		g.finishedAt = time.Now()
	} else {
		allOut := true
		for _, pl := range g.players {
			if len(g.guesses[pl.ID]) < wrMaxTries && !g.solved[pl.ID] {
				allOut = false
			}
		}
		if allOut {
			g.winner = "none"
			g.finishedAt = time.Now()
		}
	}
	scheduleWrSave()
	writeJSON(w, g.snapshot(id))
}

func WordRaceReset(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	p := readP(r)
	inst := str(p, "instance")
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	wrMu.Lock()
	defer wrMu.Unlock()
	g, ok := wrExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	if !g.has(id) {
		writeErr(w, 400, "not a player")
		return
	}
	if g.winner == "" {
		writeErr(w, 400, "game not finished")
		return
	}
	if id != g.winner && g.winner != "none" && g.winner != "draw" {
		writeErr(w, 400, "only the winner can reset")
		return
	}
	for i := range g.players {
		if g.players[i].ID == id {
			g.players[i].Seen = time.Now().UnixNano()
		}
	}
	g.newRound()
	g.round++
	scheduleWrSave()
	writeJSON(w, g.snapshot(id))
}
