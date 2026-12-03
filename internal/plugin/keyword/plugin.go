package keyword

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Van-Zone/CatnipVan/internal/config"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/Van-Zone/CatnipVan/internal/rpc"
	"github.com/Van-Zone/CatnipVan/internal/runtime"
)

// Plugin is the keyword lexicon plugin.
type Plugin struct {
	cfg    config.KeywordConfig
	rt     *runtime.Runtime
	store  *storage
	lex    *LexiconManager
	tasks  *taskRunner
	cancel context.CancelFunc
}

// New creates the plugin.
func New(cfg config.KeywordConfig) runtime.Plugin {
	return &Plugin{cfg: cfg}
}

func (p *Plugin) Name() string { return "keyword" }

func (p *Plugin) Start(ctx context.Context, r *runtime.Runtime) error {
	if !p.cfg.Enable {
		return nil
	}
	p.rt = r
	dataDir := p.cfg.DataDir
	if dataDir == "" {
		dataDir = "data/keyword"
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	cfgPath := filepath.Join(dataDir, "config.json")
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		_ = os.WriteFile(cfgPath, []byte("{}\n"), 0o644)
	}
	p.store = newStorage(dataDir)
	p.lex = newLexiconManager(p.store)
	p.tasks = newTaskRunner(r, p.store)
	runCtx, cancel := context.WithCancel(ctx)
	p.cancel = cancel
	p.tasks.restartAll(runCtx)
	p.registerRPC()
	r.Bus.On(message.PostGroupMessage, p.onMessage)
	r.Bus.On(message.PostPrivateMessage, p.onMessage)
	r.Log.Info("keyword ready", map[string]any{"dataDir": dataDir})
	return nil
}

func (p *Plugin) Stop(ctx context.Context) error {
	if p.cancel != nil {
		p.cancel()
	}
	return nil
}

func (p *Plugin) registerRPC() {
	rpc.Register("keyword.listLexicons", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		selfID, _ := params["selfId"].(string)
		if selfID == "" {
			return nil, fmt.Errorf("selfId required")
		}
		dir := filepath.Join(p.store.root(), selfID, "lexicon")
		ents, err := os.ReadDir(dir)
		if err != nil {
			return []string{"default"}, nil
		}
		var names []string
		for _, e := range ents {
			if !e.IsDir() && filepath.Ext(e.Name()) == ".json" {
				names = append(names, strings.TrimSuffix(e.Name(), ".json"))
			}
		}
		return names, nil
	})
	rpc.Register("keyword.getLexicon", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		selfID, _ := params["selfId"].(string)
		lexID, _ := params["lexiconId"].(string)
		if selfID == "" || lexID == "" {
			return nil, fmt.Errorf("selfId and lexiconId required")
		}
		return p.store.loadLex(selfID, lexID)
	})
	rpc.Register("keyword.saveLexicon", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		selfID, _ := params["selfId"].(string)
		lexID, _ := params["lexiconId"].(string)
		if selfID == "" || lexID == "" {
			return nil, fmt.Errorf("selfId and lexiconId required")
		}
		root := &LexRoot{}
		raw, ok := params["data"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("data must be object")
		}
		if w, ok := raw["work"].([]any); ok {
			for _, it := range w {
				if m, ok := it.(map[string]any); ok {
					root.Work = append(root.Work, m)
				}
			}
		}
		if r, ok := raw["recycle"].([]any); ok {
			for _, it := range r {
				if m, ok := it.(map[string]any); ok {
					root.Recycle = append(root.Recycle, m)
				}
			}
		}
		if m, ok := raw["maxId"].(float64); ok {
			root.MaxID = int(m)
		}
		return true, p.store.saveLex(selfID, lexID, root)
	})
	rpc.Register("keyword.listTasks", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		selfID, _ := params["selfId"].(string)
		if selfID == "" {
			return nil, fmt.Errorf("selfId required")
		}
		return p.store.readTasks(selfID), nil
	})
	rpc.Register("keyword.listSkills", func(ctx context.Context, _ *rpc.Server, _ map[string]any) (any, error) {
		return globalSkills.List(), nil
	})
	rpc.Register("keyword.saveTasks", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		selfID, _ := params["selfId"].(string)
		if selfID == "" {
			return nil, fmt.Errorf("selfId required")
		}
		list := TaskList{}
		if w, ok := params["work"].([]any); ok {
			for _, it := range w {
				m, ok := it.(map[string]any)
				if !ok {
					continue
				}
				list.Work = append(list.Work, TaskConfig{
					BotID:   fmt.Sprint(m["botId"]),
					GroupID: fmt.Sprint(m["groupId"]),
					UserID:  fmt.Sprint(m["userId"]),
					Msg:     fmt.Sprint(m["msg"]),
					Time:    fmt.Sprint(m["time"]),
					Cache:   fmt.Sprint(m["cache"]) == "true",
				})
			}
		}
		if err := p.store.saveTasks(selfID, list); err != nil {
			return false, err
		}
		p.tasks.restartSelf(ctx, selfID, list)
		return true, nil
	})
}

func (p *Plugin) onMessage(ev *message.Event) {
	if ev == nil || ev.PostType == message.PostMessageSent {
		return
	}
	text := ev.Message.ToText()
	if text == "" {
		text = ev.RawText
	}
	cfg := p.store.loadConfig()
	if handleOwnerCmd(context.Background(), p.rt, ev, p.store, p.lex, text, cfg.OWNER_LIST) {
		return
	}
	selfID := ev.SelfID
	if selfID == "" {
		selfID = ev.BotID
	}
	lexID := activeLexicon(p.store, selfID)
	hit, err := p.lex.Get(selfID, lexID, text)
	if err != nil || hit == nil {
		return
	}
	reply := pickRandomReply(hit.ReplyList)
	reply = applyCapture(reply, hit.Capture)
	chain := ParseBracket(reply)
	chain = message.ApplyFallback(chain, ev.Capabilities)
	_, _ = p.rt.Reply(context.Background(), ev, chain)
}