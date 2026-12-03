package discord

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/adapter/chainutil"
	"github.com/Van-Zone/CatnipVan/internal/adapter/wsjson"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/coder/websocket"
)

const restBase = "https://discord.com/api/v10"

func init() {
	adapter.Register("discord", New)
}

const (
	opDispatch       = 0
	opHeartbeat      = 1
	opIdentify       = 2
	opResume         = 6
	opReconnect      = 7
	opInvalidSession = 9
	opHello          = 10
)

type Adapter struct {
	adapter.Base
	token   string
	intents int

	ws            *wsjson.Conn
	stopped       bool
	cancel        context.CancelFunc
	hbCancel      context.CancelFunc
	lastSeq       *int
	sessionID     string
	shouldResume  bool
	dmCache       map[string]string
	dmMu          sync.RWMutex
	reconnDelay   int
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	defIntents := 1<<0 | 1<<9 | 1<<12 | 1<<15 // guilds, messages, dm, message_content
	a := &Adapter{
		token:       adapter.ExtraString(extra, "token", ""),
		intents:     adapter.ExtraInt(extra, "intents", defIntents),
		dmCache:     make(map[string]string),
		reconnDelay: adapter.ExtraInt(extra, "reconnectDelay", 5000),
	}
	a.Init(botID, "discord")
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

func (a *Adapter) ComputeCapabilities(_ *message.Event) capability.Set {
	return capability.Set{
		capability.Text: true, capability.Image: true, capability.Video: true,
		capability.Audio: true, capability.File: true,
		capability.Markdown: true, capability.At: true,
	}
}

func (a *Adapter) Connect(ctx context.Context) error {
	if a.token == "" {
		return fmt.Errorf("discord: missing token")
	}
	a.stopped = false
	ctx, a.cancel = context.WithCancel(ctx)
	gw, err := a.resolveGateway(ctx)
	if err != nil {
		gw = "wss://gateway.discord.gg/?v=10&encoding=json"
	}
	c, _, err := websocket.Dial(ctx, gw, nil)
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
	p := map[string]any{"message": segs}
	if target.Scene == "group" {
		p["group_id"] = target.ID
		_, err := a.doAPI(ctx, "send_group_msg", p)
		if err != nil {
			return message.SendResult{}, err
		}
	} else {
		p["user_id"] = target.ID
		_, err := a.doAPI(ctx, "send_private_msg", p)
		if err != nil {
			return message.SendResult{}, err
		}
	}
	return message.SendResult{Platform: a.Platform()}, nil
}

func (a *Adapter) cacheDM(userID, channelID string) {
	a.dmMu.Lock()
	a.dmCache[userID] = channelID
	a.dmMu.Unlock()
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
		case opHello:
			interval := 41250
			if p.D != nil {
				if v, ok := p.D["heartbeat_interval"].(float64); ok {
					interval = int(v)
				}
			}
			a.startHeartbeat(ctx, interval)
			if a.sessionID != "" && a.shouldResume {
				_ = a.ws.WriteJSON(ctx, map[string]any{
					"op": opResume,
					"d": map[string]any{
						"token": a.token, "session_id": a.sessionID, "seq": a.lastSeq,
					},
				})
			} else {
				_ = a.ws.WriteJSON(ctx, map[string]any{
					"op": opIdentify,
					"d": map[string]any{
						"token":   a.token,
						"intents": a.intents,
						"properties": map[string]any{
							"os": "linux", "browser": "CatnipVan", "device": "CatnipVan",
						},
					},
				})
			}
		case opDispatch:
			switch p.T {
			case "READY":
				if p.D != nil {
					a.sessionID, _ = p.D["session_id"].(string)
					if user, ok := p.D["user"].(map[string]any); ok {
						a.SetSelfID(fmt.Sprint(user["id"]))
					}
					a.SetConnected(true)
					a.shouldResume = true
				}
			case "MESSAGE_CREATE":
				if p.D != nil {
					if author, ok := p.D["author"].(map[string]any); ok {
						if fmt.Sprint(author["id"]) == a.SelfID() {
							break
						}
					}
					convertDiscordMessage(p.D, a)
				}
			}
		case opReconnect:
			a.shouldResume = true
			a.ws.Close(websocket.StatusNormalClosure, "reconnect")
		case opInvalidSession:
			a.shouldResume = false
			a.sessionID = ""
			a.ws.Close(websocket.StatusNormalClosure, "invalid")
		}
	}
}

func (a *Adapter) startHeartbeat(ctx context.Context, ms int) {
	a.stopHeartbeat()
	hbCtx, cancel := context.WithCancel(ctx)
	a.hbCancel = cancel
	go func() {
		t := time.NewTicker(time.Duration(ms) * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-t.C:
				_ = a.ws.WriteJSON(hbCtx, map[string]any{"op": opHeartbeat, "d": a.lastSeq})
			}
		}
	}()
}

func (a *Adapter) stopHeartbeat() {
	if a.hbCancel != nil {
		a.hbCancel()
		a.hbCancel = nil
	}
}

func (a *Adapter) resolveGateway(ctx context.Context) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, restBase+"/gateway", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var data map[string]any
	_ = json.NewDecoder(res.Body).Decode(&data)
	if u, ok := data["url"].(string); ok {
		return u + "/?v=10&encoding=json", nil
	}
	return "", fmt.Errorf("no gateway url")
}

