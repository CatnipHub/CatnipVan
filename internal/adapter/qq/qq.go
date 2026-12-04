package qq

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/adapter/wsjson"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/coder/websocket"
)

const openAPI = "https://api.bot.qq.com"

func init() {
	adapter.Register("qq", New)
}

const (
	qqOpDispatch     = 0
	qqOpHeartbeat    = 1
	qqOpIdentify     = 2
	qqOpResume       = 6
	qqOpReconnect    = 7
	qqOpInvalid      = 9
	qqOpHello        = 10
	qqIntentGroup    = 1 << 25
	qqIntentInteract = 1 << 26
)

type Adapter struct {
	adapter.Base
	appID       string
	botToken    string
	appSecret   string
	accessToken string
	intents     int

	ws          *wsjson.Conn
	stopped     bool
	cancel      context.CancelFunc
	lastSeq     *int
	sessionID   string
	hbCancel    context.CancelFunc
	hbMu        sync.Mutex
	msgSeq      map[string]int
	msgSeqMu    sync.Mutex
	reconnDelay int

	msgCacheMu        sync.RWMutex
	msgCache          map[string]cachedMsg
	streamMu          sync.Mutex
	streamSessions    map[string]*streamSession
	interMu           sync.Mutex
	ackedInteractions map[string]struct{}
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	intents := adapter.ExtraInt(extra, "intents", qqIntentGroup|qqIntentInteract)
	a := &Adapter{
		appID:             adapter.ExtraString(extra, "appId", ""),
		botToken:          adapter.ExtraString(extra, "botToken", ""),
		appSecret:         adapter.ExtraString(extra, "appSecret", ""),
		intents:           intents,
		msgSeq:            make(map[string]int),
		reconnDelay:       adapter.ExtraInt(extra, "reconnectDelay", 5000),
		streamSessions:    make(map[string]*streamSession),
		ackedInteractions: make(map[string]struct{}),
	}
	a.Init(botID, "qq-official")
	if a.appID != "" {
		a.SetSelfID(a.appID)
	}
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

func (a *Adapter) ComputeCapabilities(ev *message.Event) capability.Set {
	isGroup := ev.GroupID != ""
	chatType := 0
	if raw, ok := ev.Raw.(map[string]any); ok {
		if v, ok := raw["chat_type"].(float64); ok {
			chatType = int(v)
		} else if v, ok := raw["chat_type"].(int); ok {
			chatType = v
		}
	}
	if chatType == 1 || chatType == 2 {
		caps := capability.Merge(capability.MediaBasic(), capability.Set{
			capability.Markdown: true, capability.Button: true,
		})
		if chatType == 1 {
			caps[capability.At] = true
			caps[capability.CanMute] = true
			caps[capability.CanKick] = true
		}
		return caps
	}
	caps := capability.MediaBasic()
	if isGroup {
		caps[capability.CanMute] = true
		caps[capability.CanKick] = true
	}
	return caps
}

func (a *Adapter) Connect(ctx context.Context) error {
	if a.appID == "" {
		return fmt.Errorf("qq: missing appId")
	}
	token, err := a.resolveToken(ctx)
	if err != nil {
		return err
	}
	a.accessToken = token
	a.stopped = false
	ctx, a.cancel = context.WithCancel(ctx)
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

func (a *Adapter) resolveToken(ctx context.Context) (string, error) {
	if a.botToken != "" {
		return a.appID + "." + a.botToken, nil
	}
	if a.appSecret == "" {
		return "", fmt.Errorf("qq: need botToken or appSecret")
	}
	body, _ := json.Marshal(map[string]any{"appId": a.appID, "clientSecret": a.appSecret})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, openAPI+"/app/getAppAccessToken", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", err
	}
	tok, _ := out["access_token"].(string)
	if tok == "" {
		return "", fmt.Errorf("qq: getAppAccessToken failed")
	}
	return tok, nil
}

func (a *Adapter) resolveGateway(ctx context.Context) (string, error) {
	for _, host := range []string{openAPI, "https://api.sgroup.qq.com"} {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, host+"/gateway/bot", nil)
		req.Header.Set("Authorization", "QQBot "+a.accessToken)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			continue
		}
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		if u, ok := out["url"].(string); ok && u != "" {
			return u, nil
		}
	}
	return "wss://api.sgroup.qq.com", nil
}

func (a *Adapter) readLoop(ctx context.Context) {
	for {
		var p struct {
			Op int            `json:"op"`
			D  map[string]any `json:"d"`
			S  *int           `json:"s"`
			T  string         `json:"t"`
		}
		if err := a.ws.ReadJSON(ctx, &p); err != nil {
			if !a.stopped {
				a.SetConnected(false)
				time.AfterFunc(time.Duration(a.reconnDelay)*time.Millisecond, func() {
					_ = a.Connect(context.Background())
				})
			}
			return
		}
		if p.S != nil {
			a.lastSeq = p.S
		}
		switch p.Op {
		case qqOpHello:
			interval := 45000
			if p.D != nil {
				if v, ok := p.D["heartbeat_interval"].(float64); ok {
					interval = int(v)
				}
			}
			a.startHeartbeat(ctx, interval)
			_ = a.ws.WriteJSON(ctx, map[string]any{
				"op": qqOpIdentify,
				"d": map[string]any{
					"token":      "QQBot " + a.accessToken,
					"intents":    a.intents,
					"shard":      []int{0, 1},
					"properties": map[string]any{},
				},
			})
		case qqOpDispatch:
			if p.T == "READY" {
				if p.D != nil {
					a.sessionID, _ = p.D["session_id"].(string)
					a.SetConnected(true)
				}
				continue
			}
			convertQqDispatch(p.T, p.D, a)
		case qqOpReconnect, qqOpInvalid:
			a.ws.Close(websocket.StatusNormalClosure, "reconnect")
		}
	}
}

func (a *Adapter) startHeartbeat(ctx context.Context, ms int) {
	a.hbMu.Lock()
	if a.hbCancel != nil {
		a.hbCancel()
	}
	hbCtx, cancel := context.WithCancel(ctx)
	a.hbCancel = cancel
	a.hbMu.Unlock()
	go func() {
		t := time.NewTicker(time.Duration(ms) * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-t.C:
				_ = a.ws.WriteJSON(hbCtx, map[string]any{"op": qqOpHeartbeat, "d": a.lastSeq})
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

func (a *Adapter) nextMsgSeq(key string) int {
	a.msgSeqMu.Lock()
	defer a.msgSeqMu.Unlock()
	a.msgSeq[key]++
	return a.msgSeq[key]
}

func (a *Adapter) doAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	return a.dispatchCallAPI(ctx, action, params)
}
