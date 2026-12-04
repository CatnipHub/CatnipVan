package hostbridge

import (
	"context"

	"github.com/Van-Zone/CatnipVan/internal/rpc"
)

func (p *Plugin) registerRPC() {
	rpc.Register("host.list", func(ctx context.Context, _ *rpc.Server, _ map[string]any) (any, error) {
		if p.mgr == nil {
			return []any{}, nil
		}
		return p.mgr.List(), nil
	})
	rpc.Register("host.reload", func(ctx context.Context, s *rpc.Server, _ map[string]any) (any, error) {
		if p.mgr == nil {
			return false, nil
		}
		if err := p.mgr.Reload(ctx, s.RT); err != nil {
			return nil, err
		}
		return true, nil
	})
}
