package milky

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/adapter/wsjson"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/coder/websocket"
)

func init() {
	adapter.Register("milky", New)
}

type Adapter struct {
	adapter.Base
	mode   string
	host   string
	port   int
	path   string
	token  string
	extra  map[string]any

	ws      *wsjson.Conn
	httpSrv *http.Server
	stopped bool
	cancel  context.CancelFunc
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	a := &Adapter{
		extra: extra,
		mode:  adapter.ExtraString(extra, "mode", "ws"),
		host:  adapter.ExtraString(extra, "host", "127.0.0.1"),
		port:  adapter.ExtraInt(extra, "port", 3000),
		path:  adapter.ExtraString(extra, "path", "/event"),
		token: adapter.ExtraString(extra, "token", ""),
	}
	a.Init(botID, "milky")
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

func (a *Adapter) ComputeCapabilities(ev *message.Event) capability.Set {
	return milkyCaps(ev)
}

func (a *Adapter) Connect(ctx context.Context) error {
	a.stopped = false
	ctx, a.cancel = context.WithCancel(ctx)
	switch a.mode {
	case "ws_reverse":
		return a.startWSReverse(ctx)
	case "http":
		return a.startHTTP(ctx)
	default:
		url := fmt.Sprintf("ws://%s:%d%s", a.host, a.port, a.path)
		if a.token != "" {
			url += "?token=" + a.token
		}
		c, _, err := websocket.Dial(ctx, url, nil)
		if err != nil {
			return err
		}
		a.ws = wsjson.Wrap(c)
		a.SetConnected(true)
		go a.readLoop(ctx)
		return nil
	}
}

func (a *Adapter) Disconnect(ctx context.Context) error {
	a.stopped = true
	if a.cancel != nil {
		a.cancel()
	}
	if a.ws != nil {
		a.ws.Close(websocket.StatusNormalClosure, "bye")
		a.ws = nil
	}
	if a.httpSrv != nil {
		sh, c := context.WithTimeout(ctx, 3*time.Second)
		_ = a.httpSrv.Shutdown(sh)
		c()
		a.httpSrv = nil
	}
	a.SetConnected(false)
	return nil
}

func (a *Adapter) CallAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	return a.EnqueueAPI(ctx, action, params)
}

func (a *Adapter) SendUnified(ctx context.Context, target message.SendTarget, chain message.Chain, opts message.SendOptions) (message.SendResult, error) {
	segs := message.ApplyFallback(chain, opts.Capabilities)
	return a.DefaultTransmit(ctx, a.CallAPI, target, segs, opts)
}

func (a *Adapter) readLoop(ctx context.Context) {
	for {
		var raw map[string]any
		if err := a.ws.ReadJSON(ctx, &raw); err != nil {
			if !a.stopped {
				a.SetConnected(false)
			}
			return
		}
		convertMilkyEvent(raw, a)
	}
}

func (a *Adapter) startWSReverse(ctx context.Context) error {
	mux := http.NewServeMux()
	path := a.path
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
		go a.readLoop(ctx)
	})
	a.httpSrv = &http.Server{Addr: fmt.Sprintf(":%d", a.port), Handler: mux}
	go func() { _ = a.httpSrv.ListenAndServe() }()
	return nil
}

func (a *Adapter) startHTTP(ctx context.Context) error {
	path := a.path
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || (path != "/" && r.URL.Path != path) {
			http.NotFound(w, r)
			return
		}
		var raw map[string]any
		_ = json.NewDecoder(r.Body).Decode(&raw)
		convertMilkyEvent(raw, a)
		w.WriteHeader(http.StatusNoContent)
	})
	a.httpSrv = &http.Server{Addr: fmt.Sprintf(":%d", a.port), Handler: mux}
	go func() { _ = a.httpSrv.ListenAndServe() }()
	a.SetConnected(true)
	return nil
}

func (a *Adapter) doAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	target := action
	reqParams := map[string]any{}
	for k, v := range params {
		reqParams[k] = v
	}
	if action == "send_msg" {
		if gid := reqParams["group_id"]; gid != nil {
			target = "send_group"
			reqParams["gid"] = gid
			delete(reqParams, "group_id")
		} else if uid := reqParams["user_id"]; uid != nil {
			target = "send_private"
			reqParams["uid"] = uid
			delete(reqParams, "user_id")
		}
	}
	url := fmt.Sprintf("http://%s:%d/api/%s", a.host, a.port, target)
	echo := newEcho()
	body, _ := json.Marshal(map[string]any{"echo": echo, "params": reqParams})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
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
	raw, _ := io.ReadAll(res.Body)
	var out struct {
		Retcode int            `json:"retcode"`
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("milky api: non-json %s", string(raw))
	}
	if out.Retcode != 0 {
		return nil, fmt.Errorf("milky api: %s", out.Message)
	}
	return out.Data, nil
}