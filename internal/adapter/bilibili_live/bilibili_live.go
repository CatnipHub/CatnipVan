package bilibili_live

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/adapter/chainutil"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/coder/websocket"
)

const defaultUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0.0.0 Safari/537.36"

func init() {
	adapter.Register("bilibili_live", New)
}

type Adapter struct {
	adapter.Base
	roomID   int
	cookie   string
	csrf     string
	uid      int

	ws          *websocket.Conn
	realRoomID  int
	stopped     bool
	cancel      context.CancelFunc
	hbCancel    context.CancelFunc
	hbMu        sync.Mutex
	reconnDelay int
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	a := &Adapter{
		roomID:      adapter.ExtraInt(extra, "roomId", 0),
		cookie:      adapter.ExtraString(extra, "cookie", ""),
		csrf:        adapter.ExtraString(extra, "csrf", ""),
		uid:         adapter.ExtraInt(extra, "uid", 0),
		reconnDelay: adapter.ExtraInt(extra, "reconnectDelay", 5000),
	}
	a.Init(botID, "bilibili_live")
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

func (a *Adapter) ComputeCapabilities(_ *message.Event) capability.Set {
	return capability.TextOnly()
}

func (a *Adapter) Connect(ctx context.Context) error {
	if a.roomID == 0 {
		return fmt.Errorf("bilibili_live: missing roomId")
	}
	a.stopped = false
	ctx, a.cancel = context.WithCancel(ctx)
	real, err := a.resolveRoom(ctx, a.roomID)
	if err != nil {
		real = a.roomID
	}
	a.realRoomID = real
	if a.uid == 0 && a.cookie != "" {
		a.uid, _ = a.resolveUID(ctx)
		if a.uid > 0 {
			a.SetSelfID(strconv.Itoa(a.uid))
		}
	}
	host, token, err := a.resolveDanmuHost(ctx, real)
	if err != nil {
		return err
	}
	wsURL := fmt.Sprintf("wss://%s:%d/sub", host, 8843)
	if !strings.Contains(host, ".") {
		wsURL = "wss://broadcastlv.chat.bilibili.com:443/sub"
	}
	c, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"User-Agent": []string{defaultUA}},
	})
	if err != nil {
		c, _, err = websocket.Dial(ctx, "wss://broadcastlv.chat.bilibili.com:443/sub", nil)
		if err != nil {
			return err
		}
	}
	a.ws = c
	authBody, _ := json.Marshal(map[string]any{
		"uid":      a.uid,
		"roomid":   real,
		"protover": 2,
		"platform": "web",
		"type":     2,
		"key":      token,
	})
	_ = c.Write(ctx, websocket.MessageBinary, encodePacket(7, authBody, 1))
	a.SetConnected(true)
	a.startHeartbeat(ctx)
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
	text := segmentsToDanmaku(message.ApplyFallback(chain, opts.Capabilities))
	_, err := a.doAPI(ctx, "send_group_msg", map[string]any{"message": text})
	if err != nil {
		return message.SendResult{}, err
	}
	return message.SendResult{Platform: a.Platform()}, nil
}

func (a *Adapter) readLoop(ctx context.Context) {
	for {
		typ, data, err := a.ws.Read(ctx)
		if err != nil {
			if !a.stopped {
				a.SetConnected(false)
			}
			return
		}
		if typ != websocket.MessageBinary && typ != websocket.MessageText {
			continue
		}
		for _, pkt := range decodePackets(data) {
			switch pkt.Op {
			case 5:
				parseBiliCmd(pkt.Body, a.realRoomID, a)
			case 8:
				// auth ok
			}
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
				_ = a.ws.Write(hbCtx, websocket.MessageBinary, encodePacket(2, []byte("[object Object]"), 1))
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

func (a *Adapter) resolveRoom(ctx context.Context, roomID int) (int, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("https://api.live.bilibili.com/room/v1/Room/get_info?room_id=%d", roomID), nil)
	req.Header.Set("User-Agent", defaultUA)
	if a.cookie != "" {
		req.Header.Set("Cookie", a.cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	var out struct {
		Data struct {
			RoomID int `json:"room_id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return 0, err
	}
	if out.Data.RoomID > 0 {
		return out.Data.RoomID, nil
	}
	return roomID, nil
}

func (a *Adapter) resolveUID(ctx context.Context) (int, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.bilibili.com/x/web-interface/nav", nil)
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("Cookie", a.cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	var out struct {
		Data struct {
			Mid int `json:"mid"`
		} `json:"data"`
	}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return out.Data.Mid, nil
}

func (a *Adapter) resolveDanmuHost(ctx context.Context, roomID int) (string, string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("https://api.live.bilibili.com/xlive/web-room/v1/index/getDanmuInfo?id=%d&type=0", roomID), nil)
	req.Header.Set("User-Agent", defaultUA)
	if a.cookie != "" {
		req.Header.Set("Cookie", a.cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer res.Body.Close()
	var out struct {
		Data struct {
			Token string `json:"token"`
			HostList []struct {
				Host string `json:"host"`
				Port int    `json:"port"`
			} `json:"host_list"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", "", err
	}
	host := ""
	if len(out.Data.HostList) > 0 {
		host = out.Data.HostList[0].Host
	}
	return host, out.Data.Token, nil
}

func (a *Adapter) doAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	switch action {
	case "send_group_msg", "send_private_msg", "send_msg":
		if a.cookie == "" {
			return nil, fmt.Errorf("bilibili_live: send requires cookie credentials")
		}
		text := segmentsToDanmaku(chainutil.ParamsChain(params))
		if text == "" {
			text = fmt.Sprint(params["message"])
		}
		csrf := a.csrf
		if csrf == "" {
			csrf = parseCookie(a.cookie, "bili_jct")
		}
		if csrf == "" {
			return nil, fmt.Errorf("bilibili_live: missing csrf / bili_jct in cookie")
		}
		form := url.Values{}
		form.Set("bubble", "0")
		form.Set("msg", text)
		form.Set("color", "16777215")
		form.Set("mode", "1")
		form.Set("fontsize", "25")
		form.Set("rnd", strconv.FormatInt(time.Now().Unix(), 10))
		form.Set("roomid", strconv.Itoa(a.realRoomID))
		form.Set("csrf", csrf)
		form.Set("csrf_token", csrf)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			"https://api.live.bilibili.com/msg/send", strings.NewReader(form.Encode()))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", defaultUA)
		req.Header.Set("Cookie", a.cookie)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		var out map[string]any
		_ = json.Unmarshal(body, &out)
		if code, ok := out["code"].(float64); ok && int(code) != 0 {
			return nil, fmt.Errorf("bilibili send: %s", string(body))
		}
		a.IncSent()
		return out, nil
	case "get_me", "get_room_info":
		return map[string]any{
			"roomId":      a.realRoomID,
			"displayRoom": a.roomID,
			"selfId":      a.SelfID(),
			"connected":   a.Connected(),
		}, nil
	default:
		return nil, fmt.Errorf("bilibili_live unsupported api: %s", action)
	}
}

func parseCookie(cookie, key string) string {
	for _, part := range strings.Split(cookie, ";") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, key+"=") {
			return strings.TrimPrefix(part, key+"=")
		}
	}
	return ""
}