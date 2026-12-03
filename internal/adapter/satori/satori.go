package satori

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/adapter/wsjson"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/coder/websocket"
)

func init() {
	adapter.Register("satori", New)
}

type Adapter struct {
	adapter.Base
	mode      string
	host      string
	port      int
	path      string
	token     string
	apiBase   string
	platform  string
	selfCfg   string

	ws        *wsjson.Conn
	httpSrv   *http.Server
	stopped   bool
	cancel    context.CancelFunc
	hbCancel  context.CancelFunc
	hbMu      sync.Mutex
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	a := &Adapter{
		mode:     adapter.ExtraString(extra, "mode", "ws"),
		host:     adapter.ExtraString(extra, "host", "127.0.0.1"),
		port:     adapter.ExtraInt(extra, "port", 5140),
		path:     adapter.ExtraString(extra, "path", "/v1/events"),
		token:    adapter.ExtraString(extra, "token", ""),
		platform: adapter.ExtraString(extra, "platform", "satori"),
		selfCfg:  adapter.ExtraString(extra, "selfId", botID),
	}
	a.apiBase = fmt.Sprintf("http://%s:%d/v1", a.host, a.port)
	a.Init(botID, "satori")
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

func (a *Adapter) ComputeCapabilities(ev *message.Event) capability.Set {
	return satoriCaps(ev)
}

func (a *Adapter) Connect(ctx context.Context) error {
	a.stopped = false
	ctx, a.cancel = context.WithCancel(ctx)
	switch a.mode {
	case "ws_reverse":
		return a.wsReverse(ctx)
	case "http":
		return a.httpWebhook(ctx)
	default:
		url := fmt.Sprintf("ws://%s:%d%s", a.host, a.port, a.path)
		c, _, err := websocket.Dial(ctx, url, nil)
		if err != nil {
			return err
		}
		a.ws = wsjson.Wrap(c)
		_ = a.ws.WriteJSON(ctx, map[string]any{"op": 3, "body": map[string]any{"token": a.token}})
		a.SetConnected(true)
		a.startHeartbeat(ctx)
		go a.readLoop(ctx)
		return nil
	}
}

func (a *Adapter) Disconnect(ctx context.Context) error {
	a.stopped = true
	if a.cancel != nil {
		a.cancel()
	}
	a.stopHeartbeat()
	if a.ws != nil {
		a.ws.Close(websocket.StatusNormalClosure, "bye")
		a.ws = nil
	}
	if a.httpSrv != nil {
		sh, c := context.WithTimeout(ctx, 3*time.Second)
		_ = a.httpSrv.Shutdown(sh)
		c()
	}
	a.SetConnected(false)
	return nil
}

func (a *Adapter) CallAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	return a.EnqueueAPI(ctx, action, params)
}

func (a *Adapter) SendUnified(ctx context.Context, target message.SendTarget, chain message.Chain, opts message.SendOptions) (message.SendResult, error) {
	segs := message.ApplyFallback(chain, opts.Capabilities)
	text := segmentsToSatoriContent(segs)
	chID := target.ID
	if target.Scene == "private" {
		return a.sendCreateMessage(ctx, "", chID, text)
	}
	res, err := a.sendCreateMessage(ctx, chID, "", text)
	if err != nil {
		return message.SendResult{}, err
	}
	a.IncSent()
	return res, nil
}

func (a *Adapter) sendCreateMessage(ctx context.Context, channelID, userID, content string) (message.SendResult, error) {
	body := map[string]any{"content": content}
	if channelID != "" {
		body["channel_id"] = channelID
	}
	if userID != "" {
		body["user_id"] = userID
	}
	raw, err := a.doAPI(ctx, "message.create", body)
	if err != nil {
		return message.SendResult{}, err
	}
	mid := ""
	if m, ok := raw.(map[string]any); ok {
		mid = fmt.Sprint(m["id"])
	}
	return message.SendResult{MessageID: mid, Platform: a.Platform(), Raw: raw}, nil
}

func (a *Adapter) readLoop(ctx context.Context) {
	for {
		var frame struct {
			Op   int            `json:"op"`
			Body map[string]any `json:"body"`
		}
		if err := a.ws.ReadJSON(ctx, &frame); err != nil {
			if !a.stopped {
				a.SetConnected(false)
			}
			return
		}
		switch frame.Op {
		case 0:
			if frame.Body != nil {
				convertSatoriEvent(frame.Body, a)
			}
		case 1:
			_ = a.ws.WriteJSON(ctx, map[string]any{"op": 2})
		case 4:
			a.SetConnected(true)
			if logins, ok := frame.Body["logins"].([]any); ok && len(logins) > 0 {
				if m, ok := logins[0].(map[string]any); ok {
					a.SetSelfID(fmt.Sprint(m["self_id"]))
				}
			}
		}
	}
}

func (a *Adapter) wsReverse(ctx context.Context) error {
	path := a.path
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if path != "/" && r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		a.ws = wsjson.Wrap(c)
		a.SetConnected(true)
		a.startHeartbeat(ctx)
		go a.readLoop(ctx)
		_ = a.ws.WriteJSON(r.Context(), map[string]any{
			"op": 4,
			"body": map[string]any{
				"logins": []map[string]any{{"self_id": a.selfCfg, "platform": a.platform}},
			},
		})
	})
	a.httpSrv = &http.Server{Addr: fmt.Sprintf(":%d", a.port), Handler: mux}
	go func() { _ = a.httpSrv.ListenAndServe() }()
	return nil
}

func (a *Adapter) httpWebhook(ctx context.Context) error {
	path := a.path
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || (path != "/" && r.URL.Path != path) {
			http.NotFound(w, r)
			return
		}
		var ev map[string]any
		_ = json.NewDecoder(r.Body).Decode(&ev)
		convertSatoriEvent(ev, a)
		w.WriteHeader(http.StatusNoContent)
	})
	a.httpSrv = &http.Server{Addr: fmt.Sprintf(":%d", a.port), Handler: mux}
	go func() { _ = a.httpSrv.ListenAndServe() }()
	a.SetConnected(true)
	return nil
}

func (a *Adapter) startHeartbeat(ctx context.Context) {
	a.hbMu.Lock()
	if a.hbCancel != nil {
		a.hbCancel()
	}
	hbCtx, cancel := context.WithCancel(ctx)
	a.hbCancel = cancel
	a.hbMu.Unlock()
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-t.C:
				if a.ws != nil {
					_ = a.ws.WriteJSON(hbCtx, map[string]any{"op": 1})
				}
			}
		}
	}()
}

func (a *Adapter) stopHeartbeat() {
	a.hbMu.Lock()
	if a.hbCancel != nil {
		a.hbCancel()
		a.hbCancel = nil
	}
	a.hbMu.Unlock()
}

func (a *Adapter) doAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	url := a.apiBase + "/" + action
	buf, _ := json.Marshal(params)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("satori api %s: HTTP %d %s", action, res.StatusCode, string(data))
	}
	var out any
	if json.Unmarshal(data, &out) == nil {
		return out, nil
	}
	return string(data), nil
}