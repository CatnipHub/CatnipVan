package onebot11

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/adapter/chainutil"
	"github.com/Van-Zone/CatnipVan/internal/adapter/wsjson"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/coder/websocket"
)

func init() {
	adapter.Register("onebot11", New)
}

type Adapter struct {
	adapter.Base
	extra map[string]any

	mode    string
	token   string
	url     string
	apiURL  string
	port    int
	path    string

	mu       sync.Mutex
	ws       *wsjson.Conn
	wsConn   *websocket.Conn
	httpSrv  *http.Server
	stopped  bool
	cancel   context.CancelFunc
	pending  sync.Map // echo -> chan apiWait
	reconnMu sync.Mutex
}

type apiWait struct {
	ch chan map[string]any
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	a := &Adapter{
		extra:  extra,
		mode:   adapter.ExtraString(extra, "mode", "ws_reverse"),
		token:  adapter.ExtraString(extra, "token", ""),
		url:    adapter.ExtraString(extra, "url", ""),
		apiURL: adapter.ExtraString(extra, "apiUrl", ""),
		port:   adapter.ExtraInt(extra, "port", 8080),
		path:   adapter.ExtraString(extra, "path", "/onebot/v11/ws"),
	}
	if a.path == "" {
		a.path = "/"
	}
	a.Init(botID, "onebot11")
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

func (a *Adapter) ComputeCapabilities(ev *message.Event) capability.Set {
	return computeOb11Caps(ev)
}

func (a *Adapter) Connect(ctx context.Context) error {
	a.stopped = false
	ctx, a.cancel = context.WithCancel(ctx)
	switch a.mode {
	case "ws_reverse":
		return a.startWSReverse(ctx)
	case "ws_client":
		return a.startWSClient(ctx)
	case "http":
		return a.startHTTPWebhook(ctx)
	default:
		return fmt.Errorf("onebot11: unknown mode %q", a.mode)
	}
}

func (a *Adapter) Disconnect(ctx context.Context) error {
	a.stopped = true
	if a.cancel != nil {
		a.cancel()
	}
	a.mu.Lock()
	if a.ws != nil {
		a.ws.Close(websocket.StatusNormalClosure, "disconnect")
		a.ws = nil
		a.wsConn = nil
	}
	a.mu.Unlock()
	if a.httpSrv != nil {
		shCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		_ = a.httpSrv.Shutdown(shCtx)
		cancel()
		a.httpSrv = nil
	}
	a.SetConnected(false)
	return nil
}

func (a *Adapter) CallAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	return a.EnqueueAPI(ctx, action, params)
}

func (a *Adapter) doAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	if a.mode == "http" {
		return a.callAPIHTTP(ctx, action, params)
	}
	return a.callAPIWS(ctx, action, params)
}

func (a *Adapter) SendUnified(ctx context.Context, target message.SendTarget, chain message.Chain, opts message.SendOptions) (message.SendResult, error) {
	segs := message.ApplyFallback(chain, opts.Capabilities)
	return a.DefaultTransmit(ctx, a.CallAPI, target, segs, opts)
}

func (a *Adapter) startWSReverse(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != a.path && a.path != "/" {
			http.NotFound(w, r)
			return
		}
		if a.token != "" {
			if r.Header.Get("Authorization") != "Bearer "+a.token {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		a.mu.Lock()
		if a.wsConn != nil {
			a.ws.Close(websocket.StatusGoingAway, "replaced")
		}
		a.wsConn = c
		a.ws = wsjson.Wrap(c)
		a.mu.Unlock()
		a.SetConnected(true)
		go a.readLoop(ctx, a.ws)
	})
	a.httpSrv = &http.Server{Addr: fmt.Sprintf(":%d", a.port), Handler: mux}
	go func() { _ = a.httpSrv.ListenAndServe() }()
	return nil
}

func (a *Adapter) startWSClient(ctx context.Context) error {
	if a.url == "" {
		return fmt.Errorf("onebot11 ws_client: missing url")
	}
	return a.dialWS(ctx, a.url)
}

