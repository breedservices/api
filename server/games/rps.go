package games

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type rpsGame struct {
	players    []tttPlayer
	picks      map[string]string
	scores     map[string]int
	round      int
	winner     string
	finishedAt time.Time
}

var (
	rpsMu    sync.Mutex
	rpsGames = map[string]*rpsGame{}
	rpsDirty bool
	rpsTimer *time.Timer
)

func rpsPath() string {
	if p := os.Getenv("RPS_FILE"); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "rps.json")
	}
	return "rps.json"
}

type rpsSave struct {
	Players    []tttPlayer       `json:"players"`
	Picks      map[string]string `json:"picks"`
	Scores     map[string]int    `json:"scores"`
	Round      int               `json:"round"`
	Winner     string            `json:"winner"`
	FinishedAt time.Time         `json:"finished_at"`
}

func saveRpsLocked() {
	p := rpsPath()
	out := map[string]rpsSave{}
	for id, g := range rpsGames {
		out[id] = rpsSave{
			Players: g.players, Picks: g.picks, Scores: g.scores,
			Round: g.round, Winner: g.winner, FinishedAt: g.finishedAt,
		}
	}
	if err := saveMap(p, out); err != nil {
		log.Printf("games: save %s: %v", p, err)
	}
}

func scheduleRpsSave() {
	rpsDirty = true
	if rpsTimer != nil {
		rpsTimer.Reset(500 * time.Millisecond)
		return
	}
	rpsTimer = time.AfterFunc(500*time.Millisecond, func() {
		rpsMu.Lock()
		defer rpsMu.Unlock()
		rpsTimer = nil
		if !rpsDirty {
			return
		}
		rpsDirty = false
		saveRpsLocked()
	})
}

func sweepRpsLocked() {
	changed := false
	for id, g := range rpsGames {
		g.pruneStale()
		old := g.winner != "" && !g.finishedAt.IsZero() && time.Since(g.finishedAt) > 10*time.Minute
		if len(g.players) == 0 || old {
			delete(rpsGames, id)
			changed = true
		}
	}
	if changed {
		scheduleRpsSave()
	}
}

func RpsLoad() {
	p := rpsPath()
	acquireSaveLock(p)
	in := loadMap[rpsSave](p)
	rpsMu.Lock()
	defer rpsMu.Unlock()
	for id, s := range in {
		if s.Players == nil {
			s.Players = []tttPlayer{}
		}
		if s.Picks == nil {
			s.Picks = map[string]string{}
		}
		if s.Scores == nil {
			s.Scores = map[string]int{}
		}
		for pid, pick := range s.Picks {
			if rpsBeats[pick] == "" {
				delete(s.Picks, pid)
			}
		}
		rpsGames[id] = &rpsGame{
			players: s.Players, picks: s.Picks, scores: s.Scores,
			round: s.Round, winner: s.Winner, finishedAt: s.FinishedAt,
		}
	}
	sweepRpsLocked()
}

func rpsTouch(instance, id string) {
	if g := rpsGames[instance]; g != nil {
		for i := range g.players {
			if g.players[i].ID == id {
				g.players[i].Seen = time.Now().UnixNano()
			}
		}
	}
}

func (g *rpsGame) pruneStale() {
	if g.winner != "" {
		return
	}
	kept, dropped := prunePlayers(g.players, time.Now().UnixNano())
	g.players = kept
	if len(dropped) == 0 {
		return
	}
	g.picks = map[string]string{}
}

func rpsExisting(instance string) (*rpsGame, bool) {
	g := rpsGames[instance]
	if g == nil {
		return nil, false
	}
	g.pruneStale()
	if len(g.players) == 0 {
		delete(rpsGames, instance)
		scheduleRpsSave()
		return nil, false
	}
	return g, true
}

func rpsGet(instance string) *rpsGame {
	if g, ok := rpsExisting(instance); ok {
		return g
	}
	g := &rpsGame{picks: map[string]string{}, scores: map[string]int{}, round: 1}
	rpsGames[instance] = g
	return g
}

