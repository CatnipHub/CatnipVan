package keyword

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type storage struct {
	dataDir string
	mu      sync.Mutex
	locks   map[string]*sync.Mutex
}

func newStorage(dataDir string) *storage {
	return &storage{dataDir: dataDir, locks: make(map[string]*sync.Mutex)}
}

func (s *storage) root() string {
	return s.dataDir
}

func (s *storage) configPath() string {
	return filepath.Join(s.dataDir, "config.json")
}

func (s *storage) lexPath(selfID, lexID string) string {
	return filepath.Join(s.dataDir, selfID, "lexicon", lexID+".json")
}

func (s *storage) coinPath(selfID string) string {
	return filepath.Join(s.dataDir, selfID, "data.json")
}

func (s *storage) taskPath(selfID string) string {
	return filepath.Join(s.dataDir, selfID, "task.json")
}

func (s *storage) fileLock(key string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locks[key] == nil {
		s.locks[key] = &sync.Mutex{}
	}
	return s.locks[key]
}

func (s *storage) readJSON(path string, dest any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

func (s *storage) writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func (s *storage) loadConfig() PluginConfig {
	cfg := PluginConfig{Value: map[string]any{}}
	_ = s.readJSON(s.configPath(), &cfg)
	if cfg.Value == nil {
		cfg.Value = map[string]any{}
	}
	return cfg
}

func (s *storage) loadLex(selfID, lexID string) (*LexRoot, error) {
	path := s.lexPath(selfID, lexID)
	var root LexRoot
	if err := s.readJSON(path, &root); err != nil {
		if os.IsNotExist(err) {
			root = LexRoot{Work: []map[string]any{}, Recycle: []map[string]any{}}
			return &root, nil
		}
		return nil, err
	}
	if root.Work == nil {
		root.Work = []map[string]any{}
	}
	if root.Recycle == nil {
		root.Recycle = []map[string]any{}
	}
	ensureBuiltin(&root)
	return &root, nil
}

func ensureBuiltin(root *LexRoot) {
	for _, it := range root.Work {
		if id, _ := it["id"].(float64); int(id) == 0 {
			return
		}
	}
	builtin := map[string]any{
		"id": 0,
		"[n.1]": map[string]any{
			"r": []any{`[judge.{[userid]in[coin.0.OWNER.0.0.[selfid]]}|{[userid]in[coin.0.MASTER.0.0.[selfid]]}][n.1]`},
			"s": 1,
		},
	}
	root.Work = append([]map[string]any{builtin}, root.Work...)
}

func (s *storage) saveLex(selfID, lexID string, root *LexRoot) error {
	return s.writeJSON(s.lexPath(selfID, lexID), root)
}

func (s *storage) coinsOp(selfID, group, user, change, typ, note string) (string, error) {
	path := s.coinPath(selfID)
	if change == "list" || change == "list_top" || change == "list_bottom" {
		var store CoinStorage
		_ = s.readJSON(path, &store)
		list := filterCoins(store.Work, group, typ)
		return formatCoinList(list, change), nil
	}
	if change == "0" {
		var store CoinStorage
		_ = s.readJSON(path, &store)
		for _, it := range store.Work {
			if it.Group == group && it.Type == typ && it.User == user {
				return it.Data, nil
			}
		}
		return "0", nil
	}
	lock := s.fileLock(path)
	lock.Lock()
	defer lock.Unlock()
	var store CoinStorage
	_ = s.readJSON(path, &store)
	assign, appendMode, removeMode := false, false, false
	val := change
	if strings.HasPrefix(change, "||") && strings.HasSuffix(change, "||") {
		val = change[2 : len(change)-2]
		assign = true
	} else if strings.HasPrefix(change, "++") {
		val = strings.TrimSpace(change[2:])
		appendMode = true
	} else if strings.HasPrefix(change, "--") {
		val = strings.TrimSpace(change[2:])
		removeMode = true
	} else if len(change) > 1 && (change[0] == '+' || change[0] == '-') {
		n, _ := parseInt(change[1:])
		delta := n
		if change[0] == '-' {
			delta = -n
		}
		val = ""
		change = fmt.Sprintf("%d", delta)
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	idx := -1
	for i, it := range store.Work {
		if it.Group == group && it.Type == typ && it.User == user {
			idx = i
			break
		}
	}
	if idx < 0 {
		store.Work = append(store.Work, CoinItem{Group: group, Type: typ, User: user, Data: "0", Note: note, Uptime: now})
		idx = len(store.Work) - 1
	}
	item := &store.Work[idx]
	if assign {
		item.Data = val
	} else if appendMode {
		item.Data = strings.TrimSpace(item.Data + val)
	} else if removeMode {
		item.Data = strings.ReplaceAll(item.Data, val, "")
	} else if change != "" {
		cur, _ := parseInt(item.Data)
		delta, _ := parseInt(change)
		item.Data = fmt.Sprintf("%d", cur+delta)
	}
	item.Uptime = now
	if note != "" {
		item.Note = note
	}
	return item.Data, s.writeJSON(path, store)
}

func filterCoins(items []CoinItem, group, typ string) []CoinItem {
	out := make([]CoinItem, 0, len(items))
	for _, it := range items {
		if it.Type != typ {
			continue
		}
		if group != "0" && it.Group != group {
			continue
		}
		out = append(out, it)
	}
	return out
}

func formatCoinList(list []CoinItem, mode string) string {
	lines := make([]string, 0, len(list))
	for i, it := range list {
		name := it.Note
		if name == "" {
			name = it.User
		}
		lines = append(lines, fmt.Sprintf("%d. %s ｜ %s", i+1, name, it.Data))
	}
	if mode == "list_top" {
		b, _ := json.Marshal(list)
		return string(b)
	}
	return strings.Join(lines, "\n")
}

func parseInt(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(strings.TrimSpace(s), "%d", &n)
	return n, err
}

func (s *storage) readTasks(selfID string) TaskList {
	var list TaskList
	_ = s.readJSON(s.taskPath(selfID), &list)
	if list.Work == nil {
		list.Work = []TaskConfig{}
	}
	return list
}

func (s *storage) saveTasks(selfID string, list TaskList) error {
	return s.writeJSON(s.taskPath(selfID), list)
}

func entryKeyword(it map[string]any) string {
	for k := range it {
		if k != "id" {
			return k
		}
	}
	return ""
}

func entryID(it map[string]any) int {
	switch v := it["id"].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return -1
}