func (a *Adapter) dialWS(ctx context.Context, url string) error {
	opts := &websocket.DialOptions{}
	if a.token != "" {
		opts.HTTPHeader = http.Header{"Authorization": []string{"Bearer " + a.token}}
	}
	c, _, err := websocket.Dial(ctx, url, opts)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.wsConn = c
	a.ws = wsjson.Wrap(c)
	a.mu.Unlock()
	a.SetConnected(true)
	go a.readLoop(ctx, a.ws)
	return nil
}

func (a *Adapter) startHTTPWebhook(ctx context.Context) error {
	path := a.path
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || (path != "/" && r.URL.Path != path) {
			http.NotFound(w, r)
			return
		}
		var raw map[string]any
		if err := json.NewDecoder(r.Body).Decode(&raw); err == nil {
			convertOb11Event(raw, a)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	a.httpSrv = &http.Server{Addr: fmt.Sprintf(":%d", a.port), Handler: mux}
	go func() { _ = a.httpSrv.ListenAndServe() }()
	a.SetConnected(true)
	return nil
}

func (a *Adapter) readLoop(ctx context.Context, conn *wsjson.Conn) {
	for {
		var raw map[string]any
		if err := conn.ReadJSON(ctx, &raw); err != nil {
			if !a.stopped {
				a.SetConnected(false)
				a.scheduleReconnect(ctx)
			}
			return
		}
		if echo, ok := raw["echo"].(string); ok && echo != "" {
			if v, ok := a.pending.Load(echo); ok {
				ch := v.(apiWait).ch
				select {
				case ch <- raw:
				default:
				}
				a.pending.Delete(echo)
				continue
			}
		}
		convertOb11Event(raw, a)
	}
}

func (a *Adapter) scheduleReconnect(ctx context.Context) {
	if a.stopped || a.mode != "ws_client" {
		return
	}
	a.reconnMu.Lock()
	defer a.reconnMu.Unlock()
	time.AfterFunc(2*time.Second, func() {
		if a.stopped {
			return
		}
		_ = a.dialWS(ctx, a.url)
	})
}

func (a *Adapter) callAPIWS(ctx context.Context, action string, params map[string]any) (any, error) {
	a.mu.Lock()
	ws := a.ws
	a.mu.Unlock()
	if ws == nil {
		return nil, fmt.Errorf("onebot11: websocket not connected")
	}
	echo := newEcho()
	p := map[string]any{}
	for k, v := range params {
		p[k] = v
	}
	if msg, ok := p["message"]; ok {
		p["message"] = chainutil.Normalize(msg)
		arr := chainutil.ChainToOB11Message(chainutil.Normalize(msg))
		p["message"] = arr
	}
	ch := make(chan map[string]any, 1)
	a.pending.Store(echo, apiWait{ch: ch})
	req := map[string]any{"action": action, "params": p, "echo": echo}
	if err := ws.WriteJSON(ctx, req); err != nil {
		a.pending.Delete(echo)
		return nil, err
	}
	t := time.NewTimer(15 * time.Second)
	defer t.Stop()
	select {
	case res := <-ch:
		if rc, ok := res["retcode"].(float64); ok && int(rc) != 0 {
			return nil, fmt.Errorf("onebot11 api: %v", res["msg"])
		}
		return res["data"], nil
	case <-ctx.Done():
		a.pending.Delete(echo)
		return nil, ctx.Err()
	case <-t.C:
		a.pending.Delete(echo)
		return nil, fmt.Errorf("onebot11 api %s timeout", action)
	}
}

func (a *Adapter) callAPIHTTP(ctx context.Context, action string, params map[string]any) (any, error) {
	base := a.apiURL
	if base == "" {
		base = a.url
	}
	if base == "" {
		base = "http://127.0.0.1:3000"
	}
	echo := newEcho()
	p := map[string]any{}
	for k, v := range params {
		p[k] = v
	}
	if msg, ok := p["message"]; ok {
		p["message"] = chainutil.ChainToOB11Message(chainutil.Normalize(msg))
	}
	payload := map[string]any{"echo": echo}
	for k, v := range p {
		payload[k] = v
	}
	buf, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/"+action, bytes.NewReader(buf))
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
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("onebot11 http api: non-json response")
	}
	if rc, ok := out["retcode"].(float64); ok && int(rc) != 0 {
		return nil, fmt.Errorf("onebot11 api: %v", out["msg"])
	}
	return out["data"], nil
}

func newEcho() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}