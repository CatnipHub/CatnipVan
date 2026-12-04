package txtlex

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/config"
	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/Van-Zone/CatnipVan/internal/rpc"
	"github.com/Van-Zone/CatnipVan/internal/runtime"
	"github.com/fsnotify/fsnotify"
)

// Plugin runs .txt lexicons.
type Plugin struct {
	cfg   config.TxtLexConfig
	rt    *runtime.Runtime
	mu    sync.RWMutex
	lex   map[string]*Lexicon
	store map[string]*LexiconStore
	watch *fsnotify.Watcher
	stop  context.CancelFunc
	last  *message.Event
	tick  string
	group map[string]struct{}
	mem   map[string]memCache
}

type memCache struct {
	at   time.Time
	list []MemberInfo
}

// New creates the txtlex plugin.
func New(cfg config.TxtLexConfig) runtime.Plugin {
	return &Plugin{cfg: cfg, lex: make(map[string]*Lexicon), store: make(map[string]*LexiconStore), group: make(map[string]struct{}), mem: make(map[string]memCache)}
}

func (p *Plugin) Name() string { return "txtlex" }

func (p *Plugin) Start(ctx context.Context, r *runtime.Runtime) error {
	p.rt = r
	if err := p.reloadAll(); err != nil {
		return err
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	p.watch = w
	_ = os.MkdirAll(p.cfg.LexDir, 0o755)
	_ = w.Add(p.cfg.LexDir)
	runCtx, cancel := context.WithCancel(ctx)
	p.stop = cancel

	go p.watchLoop(runCtx)
	go p.tickLoop(runCtx)

	p.rt.Bus.On(message.PostGroupMessage, p.onMessage)
	p.rt.Bus.On(message.PostPrivateMessage, p.onMessage)
	p.rt.Bus.On(message.PostNotice, p.onNotice)

	p.registerRPC()
	p.registerWorkshop()
	r.Log.Info("txtlex ready", map[string]any{"lexDir": p.cfg.LexDir, "count": len(p.lex)})
	return nil
}

func (p *Plugin) Stop(ctx context.Context) error {
	if p.stop != nil {
		p.stop()
	}
	if p.watch != nil {
		_ = p.watch.Close()
	}
	return nil
}

func (p *Plugin) registerRPC() {
	rpc.Register("txtlex.list", func(ctx context.Context, _ *rpc.Server, _ map[string]any) (any, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()
		out := make([]map[string]any, 0, len(p.lex))
		for name, lx := range p.lex {
			out = append(out, map[string]any{
				"name": name, "file": lx.File, "sections": len(lx.Sections), "lines": lx.LineCount,
				"warnings": len(lx.Warnings),
			})
		}
		return out, nil
	})
	rpc.Register("txtlex.reload", func(ctx context.Context, _ *rpc.Server, _ map[string]any) (any, error) {
		return true, p.reloadAll()
	})
	rpc.Register("txtlex.get", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		name, _ := params["name"].(string)
		if !safeLexName(name) {
			return nil, fmt.Errorf("词库名称不合法")
		}
		p.mu.RLock()
		lx, ok := p.lex[name]
		p.mu.RUnlock()
		if !ok {
			return nil, fmt.Errorf("lexicon not found: %s", name)
		}
		raw, err := os.ReadFile(lx.File)
		if err != nil {
			return nil, err
		}
		return map[string]any{"name": name, "text": string(raw)}, nil
	})
	rpc.Register("txtlex.save", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		name, _ := params["name"].(string)
		text, _ := params["text"].(string)
		if !safeLexName(name) {
			return nil, fmt.Errorf("词库名称不合法")
		}
		if err := os.MkdirAll(p.cfg.LexDir, 0o755); err != nil {
			return nil, err
		}
		path := filepath.Join(p.cfg.LexDir, name+".txt")
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return nil, err
		}
		return true, p.reloadAll()
	})
}

func (p *Plugin) lexRoot(name string) string {
	return filepath.Join(p.cfg.DataDir, name)
}

