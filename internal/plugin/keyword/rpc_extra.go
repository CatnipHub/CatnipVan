package keyword

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/Van-Zone/CatnipVan/internal/rpc"
)

// safeSeg guards path segments (selfId / lexicon id) received from the GUI.
func safeSeg(s string) bool {
	if s == "" || len([]rune(s)) > 64 || strings.HasPrefix(s, ".") {
		return false
	}
	return !strings.ContainsAny(s, "/\\\x00:*?\"<>|") && !strings.Contains(s, "..")
}

// anyStr renders a JSON scalar as text; nil becomes "".
func anyStr(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return fmt.Sprintf("%.0f", t)
	default:
		return fmt.Sprint(t)
	}
}

func (p *Plugin) registerExtraRPC() {
	rpc.Register("keyword.selfIds", func(ctx context.Context, _ *rpc.Server, _ map[string]any) (any, error) {
		set := map[string]bool{}
		if ents, err := os.ReadDir(p.store.root()); err == nil {
			for _, e := range ents {
				if e.IsDir() && safeSeg(e.Name()) {
					set[e.Name()] = true
				}
			}
		}
		for _, b := range p.rt.ListBots() {
			if id, _ := b["selfId"].(string); safeSeg(id) {
				set[id] = true
			}
		}
		out := make([]string, 0, len(set))
		for k := range set {
			out = append(out, k)
		}
		sort.Strings(out)
		return out, nil
	})
	rpc.Register("keyword.getTags", func(ctx context.Context, _ *rpc.Server, _ map[string]any) (any, error) {
		return p.store.loadConfig().Value, nil
	})
	rpc.Register("keyword.saveTags", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		val, ok := params["value"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("value 必须是对象")
		}
		l := p.store.fileLock("config")
		l.Lock()
		defer l.Unlock()
		cfg := p.store.loadConfig()
		cfg.Value = val
		return true, p.store.writeJSON(p.store.configPath(), cfg)
	})
	rpc.Register("keyword.getData", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		selfID, _ := params["selfId"].(string)
		if !safeSeg(selfID) {
			return nil, fmt.Errorf("selfId 不合法")
		}
		var store CoinStorage
		_ = p.store.readJSON(p.store.coinPath(selfID), &store)
		if store.Work == nil {
			store.Work = []CoinItem{}
		}
		return store, nil
	})
	rpc.Register("keyword.saveData", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		selfID, _ := params["selfId"].(string)
		if !safeSeg(selfID) {
			return nil, fmt.Errorf("selfId 不合法")
		}
		raw, _ := json.Marshal(params["data"])
		var store CoinStorage
		if err := json.Unmarshal(raw, &store); err != nil {
			return nil, fmt.Errorf("data 结构不合法：%v", err)
		}
		if store.Work == nil {
			store.Work = []CoinItem{}
		}
		return true, p.store.writeJSON(p.store.coinPath(selfID), store)
	})
	rpc.Register("keyword.deleteTask", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		selfID, _ := params["selfId"].(string)
		if !safeSeg(selfID) {
			return nil, fmt.Errorf("selfId 不合法")
		}
		idx, ok := params["index"].(float64)
		list := p.store.readTasks(selfID)
		i := int(idx)
		if !ok || float64(i) != idx || i < 0 || i >= len(list.Work) {
			return nil, fmt.Errorf("任务序号越界")
		}
		list.Work = append(list.Work[:i], list.Work[i+1:]...)
		if err := p.store.saveTasks(selfID, list); err != nil {
			return nil, err
		}
		p.tasks.restartSelf(ctx, selfID, list)
		return list, nil
	})
}