func (a *Adapter) doAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	switch action {
	case "send_group_msg", "send_private_msg", "send_msg":
		channelID := fmt.Sprint(params["channel_id"])
		if channelID == "" || channelID == "<nil>" {
			channelID = fmt.Sprint(params["group_id"])
		}
		if channelID == "" || channelID == "<nil>" {
			uid := fmt.Sprint(params["user_id"])
			var err error
			channelID, err = a.resolveDM(ctx, uid)
			if err != nil {
				return nil, err
			}
		}
		return a.sendDiscordMessage(ctx, channelID, chainutil.ParamsChain(params))
	case "get_me":
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, restBase+"/users/@me", nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bot "+a.token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		var out map[string]any
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
			return nil, err
		}
		if res.StatusCode >= 400 {
			return nil, fmt.Errorf("discord get_me: %v", out)
		}
		return out, nil
	case "delete_msg":
		cid := fmt.Sprint(params["channel_id"])
		if cid == "" {
			cid = fmt.Sprint(params["group_id"])
		}
		mid := fmt.Sprint(params["message_id"])
		if cid == "" || mid == "" {
			return nil, fmt.Errorf("discord delete_msg needs channel_id and message_id")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodDelete, restBase+"/channels/"+cid+"/messages/"+mid, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bot "+a.token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode >= 400 {
			return nil, fmt.Errorf("discord delete_msg: http %d", res.StatusCode)
		}
		return map[string]any{"ok": true}, nil
	default:
		return nil, fmt.Errorf("discord unsupported api: %s", action)
	}
}

func (a *Adapter) resolveDM(ctx context.Context, userID string) (string, error) {
	a.dmMu.RLock()
	if ch, ok := a.dmCache[userID]; ok {
		a.dmMu.RUnlock()
		return ch, nil
	}
	a.dmMu.RUnlock()
	body, _ := json.Marshal(map[string]any{"recipient_id": userID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, restBase+"/users/@me/channels", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bot "+a.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var data map[string]any
	if err := json.NewDecoder(res.Body).Decode(&data); err != nil {
		return "", err
	}
	if res.StatusCode >= 400 {
		return "", fmt.Errorf("discord create dm: %v", data)
	}
	ch := fmt.Sprint(data["id"])
	a.cacheDM(userID, ch)
	return ch, nil
}

func (a *Adapter) sendDiscordMessage(ctx context.Context, channelID string, segs message.Chain) (any, error) {
	text := segmentsToDiscordText(segs)
	var imageSeg, mediaSeg *message.Segment
	for i := range segs {
		switch segs[i].Type {
		case "image":
			if imageSeg == nil {
				imageSeg = &segs[i]
			}
		case "video", "record", "audio", "file":
			if mediaSeg == nil {
				mediaSeg = &segs[i]
			}
		}
	}

	if mediaSeg != nil {
		buf, name, err := discordLoadAttachment(mediaSeg)
		if err != nil {
			return nil, err
		}
		return a.sendDiscordAttachment(ctx, channelID, text, buf, name)
	}

	body := map[string]any{"content": text}
	if imageSeg != nil {
		u := discordMediaURL(imageSeg.Data)
		if u != "" {
			if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
				body["embeds"] = []map[string]any{{"image": map[string]any{"url": u}}}
			} else {
				buf, name, err := discordLoadAttachment(imageSeg)
				if err != nil {
					return nil, err
				}
				return a.sendDiscordAttachment(ctx, channelID, text, buf, name)
			}
		}
	}
	buf, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, restBase+"/channels/"+channelID+"/messages", bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bot "+a.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("discord send: %v", out)
	}
	a.IncSent()
	return out, nil
}

func discordMediaURL(data map[string]any) string {
	for _, k := range []string{"url", "file", "path"} {
		if v, ok := data[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func discordLoadAttachment(seg *message.Segment) ([]byte, string, error) {
	if seg == nil {
		return nil, "", fmt.Errorf("discord: missing attachment")
	}
	src := discordMediaURL(seg.Data)
	name := fmt.Sprint(seg.Data["name"])
	if name == "" {
		name = "attachment"
	}
	if strings.HasPrefix(src, "base64://") {
		buf, err := base64.StdEncoding.DecodeString(src[len("base64://"):])
		if err != nil {
			return nil, "", err
		}
		return buf, name, nil
	}
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		req, err := http.NewRequest(http.MethodGet, src, nil)
		if err != nil {
			return nil, "", err
		}
		client := &http.Client{Timeout: 30 * time.Second}
		res, err := client.Do(req)
		if err != nil {
			return nil, "", err
		}
		defer res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return nil, "", fmt.Errorf("discord: download http %d", res.StatusCode)
		}
		buf, err := io.ReadAll(res.Body)
		if err != nil {
			return nil, "", err
		}
		return buf, name, nil
	}
	return nil, "", fmt.Errorf("discord: attachment requires http url or base64://")
}

func (a *Adapter) sendDiscordAttachment(ctx context.Context, channelID, text string, fileData []byte, name string) (any, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("content", text)
	fw, err := w.CreateFormFile("files[0]", name)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(fileData); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, restBase+"/channels/"+channelID+"/messages", &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bot "+a.token)
	req.Header.Set("Content-Type", w.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("discord send attachment: %v", out)
	}
	a.IncSent()
	return out, nil
}