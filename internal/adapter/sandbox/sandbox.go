// Package sandbox is the simulated chat environment: a web page where group
// and private chats are played out against the real plugin pipeline. It
// supports text, images, audio, video, files, quotes, buttons and recalls.
package sandbox

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

//go:embed web.html
var webHTML []byte

func init() {
	adapter.Register("sandbox", New)
}

const (
	scenePrivate = "private"
	sceneGroup   = "group"
	maxJSONBytes = 8 << 20
)

// Seg is one renderable segment on the page.
type Seg struct {
	Type string         `json:"type"`
	Data map[string]any `json:"data"`
}

// Msg is one message in the simulated environment (polled by the page).
type Msg struct {
	Seq      int    `json:"seq"`
	ID       string `json:"id"`
	Scene    string `json:"scene"`
	GroupID  string `json:"groupId"`
	UserID   string `json:"userId"`
	Role     string `json:"role"`
	Name     string `json:"name"`
	Text     string `json:"text"`
	Segments []Seg  `json:"segments"`
	Time     int64  `json:"time"`
	Recalled bool   `json:"recalled,omitempty"`
	RecallBy string `json:"recallBy,omitempty"`
}

type media struct {
	ID   string
	Name string
	Mime string
	Kind string
	Buf  []byte
	At   time.Time
}

type Adapter struct {
	adapter.Base
	port           int
	selfName       string
	maxUploadBytes int64
	maxMediaBytes  int64

	srv *http.Server
	ln  net.Listener

	mu         sync.Mutex
	history    []Msg
	seq        int
	media      map[string]*media
	mediaBytes int64
	mediaSeq   int
}

func New(botID string, extra map[string]any) (adapter.Adapter, error) {
	a := &Adapter{
		port:           adapter.ExtraInt(extra, "port", 8800),
		selfName:       adapter.ExtraString(extra, "selfName", "Bot"),
		maxUploadBytes: int64(max(1, adapter.ExtraInt(extra, "maxUploadMB", 30))) << 20,
		maxMediaBytes:  int64(max(1, adapter.ExtraInt(extra, "mediaBudgetMB", 200))) << 20,
		media:          map[string]*media{},
	}
	if a.port < 1 || a.port > 65535 {
		return nil, fmt.Errorf("sandbox: 端口 %d 不合法", a.port)
	}
	a.Init(botID, "sandbox")
	a.SetSelfID(adapter.ExtraString(extra, "selfId", botID))
	a.EnsureAPIWorker(a.doAPI)
	return a, nil
}

// ComputeCapabilities: the sandbox plays an admin in groups, nothing in privates.
func (a *Adapter) ComputeCapabilities(ev *message.Event) capability.Set {
	set := capability.Set{
		capability.Text: true, capability.Image: true, capability.Video: true, capability.Audio: true,
		capability.File: true, capability.Markdown: true, capability.Button: true, capability.At: true,
		capability.Reply: true, capability.Face: true, capability.Forward: true, capability.JSON: true,
	}
	if ev != nil && ev.GroupID != "" && ev.GroupID != "0" {
		set[capability.CanMute] = true
		set[capability.CanKick] = true
	}
	return set
}

func (a *Adapter) Connect(ctx context.Context) error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", a.port))
	if err != nil {
		return fmt.Errorf("端口 %d 无法监听（%v）；请关闭占用该端口的实例，或修改该机器人的 port", a.port, err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.handleIndex)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]any{"ok": true}) })
	mux.HandleFunc("/media/", a.handleMedia)
	mux.HandleFunc("/api/state", a.handleState)
	mux.HandleFunc("/api/upload", a.handleUpload)
	mux.HandleFunc("/api/send", a.handleSend)
	mux.HandleFunc("/api/recall", a.handleRecall)
	mux.HandleFunc("/api/button", a.handleButton)
	a.ln = ln
	a.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := a.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.SetConnected(false)
		}
	}()
	a.SetConnected(true)
	return nil
}

