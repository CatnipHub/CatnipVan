package hostbridge

import (
	"context"

	"github.com/Van-Zone/CatnipVan/internal/config"
	"github.com/Van-Zone/CatnipVan/internal/logx"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/Van-Zone/CatnipVan/internal/runtime"
)

type Plugin struct {
	cfg  config.HostConfig
	log  *logx.Logger
	mgr  *Manager
	data string
}

func New(cfg config.HostConfig, log *logx.Logger) runtime.Plugin {
	return &Plugin{cfg: cfg, log: log}
}

func (p *Plugin) Name() string { return "hostbridge" }

func (p *Plugin) Start(ctx context.Context, rt *runtime.Runtime) error {
	if !p.cfg.Enable {
		return nil
	}
	p.data = rt.Cfg.DataDir
	p.mgr = NewManager(p.cfg, p.data, p.log)
	p.registerRPC()

	if err := p.mgr.Reload(ctx, rt); err != nil {
		return err
	}

	rt.Bus.On("*", func(ev *message.Event) {
		if p.mgr != nil {
			p.mgr.OnEvent(ev)
		}
	})
	return nil
}

func (p *Plugin) Stop(ctx context.Context) error {
	if p.mgr != nil {
		p.mgr.Stop(ctx)
	}
	return nil
}