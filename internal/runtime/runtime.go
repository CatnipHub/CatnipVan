package runtime

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/bus"
	"github.com/Van-Zone/CatnipVan/internal/config"
	"github.com/Van-Zone/CatnipVan/internal/logx"
	"github.com/Van-Zone/CatnipVan/internal/message"

	// register built-in adapters
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/bilibili_live"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/discord"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/kook"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/kuaishou_live"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/milky"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/minecraft"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/onebot11"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/qq"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/sandbox"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/satori"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/telegram"
	_ "github.com/Van-Zone/CatnipVan/internal/adapter/wechat"
)

// Plugin is a built-in capability module (keyword, txtlex, host bridge).
type Plugin interface {
	Name() string
	Start(ctx context.Context, r *Runtime) error
	Stop(ctx context.Context) error
}

// Toggler is implemented by plugins that need an action when enabled or
// disabled at runtime (everything else is gated through PluginEnabled).
type Toggler interface {
	SetEnabled(ctx context.Context, on bool) error
}

type Runtime struct {
	Cfg      *config.Config
	CfgPath  string
	Bus      *bus.Bus
	Log      *logx.Logger
	Messages *MessageLog

	mu        sync.RWMutex
	cfgMu     sync.Mutex
	bots      map[string]adapter.Adapter
	botErr    map[string]string
	plugins   []Plugin
	pluginErr map[string]string
	ctx       context.Context
	cancel    context.CancelFunc
	started   time.Time
	sampler   sysSampler
}

func New(cfg *config.Config, log *logx.Logger) *Runtime {
	r := &Runtime{
		Cfg:       cfg,
		Bus:       bus.New(),
		Log:       log,
		Messages:  newMessageLog(),
		bots:      make(map[string]adapter.Adapter),
		botErr:    make(map[string]string),
		pluginErr: make(map[string]string),
		started:   time.Now(),
	}
	r.Bus.On("*", r.Messages.record)
	return r
}

func (r *Runtime) RegisterPlugin(p Plugin) {
	r.plugins = append(r.plugins, p)
}

func (r *Runtime) Start(ctx context.Context) error {
	ctx, r.cancel = context.WithCancel(ctx)
	r.ctx = ctx
	r.sampler.start()

	for _, bc := range r.Cfg.Bots {
		if !bc.Enable {
			continue
		}
		if err := r.startBot(bc); err != nil {
			r.Log.Error("bot start failed", map[string]any{"botId": bc.BotID, "type": bc.Type, "err": err.Error()})
		}
	}

	for _, p := range r.plugins {
		if err := p.Start(ctx, r); err != nil {
			r.mu.Lock()
			r.pluginErr[p.Name()] = err.Error()
			r.mu.Unlock()
			r.Log.Error("plugin start failed", map[string]any{"plugin": p.Name(), "err": err.Error()})
			continue
		}
		r.Log.Info("plugin started", map[string]any{"plugin": p.Name()})
	}
	return nil
}