func (a *Adapter) Disconnect(ctx context.Context) error {
	a.SetConnected(false)
	if a.srv != nil {
		c, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		_ = a.srv.Shutdown(c)
		a.srv = nil
	}
	a.mu.Lock()
	a.media = map[string]*media{}
	a.mediaBytes = 0
	a.mu.Unlock()
	return nil
}

// ---- adapter API -----------------------------------------------------------

func (a *Adapter) CallAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	return a.EnqueueAPI(ctx, action, params)
}

func (a *Adapter) doAPI(_ context.Context, action string, params map[string]any) (any, error) {
	switch action {
	case "send_group_msg", "send_private_msg", "send_msg":
		scene, gid, uid := sceneGroup, str(params["group_id"]), ""
		switch {
		case action == "send_group_msg" || gid != "":
		case action == "send_private_msg" || str(params["user_id"]) != "":
			scene, uid = scenePrivate, str(params["user_id"])
		default:
			return nil, fmt.Errorf("%s 缺少目标 group_id/user_id", action)
		}
		chain := toChain(params["message"])
		msg := a.push(scene, gid, uid, "bot", a.selfName, chain.ToText(), a.chainToDisplay(chain))
		return map[string]any{"message_id": msg.ID}, nil
	case "get_login_info", "get_me":
		id, _ := strconv.Atoi(a.SelfID())
		return map[string]any{"user_id": id, "nickname": a.selfName}, nil
	case "delete_msg", "delete_group_msg", "delete_private_msg":
		id := str(params["message_id"])
		if id == "" {
			id = str(params["id"])
		}
		if !a.markRecalled(id, a.selfName) {
			return nil, fmt.Errorf("撤回失败：找不到消息 %s", id)
		}
		return map[string]any{"message_id": id, "status": "ok"}, nil
	default:
		// The sandbox simulates success for admin-style APIs (mute, kick, ...).
		return map[string]any{"status": "ok", "data": map[string]any{}}, nil
	}
}

func (a *Adapter) SendUnified(ctx context.Context, target message.SendTarget, chain message.Chain, opts message.SendOptions) (message.SendResult, error) {
	if target.Scene != sceneGroup && target.Scene != scenePrivate {
		return message.SendResult{}, fmt.Errorf("unsupported scene: %s", target.Scene)
	}
	segs := message.ApplyFallback(chain, opts.Capabilities)
	raw, err := a.CallAPI(ctx, map[string]string{sceneGroup: "send_group_msg", scenePrivate: "send_private_msg"}[target.Scene],
		map[string]any{map[string]string{sceneGroup: "group_id", scenePrivate: "user_id"}[target.Scene]: target.ID, "message": segs})
	if err != nil {
		return message.SendResult{}, err
	}
	a.IncSent()
	mid := ""
	if m, ok := raw.(map[string]any); ok {
		mid = str(m["message_id"])
	}
	ev := &message.Event{PostType: message.PostMessageSent, BotID: a.BotID(), SelfID: a.SelfID(), Message: segs,
		MessageID: mid, Platform: "sandbox", Time: time.Now(), Raw: raw}
	if target.Scene == sceneGroup {
		ev.GroupID, ev.MessageType = target.ID, "group"
	} else {
		ev.UserID, ev.MessageType = target.ID, "private"
	}
	a.EmitEvent(message.PostMessageSent, ev, nil)
	return message.SendResult{MessageID: mid, Platform: "sandbox", Raw: raw}, nil
}

// ---- history ---------------------------------------------------------------

func (a *Adapter) push(scene, gid, uid, role, name, text string, segs []Seg) Msg {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.seq++
	m := Msg{Seq: a.seq, ID: fmt.Sprintf("sb_%d", a.seq), Scene: scene, GroupID: gid, UserID: uid, Role: role,
		Name: name, Text: text, Segments: segs, Time: time.Now().Unix()}
	a.history = append(a.history, m)
	if len(a.history) > 5000 {
		a.history = append([]Msg(nil), a.history[len(a.history)-3000:]...)
	}
	return m
}

