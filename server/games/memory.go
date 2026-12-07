package games

import (
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type memoryGame struct {
	players    []tttPlayer
	deck       []string
	matched    []bool
	flipped    []int
	turn       string
	scores     map[string]int
	winner     string
	lockUntil  time.Time
	finishedAt time.Time
}

var (
	memMu    sync.Mutex
	memGames = map[string]*memoryGame{}
	memDirty bool
	memTimer *time.Timer
)

var memSymbols = []string{"🐟", "🦊", "🍄", "🌙", "⭐", "🔥", "🍀", "💎"}

const (
	memMaxPlayers = 4
	memLock       = 1500 * time.Millisecond
)

func memPath() string {
	if p := os.Getenv("MEMORY_FILE"); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "memory.json")
	}
	return "memory.json"
}

type memSave struct {
	Players    []tttPlayer    `json:"players"`
	Deck       []string       `json:"deck"`
	Matched    []bool         `json:"matched"`
	Flipped    []int          `json:"flipped"`
	Turn       string         `json:"turn"`
	Scores     map[string]int `json:"scores"`
	Winner     string         `json:"winner"`
	LockUntil  time.Time      `json:"lock_until"`
	FinishedAt time.Time      `json:"finished_at"`
}

func saveMemLocked() {
	p := memPath()
	out := map[string]memSave{}
	for id, g := range memGames {
		out[id] = memSave{
			Players: g.players, Deck: g.deck, Matched: g.matched, Flipped: g.flipped,
			Turn: g.turn, Scores: g.scores, Winner: g.winner, LockUntil: g.lockUntil, FinishedAt: g.finishedAt,
		}
	}
	if err := saveMap(p, out); err != nil {
		log.Printf("games: save %s: %v", p, err)
	}
}

func scheduleMemSave() {
	memDirty = true
	if memTimer != nil {
		memTimer.Reset(500 * time.Millisecond)
		return
	}
	memTimer = time.AfterFunc(500*time.Millisecond, func() {
		memMu.Lock()
		defer memMu.Unlock()
		memTimer = nil
		if !memDirty {
			return
		}
		memDirty = false
		saveMemLocked()
	})
}

func sweepMemLocked() {
	changed := false
	for id, g := range memGames {
		g.pruneStale()
		old := g.winner != "" && !g.finishedAt.IsZero() && time.Since(g.finishedAt) > 10*time.Minute
		if len(g.players) == 0 || old {
			delete(memGames, id)
			changed = true
		}
	}
	if changed {
		scheduleMemSave()
	}
}

func MemoryLoad() {
	p := memPath()
	acquireSaveLock(p)
	in := loadMap[memSave](p)
	memMu.Lock()
	defer memMu.Unlock()
	for id, s := range in {
		if len(s.Deck) != len(s.Matched) || len(s.Deck) != len(memSymbols)*2 {
			continue
		}
		if s.Players == nil {
			s.Players = []tttPlayer{}
		}
		if s.Scores == nil {
			s.Scores = map[string]int{}
		}
		flipped := []int{}
		seen := map[int]bool{}
		for _, f := range s.Flipped {
			if f >= 0 && f < len(s.Deck) && !seen[f] {
				seen[f] = true
				flipped = append(flipped, f)
				if len(flipped) == 2 {
					break
				}
			}
		}
		s.Flipped = flipped
		memGames[id] = &memoryGame{
			players: s.Players, deck: s.Deck, matched: s.Matched, flipped: s.Flipped,
			turn: s.Turn, scores: s.Scores, winner: s.Winner, lockUntil: s.LockUntil, finishedAt: s.FinishedAt,
		}
	}
	sweepMemLocked()
}

func (g *memoryGame) newBoard() {
	g.deck = append([]string{}, memSymbols...)
	g.deck = append(g.deck, memSymbols...)
	rand.Shuffle(len(g.deck), func(i, j int) { g.deck[i], g.deck[j] = g.deck[j], g.deck[i] })
	g.matched = make([]bool, len(g.deck))
	g.flipped = nil
	g.winner = ""
	g.lockUntil = time.Time{}
	g.finishedAt = time.Time{}
}

func (g *memoryGame) nextTurn() {
	if len(g.players) == 0 {
		g.turn = ""
		return
	}
	for i, p := range g.players {
		if p.ID == g.turn {
			g.turn = g.players[(i+1)%len(g.players)].ID
			return
		}
	}
	g.turn = g.players[0].ID
}

func (g *memoryGame) tick() {
	if !g.lockUntil.IsZero() && time.Now().After(g.lockUntil) {
		g.flipped = nil
		g.lockUntil = time.Time{}
		g.nextTurn()
	}
}

func (g *memoryGame) has(id string) bool {
	for _, p := range g.players {
		if p.ID == id {
			return true
		}
	}
	return false
}

func (g *memoryGame) checkDone() {
	for _, m := range g.matched {
		if !m {
			return
		}
	}
	best, bestID, tie := -1, "", false
	for _, p := range g.players {
		s := g.scores[p.ID]
		if s > best {
			best, bestID, tie = s, p.ID, false
		} else if s == best {
			tie = true
		}
	}
	if tie {
		g.winner = "draw"
	} else {
		g.winner = bestID
	}
	g.finishedAt = time.Now()
}

