package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

func init() {
	adapter.Register("sandbox", New)
}

type Adapter struct {
	adapter.Base
	port   int
	server *http.Server
	mu     sync.Mutex
	inbox  []map[string]any
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	port := 7799
	if v, ok := extra["port"].(float64); ok {
		port = int(v)
	}
	a := &Adapter{port: port}
	a.Init(botID, "sandbox")
	a.SetSelfID("sandbox-bot")
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

func (a *Adapter) ComputeCapabilities(_ *message.Event) capability.Set {
	return capability.MediaBasic()
}

func (a *Adapter) Connect(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/api/send", a.handleInject)
	mux.HandleFunc("/api/inbox", a.handleInbox)
	a.server = &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", a.port), Handler: mux}
	go func() {
		_ = a.server.ListenAndServe()
	}()
	a.SetConnected(true)
	return nil
}

func (a *Adapter) Disconnect(ctx context.Context) error {
	a.SetConnected(false)
	if a.server != nil {
		c, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		_ = a.server.Shutdown(c)
	}
	return nil
}

func (a *Adapter) CallAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	return a.EnqueueAPI(ctx, action, params)
}

func (a *Adapter) doAPI(_ context.Context, action string, params map[string]any) (any, error) {
	switch action {
	case "send_group_msg", "send_private_msg", "send_msg":
		a.mu.Lock()
		a.inbox = append(a.inbox, map[string]any{"action": action, "params": params, "time": time.Now()})
		a.mu.Unlock()
		return map[string]any{"message_id": fmt.Sprintf("sb-%d", time.Now().UnixNano())}, nil
	case "get_me":
		return map[string]any{"user_id": a.SelfID(), "nickname": "Sandbox"}, nil
	default:
		return nil, fmt.Errorf("sandbox unsupported api: %s", action)
	}
}

func (a *Adapter) SendUnified(ctx context.Context, target message.SendTarget, chain message.Chain, opts message.SendOptions) (message.SendResult, error) {
	segs := message.ApplyFallback(chain, opts.Capabilities)
	return a.DefaultTransmit(ctx, a.CallAPI, target, segs, opts)
}

func (a *Adapter) handleInject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	var body struct {
		Scene   string `json:"scene"`
		UserID  string `json:"userId"`
		GroupID string `json:"groupId"`
		Text    string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	ev := &message.Event{
		UserID:  body.UserID,
		GroupID: body.GroupID,
		Message: message.Normalize(body.Text),
		SelfID:  a.SelfID(),
	}
	name := message.PostPrivateMessage
	if body.Scene == "group" || body.GroupID != "" {
		name = message.PostGroupMessage
		ev.PostType = message.PostGroupMessage
		ev.MessageType = "group"
	} else {
		ev.PostType = message.PostPrivateMessage
		ev.MessageType = "private"
	}
	a.EmitEvent(name, ev, a.ComputeCapabilities(ev))
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func (a *Adapter) handleInbox(w http.ResponseWriter, _ *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.inbox)
}