func (a *Adapter) find(id string) (int, bool) {
	if id == "" {
		return 0, false
	}
	for i := len(a.history) - 1; i >= 0; i-- {
		if a.history[i].ID == id {
			return i, true
		}
	}
	return 0, false
}

func (a *Adapter) markRecalled(id, by string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	i, ok := a.find(id)
	if !ok {
		return false
	}
	a.history[i].Recalled, a.history[i].RecallBy = true, by
	return true
}

func (a *Adapter) lookup(id string) (Msg, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if i, ok := a.find(id); ok {
		return a.history[i], true
	}
	return Msg{}, false
}

var mdMark = regexp.MustCompile("^[>#]+|\\*\\*|`")

func quotePreview(m Msg) string {
	if m.Recalled {
		return "[该消息已撤回]"
	}
	for _, s := range m.Segments {
		d := s.Data
		switch s.Type {
		case "markdown":
			for _, line := range strings.Split(str(d["content"]), "\n") {
				t := strings.TrimSpace(mdMark.ReplaceAllString(strings.TrimSpace(line), ""))
				t = strings.TrimSpace(strings.TrimLeft(t, "-*+ "))
				if t != "" {
					return clip(t, 120)
				}
			}
			return "[卡片消息]"
		case "image":
			return strings.TrimSpace("[图片] " + str(d["name"]))
		case "video":
			return strings.TrimSpace("[视频] " + str(d["name"]))
		case "audio":
			return "[语音]"
		case "file":
			return strings.TrimSpace("[文件] " + str(d["name"]))
		case "button":
			return strings.TrimSpace("[按钮] " + str(d["text"]))
		}
	}
	return clip(strings.TrimSpace(strings.ReplaceAll(m.Text, "[reply]", "")), 200)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func str(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	default:
		return fmt.Sprint(t)
	}
}

// toChain accepts whatever an API caller put under "message".
func toChain(v any) message.Chain {
	switch t := v.(type) {
	case message.Chain:
		return t
	case []message.Segment:
		return message.Chain(t)
	case string:
		return message.Normalize(t)
	case []any:
		var out message.Chain
		for _, it := range t {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			d, _ := m["data"].(map[string]any)
			out = append(out, message.Segment{Type: str(m["type"]), Data: d})
		}
		return out
	}
	return nil
}

// ---- chain <-> page segments -------------------------------------------------