func (p *Plugin) storeOf(name string) (*LexiconStore, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s, ok := p.store[name]; ok {
		return s, nil
	}
	s, err := NewLexiconStore(p.lexRoot(name))
	if err != nil {
		return nil, err
	}
	p.store[name] = s
	return s, nil
}

func (p *Plugin) reloadAll() error {
	if err := os.MkdirAll(p.cfg.LexDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(p.cfg.DataDir, 0o755); err != nil {
		return err
	}
	ents, err := os.ReadDir(p.cfg.LexDir)
	if err != nil {
		return err
	}
	next := make(map[string]*Lexicon)
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".txt") {
			continue
		}
		full := filepath.Join(p.cfg.LexDir, e.Name())
		lx, err := LoadLexiconFile(full)
		if err != nil {
			if p.rt != nil {
				p.rt.Log.Error("txtlex load failed", map[string]any{"file": full, "err": err.Error()})
			}
			continue
		}
		next[lx.Name] = lx
		_ = os.MkdirAll(filepath.Join(p.lexRoot(lx.Name), "_config"), 0o755)
		_ = os.MkdirAll(filepath.Join(p.lexRoot(lx.Name), "_state"), 0o755)
	}
	p.mu.Lock()
	p.lex = next
	p.mu.Unlock()
	return nil
}

func (p *Plugin) watchLoop(ctx context.Context) {
	if p.watch == nil {
		return
	}
	var debounce *time.Timer
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-p.watch.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) != 0 {
				if debounce != nil {
					debounce.Stop()
				}
				debounce = time.AfterFunc(400*time.Millisecond, func() {
					_ = p.reloadAll()
				})
			}
		case _, ok := <-p.watch.Errors:
			if !ok {
				return
			}
		}
	}
}

func (p *Plugin) tickLoop(ctx context.Context) {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			key := fmt.Sprintf("%d:%d", now.Hour(), now.Minute())
			if key == p.tick || !p.rt.PluginEnabled("txtlex") {
				continue
			}
			p.tick = key
			p.mu.RLock()
			last := p.last
			lexicons := make([]*Lexicon, 0, len(p.lex))
			for _, lx := range p.lex {
				if _, ok := lx.Events["系统消息|定时任务"]; ok {
					lexicons = append(lexicons, lx)
				}
			}
			p.mu.RUnlock()
			if last == nil || len(lexicons) == 0 {
				continue
			}
			info := describeEvent(last)
			for _, lx := range lexicons {
				env := p.makeEnv(context.Background(), last, lx, info)
				_, _ = HandleEventSection(context.Background(), lx, env, "系统消息", "定时任务")
			}
		}
	}
}

func (p *Plugin) onMessage(ev *message.Event) {
	if ev == nil || ev.PostType == message.PostMessageSent || !p.rt.PluginEnabled("txtlex") {
		return
	}
	p.mu.Lock()
	p.last = ev
	p.mu.Unlock()
	p.mu.RLock()
	list := make([]*Lexicon, 0, len(p.lex))
	for _, lx := range p.lex {
		list = append(list, lx)
	}
	p.mu.RUnlock()
	if len(list) == 0 {
		return
	}
	info := describeEvent(ev)
	if ev.GroupID != "" {
		p.noteGroup(ev.GroupID)
	}
	if ev.PostType == message.PostGroupMessage {
		for _, lx := range list {
			if info.HasImage {
				_, _ = HandleEventSection(context.Background(), lx, p.makeEnv(context.Background(), ev, lx, info), "群聊消息", "图片")
			}
			if info.HasFile {
				_, _ = HandleEventSection(context.Background(), lx, p.makeEnv(context.Background(), ev, lx, info), "群聊消息", "新文件")
			}
		}
	}
	for _, lx := range list {
		env := p.makeEnv(context.Background(), ev, lx, info)
		_, _ = HandleMessage(context.Background(), lx, env)
	}
}

