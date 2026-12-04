package kuaishou_live

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/adapter/chainutil"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/coder/websocket"
)

const defaultUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36"

func init() {
	adapter.Register("kuaishou_live", New)
}

type Adapter struct {
	adapter.Base
	cookie      string
	principalID string
	roomName    string

	ws         *websocket.Conn
	liveStream string
	token      string
	pageID     string
	stopped    bool
	cancel     context.CancelFunc
	hbCancel   context.CancelFunc
	hbMu       sync.Mutex
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	pid := adapter.ExtraString(extra, "principalId", "")
	if pid == "" {
		if rooms, ok := extra["rooms"].([]any); ok && len(rooms) > 0 {
			if m, ok := rooms[0].(map[string]any); ok {
				pid = fmt.Sprint(m["principalId"])
			}
		}
	}
	a := &Adapter{
		cookie:      adapter.ExtraString(extra, "cookie", ""),
		principalID: pid,
		roomName:    adapter.ExtraString(extra, "roomName", pid),
		pageID:      genPageID(),
	}
	a.Init(botID, "kuaishou_live")
	if sid := adapter.ExtraString(extra, "selfId", ""); sid != "" {
		a.SetSelfID(sid)
	} else if uid := readCookie(a.cookie, "userId"); uid != "" {
		a.SetSelfID(uid)
	}
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

func (a *Adapter) ComputeCapabilities(_ *message.Event) capability.Set {
	return capability.TextOnly()
}

func (a *Adapter) Connect(ctx context.Context) error {
	if a.principalID == "" {
		return fmt.Errorf("kuaishou_live: missing principalId")
	}
	a.stopped = false
	ctx, a.cancel = context.WithCancel(ctx)
	detail, err := a.fetchLiveDetail(ctx, a.principalID)
	if err != nil {
		return err
	}
	a.liveStream = detail.LiveStreamID
	wsInfo, err := a.fetchWSInfo(ctx, a.liveStream)
	if err != nil {
		return err
	}
	a.token = wsInfo.Token
	if len(wsInfo.URLs) == 0 {
		return fmt.Errorf("kuaishou_live: no websocket urls")
	}
	c, _, err := websocket.Dial(ctx, wsInfo.URLs[0], &websocket.DialOptions{
		HTTPHeader: http.Header{"User-Agent": []string{defaultUA}},
	})
	if err != nil {
		return err
	}
	a.ws = c
	payload := encodeEnterRoom(a.token, a.liveStream, a.pageID)
	frame := encodeSocketMessage(payloadCSEnterRoom, payload, compressNone)
	_ = c.Write(ctx, websocket.MessageBinary, frame)
	a.SetConnected(true)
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
	text := chainutil.SegmentsToPlain(message.ApplyFallback(chain, opts.Capabilities))
	_, err := a.doAPI(ctx, "send_comment", map[string]any{"message": text, "room_id": target.ID})
	if err != nil {
		return message.SendResult{}, err
	}
	return message.SendResult{Platform: a.Platform()}, nil
}

type liveDetail struct {
	LiveStreamID string
	Title        string
}

type wsInfo struct {
	Token string
	URLs  []string
}

func (a *Adapter) fetchLiveDetail(ctx context.Context, principalID string) (liveDetail, error) {
	url := "https://live.kuaishou.com/live_api/liveroom/livedetail?principalId=" + principalID
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", defaultUA)
	if a.cookie != "" {
		req.Header.Set("Cookie", a.cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return liveDetail{}, err
	}
	defer res.Body.Close()
	var out struct {
		Data struct {
			LiveStream struct {
				ID string `json:"id"`
			} `json:"liveStream"`
			Title string `json:"caption"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return liveDetail{}, err
	}
	id := out.Data.LiveStream.ID
	if id == "" {
		return liveDetail{}, fmt.Errorf("kuaishou_live: room offline or principalId invalid")
	}
	return liveDetail{LiveStreamID: id, Title: out.Data.Title}, nil
}

func (a *Adapter) fetchWSInfo(ctx context.Context, liveStreamID string) (wsInfo, error) {
	url := "https://live.kuaishou.com/live_api/liveroom/websocketinfo?liveStreamId=" + liveStreamID
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", defaultUA)
	if a.cookie != "" {
		req.Header.Set("Cookie", a.cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return wsInfo{}, err
	}
	defer res.Body.Close()
	var out struct {
		Data struct {
			Token         string   `json:"token"`
			WebsocketURLs []string `json:"websocketUrls"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return wsInfo{}, err
	}
	return wsInfo{Token: out.Data.Token, URLs: out.Data.WebsocketURLs}, nil
}

func (a *Adapter) readLoop(ctx context.Context) {
	ctxData := convertCtx{roomID: a.principalID, liveStreamID: a.liveStream}
	for {
		_, data, err := a.ws.Read(ctx)
		if err != nil {
			if !a.stopped {
				a.SetConnected(false)
			}
			return
		}
		sm := decodeSocketMessage(data)
		payload, err := inflatePayload(sm)
		if err != nil || payload == nil {
			payload = sm.Payload
		}
		switch sm.PayloadType {
		case payloadSCEnterAck:
			interval := decodeEnterRoomAck(payload)
			a.startHeartbeat(ctx, interval)
		case payloadSCFeedPush:
			for _, c := range decodeFeedPush(payload) {
				commentToEvent(c, ctxData, a)
			}
		}
	}
}

func (a *Adapter) startHeartbeat(ctx context.Context, ms int) {
	if ms <= 0 {
		ms = 20000
	}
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
				p := encodeHeartbeat(time.Now().UnixMilli())
				frame := encodeSocketMessage(payloadCSHeartbeat, p, compressNone)
				_ = a.ws.Write(hbCtx, websocket.MessageBinary, frame)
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
	if action == "send_group_msg" || action == "send_private_msg" || action == "send_msg" || action == "send_comment" {
		if a.cookie == "" {
			return nil, fmt.Errorf("kuaishou_live: send requires login cookie")
		}
		text := chainutil.SegmentsToPlain(chainutil.ParamsChain(params))
		if text == "" {
			text = fmt.Sprint(params["message"])
		}
		principalID := a.principalID
		if rid := fmt.Sprint(params["room_id"]); rid != "" && rid != "<nil>" {
			principalID = rid
		}
		body := map[string]any{
			"liveStreamId": a.liveStream,
			"content":      text,
			"principalId":  principalID,
		}
		buf, _ := json.Marshal(body)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			"https://live.kuaishou.com/live_api/liveroom/sendComment", strings.NewReader(string(buf)))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", defaultUA)
		req.Header.Set("Cookie", a.cookie)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		if res.StatusCode >= 400 {
			return nil, fmt.Errorf("kuaishou send: HTTP %d %s", res.StatusCode, string(raw))
		}
		a.IncSent()
		return out, nil
	}
	if action == "get_me" || action == "get_room_info" {
		return map[string]any{
			"liveStreamId": a.liveStream,
			"principalId":  a.principalID,
			"selfId":       a.SelfID(),
			"connected":    a.Connected(),
		}, nil
	}
	return nil, fmt.Errorf("kuaishou_live unsupported api: %s", action)
}

func readCookie(cookie, key string) string {
	for _, part := range strings.Split(cookie, ";") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, key+"=") {
			return strings.TrimPrefix(part, key+"=")
		}
	}
	return ""
}