func (a *Adapter) chainToDisplay(chain message.Chain) []Seg {
	out := []Seg{}
	for _, s := range chain {
		d := s.Data
		if d == nil {
			d = map[string]any{}
		}
		switch s.Type {
		case "text":
			if t := str(d["text"]); t != "" {
				out = append(out, Seg{"text", map[string]any{"text": t}})
			}
		case "markdown":
			content := clip(firstNonEmpty(str(d["content"]), str(d["text"])), 40000)
			seg := Seg{"markdown", map[string]any{"content": content}}
			btns := normalizeButtons(d["buttons"])
			if len(btns) > 0 {
				seg.Data["buttons"] = btns
			}
			if content != "" || len(btns) > 0 {
				out = append(out, seg)
			}
		case "button":
			if one := normalizeButtons([]any{d}); len(one) > 0 {
				out = append(out, Seg{"button", one[0]})
			}
		case "reply":
			id := firstNonEmpty(str(d["id"]), str(d["message_id"]))
			data := map[string]any{"id": id, "name": firstNonEmpty(str(d["name"]), str(d["nickname"])), "text": str(d["text"]), "role": "", "seq": 0}
			if q, ok := a.lookup(id); ok {
				data["name"], data["text"], data["role"], data["seq"] = q.Name, quotePreview(q), q.Role, q.Seq
			}
			out = append(out, Seg{"reply", data})
		case "at":
			out = append(out, Seg{"at", map[string]any{"name": firstNonEmpty(str(d["name"]), str(d["qq"]), str(d["id"]), "全体成员")}})
		case "image", "video", "record", "audio", "file":
			kind := s.Type
			if kind == "record" {
				kind = "audio"
			}
			if u := a.resolveMedia(d, kind); u != "" {
				name, mime, size := str(d["name"]), str(d["mime"]), 0
				a.mu.Lock()
				if m, ok := a.media[strings.TrimPrefix(u, "/media/")]; ok {
					name, mime, size = firstNonEmpty(name, m.Name), firstNonEmpty(mime, m.Mime), len(m.Buf)
				}
				a.mu.Unlock()
				out = append(out, Seg{kind, map[string]any{"url": u, "name": name, "mime": mime, "size": size}})
			} else if kind == "file" {
				out = append(out, Seg{"text", map[string]any{"text": "[文件] " + firstNonEmpty(str(d["name"]), "无法读取")}})
			} else {
				out = append(out, Seg{"text", map[string]any{"text": message.Chain{s}.ToText()}})
			}
		default:
			if t := (message.Chain{s}).ToText(); t != "" {
				out = append(out, Seg{"text", map[string]any{"text": t}})
			}
		}
	}
	return out
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

var dataURL = regexp.MustCompile(`(?i)^data:(image|audio|video)/`)

func (a *Adapter) resolveMedia(d map[string]any, kind string) string {
	raw := strings.TrimSpace(firstNonEmpty(str(d["url"]), str(d["file"]), str(d["file_url"]), str(d["src"])))
	switch {
	case raw == "":
		return ""
	case strings.HasPrefix(strings.ToLower(raw), "/media/"):
		return raw
	case regexp.MustCompile(`(?i)^https?://`).MatchString(raw), dataURL.MatchString(raw):
		return raw
	case strings.HasPrefix(strings.ToLower(raw), "base64://"):
		mime := firstNonEmpty(str(d["mime"]), guessMime(kind, raw))
		return "data:" + mime + ";base64," + raw[9:]
	}
	return a.localMedia(raw, kind, d)
}

var localExt = map[string]bool{}

func init() {
	for _, e := range strings.Fields("png jpg jpeg gif webp bmp svg avif mp3 wav ogg m4a aac flac amr silk mp4 webm mov mkv m4v pdf txt md csv json xml log zip gz 7z tar doc docx xls xlsx ppt pptx epub rtf yaml yml") {
		localExt[e] = true
	}
}

// localMedia loads a local file referenced by a lexicon into the media store.
// Only whitelisted extensions are served so arbitrary files cannot be read.
func (a *Adapter) localMedia(raw, kind string, d map[string]any) string {
	path := raw
	if strings.HasPrefix(strings.ToLower(raw), "file://") {
		u, err := url.Parse(raw)
		if err != nil {
			return ""
		}
		path = u.Path
	}
	if !filepath.IsAbs(path) {
		if strings.Contains(path, ":") {
			return ""
		}
		wd, err := os.Getwd()
		if err != nil {
			return ""
		}
		path = filepath.Join(wd, path)
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	if !localExt[ext] {
		return ""
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > a.maxUploadBytes {
		return ""
	}
	buf, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	m := a.saveMedia(buf, firstNonEmpty(str(d["mime"]), guessMime(kind, path)), firstNonEmpty(str(d["name"]), filepath.Base(path)))
	return "/media/" + m.ID
}

var attrBad = regexp.MustCompile(`[^a-z0-9]`)

func kindFor(mime, name string) string {
	m := strings.ToLower(mime)
	switch {
	case strings.HasPrefix(m, "image/"):
		return "image"
	case strings.HasPrefix(m, "audio/"):
		return "audio"
	case strings.HasPrefix(m, "video/"):
		return "video"
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
	for kind, list := range map[string]string{
		"image": "png jpg jpeg gif webp bmp svg avif",
		"audio": "mp3 wav ogg m4a aac flac amr silk",
		"video": "mp4 webm mov mkv m4v",
	} {
		for _, e := range strings.Fields(list) {
			if e == ext {
				return kind
			}
		}
	}
	return "file"
}

func guessMime(kind, nameOrURL string) string {
	clean := strings.SplitN(strings.ToLower(nameOrURL), "?", 2)[0]
	ext := strings.TrimPrefix(filepath.Ext(clean), ".")
	tbl := map[string]map[string]string{
		"image": {"png": "image/png", "gif": "image/gif", "webp": "image/webp", "avif": "image/avif", "bmp": "image/bmp", "svg": "image/svg+xml"},
		"audio": {"wav": "audio/wav", "ogg": "audio/ogg", "m4a": "audio/mp4", "flac": "audio/flac"},
		"file": {"pdf": "application/pdf", "txt": "text/plain; charset=utf-8", "md": "text/markdown; charset=utf-8",
			"csv": "text/csv; charset=utf-8", "json": "application/json", "xml": "application/xml", "log": "text/plain; charset=utf-8",
			"zip": "application/zip", "gz": "application/gzip", "7z": "application/x-7z-compressed", "tar": "application/x-tar",
			"doc": "application/msword", "docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
			"xls": "application/vnd.ms-excel", "xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
			"ppt": "application/vnd.ms-powerpoint", "pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
			"epub": "application/epub+zip"},
		"video": {"webm": "video/webm", "mov": "video/quicktime", "mkv": "video/x-matroska"},
	}
	if kind == "record" {
		kind = "audio"
	}
	if m, ok := tbl[kind][ext]; ok {
		return m
	}
	switch kind {
	case "image":
		return "image/jpeg"
	case "audio":
		return "audio/mpeg"
	case "file":
		return "application/octet-stream"
	}
	return "video/mp4"
}

func (a *Adapter) saveMedia(buf []byte, mime, name string) *media {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.mediaSeq++
	ext := attrBad.ReplaceAllString(strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), "."), "")
	if len(ext) > 5 {
		ext = ext[:5]
	}
	id := strconv.FormatInt(time.Now().UnixMilli(), 36) + strconv.Itoa(a.mediaSeq)
	if ext != "" {
		id += "." + ext
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	if name == "" {
		name = id
	}
	m := &media{ID: id, Name: name, Mime: mime, Kind: kindFor(mime, name), Buf: buf, At: time.Now()}
	a.media[id] = m
	a.mediaBytes += int64(len(buf))
	if a.mediaBytes > a.maxMediaBytes {
		list := make([]*media, 0, len(a.media))
		for _, it := range a.media {
			list = append(list, it)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].At.Before(list[j].At) })
		for _, it := range list {
			if a.mediaBytes <= a.maxMediaBytes || it.ID == id {
				break
			}
			delete(a.media, it.ID)
			a.mediaBytes -= int64(len(it.Buf))
		}
	}
	return m
}

func normalizeButtons(raw any) []map[string]any {
	list, _ := raw.([]any)
	if len(list) > 30 {
		list = list[:30]
	}
	out := []map[string]any{}
	for _, it := range list {
		b, ok := it.(map[string]any)
		if !ok {
			continue
		}
		item := map[string]any{}
		if t := strings.TrimSpace(firstNonEmpty(str(b["text"]), str(b["label"]))); t != "" {
			item["text"] = clip(t, 120)
		}
		for _, k := range []string{"callback", "data", "value"} {
			if s, ok := b[k].(string); ok && s != "" {
				item["callback"] = clip(s, 400)
				break
			}
		}
		if u := firstNonEmpty(str(b["url"]), str(b["link"])); regexp.MustCompile(`(?i)^https?://`).MatchString(u) {
			item["url"] = clip(u, 2000)
		}
		if row, err := strconv.ParseFloat(firstNonEmpty(str(b["row"]), str(b["rowIndex"])), 64); err == nil && row > 0 {
			item["row"] = min(20, int(row))
		}
		if len(item) > 0 {
			out = append(out, item)
		}
	}
	return out
}

var clientURL = regexp.MustCompile(`(?i)^(/media/|https?://|data:(image|audio|video)/|blob:)`)

// normalizeClientSegs validates segments posted by the page.
func normalizeClientSegs(raw any, text string) []Seg {
	out := []Seg{}
	list, _ := raw.([]any)
	if len(list) > 12 {
		list = list[:12]
	}
	for _, it := range list {
		s, ok := it.(map[string]any)
		if !ok {
			continue
		}
		d, _ := s["data"].(map[string]any)
		if d == nil {
			d = map[string]any{}
		}
		switch typ := str(s["type"]); typ {
		case "text":
			if t := str(d["text"]); t != "" {
				out = append(out, Seg{"text", map[string]any{"text": clip(t, 20000)}})
			}
		case "reply":
			if id := clip(str(d["id"]), 64); id != "" {
				out = append(out, Seg{"reply", map[string]any{"id": id, "name": clip(str(d["name"]), 60), "text": clip(str(d["text"]), 200)}})
			}
		case "image", "video", "audio", "file":
			u := str(d["url"])
			if !clientURL.MatchString(u) {
				continue
			}
			size, _ := d["size"].(float64)
			out = append(out, Seg{typ, map[string]any{"url": u, "name": clip(str(d["name"]), 200), "mime": clip(str(d["mime"]), 100), "size": size}})
		}
	}
	if len(out) == 0 {
		if t := strings.TrimSpace(text); t != "" {
			out = append(out, Seg{"text", map[string]any{"text": t}})
		}
	}
	return out
}

func toFrameworkChain(segs []Seg) message.Chain {
	var out message.Chain
	for _, s := range segs {
		switch s.Type {
		case "text":
			out = append(out, message.Text(str(s.Data["text"])))
		case "reply":
			out = append(out, message.ReplyTo(str(s.Data["id"])))
		case "image", "video", "file", "audio":
			typ, need := s.Type, capability.Cap(s.Type)
			if typ == "audio" {
				typ, need = "record", capability.Audio
			}
			out = append(out, message.Segment{Type: typ, Data: map[string]any{
				"file": s.Data["url"], "url": s.Data["url"], "name": s.Data["name"], "mime": s.Data["mime"],
			}, Capabilities: []capability.Cap{need}})
		}
	}
	return out
}

// ---- HTTP --------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *Adapter) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(webHTML)
}