func (p *Plugin) onNotice(ev *message.Event) {
	if ev == nil || !p.rt.PluginEnabled("txtlex") {
		return
	}
	typ, subj := noticeSubject(ev)
	if typ == "" {
		return
	}
	p.mu.RLock()
	list := make([]*Lexicon, 0, len(p.lex))
	for _, lx := range p.lex {
		list = append(list, lx)
	}
	p.mu.RUnlock()
	info := describeEvent(ev)
	for _, lx := range list {
		env := p.makeEnv(context.Background(), ev, lx, info)
		_, _ = HandleEventSection(context.Background(), lx, env, typ, subj)
	}
}

func (p *Plugin) noteGroup(gid string) {
	if gid == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.group[gid]; ok {
		return
	}
	p.group[gid] = struct{}{}
}

type eventInfo struct {
	RawText   string
	AtUin     string
	AtName    string
	AtUins    []string
	AtNames   []string
	Nickname  string
	HasImage  bool
	HasFile   bool
	MsgID     string
	GroupName string
	Inviter   string
}

func describeEvent(ev *message.Event) eventInfo {
	var info eventInfo
	for _, seg := range ev.Message {
		switch seg.Type {
		case "text":
			if t, ok := seg.Data["text"].(string); ok {
				info.RawText += t
			}
		case "at":
			id := strSeg(seg, "qq", "id", "user_id")
			name := strSeg(seg, "name")
			if name == "" {
				name = id
			}
			if id != "" && id != "all" {
				info.AtUins = append(info.AtUins, id)
				info.AtNames = append(info.AtNames, name)
				info.RawText += "@" + name
			}
		case "image":
			info.HasImage = true
		case "file":
			info.HasFile = true
		}
	}
	if info.AtUin == "" && len(info.AtUins) > 0 {
		info.AtUin = info.AtUins[0]
		info.AtName = info.AtNames[0]
	}
	info.Nickname = ev.UserID
	if raw, ok := ev.Raw.(map[string]any); ok {
		if sender, ok := raw["sender"].(map[string]any); ok {
			info.Nickname = firstStr(sender, "card", "nickname", "name", ev.UserID)
		}
		info.MsgID = firstStr(raw, "message_id", "msg_id", "flag")
		info.GroupName = firstStr(raw, "group_name")
		info.Inviter = firstStr(raw, "operator_id", "user_id")
	}
	if info.RawText == "" {
		info.RawText = ev.RawText
	}
	return info
}

func strSeg(seg message.Segment, keys ...string) string {
	for _, k := range keys {
		if v, ok := seg.Data[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func firstStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			return fmt.Sprint(v)
		}
	}
	return ""
}

func noticeSubject(ev *message.Event) (string, string) {
	raw, ok := ev.Raw.(map[string]any)
	if !ok {
		return "", ""
	}
	nt := firstStr(raw, "notice_type", "noticeType")
	sub := firstStr(raw, "sub_type", "subType")
	switch nt {
	case "poke":
		return "群聊消息", "戳一戳"
	case "like":
		return "系统消息", "收到点赞"
	case "group_admin":
		if regexpMatchSub(sub, `de|unset|取消|撤`) {
			return "群聊消息", "群管删除"
		}
		return "群聊消息", "群管添加"
	case "group_increase":
		if sub == "invite" {
			return "群聊消息", "被动进群"
		}
		return "群聊消息", "主动进群"
	case "group_decrease":
		if regexpMatchSub(sub, `kick|leave_self`) {
			return "群聊消息", "被动退群"
		}
		return "群聊消息", "主动退群"
	case "group_upload":
		return "群聊消息", "新文件"
	}
	return "", ""
}

func regexpMatchSub(s, pattern string) bool {
	return regexp.MustCompile(pattern).MatchString(s)
}

func (p *Plugin) mastersOf(name string) []string {
	file := filepath.Join(p.lexRoot(name), "_config", "masters.txt")
	data, err := os.ReadFile(file)
	if err != nil {
		_ = os.MkdirAll(filepath.Dir(file), 0o755)
		_ = os.WriteFile(file, []byte("# 每行一个 QQ\n"), 0o644)
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "#") {
			out = append(out, t)
		}
	}
	return out
}

