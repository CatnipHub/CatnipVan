package txtlex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// LexiconStore is a path-jailed key-value and list store.
type LexiconStore struct {
	root  string
	mu    sync.Mutex
	cache map[string]*fileCache
}

type fileCache struct {
	mtime int64
	m     map[string]string
}

func NewLexiconStore(root string) (*LexiconStore, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	return &LexiconStore{root: root, cache: make(map[string]*fileCache)}, nil
}

func encKV(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, "\t", `\t`)
	v = strings.ReplaceAll(v, "\r", "")
	v = strings.ReplaceAll(v, "\n", `\n`)
	return v
}

func decKV(v string) string {
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' && i+1 < len(v) {
			switch v[i+1] {
			case '\\':
				b.WriteByte('\\')
				i++
			case 't':
				b.WriteByte('\t')
				i++
			case 'n':
				b.WriteByte('\n')
				i++
			default:
				b.WriteByte(v[i])
			}
			continue
		}
		b.WriteByte(v[i])
	}
	return b.String()
}

// Resolve checks path jail.
func (s *LexiconStore) Resolve(file string) (string, error) {
	file = strings.TrimSpace(file)
	var p string
	if filepath.IsAbs(file) {
		p = filepath.Clean(file)
	} else {
		raw := strings.TrimLeft(file, `/\`)
		raw = strings.TrimLeft(raw, "\\")
		p = filepath.Join(s.root, raw)
	}
	p, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	root := s.root
	if !strings.HasSuffix(root, string(os.PathSeparator)) {
		root += string(os.PathSeparator)
	}
	if p != s.root && !strings.HasPrefix(p, root) {
		return "", fmt.Errorf("词库路径越界：%s", file)
	}
	return p, nil
}

func (s *LexiconStore) load(file string) (string, map[string]string, error) {
	p, err := s.Resolve(file)
	if err != nil {
		return "", nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := os.Stat(p)
	if err != nil {
		return p, make(map[string]string), nil
	}
	if c, ok := s.cache[p]; ok && c.mtime == st.ModTime().UnixNano() {
		cp := make(map[string]string, len(c.m))
		for k, v := range c.m {
			cp[k] = v
		}
		return p, cp, nil
	}
	data, _ := os.ReadFile(p)
	m := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		if tab := strings.Index(line, "\t"); tab >= 0 {
			m[decKV(line[:tab])] = decKV(line[tab+1:])
			continue
		}
		if eq := strings.Index(line, "="); eq > 0 {
			m[line[:eq]] = line[eq+1:]
		} else {
			m[line] = ""
		}
	}
	s.cache[p] = &fileCache{mtime: st.ModTime().UnixNano(), m: m}
	cp := make(map[string]string, len(m))
	for k, v := range m {
		cp[k] = v
	}
	return p, cp, nil
}

// Read returns a key value.
func (s *LexiconStore) Read(file, key, def string) (string, error) {
	_, m, err := s.load(file)
	if err != nil {
		return def, err
	}
	if v, ok := m[key]; ok {
		return v, nil
	}
	return def, nil
}

// Write sets a key value.
func (s *LexiconStore) Write(file, key, value string) error {
	p, m, err := s.load(file)
	if err != nil {
		return err
	}
	m[key] = value
	return s.saveMap(p, m)
}

func (s *LexiconStore) saveMap(p string, m map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	var lines []string
	for k, v := range m {
		lines = append(lines, encKV(k)+"\t"+encKV(v))
	}
	body := strings.Join(lines, "\n")
	if body != "" {
		body += "\n"
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(body), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		return err
	}
	st, _ := os.Stat(p)
	s.mu.Lock()
	s.cache[p] = &fileCache{mtime: st.ModTime().UnixNano(), m: m}
	s.mu.Unlock()
	return nil
}

// Keys lists keys in a file.
func (s *LexiconStore) Keys(file string) ([]string, error) {
	_, m, err := s.load(file)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out, nil
}

// Has reports key presence.
func (s *LexiconStore) Has(file, key string) (bool, error) {
	_, m, err := s.load(file)
	if err != nil {
		return false, err
	}
	_, ok := m[key]
	return ok, nil
}

// Del removes a key.
func (s *LexiconStore) Del(file, key string) (bool, error) {
	p, m, err := s.load(file)
	if err != nil {
		return false, err
	}
	if _, ok := m[key]; !ok {
		return false, nil
	}
	delete(m, key)
	if err := s.saveMap(p, m); err != nil {
		return false, err
	}
	s.mu.Lock()
	delete(s.cache, p)
	s.mu.Unlock()
	return true, nil
}

// DelFile removes a store file.
func (s *LexiconStore) DelFile(file string) (bool, error) {
	p, err := s.Resolve(file)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	delete(s.cache, p)
	s.mu.Unlock()
	if _, err := os.Stat(p); err != nil {
		return false, nil
	}
	if err := os.Remove(p); err != nil {
		return false, err
	}
	return true, nil
}

// List reads a list file.
func (s *LexiconStore) List(file string) ([]string, error) {
	p, err := s.Resolve(file)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return []string{}, nil
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		if tab := strings.Index(line, "\t"); tab >= 0 {
			out = append(out, decKV(line[:tab]))
		} else {
			out = append(out, decKV(line))
		}
	}
	return out, nil
}

// ListWrite writes list items.
func (s *LexiconStore) ListWrite(file string, items []string) error {
	p, err := s.Resolve(file)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	var lines []string
	for _, i := range items {
		lines = append(lines, encKV(i))
	}
	body := strings.Join(lines, "\n")
	if body != "" {
		body += "\n"
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.cache, p)
	s.mu.Unlock()
	return nil
}

func (s *LexiconStore) ListAdd(file, item string) (bool, error) {
	items, err := s.List(file)
	if err != nil {
		return false, err
	}
	for _, i := range items {
		if i == item {
			return false, nil
		}
	}
	items = append(items, item)
	return true, s.ListWrite(file, items)
}

func (s *LexiconStore) ListDel(file, item string) (bool, error) {
	items, err := s.List(file)
	if err != nil {
		return false, err
	}
	next := items[:0]
	removed := false
	for _, i := range items {
		if i == item {
			removed = true
			continue
		}
		next = append(next, i)
	}
	if !removed {
		return false, nil
	}
	return true, s.ListWrite(file, next)
}

func (s *LexiconStore) ListClear(file string) error {
	return s.ListWrite(file, nil)
}

func (s *LexiconStore) ListHas(file, item string, exact bool) (bool, error) {
	items, err := s.List(file)
	if err != nil {
		return false, err
	}
	if exact {
		for _, i := range items {
			if i == item {
				return true, nil
			}
		}
		return false, nil
	}
	for _, i := range items {
		if strings.Contains(i, item) {
			return true, nil
		}
	}
	return false, nil
}

func (s *LexiconStore) ListCount(file string) (int, error) {
	items, err := s.List(file)
	return len(items), err
}
