package rpc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/Van-Zone/CatnipVan/internal/adapter/schema"
	"github.com/Van-Zone/CatnipVan/internal/config"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

var coreOnce sync.Once

func registerCore() {
	coreOnce.Do(func() {
		registerSystem()
		registerBots()
		registerMarket()
		registerAI()
	})
}

func str(p map[string]any, k string) string {
	v, _ := p[k].(string)
	return strings.TrimSpace(v)
}

func boolean(p map[string]any, k string) bool {
	v, _ := p[k].(bool)
	return v
}

func registerSystem() {
	Register("ping", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		return "pong", nil
	})
	Register("status", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		cfg := s.RT.Snapshot()
		return map[string]any{
			"system":       s.RT.System(),
			"bots":         s.RT.ListBots(),
			"plugins":      s.RT.ListPlugins(),
			"adapterTypes": s.RT.AdapterTypes(),
			"warnings":     s.RT.Warnings(),
			"events": map[string]any{
				"total":    s.RT.Bus.ErrorCount(),
				"lastText": s.RT.Bus.LastError(),
			},
			"hostEnabled": s.RT.PluginEnabled("hostbridge"),
			"keyword":     cfg.Keyword,
			"txtlex":      cfg.TxtLex,
		}, nil
	})
	Register("logs.history", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		return s.Log.Recent(500), nil
	})
	Register("messages.history", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		return s.RT.Messages.Recent(500), nil
	})
	Register("stats.hourly", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		return s.RT.Messages.Hourly(), nil
	})
	Register("config.get", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		cfg := s.RT.Snapshot()
		return redactedConfig(&cfg), nil
	})
	Register("config.save", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		raw, _ := json.Marshal(p["config"])
		// Keep the stored AI key when the GUI sends the redacted placeholder.
		var incoming map[string]any
		_ = json.Unmarshal(raw, &incoming)
		if ai, ok := incoming["ai"].(map[string]any); ok {
			if k, _ := ai["apiKey"].(string); k == "" || k == redactedKey {
				ai["apiKey"] = s.RT.Snapshot().AI.APIKey
			}
			raw, _ = json.Marshal(incoming)
		}
		tmp := s.CfgPath + ".tmp"
		if err := os.WriteFile(tmp, raw, 0o600); err != nil {
			return nil, err
		}
		defer os.Remove(tmp)
		cfg, err := config.Load(tmp)
		if err != nil {
			return nil, err
		}
		// Bots are managed through bots.*; everything else is replaced and
		// persisted. Listener/plugin settings take effect after a restart.
		err = s.RT.WithConfig(func(c *config.Config) error {
			bots := c.Bots
			*c = *cfg
			c.Bots = bots
			return nil
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "restartRequired": true}, nil
	})
	Register("config.sources.get", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		cfg := s.RT.Snapshot()
		return map[string]any{"adapterApi": cfg.AdapterAPI, "pluginApi": cfg.PluginAPI}, nil
	})
	Register("config.sources.set", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		a, aok := p["adapterApi"].(string)
		pl, pok := p["pluginApi"].(string)
		err := s.RT.WithConfig(func(c *config.Config) error {
			if aok {
				c.AdapterAPI = strings.TrimSpace(a)
			}
			if pok {
				c.PluginAPI = strings.TrimSpace(pl)
			}
			return nil
		})
		return map[string]any{"ok": err == nil}, err
	})
}

const redactedKey = "********"

// redactedConfig returns a copy of the config safe to show in the GUI.
func redactedConfig(c *config.Config) *config.Config {
	cp := *c
	if cp.AI.APIKey != "" {
		cp.AI.APIKey = redactedKey
	}
	bots := make([]config.BotConfig, len(c.Bots))
	copy(bots, c.Bots)
	cp.Bots = bots
	return &cp
}

