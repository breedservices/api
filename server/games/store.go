package games

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"syscall"
	"time"
)

var (
	saveLockMu    sync.Mutex
	saveLockFiles = map[string]*os.File{}
)

func writeSave(path string, b []byte) error {
	tmp := fmt.Sprintf("%s.tmp-%d-%d", path, os.Getpid(), time.Now().UnixNano())
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func acquireSaveLock(path string) {
	saveLockMu.Lock()
	defer saveLockMu.Unlock()
	if _, ok := saveLockFiles[path]; ok {
		return
	}
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		log.Fatalf("games: cannot open save lock for %s: %v", path, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		log.Fatalf("games: save lock for %s already held: %v", path, err)
	}
	saveLockFiles[path] = f
}

func saveMap[T any](path string, m map[string]T) error {
	if len(m) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return writeSave(path, b)
}

func loadMap[T any](path string) map[string]T {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var in map[string]T
	if err := json.Unmarshal(b, &in); err != nil {
		log.Printf("games: load %s: %v", path, err)
		return nil
	}
	return in
}
