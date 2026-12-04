package rpc

import (
	"context"
	"fmt"
	"strings"

	"github.com/Van-Zone/CatnipVan/internal/market"
)

var marketClient = market.NewClient()

func marketDirs(s *Server) market.Dirs {
	cfg := s.RT.Snapshot()
	return market.Dirs{LexDir: cfg.TxtLex.LexDir, NativeDir: cfg.Host.PluginDir}
}

func registerMarket() {
	Register("market.adapters", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		cfg := s.RT.Snapshot()
		list, err := marketClient.List(ctx, cfg.AdapterAPI, "adapters")
		if err != nil {
			return nil, err
		}
		builtin := map[string]bool{}
		for _, t := range s.RT.AdapterTypes() {
			builtin[t] = true
		}
		for i := range list {
			list[i].Compatible = false
			if builtin[list[i].Name] {
				list[i].Builtin = true
				list[i].Installed = true
				list[i].Reason = "CatnipVan 已内置该适配器，无需安装"
			} else {
				list[i].Reason = "社区适配器为 TS 实现，CatnipVan 不加载外部脚本；所需适配器请在源码中提交 Go 实现"
			}
		}
		return list, nil
	})
	Register("market.plugins", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		cfg := s.RT.Snapshot()
		list, err := marketClient.List(ctx, cfg.PluginAPI, "plugins")
		if err != nil {
			return nil, err
		}
		marketDirs(s).MarkInstalled(list)
		return list, nil
	})
	Register("market.installed", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		return marketDirs(s).ListInstalled(), nil
	})
	Register("market.install", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		name := str(p, "name")
		if !market.SafeName(name) {
			return market.Result{Message: "非法名称"}, nil
		}
		cfg := s.RT.Snapshot()
		if strings.TrimSpace(cfg.PluginAPI) == "" {
			return market.Result{Message: "未配置市场源，请先在市场页设置插件清单地址"}, nil
		}
		list, err := marketClient.List(ctx, cfg.PluginAPI, "plugins")
		if err != nil {
			return nil, err
		}
		for _, e := range list {
			if e.Name != name {
				continue
			}
			res := marketClient.Install(ctx, cfg.PluginAPI, e, marketDirs(s), boolean(p, "confirm"), boolean(p, "update"))
			if res.OK {
				s.Log.Info("market installed", map[string]any{"name": name, "kind": res.Kind})
				afterInstall(ctx, s, res.Reload)
			}
			return res, nil
		}
		return market.Result{Message: fmt.Sprintf("社区源中未找到 %s", name)}, nil
	})
	Register("market.remove", func(ctx context.Context, s *Server, p map[string]any) (any, error) {
		kind, name := str(p, "kind"), str(p, "name")
		if err := marketDirs(s).Remove(kind, name); err != nil {
			return nil, err
		}
		s.Log.Info("market removed", map[string]any{"name": name, "kind": kind})
		if kind == market.KindTxtLex {
			afterInstall(ctx, s, "txtlex")
		}
		return map[string]any{"ok": true}, nil
	})
}

// afterInstall asks the owning plugin to rescan its directory, if it exposes
// a reload method. Failures are logged, never fatal.
func afterInstall(ctx context.Context, s *Server, which string) {
	method := map[string]string{"txtlex": "txtlex.reload", "host": ""}[which]
	if method == "" {
		return
	}
	hmu.RLock()
	h, ok := methodHandlers[method]
	hmu.RUnlock()
	if !ok {
		return
	}
	if _, err := h(ctx, s, map[string]any{}); err != nil {
		s.Log.Warn("reload after install failed", map[string]any{"method": method, "err": err.Error()})
	}
}
