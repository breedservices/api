package games

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

type P = map[string]any

func readP(r *http.Request) P {
	b, _ := io.ReadAll(http.MaxBytesReader(nil, r.Body, 32*1024*1024))
	var p P
	if err := json.Unmarshal(b, &p); err != nil || p == nil {
		p = P{}
	}
	return p
}

func writeJSON(w http.ResponseWriter, v any) {
	b, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(`{"error":` + strconv.Quote(msg) + `}`))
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
	}
	return def
}

type tttPlayer struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Symbol string `json:"symbol"`
	Avatar string `json:"avatar"`
	Seen   int64  `json:"seen"`
}

const seenTTL = 60 * time.Second

func prunePlayers(players []tttPlayer, now int64) (kept []tttPlayer, dropped []tttPlayer) {
	kept = make([]tttPlayer, 0, len(players))
	for _, p := range players {
		if p.Seen == 0 {
			p.Seen = now
			kept = append(kept, p)
		} else if now-p.Seen <= int64(seenTTL) {
			kept = append(kept, p)
		} else {
			dropped = append(dropped, p)
		}
	}
	return kept, dropped
}

type tttGame struct {
	players    []tttPlayer
	board      [9]string
	turn       string
	winner     string
	line       []int
	finishedAt time.Time
}

var (
	tttMu    sync.Mutex
	tttGames = map[string]*tttGame{}
	tttDirty bool
	tttTimer *time.Timer
)

var tttLines = [][3]int{
	{0, 1, 2}, {3, 4, 5}, {6, 7, 8},
	{0, 3, 6}, {1, 4, 7}, {2, 5, 8},
	{0, 4, 8}, {2, 4, 6},
}

func (g *tttGame) symbolOf(id string) string {
	for _, p := range g.players {
		if p.ID == id {
			return p.Symbol
		}
	}
	return ""
}

func (g *tttGame) snapshot(me string) P {
	board := make([]any, 9)
	for i, c := range g.board {
		board[i] = c
	}
	players := make([]any, len(g.players))
	for i, p := range g.players {
		players[i] = P{"id": p.ID, "name": p.Name, "symbol": p.Symbol, "avatar": p.Avatar}
	}
	var line any
	if g.line != nil {
		ln := make([]any, len(g.line))
		for i, v := range g.line {
			ln[i] = v
		}
		line = ln
	}
	ts := g.symbolOf(g.turn)
	return P{
		"board":       board,
		"turn":        g.turn,
		"turn_symbol": ts,
		"winner":      g.winner,
		"line":        line,
		"players":     players,
		"you":         g.symbolOf(me),
		"started":     len(g.players) >= 2,
	}
}

func gamesPath() string {
	if p := os.Getenv("GAMES_FILE"); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "games.json")
	}
	return "games.json"
}

type tttSave struct {
	Players    []tttPlayer `json:"players"`
	Board      [9]string   `json:"board"`
	Turn       string      `json:"turn"`
	Winner     string      `json:"winner"`
	Line       []int       `json:"line"`
	FinishedAt time.Time   `json:"finished_at"`
}

func saveGamesLocked() {
	p := gamesPath()
	out := map[string]tttSave{}
	for id, g := range tttGames {
		out[id] = tttSave{
			Players: g.players, Board: g.board, Turn: g.turn,
			Winner: g.winner, Line: g.line, FinishedAt: g.finishedAt,
		}
	}
	if err := saveMap(p, out); err != nil {
		log.Printf("games: save %s: %v", p, err)
	}
}

func scheduleTttSave() {
	tttDirty = true
	if tttTimer != nil {
		tttTimer.Reset(500 * time.Millisecond)
		return
	}
	tttTimer = time.AfterFunc(500*time.Millisecond, func() {
		tttMu.Lock()
		defer tttMu.Unlock()
		tttTimer = nil
		if !tttDirty {
			return
		}
		tttDirty = false
		saveGamesLocked()
	})
}

func sweepTttLocked() {
	changed := false
	for id, g := range tttGames {
		g.pruneStale()
		old := g.winner != "" && !g.finishedAt.IsZero() && time.Since(g.finishedAt) > 10*time.Minute
		if len(g.players) == 0 || old {
			delete(tttGames, id)
			changed = true
		}
	}
	if changed {
		scheduleTttSave()
	}
}

