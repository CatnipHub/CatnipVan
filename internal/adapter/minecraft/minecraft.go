package minecraft

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/adapter/chainutil"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

func init() {
	adapter.Register("minecraft", New)
}

// Minecraft adapter connects to a local TCP JSON bridge (e.g. mineflayer sidecar).
// Config: bridgeAddr (required unless host set with bridge auto), username, host (metadata only).
type Adapter struct {
	adapter.Base
	bridgeAddr string
	username   string
	host       string
	port       int

	conn    net.Conn
	mu      sync.Mutex
	stopped bool
	cancel  context.CancelFunc
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	a := &Adapter{
		bridgeAddr: adapter.ExtraString(extra, "bridgeAddr", adapter.ExtraString(extra, "bridge", "")),
		username:   adapter.ExtraString(extra, "username", ""),
		host:       adapter.ExtraString(extra, "host", ""),
		port:       adapter.ExtraInt(extra, "port", 25565),
	}
	if a.bridgeAddr == "" {
		a.bridgeAddr = adapter.ExtraString(extra, "bridgeSocket", "127.0.0.1:25575")
	}
	a.Init(botID, "minecraft")
	if a.username != "" {
		a.SetSelfID(a.username)
	}
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

func (a *Adapter) ComputeCapabilities(_ *message.Event) capability.Set {
	return capability.TextOnly()
}

func (a *Adapter) Connect(ctx context.Context) error {
	if a.bridgeAddr == "" {
		if a.host == "" {
			return fmt.Errorf("minecraft: set bridgeAddr (TCP JSON bridge) or run a sidecar; native mineflayer is not embedded in Go")
		}
		return fmt.Errorf("minecraft: host/port alone unsupported in Go adapter — use bridgeAddr pointing at a JSON bridge (send {\"type\":\"chat\"} lines)")
	}
	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", a.bridgeAddr)
	if err != nil {
		return fmt.Errorf("minecraft bridge dial %s: %w", a.bridgeAddr, err)
	}
	a.conn = conn
	a.stopped = false
	ctx, a.cancel = context.WithCancel(ctx)
	if a.host != "" && a.username == "" {
		a.SetSelfID("minecraft-bot")
	}
	a.SetConnected(true)
	go a.readLoop(ctx)
	return nil
}

func (a *Adapter) Disconnect(ctx context.Context) error {
	a.stopped = true
	if a.cancel != nil {
		a.cancel()
	}
	a.mu.Lock()
	if a.conn != nil {
		_ = a.conn.Close()
		a.conn = nil
	}
	a.mu.Unlock()
	a.SetConnected(false)
	return nil
}

func (a *Adapter) CallAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	return a.EnqueueAPI(ctx, action, params)
}

func (a *Adapter) SendUnified(ctx context.Context, target message.SendTarget, chain message.Chain, opts message.SendOptions) (message.SendResult, error) {
	text := chainutil.SegmentsToPlain(message.ApplyFallback(chain, opts.Capabilities))
	_, err := a.doAPI(ctx, "send_group_msg", map[string]any{"group_id": target.ID, "message": text})
	if err != nil {
		return message.SendResult{}, err
	}
	return message.SendResult{Platform: a.Platform()}, nil
}

func (a *Adapter) readLoop(ctx context.Context) {
	sc := bufio.NewScanner(a.conn)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		if a.stopped {
			return
		}
		var raw map[string]any
		if err := json.Unmarshal(sc.Bytes(), &raw); err != nil {
			continue
		}
		typ := fmt.Sprint(raw["type"])
		if typ == "chat" || typ == "message" {
			mcChatToEvent(raw, a)
		}
		if typ == "ready" {
			if u := fmt.Sprint(raw["username"]); u != "" {
				a.SetSelfID(u)
			}
		}
	}
	if err := sc.Err(); err != nil && !a.stopped {
		a.SetConnected(false)
	}
}

func (a *Adapter) doAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	switch action {
	case "get_me":
		return map[string]any{
			"botId":    a.BotID(),
			"selfId":   a.SelfID(),
			"host":     a.host,
			"port":     a.port,
			"username": a.username,
			"online":   a.Connected(),
			"bridge":   a.bridgeAddr,
		}, nil
	case "send_group_msg", "send_private_msg", "send_msg", "chat":
		text := chainutil.SegmentsToPlain(chainutil.Normalize(params["message"]))
		if text == "" {
			text = fmt.Sprint(params["text"])
		}
		if text == "" {
			return nil, fmt.Errorf("minecraft: empty chat")
		}
		a.mu.Lock()
		conn := a.conn
		a.mu.Unlock()
		if conn == nil {
			return nil, fmt.Errorf("minecraft: bridge not connected")
		}
		line, _ := json.Marshal(map[string]any{"action": "chat", "text": text})
		line = append(line, '\n')
		if _, err := conn.Write(line); err != nil {
			return nil, err
		}
		a.IncSent()
		return map[string]any{"ok": true}, nil
	default:
		return a.bridgeCallAPI(ctx, action, params)
	}
}

func (a *Adapter) bridgeCallAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	a.mu.Lock()
	conn := a.conn
	a.mu.Unlock()
	if conn == nil {
		return nil, fmt.Errorf("minecraft: bridge not connected")
	}
	req := map[string]any{"type": "call_api", "action": action, "params": params}
	line, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	line = append(line, '\n')
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(30 * time.Second)
	}
	_ = conn.SetWriteDeadline(deadline)
	if _, err := conn.Write(line); err != nil {
		return nil, err
	}
	// Bridge may not reply; treat write as acceptance.
	return map[string]any{"ok": true, "forwarded": action}, nil
}
