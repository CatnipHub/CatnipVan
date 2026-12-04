package wechat

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/adapter/chainutil"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

func init() {
	adapter.Register("wechat", New)
}

type Adapter struct {
	adapter.Base
	appID     string
	appSecret string
	token     string
	port      int
	path      string

	server   *http.Server
	accToken string
	accExp   time.Time
	accMu    sync.Mutex
	passive  sync.Map // user -> content
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	a := &Adapter{
		appID:     adapter.ExtraString(extra, "appId", ""),
		appSecret: adapter.ExtraString(extra, "appSecret", ""),
		token:     adapter.ExtraString(extra, "token", ""),
		port:      adapter.ExtraInt(extra, "port", 8088),
		path:      adapter.ExtraString(extra, "path", "/wechat/callback"),
	}
	a.Init(botID, "wechat")
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

func (a *Adapter) ComputeCapabilities(_ *message.Event) capability.Set {
	return capability.TextOnly()
}

func (a *Adapter) Connect(ctx context.Context) error {
	if a.token == "" {
		return fmt.Errorf("wechat: missing token")
	}
	mux := http.NewServeMux()
	mux.HandleFunc(a.path, a.handleCallback)
	a.server = &http.Server{Addr: fmt.Sprintf(":%d", a.port), Handler: mux}
	go func() { _ = a.server.ListenAndServe() }()
	a.SetConnected(true)
	go func() { _ = a.refreshToken(context.Background()) }()
	return nil
}

func (a *Adapter) Disconnect(ctx context.Context) error {
	if a.server != nil {
		sh, c := context.WithTimeout(ctx, 3*time.Second)
		_ = a.server.Shutdown(sh)
		c()
	}
	a.SetConnected(false)
	return nil
}

func (a *Adapter) CallAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	return a.EnqueueAPI(ctx, action, params)
}

func (a *Adapter) SendUnified(ctx context.Context, target message.SendTarget, chain message.Chain, opts message.SendOptions) (message.SendResult, error) {
	text := chainutil.SegmentsToPlain(message.ApplyFallback(chain, opts.Capabilities))
	_, err := a.doAPI(ctx, "send_private_msg", map[string]any{"user_id": target.ID, "message": text})
	if err != nil {
		return message.SendResult{}, err
	}
	return message.SendResult{Platform: a.Platform()}, nil
}

func (a *Adapter) handleCallback(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		if a.verifySignature(q.Get("signature"), q.Get("timestamp"), q.Get("nonce")) {
			_, _ = w.Write([]byte(q.Get("echostr")))
		} else {
			http.Error(w, "forbidden", http.StatusForbidden)
		}
	case http.MethodPost:
		body, _ := io.ReadAll(r.Body)
		convertWechatXML(body, a)
		if user := parseWechatFromUser(body); user != "" {
			if v, ok := a.passive.LoadAndDelete(user); ok {
				if text, ok := v.(string); ok {
					w.Header().Set("Content-Type", "application/xml")
					_, _ = w.Write([]byte(buildPassiveReplyXML(user, a.SelfID(), text)))
					return
				}
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("success"))
	default:
		http.Error(w, "method", http.StatusMethodNotAllowed)
	}
}

func (a *Adapter) verifySignature(sig, ts, nonce string) bool {
	arr := []string{a.token, ts, nonce}
	sort.Strings(arr)
	h := sha1.Sum([]byte(strings.Join(arr, "")))
	return fmt.Sprintf("%x", h) == sig
}

func (a *Adapter) refreshToken(ctx context.Context) error {
	if a.appID == "" || a.appSecret == "" {
		return fmt.Errorf("wechat: missing appId/appSecret for access_token")
	}
	url := fmt.Sprintf(
		"https://api.weixin.qq.com/cgi-bin/token?grant_type=client_credential&appid=%s&secret=%s",
		a.appID, a.appSecret,
	)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return err
	}
	if out.AccessToken == "" {
		return fmt.Errorf("wechat token: %s", out.ErrMsg)
	}
	a.accMu.Lock()
	a.accToken = out.AccessToken
	a.accExp = time.Now().Add(time.Duration(out.ExpiresIn-60) * time.Second)
	a.accMu.Unlock()
	return nil
}

func (a *Adapter) getToken(ctx context.Context) (string, error) {
	a.accMu.Lock()
	if a.accToken != "" && time.Now().Before(a.accExp) {
		t := a.accToken
		a.accMu.Unlock()
		return t, nil
	}
	a.accMu.Unlock()
	if err := a.refreshToken(ctx); err != nil {
		return "", err
	}
	a.accMu.Lock()
	defer a.accMu.Unlock()
	return a.accToken, nil
}

func (a *Adapter) doAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	switch action {
	case "passive_reply":
		uid := fmt.Sprint(params["user_id"])
		text := fmt.Sprint(params["message"])
		a.passive.Store(uid, text)
		return map[string]any{"ok": true}, nil
	case "send_private_msg", "send_msg":
		uid := fmt.Sprint(params["user_id"])
		text := chainutil.SegmentsToPlain(chainutil.Normalize(params["message"]))
		if text == "" {
			text = fmt.Sprint(params["message"])
		}
		tok, err := a.getToken(ctx)
		if err != nil {
			return nil, err
		}
		body, _ := json.Marshal(map[string]any{
			"touser":  uid,
			"msgtype": "text",
			"text":    map[string]any{"content": text},
		})
		url := fmt.Sprintf("https://api.weixin.qq.com/cgi-bin/message/custom/send?access_token=%s", tok)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		var out map[string]any
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
			return nil, err
		}
		if code, ok := out["errcode"].(float64); ok && int(code) != 0 {
			return nil, fmt.Errorf("wechat send: %v", out["errmsg"])
		}
		a.IncSent()
		return out, nil
	case "get_me":
		tok, err := a.getToken(ctx)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet,
			fmt.Sprintf("https://api.weixin.qq.com/cgi-bin/get_current_selfmenu_info?access_token=%s", tok), nil)
		if err != nil {
			return nil, err
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		var out map[string]any
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
			return nil, err
		}
		return map[string]any{"botId": a.BotID(), "selfId": a.SelfID(), "platform": a.Platform(), "raw": out}, nil
	default:
		return nil, fmt.Errorf("wechat unsupported api: %s", action)
	}
}