func (a *Adapter) handleState(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.Atoi(r.URL.Query().Get("since"))
	a.mu.Lock()
	fresh := []Msg{}
	recalls := []map[string]any{}
	for _, m := range a.history {
		if m.Seq > since {
			fresh = append(fresh, m)
		}
		if m.Recalled {
			recalls = append(recalls, map[string]any{"id": m.ID, "by": m.RecallBy, "seq": m.Seq})
		}
	}
	seq := a.seq
	a.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"seq": seq, "selfName": a.selfName, "messages": fresh, "recalls": recalls})
}

func (a *Adapter) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, a.maxUploadBytes)
	buf, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, 413, map[string]any{"error": fmt.Sprintf("文件超过 %dMB 限制", a.maxUploadBytes>>20)})
		return
	}
	if len(buf) == 0 {
		writeJSON(w, 400, map[string]any{"error": "文件为空"})
		return
	}
	mime := strings.TrimSpace(strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0])
	name, err := url.PathUnescape(r.Header.Get("X-File-Name"))
	if err != nil || name == "" {
		name = "file"
	}
	m := a.saveMedia(buf, mime, filepath.Base(name))
	writeJSON(w, 200, map[string]any{"ok": true, "media": map[string]any{
		"id": m.ID, "url": "/media/" + m.ID, "name": m.Name, "mime": m.Mime, "size": len(m.Buf), "kind": m.Kind,
	}})
}