func (g *rpsGame) has(id string) bool {
	for _, p := range g.players {
		if p.ID == id {
			return true
		}
	}
	return false
}

func (g *rpsGame) snapshot(me string) P {
	players := make([]any, len(g.players))
	for i, p := range g.players {
		players[i] = P{"id": p.ID, "name": p.Name, "avatar": p.Avatar}
	}
	picks := P{}
	if len(g.picks) >= 2 {
		for k, v := range g.picks {
			picks[k] = v
		}
	}
	scores := P{}
	for k, v := range g.scores {
		scores[k] = v
	}
	oppChosen := false
	for _, p := range g.players {
		if p.ID != me {
			_, oppChosen = g.picks[p.ID]
		}
	}
	return P{
		"players":    players,
		"you":        g.has(me),
		"your_pick":  g.picks[me],
		"opp_chosen": oppChosen,
		"picks":      picks,
		"scores":     scores,
		"round":      g.round,
		"winner":     g.winner,
		"started":    len(g.players) >= 2,
	}
}

func avatarURL(id, raw string) string {
	if raw == "" || len(raw) > 128 || strings.Contains(raw, "/") ||
		strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return ""
	}
	for _, c := range raw {
		ok := c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-'
		if !ok {
			return ""
		}
	}
	return fmt.Sprintf("https://cdn.discordapp.com/avatars/%s/%s.png?size=128", id, raw)
}

func RpsJoin(w http.ResponseWriter, r *http.Request) {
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
	rpsMu.Lock()
	defer rpsMu.Unlock()
	sweepRpsLocked()
	g := rpsGet(inst)
	avatar := avatarURL(id, str(p, "avatar"))
	if !g.has(id) && len(g.players) < 2 {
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
	scheduleRpsSave()
	writeJSON(w, g.snapshot(id))
}

func RpsState(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	inst := r.URL.Query().Get("instance")
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	rpsMu.Lock()
	defer rpsMu.Unlock()
	rpsTouch(inst, id)
	g, ok := rpsExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	writeJSON(w, g.snapshot(id))
}

var rpsBeats = map[string]string{"rock": "scissors", "paper": "rock", "scissors": "paper"}

func RpsPick(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	p := readP(r)
	inst, choice := str(p, "instance"), strings.ToLower(str(p, "choice"))
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	rpsMu.Lock()
	defer rpsMu.Unlock()
	g, ok := rpsExisting(inst)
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
		writeErr(w, 400, "round over")
		return
	case rpsBeats[choice] == "":
		writeErr(w, 400, "bad choice")
		return
	}
	g.picks[id] = choice
	for i := range g.players {
		if g.players[i].ID == id {
			g.players[i].Seen = time.Now().UnixNano()
		}
	}
	if len(g.picks) >= 2 {
		var a, b string
		for _, pl := range g.players {
			if a == "" {
				a = pl.ID
			} else {
				b = pl.ID
			}
		}
		ca, cb := g.picks[a], g.picks[b]
		switch {
		case ca == cb:
			g.winner = "draw"
		case rpsBeats[ca] == cb:
			g.winner = a
		default:
			g.winner = b
		}
		if g.winner != "draw" {
			g.scores[g.winner]++
		}
		g.finishedAt = time.Now()
	}
	scheduleRpsSave()
	writeJSON(w, g.snapshot(id))
}

func RpsReset(w http.ResponseWriter, r *http.Request) {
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
	rpsMu.Lock()
	defer rpsMu.Unlock()
	g, ok := rpsExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	if !g.has(id) {
		writeErr(w, 400, "not a player")
		return
	}
	if g.winner == "" {
		writeErr(w, 400, "round not finished")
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
	g.picks = map[string]string{}
	g.winner = ""
	g.round++
	g.finishedAt = time.Time{}
	scheduleRpsSave()
	writeJSON(w, g.snapshot(id))
}