func (r *Runtime) Stop(ctx context.Context) {
	r.sampler.stop()
	if r.cancel != nil {
		r.cancel()
	}
	for _, p := range r.plugins {
		_ = p.Stop(ctx)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, ad := range r.bots {
		_ = ad.Disconnect(ctx)
		delete(r.bots, id)
	}
}

// ---- bots ------------------------------------------------------------------

func (r *Runtime) startBot(bc config.BotConfig) error {
	emitter := adapter.BusEmitter{Bus: r.Bus}
	ad, err := adapter.Create(bc.Type, bc.BotID, bc.Extra)
	if err != nil {
		r.setBotErr(bc.BotID, err.Error())
		return err
	}
	ad.SetEmitter(emitter)
	ad.SetIgnoreSelf(bc.IgnoreSelf)
	if err := ad.Connect(r.ctx); err != nil {
		r.setBotErr(bc.BotID, err.Error())
		return err
	}
	r.mu.Lock()
	r.bots[bc.BotID] = ad
	delete(r.botErr, bc.BotID)
	r.mu.Unlock()
	r.Log.Info("bot connected", map[string]any{"botId": bc.BotID, "type": bc.Type, "platform": ad.Platform()})
	return nil
}

func (r *Runtime) stopBot(botID string) {
	r.mu.Lock()
	ad, ok := r.bots[botID]
	delete(r.bots, botID)
	r.mu.Unlock()
	if ok {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = ad.Disconnect(ctx)
		r.Log.Info("bot stopped", map[string]any{"botId": botID})
	}
}

func (r *Runtime) setBotErr(id, msg string) {
	r.mu.Lock()
	r.botErr[id] = msg
	r.mu.Unlock()
}

func (r *Runtime) findBotCfg(botID string) (int, bool) {
	for i, b := range r.Cfg.Bots {
		if b.BotID == botID {
			return i, true
		}
	}
	return -1, false
}

func (r *Runtime) saveLocked() error {
	if r.CfgPath == "" {
		return nil
	}
	return r.Cfg.Save(r.CfgPath)
}

// BotConfigMap returns the editable flat config of a bot (botId/type/enable/ignoreSelf + extras).
func (r *Runtime) BotConfigMap(botID string) (map[string]any, bool) {
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	i, ok := r.findBotCfg(botID)
	if !ok {
		return nil, false
	}
	return botToMap(r.Cfg.Bots[i]), true
}

func botToMap(b config.BotConfig) map[string]any {
	m := map[string]any{}
	for k, v := range b.Extra {
		m[k] = v
	}
	m["botId"], m["type"], m["enable"], m["ignoreSelf"] = b.BotID, b.Type, b.Enable, b.IgnoreSelf
	return m
}

func mapToBot(m map[string]any) (config.BotConfig, error) {
	id, _ := m["botId"].(string)
	typ, _ := m["type"].(string)
	if id == "" || typ == "" {
		return config.BotConfig{}, fmt.Errorf("配置必须包含 botId 和 type")
	}
	bc := config.BotConfig{BotID: id, Type: typ, Enable: true, IgnoreSelf: true, Extra: map[string]any{}}
	if v, ok := m["enable"].(bool); ok {
		bc.Enable = v
	}
	if v, ok := m["ignoreSelf"].(bool); ok {
		bc.IgnoreSelf = v
	}
	for k, v := range m {
		switch k {
		case "botId", "type", "enable", "ignoreSelf":
		default:
			bc.Extra[k] = v
		}
	}
	return bc, nil
}

// AddBot persists a new bot and starts it when enabled.
func (r *Runtime) AddBot(cfg map[string]any) error {
	bc, err := mapToBot(cfg)
	if err != nil {
		return err
	}
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	if _, dup := r.findBotCfg(bc.BotID); dup {
		return fmt.Errorf("机器人 %s 已存在", bc.BotID)
	}
	r.Cfg.Bots = append(r.Cfg.Bots, bc)
	if err := r.saveLocked(); err != nil {
		r.Cfg.Bots = r.Cfg.Bots[:len(r.Cfg.Bots)-1]
		return err
	}
	if bc.Enable {
		if err := r.startBot(bc); err != nil {
			return fmt.Errorf("已保存，但启动失败：%w", err)
		}
	}
	return nil
}

// UpdateBot replaces a bot's config (botId cannot change) and restarts it.
func (r *Runtime) UpdateBot(botID string, cfg map[string]any) error {
	cfg["botId"] = botID
	bc, err := mapToBot(cfg)
	if err != nil {
		return err
	}
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	i, ok := r.findBotCfg(botID)
	if !ok {
		return fmt.Errorf("机器人未找到")
	}
	old := r.Cfg.Bots[i]
	r.Cfg.Bots[i] = bc
	if err := r.saveLocked(); err != nil {
		r.Cfg.Bots[i] = old
		return err
	}
	r.stopBot(botID)
	if bc.Enable {
		if err := r.startBot(bc); err != nil {
			return fmt.Errorf("已保存，但重启失败：%w", err)
		}
	}
	return nil
}

// RemoveBot stops and deletes a bot.
func (r *Runtime) RemoveBot(botID string) error {
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	i, ok := r.findBotCfg(botID)
	if !ok {
		return fmt.Errorf("机器人未找到")
	}
	r.stopBot(botID)
	r.Cfg.Bots = append(r.Cfg.Bots[:i], r.Cfg.Bots[i+1:]...)
	r.mu.Lock()
	delete(r.botErr, botID)
	r.mu.Unlock()
	return r.saveLocked()
}

// EnableBot starts or stops a bot and persists the flag.
func (r *Runtime) EnableBot(botID string, on bool) error {
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	i, ok := r.findBotCfg(botID)
	if !ok {
		return fmt.Errorf("机器人未找到")
	}
	r.Cfg.Bots[i].Enable = on
	if err := r.saveLocked(); err != nil {
		return err
	}
	if !on {
		r.stopBot(botID)
		return nil
	}
	if _, running := r.GetBot(botID); running {
		return nil
	}
	return r.startBot(r.Cfg.Bots[i])
}

func (r *Runtime) GetBot(id string) (adapter.Adapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.bots[id]
	return a, ok
}

// ListBots lists every configured bot, running or not.
func (r *Runtime) ListBots() []map[string]any {
	r.cfgMu.Lock()
	cfgs := append([]config.BotConfig{}, r.Cfg.Bots...)
	r.cfgMu.Unlock()
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]map[string]any, 0, len(cfgs))
	for _, bc := range cfgs {
		item := map[string]any{
			"botId":     bc.BotID,
			"type":      bc.Type,
			"enabled":   bc.Enable,
			"connected": false,
			"platform":  bc.Type,
			"selfId":    "",
			"received":  int64(0),
			"sent":      int64(0),
			"stats":     map[string]any{"received": int64(0), "sent": int64(0)},
		}
		if p, ok := bc.Extra["port"].(float64); ok {
			item["port"] = int(p)
		}
		if a, ok := r.bots[bc.BotID]; ok {
			recv, sent := a.Stats()
			item["connected"] = a.Connected()
			item["platform"] = a.Platform()
			item["selfId"] = a.SelfID()
			item["received"], item["sent"] = recv, sent
			item["stats"] = map[string]any{"received": recv, "sent": sent}
		}
		if e := r.botErr[bc.BotID]; e != "" {
			item["error"] = e
		}
		out = append(out, item)
	}
	return out
}

