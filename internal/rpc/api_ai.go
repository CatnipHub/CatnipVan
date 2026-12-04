package rpc

import (
	"context"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/ai"
	"github.com/Van-Zone/CatnipVan/internal/config"
)

func registerAI() {
	Register("dev.ai.get", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		return ai.Describe(s.RT.Snapshot().AI), nil
	})
	Register("dev.ai.config", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		err := s.RT.WithConfig(func(c *config.Config) error {
			next, err := ai.Patch(c.AI, p)
			if err != nil {
				return err
			}
			c.AI = next
			return nil
		})
		if err != nil {
			return nil, err
		}
		return ai.Describe(s.RT.Snapshot().AI), nil
	})
	Register("dev.ai.test", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		cfg := s.RT.Snapshot().AI
		st := ai.Describe(cfg)
		if !st.Configured {
			return map[string]any{"ok": false, "message": st.Reason, "latencyMs": 0}, nil
		}
		start := time.Now()
		reply, err := ai.Chat(ctx, cfg, []ai.Message{{Role: "user", Content: "只回复两个字：可用"}}, 20*time.Second)
		ms := time.Since(start).Milliseconds()
		if err != nil {
			return map[string]any{"ok": false, "message": "连接失败：" + err.Error(), "latencyMs": ms}, nil
		}
		shown := ai.StripThinking(reply)
		if shown == "" {
			shown = reply
		}
		r := []rune(shown)
		if len(r) > 40 {
			shown = string(r[:40])
		}
		return map[string]any{"ok": true, "message": "连接正常，模型回复：" + shown, "latencyMs": ms}, nil
	})
}
