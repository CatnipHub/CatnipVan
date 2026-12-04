package hostbridge

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const (
	fnvOffset = uint64(0xcbf29ce484222325)
	fnvPrime  = uint64(0x100000001b3)
	mask52    = (uint64(1) << 52) - 1
)

func hashToNumber(s string) string {
	h := fnvOffset
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h = (h * fnvPrime) & 0xffffffffffffffff
	}
	n := h & mask52
	if n < 100000000 {
		n += 100000000
	}
	return strconv.FormatUint(n, 10)
}

type idSection struct {
	fwd map[string]string
	rev map[string]targetHint
}

type targetHint struct {
	Scene string `json:"scene"`
	ID    string `json:"id"`
}

type idmapFile struct {
	Bots map[string]map[string]string `json:"bots"`
}

var storeMu sync.Mutex
var storeCache = map[string]*idmapStore{}

type idmapStore struct {
	file     string
	loaded   bool
	sections map[string]*idSection
}

type IdMap struct {
	file    string
	aiqq    string
	section *idSection
}

func loadStore(file string) *idmapStore {
	storeMu.Lock()
	defer storeMu.Unlock()
	if s, ok := storeCache[file]; ok {
		return s
	}
	s := &idmapStore{file: file, sections: make(map[string]*idSection)}
	storeCache[file] = s
	return s
}

func (s *idmapStore) load() error {
	if s.loaded {
		return nil
	}
	s.loaded = true
	raw, err := os.ReadFile(s.file)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var f idmapFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return err
	}
	if f.Bots == nil {
		return nil
	}
	for aiqq, entries := range f.Bots {
		sec := &idSection{fwd: make(map[string]string), rev: make(map[string]targetHint)}
		for k, v := range entries {
			sec.fwd[k] = v
			scene := "private"
			if strings.HasPrefix(k, "g:") {
				scene = "group"
			}
			sec.rev[v] = targetHint{Scene: scene, ID: k[2:]}
		}
		s.sections[aiqq] = sec
	}
	return nil
}

func (s *idmapStore) save() error {
	out := idmapFile{Bots: make(map[string]map[string]string)}
	for aiqq, sec := range s.sections {
		m := make(map[string]string, len(sec.fwd))
		for k, v := range sec.fwd {
			m[k] = v
		}
		out.Bots[aiqq] = m
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(s.file, append(data, '\n'), 0o600)
}

func NewIdMap(file, aiqq string) (*IdMap, error) {
	st := loadStore(file)
	if err := st.load(); err != nil {
		return nil, err
	}
	sec, ok := st.sections[aiqq]
	if !ok {
		sec = &idSection{fwd: make(map[string]string), rev: make(map[string]targetHint)}
		st.sections[aiqq] = sec
	}
	return &IdMap{file: file, aiqq: aiqq, section: sec}, nil
}

func (m *IdMap) ToNumber(scene, id string) string {
	if id == "" {
		return "0"
	}
	if isDigits(id) {
		return id
	}
	key := "u:" + id
	if scene == "group" {
		key = "g:" + id
	}
	if n, ok := m.section.fwd[key]; ok {
		return n
	}
	n := hashToNumber(key)
	m.section.fwd[key] = n
	m.section.rev[n] = targetHint{Scene: scene, ID: id}
	_ = loadStore(m.file).save()
	return n
}

func (m *IdMap) ToTarget(number, scene string) (sceneOut, id string, ok bool) {
	if hit, exists := m.section.rev[number]; exists {
		return hit.Scene, hit.ID, true
	}
	if isDigits(number) {
		if scene == "group" {
			return "group", number, true
		}
		if scene == "private" {
			return "private", number, true
		}
	}
	return "", "", false
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	if s[0] == '-' {
		s = s[1:]
	}
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func segmentsToCQText(segs any, m *IdMap) string {
	switch v := segs.(type) {
	case string:
		return v
	case []any:
		var b strings.Builder
		for _, it := range v {
			row, _ := it.(map[string]any)
			if row == nil {
				continue
			}
			typ, _ := row["type"].(string)
			data, _ := row["data"].(map[string]any)
			switch typ {
			case "text":
				b.WriteString(fmt.Sprint(data["text"]))
			case "at":
				qq := fmt.Sprint(data["qq"])
				b.WriteString("[CQ:at,qq=" + m.ToNumber("private", qq) + "]")
			case "image":
				b.WriteString("[CQ:image,file=" + fmt.Sprint(data["file"]) + "]")
			case "face":
				b.WriteString("[CQ:face,id=" + fmt.Sprint(data["id"]) + "]")
			}
		}
		return b.String()
	default:
		return fmt.Sprint(segs)
	}
}