func (a *Adapter) handleMedia(w http.ResponseWriter, r *http.Request) {
	id, err := url.PathUnescape(strings.TrimPrefix(r.URL.Path, "/media/"))
	a.mu.Lock()
	m := a.media[id]
	a.mu.Unlock()
	if err != nil || m == nil {
		http.Error(w, "媒体不存在或已被清理", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", m.Mime)
	w.Header().Set("Cache-Control", "public, max-age=31536000")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if m.Kind == "file" {
		ascii := regexp.MustCompile(`[^\x20-\x7e]|["\\]`).ReplaceAllString(m.Name, "_")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s", ascii, url.PathEscape(m.Name)))
	}
	// http.ServeContent implements Range requests (video seeking).
	http.ServeContent(w, r, "", m.At, bytes.NewReader(m.Buf))
}

type sendBody struct {
	Scene    string `json:"scene"`
	GroupID  any    `json:"groupId"`
	UserID   any    `json:"userId"`
	Name     string `json:"name"`
	Text     string `json:"text"`
	Segments any    `json:"segments"`
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeJSON(w, 400, map[string]any{"error": "请求格式错误：" + err.Error()})
		return false
	}
	return true
}

func sceneOf(s string) string {
	if s == scenePrivate {
		return scenePrivate
	}
	return sceneGroup
}

func (a *Adapter) event(scene, gid, uid, name string, post string, chain message.Chain, raw map[string]any) *message.Event {
	if raw == nil {
		raw = map[string]any{}
	}
	raw["time"] = time.Now().Unix()
	raw["sender"] = map[string]any{"user_id": uid, "nickname": name}
	ev := &message.Event{PostType: post, BotID: a.BotID(), SelfID: a.SelfID(), UserID: uid, Message: chain, Platform: "sandbox", Raw: raw}
	if scene == sceneGroup {
		ev.GroupID = gid
		ev.MessageType = "group"
		raw["group_id"] = gid
	} else if post != message.PostNotice {
		ev.MessageType = "private"
	}
	return ev
}

func (a *Adapter) handleSend(w http.ResponseWriter, r *http.Request) {
	var p sendBody
	if !decodeBody(w, r, &p) {
		return
	}
	scene := sceneOf(p.Scene)
	gid := firstNonEmpty(str(p.GroupID), "10001")
	uid := str(p.UserID)
	if uid == "" {
		uid = map[bool]string{true: fmt.Sprintf("u_%x", time.Now().UnixNano()&0xffffff), false: "10086"}[scene == sceneGroup]
	}
	name := firstNonEmpty(p.Name, uid)
	segs := normalizeClientSegs(p.Segments, p.Text)
	if len(segs) == 0 {
		writeJSON(w, 400, map[string]any{"error": "消息为空"})
		return
	}
	chain := toFrameworkChain(segs)
	msg := a.push(scene, gid, uid, "user", name, chain.ToText(), segs)
	post := message.PostGroupMessage
	if scene == scenePrivate {
		post = message.PostPrivateMessage
	}
	ev := a.event(scene, gid, uid, name, post, chain, map[string]any{"message_id": msg.ID})
	ev.MessageID = msg.ID
	a.mu.Lock()
	seq := a.seq
	a.mu.Unlock()
	a.EmitEvent(post, ev, a.ComputeCapabilities(ev))
	writeJSON(w, 200, map[string]any{"ok": true, "seq": seq, "id": msg.ID})
}

func (a *Adapter) handleRecall(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Scene     string `json:"scene"`
		GroupID   any    `json:"groupId"`
		UserID    any    `json:"userId"`
		Name      string `json:"name"`
		MessageID string `json:"messageId"`
	}
	if !decodeBody(w, r, &p) {
		return
	}
	scene := sceneOf(p.Scene)
	gid := firstNonEmpty(str(p.GroupID), "10001")
	uid := str(p.UserID)
	if uid == "" {
		uid = map[bool]string{true: "u_unknown", false: "10086"}[scene == sceneGroup]
	}
	id := strings.TrimSpace(p.MessageID)
	if id == "" {
		writeJSON(w, 400, map[string]any{"error": "缺少 messageId"})
		return
	}
	orig, ok := a.lookup(id)
	if !ok || orig.Recalled {
		writeJSON(w, 404, map[string]any{"error": "消息不存在或已被撤回"})
		return
	}
	a.markRecalled(id, firstNonEmpty(p.Name, uid))
	noticeType := map[bool]string{true: "group_recall", false: "friend_recall"}[scene == sceneGroup]
	sender := firstNonEmpty(orig.UserID, uid)
	ev := a.event(scene, gid, sender, sender, message.PostNotice, nil, map[string]any{
		"notice_type": noticeType, "user_id": sender, "operator_id": uid, "message_id": orig.ID, "platform": "sandbox",
	})
	a.EmitEvent(message.PostNotice, ev, a.ComputeCapabilities(ev))
	writeJSON(w, 200, map[string]any{"ok": true, "messageId": orig.ID, "noticeType": noticeType})
}