func (r *Runtime) Reply(ctx context.Context, ev *message.Event, chain message.Chain) (message.SendResult, error) {
	ad, ok := r.GetBot(ev.BotID)
	if !ok {
		return message.SendResult{}, fmt.Errorf("bot not found: %s", ev.BotID)
	}
	target := message.SendTarget{Scene: "private", ID: ev.UserID}
	if ev.GroupID != "" {
		target = message.SendTarget{Scene: "group", ID: ev.GroupID}
	}
	return ad.SendUnified(ctx, target, chain, message.SendOptions{Capabilities: ev.Capabilities})
}

func (r *Runtime) AdapterTypes() []string {
	t := adapter.Types()
	sort.Strings(t)
	return t
}

// ---- plugins ---------------------------------------------------------------

// PluginEnabled reports the persisted enable flag of a built-in plugin.
func (r *Runtime) PluginEnabled(name string) bool {
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	switch name {
	case "keyword":
		return r.Cfg.Keyword.Enable
	case "txtlex":
		return r.Cfg.TxtLex.Enable
	case "hostbridge":
		return r.Cfg.Host.Enable
	}
	return false
}

// SetPluginEnabled flips and persists a plugin's flag, notifying Togglers.
func (r *Runtime) SetPluginEnabled(ctx context.Context, name string, on bool) error {
	var target Plugin
	for _, p := range r.plugins {
		if p.Name() == name {
			target = p
		}
	}
	if target == nil {
		return fmt.Errorf("插件未找到: %s", name)
	}
	r.cfgMu.Lock()
	switch name {
	case "keyword":
		r.Cfg.Keyword.Enable = on
	case "txtlex":
		r.Cfg.TxtLex.Enable = on
	case "hostbridge":
		r.Cfg.Host.Enable = on
	}
	err := r.saveLocked()
	r.cfgMu.Unlock()
	if err != nil {
		return err
	}
	if t, ok := target.(Toggler); ok {
		if err := t.SetEnabled(ctx, on); err != nil {
			r.mu.Lock()
			r.pluginErr[name] = err.Error()
			r.mu.Unlock()
			return err
		}
	}
	r.mu.Lock()
	delete(r.pluginErr, name)
	r.mu.Unlock()
	return nil
}