func (g *memoryGame) snapshot(me string) P {
	players := make([]any, len(g.players))
	for i, p := range g.players {
		players[i] = P{"id": p.ID, "name": p.Name, "avatar": p.Avatar}
	}
	cards := make([]any, len(g.deck))
	for i := range g.deck {
		shown := g.matched[i]
		for _, f := range g.flipped {
			if f == i {
				shown = true
			}
		}
		if shown {
			cards[i] = g.deck[i]
		} else {
			cards[i] = ""
		}
	}
	scores := P{}
	for k, v := range g.scores {
		scores[k] = v
	}
	flipped := make([]any, len(g.flipped))
	for i, f := range g.flipped {
		flipped[i] = f
	}
	matched := make([]any, len(g.matched))
	for i, m := range g.matched {
		matched[i] = m
	}
	lock := 0
	if !g.lockUntil.IsZero() {
		lock = int(time.Until(g.lockUntil).Milliseconds())
		if lock < 0 {
			lock = 0
		}
	}
	return P{
		"cards":   cards,
		"matched": matched,
		"flipped": flipped,
		"players": players,
		"turn":    g.turn,
		"you":     g.has(me),
		"scores":  scores,
		"winner":  g.winner,
		"started": len(g.players) >= 2,
		"lock_ms": lock,
	}
}

func (g *memoryGame) pruneStale() {
	if g.winner != "" {
		return
	}
	old := g.players
	kept, dropped := prunePlayers(old, time.Now().UnixNano())
	g.players = kept
	if len(dropped) == 0 {
		return
	}
	if len(kept) < 2 {
		g.newBoard()
		g.flipped = nil
		g.lockUntil = time.Time{}
		if len(kept) > 0 {
			g.turn = kept[0].ID
		} else {
			g.turn = ""
		}
		return
	}
	idx := -1
	for i, p := range old {
		if p.ID == g.turn {
			idx = i
		}
	}
	if idx < 0 {
		return
	}
	keptIDs := map[string]bool{}
	for _, p := range kept {
		keptIDs[p.ID] = true
	}
	if !keptIDs[g.turn] {
		g.turn = kept[0].ID
		for i := idx + 1; i < len(old); i++ {
			if keptIDs[old[i].ID] {
				g.turn = old[i].ID
				break
			}
		}
		g.flipped = nil
		g.lockUntil = time.Time{}
	}
}

func memExisting(instance string) (*memoryGame, bool) {
	g := memGames[instance]
	if g == nil {
		return nil, false
	}
	g.pruneStale()
	if len(g.players) == 0 {
		delete(memGames, instance)
		scheduleMemSave()
		return nil, false
	}
	g.tick()
	return g, true
}

func memGet(instance string) *memoryGame {
	if g, ok := memExisting(instance); ok {
		return g
	}
	g := &memoryGame{scores: map[string]int{}}
	g.newBoard()
	memGames[instance] = g
	return g
}

func MemoryJoin(w http.ResponseWriter, r *http.Request) {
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
	memMu.Lock()
	defer memMu.Unlock()
	sweepMemLocked()
	g := memGet(inst)
	avatar := avatarURL(id, str(p, "avatar"))
	if !g.has(id) && len(g.players) < memMaxPlayers {
		g.players = append(g.players, tttPlayer{ID: id, Name: name, Avatar: avatar, Seen: time.Now().UnixNano()})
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
	scheduleMemSave()
	writeJSON(w, g.snapshot(id))
}

func MemoryState(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	inst := r.URL.Query().Get("instance")
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	memMu.Lock()
	defer memMu.Unlock()
	if g := memGames[inst]; g != nil {
		for i := range g.players {
			if g.players[i].ID == id {
				g.players[i].Seen = time.Now().UnixNano()
			}
		}
	}
	g, ok := memExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	writeJSON(w, g.snapshot(id))
}

func MemoryFlip(w http.ResponseWriter, r *http.Request) {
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
	memMu.Lock()
	defer memMu.Unlock()
	g, ok := memExisting(inst)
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
	case !g.lockUntil.IsZero():
		writeErr(w, 400, "wait")
		return
	case g.turn != id:
		writeErr(w, 400, "not your turn")
		return
	case cell < 0 || cell >= len(g.deck):
		writeErr(w, 400, "bad cell")
		return
	case g.matched[cell]:
		writeErr(w, 400, "card already matched")
		return
	}
	for _, f := range g.flipped {
		if f == cell {
			writeErr(w, 400, "card already flipped")
			return
		}
	}
	if len(g.flipped) < 2 && g.winner == "" {
		for i := range g.players {
			if g.players[i].ID == id {
				g.players[i].Seen = time.Now().UnixNano()
			}
		}
		g.flipped = append(g.flipped, cell)
		if len(g.flipped) == 2 {
			a, b := g.flipped[0], g.flipped[1]
			if g.deck[a] == g.deck[b] {
				g.matched[a], g.matched[b] = true, true
				g.scores[id]++
				g.flipped = nil
				g.checkDone()
			} else {
				g.lockUntil = time.Now().Add(memLock)
			}
		}
	}
	scheduleMemSave()
	writeJSON(w, g.snapshot(id))
}

func MemoryReset(w http.ResponseWriter, r *http.Request) {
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
	memMu.Lock()
	defer memMu.Unlock()
	g, ok := memExisting(inst)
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
	g.newBoard()
	g.nextTurn()
	scheduleMemSave()
	writeJSON(w, g.snapshot(id))
}
