package keyword

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type LexiconManager struct {
	store *storage
}

func newLexiconManager(store *storage) *LexiconManager {
	return &LexiconManager{store: store}
}

func (m *LexiconManager) Get(selfID, lexID, text string) (*LexMatch, error) {
	root, err := m.store.loadLex(selfID, lexID)
	if err != nil {
		return nil, err
	}
	var normal, wild []map[string]any
	for _, it := range root.Work {
		kw := entryKeyword(it)
		if kw == "[n.1]" {
			wild = append(wild, it)
		} else {
			normal = append(normal, it)
		}
	}
	for _, it := range normal {
		if hit := matchEntry(it, text); hit != nil {
			return hit, nil
		}
	}
	var best *LexMatch
	bestScore := -1
	for _, it := range wild {
		if hit := matchEntry(it, text); hit != nil {
			score := strings.Count(hit.Keyword, "[n.")
			if score > bestScore {
				bestScore = score
				best = hit
			}
		}
	}
	return best, nil
}

func matchEntry(it map[string]any, text string) *LexMatch {
	kw := entryKeyword(it)
	rule, ok := it[kw].(map[string]any)
	if !ok {
		return nil
	}
	mode := 1
	if v, ok := rule["s"].(float64); ok {
		mode = int(v)
	}
	var replies []string
	switch rv := rule["r"].(type) {
	case []any:
		for _, x := range rv {
			replies = append(replies, fmt.Sprint(x))
		}
	case []string:
		replies = rv
	}
	if len(replies) == 0 {
		return nil
	}
	id := entryID(it)
	if mode == 1 {
		if strings.Contains(kw, "[n.") {
			cap := matchTemplate(kw, text)
			if cap == nil {
				return nil
			}
			return &LexMatch{ReplyList: replies, Capture: cap, Exact: true, ID: id, Keyword: kw}
		}
		if text == kw {
			return &LexMatch{ReplyList: replies, Exact: true, ID: id, Keyword: kw}
		}
		return nil
	}
	if strings.Contains(text, kw) {
		cap := matchTemplate(kw, text)
		return &LexMatch{ReplyList: replies, Capture: cap, Fuzzy: true, ID: id, Keyword: kw}
	}
	return nil
}

func matchTemplate(template, input string) []string {
	safe := strings.ReplaceAll(template, "[", "\\[")
	safe = strings.ReplaceAll(safe, "]", "\\]")
	phRE := regexp.MustCompile(`\\\[n\.(\d+)\\\]`)
	placeholder := []int{}
	for _, m := range phRE.FindAllStringSubmatch(safe, -1) {
		if len(m) > 1 {
			n, _ := strconv.Atoi(m[1])
			placeholder = append(placeholder, n)
		}
	}
	pattern := "^" + phRE.ReplaceAllString(safe, "(.+?)") + "$"
	rx, err := regexp.Compile(pattern)
	if err != nil {
		return nil
	}
	m := rx.FindStringSubmatch(input)
	if m == nil {
		return nil
	}
	result := make([]string, 7)
	for i, idx := range placeholder {
		if idx < len(result) && i+1 < len(m) {
			result[idx] = m[i+1]
		}
	}
	for _, v := range result {
		if v != "" {
			return result
		}
	}
	return nil
}

func (m *LexiconManager) Add(selfID, lexID, keyword, reply string, mode int) error {
	root, err := m.store.loadLex(selfID, lexID)
	if err != nil {
		return err
	}
	for i, it := range root.Work {
		if _, ok := it[keyword]; ok {
			rule := it[keyword].(map[string]any)
			list := toStringSlice(rule["r"])
			for _, r := range list {
				if r == reply {
					return nil
				}
			}
			rule["r"] = append(toAnySlice(list), reply)
			it[keyword] = rule
			root.Work[i] = it
			return m.store.saveLex(selfID, lexID, root)
		}
	}
	root.MaxID++
	item := map[string]any{"id": root.MaxID}
	item[keyword] = map[string]any{"r": []any{reply}, "s": mode}
	root.Work = append(root.Work, item)
	return m.store.saveLex(selfID, lexID, root)
}

func toStringSlice(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			out = append(out, fmt.Sprint(x))
		}
		return out
	default:
		return nil
	}
}

func toAnySlice(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

func (m *LexiconManager) Remove(selfID, lexID, query string) (string, error) {
	root, err := m.store.loadLex(selfID, lexID)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(query, "#") {
		id, err := strconv.Atoi(strings.TrimPrefix(query, "#"))
		if err != nil {
			return "", err
		}
		for i, it := range root.Work {
			if entryID(it) == id {
				if id == 0 {
					return "禁止删除内置词条", nil
				}
				root.Work = append(root.Work[:i], root.Work[i+1:]...)
				root.Recycle = append(root.Recycle, it)
				return fmt.Sprintf("已删除 id:%d", id), m.store.saveLex(selfID, lexID, root)
			}
		}
		return fmt.Sprintf("不存在 id:%d", id), nil
	}
	var keep, deleted []map[string]any
	for _, it := range root.Work {
		if entryKeyword(it) == query {
			if entryID(it) == 0 {
				keep = append(keep, it)
				continue
			}
			deleted = append(deleted, it)
			continue
		}
		keep = append(keep, it)
	}
	root.Work = keep
	root.Recycle = append(root.Recycle, deleted...)
	msg := "未找到对应触发词"
	if len(deleted) > 0 {
		msg = fmt.Sprintf("成功删除 %d 条", len(deleted))
	}
	return msg, m.store.saveLex(selfID, lexID, root)
}

func (m *LexiconManager) Look(selfID, lexID, query string) (string, error) {
	root, err := m.store.loadLex(selfID, lexID)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if strings.HasPrefix(query, "#") {
		id, _ := strconv.Atoi(strings.TrimPrefix(query, "#"))
		for _, it := range root.Work {
			if entryID(it) == id {
				b.WriteString(fmt.Sprintf("［ID%d］%s\n", id, entryKeyword(it)))
			}
		}
	} else if query != "" {
		for _, it := range root.Work {
			kw := entryKeyword(it)
			if strings.Contains(kw, query) {
				b.WriteString(fmt.Sprintf("［ID%d］%s\n", entryID(it), kw))
			}
		}
	} else {
		for _, it := range root.Work {
			b.WriteString(fmt.Sprintf("［ID%d］%s\n", entryID(it), entryKeyword(it)))
		}
	}
	b.WriteString(fmt.Sprintf("\n工作区 %d 条，回收站 %d 条", len(root.Work), len(root.Recycle)))
	return b.String(), nil
}

func (m *LexiconManager) Reload(selfID, lexID string) error {
	path := m.store.lexPath(selfID, lexID)
	_, err := os.Stat(path)
	return err
}