func (p *Plugin) makeEnv(ctx context.Context, ev *message.Event, lx *Lexicon, info eventInfo) VMEnv {
	store, _ := p.storeOf(lx.Name)
	builtins := map[string]string{
		"QQ": ev.UserID, "昵称": info.Nickname, "群号": ev.GroupID, "群名": info.GroupName,
		"Account": ev.SelfID, "Robot": ev.SelfID, "MsgId": info.MsgID,
		"消息来源":  mapPostType(ev.PostType),
		"AtUin": info.AtUin, "AtName": info.AtName, "OpName": info.Inviter,
		"引擎目录": p.lexRoot(lx.Name), "上线模式": "Go",
	}
	for i, q := range info.AtUins {
		builtins[fmt.Sprintf("AtUin%d", i)] = q
		if i < len(info.AtNames) {
			builtins[fmt.Sprintf("AtName%d", i)] = info.AtNames[i]
		}
	}
	io := &pluginIO{p: p, ev: ev}
	return VMEnv{
		Lex: lx, Store: store, IO: io, Builtins: builtins, Masters: p.mastersOf(lx.Name),
		Caps: ev.Capabilities, Text: info.RawText, Segments: ev.Message, Args: []string{info.RawText},
	}
}

func mapPostType(t string) string {
	if t == message.PostPrivateMessage {
		return "私聊消息"
	}
	return "群聊消息"
}

type pluginIO struct {
	p  *Plugin
	ev *message.Event
}

func (io *pluginIO) Send(ctx context.Context, chain message.Chain) error {
	if io.p.rt == nil || io.ev == nil {
		return nil
	}
	chain = message.ApplyFallback(chain, io.ev.Capabilities)
	_, err := io.p.rt.Reply(ctx, io.ev, chain)
	return err
}

func (io *pluginIO) SendTo(ctx context.Context, scene, target string, chain message.Chain) error {
	ad, ok := io.p.rt.GetBot(io.ev.BotID)
	if !ok {
		return fmt.Errorf("bot not found")
	}
	st := message.SendTarget{Scene: scene, ID: target}
	chain = message.ApplyFallback(chain, io.ev.Capabilities)
	_, err := ad.SendUnified(ctx, st, chain, message.SendOptions{Capabilities: io.ev.Capabilities})
	return err
}

func (io *pluginIO) API(ctx context.Context, action string, params map[string]any) (any, error) {
	ad, ok := io.p.rt.GetBot(io.ev.BotID)
	if !ok {
		return nil, fmt.Errorf("bot not found")
	}
	return ad.CallAPI(ctx, action, params)
}

func (io *pluginIO) Reload(ctx context.Context) error {
	return io.p.reloadAll()
}

func (io *pluginIO) Groups() []string {
	io.p.mu.RLock()
	defer io.p.mu.RUnlock()
	out := make([]string, 0, len(io.p.group))
	for g := range io.p.group {
		out = append(out, g)
	}
	return out
}

func (io *pluginIO) Members(ctx context.Context, groupID string) ([]MemberInfo, error) {
	io.p.mu.RLock()
	c, ok := io.p.mem[groupID]
	io.p.mu.RUnlock()
	if ok && time.Since(c.at) < 60*time.Second {
		return c.list, nil
	}
	ad, ok := io.p.rt.GetBot(io.ev.BotID)
	if !ok {
		return nil, nil
	}
	raw, err := ad.CallAPI(ctx, "get_group_member_list", map[string]any{"group_id": groupID})
	if err != nil {
		return nil, err
	}
	list := parseMembers(raw)
	io.p.mu.Lock()
	io.p.mem[groupID] = memCache{at: time.Now(), list: list}
	io.p.mu.Unlock()
	return list, nil
}

func parseMembers(raw any) []MemberInfo {
	var arr []any
	switch t := raw.(type) {
	case []any:
		arr = t
	case map[string]any:
		if d, ok := t["data"].([]any); ok {
			arr = d
		}
	}
	out := make([]MemberInfo, 0, len(arr))
	for _, it := range arr {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		out = append(out, MemberInfo{
			Uin:  firstStr(m, "user_id", "uin", "id"),
			Nick: firstStr(m, "card", "nickname", "name"),
			Role: firstStr(m, "role", "member"),
		})
	}
	return out
}
