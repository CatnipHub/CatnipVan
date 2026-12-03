package kook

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
	"github.com/Van-Zone/CatnipVan/internal/adapter/chainutil"
	"github.com/Van-Zone/CatnipVan/internal/adapter/wsjson"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/coder/websocket"
)

const apiBase = "https://www.kookapp.cn/api/v3"

func init() {
	adapter.Register("kook", New)
}

const (
	signalEvent  = 0
	signalHello  = 1
	signalPing   = 2
	signalPong   = 3
	signalResume = 4
)

type Adapter struct {
	adapter.Base
	token       string
	reconnDelay int

	ws         *wsjson.Conn
	stopped    bool
	cancel     context.CancelFunc
	sessionID  string
	lastSn     int
	hbCancel   context.CancelFunc
	hbMu       sync.Mutex
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	a := &Adapter{
		token:       adapter.ExtraString(extra, "token", ""),
		reconnDelay: adapter.ExtraInt(extra, "reconnectDelay", 5000),
	}
	a.Init(botID, "kook")
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

func (a *Adapter) ComputeCapabilities(_ *message.Event) capability.Set {
	return capability.MediaBasic()
}

func (a *Adapter) Connect(ctx context.Context) error {
	if a.token == "" {
		return fmt.Errorf("kook: missing token")
	}
	a.stopped = false
	ctx, a.cancel = context.WithCancel(ctx)
	me, err := a.rest(ctx, "GET", "/user/me", nil)
	if err == nil {
		if data, ok := me["data"].(map[string]any); ok {
			a.SetSelfID(fmt.Sprint(data["id"]))
		}
	}
	gw, err := a.resolveGateway(ctx)
	if err != nil {
		return err
	}
	c, _, err := websocket.Dial(ctx, gw, &websocket.DialOptions{
		HTTPHeader: http.Header{"User-Agent": []string{"CatnipVan/1.0"}},
	})
	if err != nil {
		return err
	}
	a.ws = wsjson.Wrap(c)
	go a.readLoop(ctx)
	return nil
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
		var p map[string]any
		if err := a.ws.ReadJSON(ctx, &p); err != nil {
			if !a.stopped {
				a.SetConnected(false)
				time.AfterFunc(time.Duration(a.reconnDelay)*time.Millisecond, func() {
					_ = a.Connect(context.Background())
				})
			}
			return
		}
		sig, _ := p["s"].(float64)
		switch int(sig) {
		case signalHello:
			if d, ok := p["d"].(map[string]any); ok {
				if code, _ := d["code"].(float64); int(code) == 0 {
					a.sessionID, _ = d["session_id"].(string)
					a.SetConnected(true)
					if a.lastSn > 0 {
						_ = a.ws.WriteJSON(ctx, map[string]any{"s": signalResume, "sn": a.lastSn})
					}
					a.startHeartbeat(ctx)
				}
			}
		case signalEvent:
			if sn, ok := p["sn"].(float64); ok {
				a.lastSn = int(sn)
			}
			if d, ok := p["d"].(map[string]any); ok {
				if t, _ := d["type"].(float64); int(t) == 9 || int(t) == 10 {
					convertKookEvent(p, a)
				}
			}
		case signalPing:
			_ = a.ws.WriteJSON(ctx, map[string]any{"s": signalPong, "sn": a.lastSn})
		}
	}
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
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-t.C:
				_ = a.ws.WriteJSON(hbCtx, map[string]any{"s": signalPing, "sn": a.lastSn})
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

func (a *Adapter) resolveGateway(ctx context.Context) (string, error) {
	res, err := a.rest(ctx, "GET", "/gateway/index?compress=0", nil)
	if err != nil {
		return "", err
	}
	data, _ := res["data"].(map[string]any)
	url, _ := data["url"].(string)
	if url == "" {
		return "", fmt.Errorf("kook: no gateway url")
	}
	if a.sessionID != "" {
		url += fmt.Sprintf("&resume=1&sn=%d&session_id=%s", a.lastSn, a.sessionID)
	}
	return url, nil
}

func (a *Adapter) rest(ctx context.Context, method, path string, body any) (map[string]any, error) {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, apiBase+path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bot "+a.token)
	req.Header.Set("User-Agent", "CatnipVan/1.0")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if code, ok := out["code"].(float64); ok && int(code) != 0 {
		return nil, fmt.Errorf("kook api: %v", out["message"])
	}
	return out, nil
}

func (a *Adapter) doAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	text := segmentsToKookText(chainutil.ParamsChain(params))
	switch action {
	case "send_msg":
		if params["group_id"] != nil {
			params["group_id"] = fmt.Sprint(params["group_id"])
			return a.rest(ctx, "POST", "/message/create", map[string]any{
				"type": 9, "target_id": params["group_id"], "content": text,
			})
		}
		uid := fmt.Sprint(params["user_id"])
		return a.rest(ctx, "POST", "/direct-message/create", map[string]any{
			"target_id": uid, "content": text,
		})
	case "send_group_msg":
		gid := fmt.Sprint(params["group_id"])
		return a.rest(ctx, "POST", "/message/create", map[string]any{
			"type": 9, "target_id": gid, "content": text,
		})
	case "send_private_msg":
		uid := fmt.Sprint(params["user_id"])
		return a.rest(ctx, "POST", "/direct-message/create", map[string]any{
			"target_id": uid, "content": text,
		})
	default:
		return nil, fmt.Errorf("kook unsupported api: %s", action)
	}
}