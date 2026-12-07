package games

import (
	_ "embed"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed words.txt
var wordList string

var (
	wordsOnce sync.Once
	words     []string
)

func hasWord(w string) bool {
	i := sort.SearchStrings(words, w)
	return i < len(words) && words[i] == w
}

func knownWord(w string) bool {
	wordsOnce.Do(func() {
		words = strings.Split(strings.TrimSpace(wordList), "\n")
		sort.Strings(words)
	})
	w = strings.ToLower(w)
	if hasWord(w) {
		return true
	}
	for _, suf := range []string{"s", "es", "ed", "ing", "ly", "er", "ers", "d"} {
		if strings.HasSuffix(w, suf) {
			stem := strings.TrimSuffix(w, suf)
			if hasWord(stem) || hasWord(stem+"e") {
				return true
			}
		}
	}
	return false
}

func validWordPhrase(w string) bool {
	if len(w) < 2 {
		return false
	}
	found := 0
	for _, part := range strings.FieldsFunc(w, func(r rune) bool {
		return r < 'a' || r > 'z'
	}) {
		if len(part) < 2 || !knownWord(part) {
			return false
		}
		found++
	}
	return found > 0
}

type hangGame struct {
	players    []tttPlayer
	setter     string
	word       string
	guessed    []string
	misses     int
	phase      string
	winner     string
	scores     map[string]int
	finishedAt time.Time
}

var (
	hangMu    sync.Mutex
	hangGames = map[string]*hangGame{}
	hangDirty bool
	hangTimer *time.Timer
)

const (
	hangMaxMisses  = 6
	hangMaxPlayers = 10
)

func hangPath() string {
	if p := os.Getenv("HANGMAN_FILE"); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "hangman.json")
	}
	return "hangman.json"
}

type hangSave struct {
	Players    []tttPlayer    `json:"players"`
	Setter     string         `json:"setter"`
	Word       string         `json:"word"`
	Guessed    []string       `json:"guessed"`
	Misses     int            `json:"misses"`
	Phase      string         `json:"phase"`
	Winner     string         `json:"winner"`
	Scores     map[string]int `json:"scores"`
	FinishedAt time.Time      `json:"finished_at"`
}

func saveHangLocked() {
	p := hangPath()
	out := map[string]hangSave{}
	for id, g := range hangGames {
		out[id] = hangSave{
			Players: g.players, Setter: g.setter, Word: g.word, Guessed: g.guessed,
			Misses: g.misses, Phase: g.phase, Winner: g.winner, Scores: g.scores, FinishedAt: g.finishedAt,
		}
	}
	if err := saveMap(p, out); err != nil {
		log.Printf("games: save %s: %v", p, err)
	}
}

func scheduleHangSave() {
	hangDirty = true
	if hangTimer != nil {
		hangTimer.Reset(500 * time.Millisecond)
		return
	}
	hangTimer = time.AfterFunc(500*time.Millisecond, func() {
		hangMu.Lock()
		defer hangMu.Unlock()
		hangTimer = nil
		if !hangDirty {
			return
		}
		hangDirty = false
		saveHangLocked()
	})
}

func sweepHangLocked() {
	changed := false
	for id, g := range hangGames {
		g.pruneStale()
		old := g.winner != "" && !g.finishedAt.IsZero() && time.Since(g.finishedAt) > 10*time.Minute
		if len(g.players) == 0 || old {
			delete(hangGames, id)
			changed = true
		}
	}
	if changed {
		scheduleHangSave()
	}
}

func HangmanLoad() {
	p := hangPath()
	acquireSaveLock(p)
	in := loadMap[hangSave](p)
	hangMu.Lock()
	defer hangMu.Unlock()
	for id, s := range in {
		if s.Players == nil {
			s.Players = []tttPlayer{}
		}
		if s.Scores == nil {
			s.Scores = map[string]int{}
		}
		if s.Phase == "" {
			if s.Word != "" {
				s.Phase = "playing"
			} else {
				s.Phase = "picking"
			}
		}
		hangGames[id] = &hangGame{
			players: s.Players, setter: s.Setter, word: s.Word, guessed: s.Guessed,
			misses: s.Misses, phase: s.Phase, winner: s.Winner, scores: s.Scores, finishedAt: s.FinishedAt,
		}
	}
	sweepHangLocked()
}

func hangTouch(instance, id string) {
	if g := hangGames[instance]; g != nil {
		for i := range g.players {
			if g.players[i].ID == id {
				g.players[i].Seen = time.Now().UnixNano()
			}
		}
	}
}

func (g *hangGame) resetRound() {
	g.word = ""
	g.guessed = nil
	g.misses = 0
	g.phase = "picking"
	g.winner = ""
	g.finishedAt = time.Time{}
}

func (g *hangGame) pruneStale() {
	if g.winner != "" {
		return
	}
	kept, dropped := prunePlayers(g.players, time.Now().UnixNano())
	g.players = kept
	if len(dropped) == 0 {
		return
	}
	setterHere := false
	for _, p := range kept {
		if p.ID == g.setter {
			setterHere = true
		}
	}
	if !setterHere && len(kept) > 0 {
		g.setter = kept[0].ID
	}
	if !setterHere || len(kept) < 2 {
		g.resetRound()
	}
}

func hangExisting(instance string) (*hangGame, bool) {
	g := hangGames[instance]
	if g == nil {
		return nil, false
	}
	g.pruneStale()
	if len(g.players) == 0 {
		delete(hangGames, instance)
		scheduleHangSave()
		return nil, false
	}
	return g, true
}

func hangGet(instance string) *hangGame {
	if g, ok := hangExisting(instance); ok {
		return g
	}
	g := &hangGame{phase: "picking", scores: map[string]int{}}
	hangGames[instance] = g
	return g
}