func (a *Adapter) handleButton(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Scene      string `json:"scene"`
		GroupID    any    `json:"groupId"`
		UserID     any    `json:"userId"`
		Name       string `json:"name"`
		Callback   string `json:"callback"`
		Mode       string `json:"mode"`
		ButtonID   string `json:"buttonId"`
		ButtonText string `json:"buttonText"`
		MessageID  string `json:"messageId"`
	}
	if !decodeBody(w, r, &p) {
		return
	}
	scene := sceneOf(p.Scene)
	gid := firstNonEmpty(str(p.GroupID), "10001")
	uid := str(p.UserID)
	if uid == "" {
		uid = map[bool]string{true: "u_unknown", false: "10086"}[scene == sceneGroup]
	}
	cb := clip(p.Callback, 400)
	if cb == "" {
		writeJSON(w, 400, map[string]any{"error": "按钮没有回调数据"})
		return
	}
	name := firstNonEmpty(p.Name, uid)
	// Compatibility mode: deliver the callback as an ordinary user message.
	if p.Mode == "message" {
		chain := message.Chain{message.Text(cb)}
		msg := a.push(scene, gid, uid, "user", name, cb, normalizeClientSegs([]any{map[string]any{"type": "text", "data": map[string]any{"text": cb}}}, cb))
		post := message.PostGroupMessage
		if scene == scenePrivate {
			post = message.PostPrivateMessage
		}
		ev := a.event(scene, gid, uid, name, post, chain, map[string]any{"message_id": msg.ID, "button_callback": cb})
		ev.MessageID = msg.ID
		a.EmitEvent(post, ev, a.ComputeCapabilities(ev))
		writeJSON(w, 200, map[string]any{"ok": true, "mode": "message", "id": msg.ID, "callback": cb})
		return
	}
	a.mu.Lock()
	a.seq++
	no := a.seq
	a.mu.Unlock()
	chat := 2
	if scene == sceneGroup {
		chat = 1
	}
	ev := a.event(scene, gid, uid, name, message.PostNotice, message.Chain{message.Text(cb)}, map[string]any{
		"notice_type": "interaction", "sub_type": "button",
		"interaction_id": fmt.Sprintf("sb_int_%d", no), "event_id": fmt.Sprintf("sb_evt_%d", no),
		"interaction_type": 11, "chat_type": chat, "platform": "sandbox",
		"resolved": map[string]any{
			"button_id": clip(p.ButtonID, 120), "button_data": cb, "button_text": clip(p.ButtonText, 120), "message_id": clip(p.MessageID, 64),
		},
	})
	a.EmitEvent(message.PostNotice, ev, a.ComputeCapabilities(ev))
	writeJSON(w, 200, map[string]any{"ok": true, "callback": cb})
}
