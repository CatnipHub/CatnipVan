package hostbridge

import (
	"context"
	"os"
	"path/filepath"
	"sync"

	"github.com/Van-Zone/CatnipVan/internal/config"
	"github.com/Van-Zone/CatnipVan/internal/logx"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/Van-Zone/CatnipVan/internal/runtime"
)

type Manager struct {
	cfg      config.HostConfig
	dataDir  string
	log      *logx.Logger
	mu       sync.RWMutex
	sessions []*Session
}

func NewManager(cfg config.HostConfig, dataDir string, log *logx.Logger) *Manager {
	return &Manager{cfg: cfg, dataDir: dataDir, log: log}
}

// SetEnable updates the effective enable flag used by Reload.
func (m *Manager) SetEnable(on bool) {
	m.mu.Lock()
	m.cfg.Enable = on
	m.mu.Unlock()
}

func (m *Manager) Reload(ctx context.Context, rt *runtime.Runtime) error {
	m.Stop(ctx)
	if !m.cfg.Enable {
		return nil
	}
	if !hostAvailable() {
		m.log.Info("hostbridge unavailable on this OS (need Windows, or Linux catnipvan-host via loadlibrary)", nil)
		return nil
	}
	bin := m.cfg.Binary
	if !filepath.IsAbs(bin) {
		if _, err := os.Stat(bin); err != nil {
			alt := filepath.Join(m.dataDir, bin)
			if _, err2 := os.Stat(alt); err2 == nil {
				bin = alt
			}
		}
	}

	var enabled []string
	for _, b := range rt.Snapshot().Bots {
		if b.Enable {
			enabled = append(enabled, b.BotID)
		}
	}
	binds, err := listBindings(m.cfg.PluginDir, enabled)
	if err != nil {
		return err
	}
	var started []*Session
	for _, bind := range binds {
		if bind.Engine != "mc" && bind.Engine != "xlz" {
			continue
		}
		ad, ok := rt.GetBot(bind.BotID)
		if !ok {
			m.log.Error("host bind: bot not found", map[string]any{"botId": bind.BotID, "dll": bind.DLL})
			continue
		}
		s := newSession(bin, m.dataDir, bind, ad, m.log)
		if err := s.Start(ctx); err != nil {
			m.log.Error("host start failed", map[string]any{"botId": bind.BotID, "dll": filepath.Base(bind.DLL), "err": err.Error()})
			continue
		}
		started = append(started, s)
	}
	m.mu.Lock()
	m.sessions = started
	m.mu.Unlock()
	return nil
}

func (m *Manager) Stop(ctx context.Context) {
	m.mu.Lock()
	sessions := m.sessions
	m.sessions = nil
	m.mu.Unlock()
	for _, s := range sessions {
		s.Stop()
	}
}

func (m *Manager) OnEvent(ev *message.Event) {
	m.mu.RLock()
	sessions := append([]*Session(nil), m.sessions...)
	m.mu.RUnlock()
	for _, s := range sessions {
		if s.BotID == ev.BotID {
			s.PushEvent(ev)
		}
	}
}

func (m *Manager) List() []map[string]any {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]map[string]any, 0, len(m.sessions))
	for _, s := range m.sessions {
		out = append(out, s.Info())
	}
	return out
}
