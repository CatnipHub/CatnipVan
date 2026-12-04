package hostbridge

import (
	"context"
	"sync"

	"github.com/Van-Zone/CatnipVan/internal/config"
	"github.com/Van-Zone/CatnipVan/internal/logx"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/Van-Zone/CatnipVan/internal/runtime"
)

type Plugin struct {
	cfg  config.HostConfig
	log  *logx.Logger
	mgr  *Manager
	rt   *runtime.Runtime
	mu   sync.Mutex
	data string
}

func New(cfg config.HostConfig, log *logx.Logger) runtime.Plugin {
	return &Plugin{cfg: cfg, log: log}
}

func (p *Plugin) Name() string { return "hostbridge" }

func (p *Plugin) Start(ctx context.Context, rt *runtime.Runtime) error {
	p.rt = rt
	p.data = rt.Cfg.DataDir
	p.mgr = NewManager(p.cfg, p.data, p.log)
	p.registerRPC()
	rt.Bus.On("*", func(ev *message.Event) {
		if p.rt.PluginEnabled("hostbridge") {
			p.mgr.OnEvent(ev)
		}
	})
	if !p.rt.PluginEnabled("hostbridge") {
		return nil
	}
	return p.mgr.Reload(ctx, rt)
}

// SetEnabled starts or stops all native plugin sessions at runtime.
func (p *Plugin) SetEnabled(ctx context.Context, on bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mgr == nil {
		return nil
	}
	p.mgr.SetEnable(on)
	if !on {
		p.mgr.Stop(ctx)
		return nil
	}
	return p.mgr.Reload(ctx, p.rt)
}

func (p *Plugin) Stop(ctx context.Context) error {
	if p.mgr != nil {
		p.mgr.Stop(ctx)
	}
	return nil
}
