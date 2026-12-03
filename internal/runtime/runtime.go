package runtime

import (
	"context"
	"fmt"
	"sync"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/bus"
	"github.com/Van-Zone/CatnipVan/internal/config"
	"github.com/Van-Zone/CatnipVan/internal/logx"
	"github.com/Van-Zone/CatnipVan/internal/message"

	// register built-in adapters
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/bilibili_live"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/discord"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/kook"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/kuaishou_live"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/milky"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/minecraft"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/onebot11"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/qq"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/sandbox"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/satori"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/telegram"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/wechat"
)

type Plugin interface {
	Name() string
	Start(ctx context.Context, r *Runtime) error
	Stop(ctx context.Context) error
}

type Runtime struct {
	Cfg     *config.Config
	Bus     *bus.Bus
	Log     *logx.Logger
	mu      sync.RWMutex
	bots    map[string]adapter.Adapter
	plugins []Plugin
	cancel  context.CancelFunc
}

func New(cfg *config.Config, log *logx.Logger) *Runtime {
	return &Runtime{
		Cfg:  cfg,
		Bus:  bus.New(),
		Log:  log,
		bots: make(map[string]adapter.Adapter),
	}
}

func (r *Runtime) RegisterPlugin(p Plugin) {
	r.plugins = append(r.plugins, p)
}

func (r *Runtime) Start(ctx context.Context) error {
	ctx, r.cancel = context.WithCancel(ctx)
	emitter := adapter.BusEmitter{Bus: r.Bus}

	for _, bc := range r.Cfg.Bots {
		if !bc.Enable {
			continue
		}
		ad, err := adapter.Create(bc.Type, bc.BotID, bc.Extra)
		if err != nil {
			r.Log.Error("adapter create failed", map[string]any{"botId": bc.BotID, "type": bc.Type, "err": err.Error()})
			continue
		}
		ad.SetEmitter(emitter)
		ad.SetIgnoreSelf(bc.IgnoreSelf)
		if err := ad.Connect(ctx); err != nil {
			r.Log.Error("adapter connect failed", map[string]any{"botId": bc.BotID, "err": err.Error()})
			continue
		}
		r.mu.Lock()
		r.bots[bc.BotID] = ad
		r.mu.Unlock()
		r.Log.Info("bot connected", map[string]any{"botId": bc.BotID, "type": bc.Type, "platform": ad.Platform()})
	}

	for _, p := range r.plugins {
		if err := p.Start(ctx, r); err != nil {
			r.Log.Error("plugin start failed", map[string]any{"plugin": p.Name(), "err": err.Error()})
			return err
		}
		r.Log.Info("plugin started", map[string]any{"plugin": p.Name()})
	}
	return nil
}

func (r *Runtime) Stop(ctx context.Context) {
	if r.cancel != nil {
		r.cancel()
	}
	for _, p := range r.plugins {
		_ = p.Stop(ctx)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, ad := range r.bots {
		_ = ad.Disconnect(ctx)
		delete(r.bots, id)
	}
}

func (r *Runtime) GetBot(id string) (adapter.Adapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.bots[id]
	return a, ok
}

func (r *Runtime) ListBots() []map[string]any {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]map[string]any, 0, len(r.bots))
	for id, a := range r.bots {
		recv, sent := a.Stats()
		out = append(out, map[string]any{
			"botId":     id,
			"platform":  a.Platform(),
			"selfId":    a.SelfID(),
			"connected": a.Connected(),
			"received":  recv,
			"sent":      sent,
		})
	}
	return out
}

func (r *Runtime) Reply(ctx context.Context, ev *message.Event, chain message.Chain) (message.SendResult, error) {
	ad, ok := r.GetBot(ev.BotID)
	if !ok {
		return message.SendResult{}, fmt.Errorf("bot not found: %s", ev.BotID)
	}
	target := message.SendTarget{Scene: "private", ID: ev.UserID}
	if ev.GroupID != "" {
		target = message.SendTarget{Scene: "group", ID: ev.GroupID}
	}
	return ad.SendUnified(ctx, target, chain, message.SendOptions{Capabilities: ev.Capabilities})
}

func (r *Runtime) AdapterTypes() []string {
	return adapter.Types()
}