func registerBots() {
	Register("bots.list", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		return s.RT.ListBots(), nil
	})
	Register("bots.get", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		cfg, ok := s.RT.BotConfigMap(str(p, "botId"))
		if !ok {
			return nil, fmt.Errorf("机器人未找到")
		}
		return map[string]any{"ok": true, "cfg": cfg}, nil
	})
	Register("bots.enable", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		return map[string]any{"ok": true}, s.RT.EnableBot(str(p, "botId"), boolean(p, "enable"))
	})
	Register("bots.add", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		cfg, _ := p["cfg"].(map[string]any)
		if cfg == nil {
			return nil, fmt.Errorf("缺少 cfg")
		}
		if problems := schema.Validate(cfg); len(problems) > 0 {
			return nil, fmt.Errorf("配置校验失败：%s", strings.Join(problems, "；"))
		}
		return map[string]any{"ok": true}, s.RT.AddBot(cfg)
	})
	Register("bots.update", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		cfg, _ := p["cfg"].(map[string]any)
		if cfg == nil {
			return nil, fmt.Errorf("缺少 cfg")
		}
		if problems := schema.Validate(cfg); len(problems) > 0 {
			return nil, fmt.Errorf("配置校验失败：%s", strings.Join(problems, "；"))
		}
		return map[string]any{"ok": true}, s.RT.UpdateBot(str(p, "botId"), cfg)
	})
	Register("bots.remove", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		return map[string]any{"ok": true}, s.RT.RemoveBot(str(p, "botId"))
	})
	sendFn := func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		botID := str(p, "botId")
		scene := str(p, "scene")
		if scene == "" {
			scene = str(p, "targetType")
		}
		id := str(p, "id")
		if id == "" {
			id = str(p, "targetId")
		}
		text, _ := p["text"].(string)
		if text == "" {
			text, _ = p["message"].(string)
		}
		if scene != "group" && scene != "private" {
			return nil, fmt.Errorf("scene 只能是 group 或 private")
		}
		if id == "" || strings.TrimSpace(text) == "" {
			return nil, fmt.Errorf("目标和消息不能为空")
		}
		ad, ok := s.RT.GetBot(botID)
		if !ok {
			return nil, fmt.Errorf("机器人未找到或未启用")
		}
		res, err := ad.SendUnified(ctx, message.SendTarget{Scene: scene, ID: id}, message.Normalize(text), message.SendOptions{})
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "result": res}, nil
	}
	Register("send", sendFn)
	Register("bots.send", sendFn)

	Register("adapters.types", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		types := s.RT.AdapterTypes()
		out := make([]map[string]any, 0, len(types))
		for _, t := range types {
			out = append(out, map[string]any{"type": t, "hasSchema": schema.Get(t) != nil})
		}
		return out, nil
	})
	Register("adapters.schema", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		m := schema.Get(str(p, "type"))
		if m == nil {
			return map[string]any{"fallback": true}, nil
		}
		return map[string]any{"fallback": false, "version": m.Version, "groups": m.Groups, "fields": m.Fields}, nil
	})
	Register("adapters.template", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		t := str(p, "type")
		botID := str(p, "botId")
		if botID == "" {
			botID = "MyBot"
		}
		cfg := map[string]any{"botId": botID, "type": t, "enable": true}
		if m := schema.Get(t); m != nil {
			keys := make([]string, 0)
			byKey := map[string]schema.Field{}
			for _, f := range m.Fields {
				keys = append(keys, f.Key)
				byKey[f.Key] = f
			}
			sort.Strings(keys)
			for _, k := range keys {
				if d := byKey[k].Default; d != nil {
					cfg[k] = d
				}
			}
		}
		return cfg, nil
	})

	Register("plugins.list", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		return s.RT.ListPlugins(), nil
	})
	Register("plugins.enable", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		return map[string]any{"ok": true}, s.RT.SetPluginEnabled(ctx, str(p, "name"), boolean(p, "enable"))
	})
}