var pluginMeta = map[string][2]string{
	"keyword":    {"关键词词库", "按机器人账号管理的关键词/标签/定时任务回复"},
	"txtlex":     {"文本词库", "txt-lexicon 文本词库脚本引擎"},
	"hostbridge": {"原生插件宿主", "加载 MC / XLZ 原生 DLL 插件（catnipvan-host）"},
}

// ListPlugins returns the built-in plugins and their state.
func (r *Runtime) ListPlugins() []map[string]any {
	r.mu.RLock()
	errs := map[string]string{}
	for k, v := range r.pluginErr {
		errs[k] = v
	}
	r.mu.RUnlock()
	out := make([]map[string]any, 0, len(r.plugins))
	for _, p := range r.plugins {
		meta := pluginMeta[p.Name()]
		item := map[string]any{
			"name": p.Name(), "title": meta[0], "description": meta[1],
			"source": "builtin", "loaded": errs[p.Name()] == "", "enabled": r.PluginEnabled(p.Name()),
		}
		if e := errs[p.Name()]; e != "" {
			item["error"] = e
		}
		out = append(out, item)
	}
	return out
}

// Warnings returns human-readable health warnings for the overview page.
func (r *Runtime) Warnings() []string {
	w := []string{}
	bots := r.ListBots()
	enabled, online := 0, 0
	for _, b := range bots {
		if b["enabled"] == true {
			enabled++
			if b["connected"] == true {
				online++
			} else if e, _ := b["error"].(string); e != "" {
				w = append(w, fmt.Sprintf("机器人 %v 连接失败：%s", b["botId"], e))
			} else {
				w = append(w, fmt.Sprintf("机器人 %v 当前离线", b["botId"]))
			}
		}
	}
	if len(bots) == 0 {
		w = append(w, "还没有配置机器人，请到「机器人」页添加")
	} else if enabled == 0 {
		w = append(w, "所有机器人都已停用")
	}
	r.mu.RLock()
	for name, e := range r.pluginErr {
		w = append(w, fmt.Sprintf("插件 %s 加载失败：%s", name, e))
	}
	r.mu.RUnlock()
	if n := r.Bus.ErrorCount(); n > 0 {
		w = append(w, fmt.Sprintf("事件处理器累计异常 %d 次，最近一次：%s", n, r.Bus.LastError()))
	}
	return w
}

// SaveConfig persists the in-memory config (used by market/AI settings).
func (r *Runtime) SaveConfig() error {
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	return r.saveLocked()
}

// WithConfig runs fn under the config lock then saves.
func (r *Runtime) WithConfig(fn func(c *config.Config) error) error {
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	if err := fn(r.Cfg); err != nil {
		return err
	}
	return r.saveLocked()
}

// Snapshot returns a shallow copy of the live config (bots slice copied).
func (r *Runtime) Snapshot() config.Config {
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	cp := *r.Cfg
	cp.Bots = append([]config.BotConfig(nil), r.Cfg.Bots...)
	return cp
}
