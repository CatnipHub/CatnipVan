package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/adapter/chainutil"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

const tgAPI = "https://api.telegram.org"

func init() {
	adapter.Register("telegram", New)
}

type Adapter struct {
	adapter.Base
	token       string
	pollTimeout int
	reconnDelay int
	running     bool
	lastUpdate  int64
	cancel      context.CancelFunc
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	a := &Adapter{
		token:       adapter.ExtraString(extra, "token", ""),
		pollTimeout: adapter.ExtraInt(extra, "pollTimeout", 50),
		reconnDelay: adapter.ExtraInt(extra, "reconnectDelay", 3000),
	}
	a.Init(botID, "telegram")
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

func (a *Adapter) ComputeCapabilities(_ *message.Event) capability.Set {
	return tgCaps()
}

func (a *Adapter) Connect(ctx context.Context) error {
	if a.token == "" {
		return fmt.Errorf("telegram: missing token")
	}
	me, err := a.apiCall(ctx, "getMe", nil, 20*time.Second)
	if err != nil {
		return err
	}
	if ok, _ := me["ok"].(bool); !ok {
		return fmt.Errorf("telegram getMe failed: %v", me)
	}
	if res, ok := me["result"].(map[string]any); ok {
		a.SetSelfID(fmt.Sprint(res["id"]))
	}
	ctx, a.cancel = context.WithCancel(ctx)
	a.running = true
	go a.pollLoop(ctx)
	return nil
}

func (a *Adapter) Disconnect(ctx context.Context) error {
	a.running = false
	if a.cancel != nil {
		a.cancel()
	}
	a.SetConnected(false)
	return nil
}

func (a *Adapter) CallAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	return a.EnqueueAPI(ctx, action, params)
}

func (a *Adapter) SendUnified(ctx context.Context, target message.SendTarget, chain message.Chain, opts message.SendOptions) (message.SendResult, error) {
	segs := message.ApplyFallback(chain, opts.Capabilities)
	if len(segs) == 0 {
		return message.SendResult{}, fmt.Errorf("telegram: empty message")
	}
	raw, err := a.sendChainMessage(ctx, target.ID, segs)
	if err != nil {
		return message.SendResult{}, err
	}
	a.IncSent()
	return message.SendResult{Platform: a.Platform(), Raw: raw}, nil
}

func (a *Adapter) pollLoop(ctx context.Context) {
	for a.running {
		params := map[string]any{
			"timeout":         a.pollTimeout,
			"allowed_updates": `["message","edited_message","channel_post","callback_query"]`,
		}
		if a.lastUpdate > 0 {
			params["offset"] = a.lastUpdate + 1
		}
		timeout := time.Duration(a.pollTimeout)*time.Second + 10*time.Second
		data, err := a.apiCall(ctx, "getUpdates", params, timeout)
		if err != nil {
			time.Sleep(time.Duration(a.reconnDelay) * time.Millisecond)
			continue
		}
		if ok, _ := data["ok"].(bool); !ok {
			if code, _ := data["error_code"].(float64); int(code) == 401 {
				a.running = false
				return
			}
			time.Sleep(time.Duration(a.reconnDelay) * time.Millisecond)
			continue
		}
		updates, _ := data["result"].([]any)
		for _, u := range updates {
			um, ok := u.(map[string]any)
			if !ok {
				continue
			}
			if id, ok := um["update_id"].(float64); ok {
				if int64(id) > a.lastUpdate {
					a.lastUpdate = int64(id)
				}
			}
			convertTgUpdate(um, a)
		}
		if len(updates) == 0 && !a.Connected() {
			a.SetConnected(true)
		}
	}
}

func (a *Adapter) doAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	switch action {
	case "send_msg", "send_private_msg", "send_group_msg":
		chatID := params["chat_id"]
		if chatID == nil {
			chatID = params["group_id"]
		}
		if chatID == nil {
			chatID = params["user_id"]
		}
		if chatID == nil {
			return nil, fmt.Errorf("telegram: missing chat_id")
		}
		chain := chainutil.ParamsChain(params)
		if len(chain) == 0 {
			return nil, fmt.Errorf("telegram: empty message")
		}
		return a.sendChainMessage(ctx, fmt.Sprint(chatID), chain)
	case "get_me":
		return a.apiCall(ctx, "getMe", nil, 20*time.Second)
	case "delete_msg":
		return a.apiCall(ctx, "deleteMessage", map[string]any{
			"chat_id":    fmt.Sprint(params["chat_id"]),
			"message_id": params["message_id"],
		}, 20*time.Second)
	case "send_photo", "sendPhoto":
		chatID := params["chat_id"]
		if chatID == nil {
			chatID = params["group_id"]
		}
		if chatID == nil {
			chatID = params["user_id"]
		}
		photo := fmt.Sprint(params["photo"])
		if photo == "" {
			photo = fmt.Sprint(params["url"])
		}
		return a.apiCall(ctx, "sendPhoto", map[string]any{
			"chat_id": fmt.Sprint(chatID),
			"photo":   photo,
			"caption": chainutil.SegmentsToPlain(chainutil.ParamsChain(params)),
		}, 20*time.Second)
	default:
		return nil, fmt.Errorf("telegram unsupported api: %s", action)
	}
}

func (a *Adapter) apiCall(ctx context.Context, method string, params map[string]any, timeout time.Duration) (map[string]any, error) {
	base := tgAPI + "/bot" + a.token + "/" + method
	q := url.Values{}
	for k, v := range params {
		if v == nil {
			continue
		}
		switch t := v.(type) {
		case string:
			q.Set(k, t)
		case int:
			q.Set(k, strconv.Itoa(t))
		case int64:
			q.Set(k, strconv.FormatInt(t, 10))
		case float64:
			q.Set(k, strconv.FormatInt(int64(t), 10))
		default:
			b, _ := json.Marshal(v)
			q.Set(k, string(b))
		}
	}
	reqURL := base
	if len(q) > 0 {
		reqURL += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: timeout}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out, nil
}