func (g *hangGame) has(id string) bool {
	for _, p := range g.players {
		if p.ID == id {
			return true
		}
	}
	return false
}

func (g *hangGame) roleOf(id string) string {
	if id == g.setter {
		return "setter"
	}
	if g.has(id) {
		return "guesser"
	}
	return "spectator"
}

func (g *hangGame) pattern() []any {
	out := []any{}
	set := map[string]bool{}
	for _, l := range g.guessed {
		set[l] = true
	}
	for _, r := range g.word {
		s := string(r)
		if r == ' ' || r == '\'' || r == '-' {
			out = append(out, s)
		} else if set[s] {
			out = append(out, s)
		} else {
			out = append(out, "_")
		}
	}
	return out
}

func (g *hangGame) snapshot(me string) P {
	players := make([]any, len(g.players))
	for i, p := range g.players {
		players[i] = P{"id": p.ID, "name": p.Name, "avatar": p.Avatar}
	}
	scores := P{}
	for k, v := range g.scores {
		scores[k] = v
	}
	guessed := make([]any, len(g.guessed))
	for i, l := range g.guessed {
		guessed[i] = l
	}
	word := ""
	if me == g.setter || g.winner != "" {
		word = g.word
	}
	return P{
		"players":    players,
		"you":        g.roleOf(me),
		"phase":      g.phase,
		"setter":     g.setter,
		"pattern":    g.pattern(),
		"word":       word,
		"guessed":    guessed,
		"misses":     g.misses,
		"max_misses": hangMaxMisses,
		"winner":     g.winner,
		"scores":     scores,
		"started":    len(g.players) >= 2,
	}
}

func HangmanJoin(w http.ResponseWriter, r *http.Request) {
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
	hangMu.Lock()
	defer hangMu.Unlock()
	sweepHangLocked()
	g := hangGet(inst)
	avatar := avatarURL(id, str(p, "avatar"))
	if !g.has(id) && len(g.players) < hangMaxPlayers {
		g.players = append(g.players, tttPlayer{ID: id, Name: name, Avatar: avatar, Seen: time.Now().UnixNano()})
		if len(g.players) == 1 {
			g.setter = id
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
	scheduleHangSave()
	writeJSON(w, g.snapshot(id))
}

func HangmanState(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	inst := r.URL.Query().Get("instance")
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	hangMu.Lock()
	defer hangMu.Unlock()
	hangTouch(inst, id)
	g, ok := hangExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	writeJSON(w, g.snapshot(id))
}

func HangmanWord(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	p := readP(r)
	inst := str(p, "instance")
	word := strings.ToLower(strings.TrimSpace(str(p, "word")))
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	hangMu.Lock()
	defer hangMu.Unlock()
	g, ok := hangExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	letters := 0
	valid := len(word) >= 2 && len(word) <= 45
	for _, r := range word {
		if r >= 'a' && r <= 'z' {
			letters++
		} else if r != ' ' && r != '-' && r != '\'' {
			valid = false
		}
	}
	switch {
	case !g.has(id):
		writeErr(w, 400, "not a player")
	case len(g.players) < 2:
		writeErr(w, 400, "waiting for opponent")
	case id != g.setter:
		writeErr(w, 400, "only the setter picks the word")
	case g.phase != "picking":
		writeErr(w, 400, "word already set")
	case !valid || letters < 2:
		writeErr(w, 400, "word must be 2-45 letters, spaces, hyphens or apostrophes")
	case !validWordPhrase(word):
		writeErr(w, 400, "that isn't a real word")
	default:
		g.word = word
		g.phase = "playing"
		for i := range g.players {
			if g.players[i].ID == id {
				g.players[i].Seen = time.Now().UnixNano()
			}
		}
		scheduleHangSave()
		writeJSON(w, g.snapshot(id))
	}
}

func HangmanGuess(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	p := readP(r)
	inst := str(p, "instance")
	letter := strings.ToLower(strings.TrimSpace(str(p, "letter")))
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	hangMu.Lock()
	defer hangMu.Unlock()
	g, ok := hangExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	already := false
	for _, l := range g.guessed {
		if l == letter {
			already = true
		}
	}
	switch {
	case !g.has(id):
		writeErr(w, 400, "not a player")
	case id == g.setter:
		writeErr(w, 400, "you are the setter")
	case g.phase != "playing":
		writeErr(w, 400, "no word to guess yet")
	case len(letter) != 1 || letter[0] < 'a' || letter[0] > 'z':
		writeErr(w, 400, "pick a single letter a-z")
	case already:
		writeErr(w, 400, "already guessed")
	default:
		g.guessed = append(g.guessed, letter)
		for i := range g.players {
			if g.players[i].ID == id {
				g.players[i].Seen = time.Now().UnixNano()
			}
		}
		if !strings.Contains(g.word, letter) {
			g.misses++
		}
		pat := g.pattern()
		done := true
		for _, c := range pat {
			if c == "_" {
				done = false
			}
		}
		switch {
		case done:
			g.winner = id
		case g.misses >= hangMaxMisses:
			g.winner = g.setter
		}
		if g.winner != "" {
			g.phase = "done"
			g.scores[g.winner]++
			g.finishedAt = time.Now()
		}
		scheduleHangSave()
		writeJSON(w, g.snapshot(id))
	}
}

func HangmanReset(w http.ResponseWriter, r *http.Request) {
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
	hangMu.Lock()
	defer hangMu.Unlock()
	g, ok := hangExisting(inst)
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
	idx := 0
	for i, pl := range g.players {
		if pl.ID == g.setter {
			idx = i
			break
		}
	}
	g.setter = g.players[(idx+1)%len(g.players)].ID
	g.resetRound()
	scheduleHangSave()
	writeJSON(w, g.snapshot(id))
}