func Load() {
	p := gamesPath()
	acquireSaveLock(p)
	in := loadMap[tttSave](p)
	tttMu.Lock()
	defer tttMu.Unlock()
	for id, s := range in {
		if s.Players == nil {
			s.Players = []tttPlayer{}
		}
		tttGames[id] = &tttGame{
			players: s.Players, board: s.Board, turn: s.Turn,
			winner: s.Winner, line: s.Line, finishedAt: s.FinishedAt,
		}
	}
	sweepTttLocked()
}

func (g *tttGame) pruneStale() {
	if g.winner != "" {
		return
	}
	kept, dropped := prunePlayers(g.players, time.Now().UnixNano())
	g.players = kept
	if len(dropped) == 0 {
		return
	}
	g.board = [9]string{}
	g.line = nil
	if len(kept) > 0 {
		g.turn = kept[0].ID
	} else {
		g.turn = ""
	}
}

func tttTouch(instance, id string) {
	if g := tttGames[instance]; g != nil {
		for i := range g.players {
			if g.players[i].ID == id {
				g.players[i].Seen = time.Now().UnixNano()
			}
		}
	}
}

func tttExisting(instance string) (*tttGame, bool) {
	g := tttGames[instance]
	if g == nil {
		return nil, false
	}
	g.pruneStale()
	if len(g.players) == 0 {
		delete(tttGames, instance)
		scheduleTttSave()
		return nil, false
	}
	return g, true
}

func tttGet(instance string) *tttGame {
	if g, ok := tttExisting(instance); ok {
		return g
	}
	g := &tttGame{}
	tttGames[instance] = g
	return g
}

func Join(w http.ResponseWriter, r *http.Request) {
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
	tttMu.Lock()
	defer tttMu.Unlock()
	sweepTttLocked()
	g := tttGet(inst)
	avatar := avatarURL(id, str(p, "avatar"))
	if g.symbolOf(id) == "" && len(g.players) < 2 {
		sym := "X"
		if len(g.players) == 1 && g.players[0].Symbol == "X" {
			sym = "O"
		}
		g.players = append(g.players, tttPlayer{ID: id, Name: name, Symbol: sym, Avatar: avatar, Seen: time.Now().UnixNano()})
		if len(g.players) == 1 {
			g.turn = id
		}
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
	scheduleTttSave()
	writeJSON(w, g.snapshot(id))
}

func State(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	inst := r.URL.Query().Get("instance")
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	tttMu.Lock()
	defer tttMu.Unlock()
	tttTouch(inst, id)
	g, ok := tttExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	writeJSON(w, g.snapshot(id))
}

func Move(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	p := readP(r)
	inst, cell := str(p, "instance"), num(p, "cell", -1)
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	tttMu.Lock()
	defer tttMu.Unlock()
	g, ok := tttExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	sym := g.symbolOf(id)
	switch {
	case sym == "":
		writeErr(w, 400, "not a player")
	case len(g.players) < 2:
		writeErr(w, 400, "waiting for opponent")
	case g.winner != "":
		writeErr(w, 400, "game over")
	case g.turn != id:
		writeErr(w, 400, "not your turn")
	case cell < 0 || cell > 8:
		writeErr(w, 400, "bad cell")
	case g.board[cell] != "":
		writeErr(w, 400, "cell taken")
	default:
		for i := range g.players {
			if g.players[i].ID == id {
				g.players[i].Seen = time.Now().UnixNano()
			}
		}
		g.board[cell] = sym
		won := false
		for _, ln := range tttLines {
			if g.board[ln[0]] == sym && g.board[ln[1]] == sym && g.board[ln[2]] == sym {
				g.winner = id
				g.line = []int{ln[0], ln[1], ln[2]}
				won = true
				break
			}
		}
		if !won {
			full := true
			for _, c := range g.board {
				if c == "" {
					full = false
				}
			}
			if full {
				g.winner = "draw"
			}
		}
		if g.winner != "" {
			g.finishedAt = time.Now()
		}
		if g.winner == "" {
			for _, pl := range g.players {
				if pl.ID != id {
					g.turn = pl.ID
				}
			}
		}
		scheduleTttSave()
		writeJSON(w, g.snapshot(id))
	}
}

func Reset(w http.ResponseWriter, r *http.Request) {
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
	tttMu.Lock()
	defer tttMu.Unlock()
	g, ok := tttExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	if g.symbolOf(id) == "" {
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
	g.board = [9]string{}
	g.line = nil
	turn := id
	if g.winner != "" && g.winner != "draw" {
		turn = g.winner
	} else if len(g.players) > 0 {
		turn = g.players[0].ID
	}
	g.winner = ""
	g.turn = turn
	g.finishedAt = time.Time{}
	scheduleTttSave()
	writeJSON(w, g.snapshot(id))
}
