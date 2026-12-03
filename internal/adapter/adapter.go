package adapter

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/bus"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

// Adapter is the platform contract.
type Adapter interface {
	BotID() string
	Platform() string
	SelfID() string
	Connected() bool
	Stats() (received, sent int64)
	Connect(ctx context.Context) error
	Disconnect(ctx context.Context) error
	CallAPI(ctx context.Context, action string, params map[string]any) (any, error)
	ComputeCapabilities(ev *message.Event) capability.Set
	SendUnified(ctx context.Context, target message.SendTarget, chain message.Chain, opts message.SendOptions) (message.SendResult, error)
	SetEmitter(e Emitter)
	SetIgnoreSelf(v bool)
}

type Emitter interface {
	Emit(name string, ev *message.Event)
}

// Base provides shared emit/send plumbing.
type Base struct {
	mu         sync.Mutex
	botID      string
	platform   string
	selfID     string
	connected  bool
	ignoreSelf bool
	received   int64
	sent       int64
	emitter    Emitter
	apiQueue   chan apiJob
	apiOnce    sync.Once
}

type apiJob struct {
	ctx    context.Context
	action string
	params map[string]any
	resp   chan apiResp
}

type apiResp struct {
	v   any
	err error
}

func (b *Base) Init(botID, platform string) {
	b.botID = botID
	b.platform = platform
	b.ignoreSelf = true
}

func (b *Base) BotID() string    { return b.botID }
func (b *Base) Platform() string { return b.platform }
func (b *Base) SelfID() string   { return b.selfID }
func (b *Base) Connected() bool  { return b.connected }
func (b *Base) Stats() (int64, int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.received, b.sent
}
func (b *Base) SetSelfID(id string) {
	b.mu.Lock()
	b.selfID = id
	b.mu.Unlock()
}
func (b *Base) SetConnected(v bool) {
	b.mu.Lock()
	b.connected = v
	b.mu.Unlock()
}
func (b *Base) SetIgnoreSelf(v bool) { b.ignoreSelf = v }
func (b *Base) IgnoreSelf() bool     { return b.ignoreSelf }
func (b *Base) SetEmitter(e Emitter) { b.emitter = e }

func (b *Base) IncReceived() {
	b.mu.Lock()
	b.received++
	b.mu.Unlock()
}
func (b *Base) IncSent() {
	b.mu.Lock()
	b.sent++
	b.mu.Unlock()
}

// EnsureAPIWorker starts a serial API queue for this bot.
func (b *Base) EnsureAPIWorker(run func(ctx context.Context, action string, params map[string]any) (any, error)) {
	b.apiOnce.Do(func() {
		b.apiQueue = make(chan apiJob, 256)
		go func() {
			for job := range b.apiQueue {
				v, err := run(job.ctx, job.action, job.params)
				job.resp <- apiResp{v: v, err: err}
			}
		}()
	})
}

func (b *Base) EnqueueAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	if b.apiQueue == nil {
		return nil, ErrNotReady
	}
	resp := make(chan apiResp, 1)
	select {
	case b.apiQueue <- apiJob{ctx: ctx, action: action, params: params, resp: resp}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case r := <-resp:
		return r.v, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

var ErrNotReady = errString("adapter api worker not ready")

type errString string

func (e errString) Error() string { return string(e) }

func (b *Base) EmitEvent(name string, ev *message.Event, caps capability.Set) {
	if ev == nil {
		return
	}
	if b.ignoreSelf && ev.UserID != "" && ev.SelfID != "" && ev.UserID == ev.SelfID && name != message.PostMessageSent {
		return
	}
	b.IncReceived()
	if ev.BotID == "" {
		ev.BotID = b.botID
	}
	if ev.SelfID == "" {
		ev.SelfID = b.selfID
	}
	if ev.Platform == "" {
		ev.Platform = b.platform
	}
	if ev.Time.IsZero() {
		ev.Time = time.Now()
	}
	if ev.TraceID == "" {
		ev.TraceID = newTraceID()
	}
	if caps != nil {
		ev.Capabilities = caps
	} else if ev.Capabilities == nil {
		ev.Capabilities = capability.MediaBasic()
	}
	if ev.RawText == "" && len(ev.Message) > 0 {
		ev.RawText = ev.Message.ToText()
	}
	if b.emitter != nil {
		b.emitter.Emit(name, ev)
	}
}

func (b *Base) DefaultTransmit(ctx context.Context, call func(context.Context, string, map[string]any) (any, error), target message.SendTarget, segs message.Chain, opts message.SendOptions) (message.SendResult, error) {
	if target.Scene != "group" && target.Scene != "private" {
		return message.SendResult{}, errString("unsupported scene: " + target.Scene)
	}
	action := "send_private_msg"
	params := map[string]any{"user_id": target.ID, "message": segs}
	if target.Scene == "group" {
		action = "send_group_msg"
		params = map[string]any{"group_id": target.ID, "message": segs}
	}
	if opts.Passive != nil {
		if opts.Passive.MsgID != "" {
			params["msg_id"] = opts.Passive.MsgID
		}
		if opts.Passive.EventID != "" {
			params["event_id"] = opts.Passive.EventID
		}
	}
	raw, err := call(ctx, action, params)
	if err != nil {
		return message.SendResult{}, err
	}
	b.IncSent()
	mid := ""
	if m, ok := raw.(map[string]any); ok {
		if v, ok := m["message_id"]; ok {
			mid = toString(v)
		} else if v, ok := m["id"]; ok {
			mid = toString(v)
		}
	}
	res := message.SendResult{MessageID: mid, Platform: b.platform, Raw: raw}
	// publish message_sent
	ev := &message.Event{
		PostType:  message.PostMessageSent,
		BotID:     b.botID,
		SelfID:    b.selfID,
		Message:   segs,
		MessageID: mid,
		Platform:  b.platform,
		Time:      time.Now(),
		TraceID:   newTraceID(),
		Raw:       raw,
	}
	if target.Scene == "group" {
		ev.GroupID = target.ID
		ev.MessageType = "group"
	} else {
		ev.UserID = target.ID
		ev.MessageType = "private"
	}
	if b.emitter != nil {
		b.emitter.Emit(message.PostMessageSent, ev)
	}
	return res, nil
}

func toString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return trimFloat(t)
	case int64:
		return itoa(t)
	case int:
		return itoa(int64(t))
	default:
		return ""
	}
}

func trimFloat(f float64) string {
	return itoa(int64(f))
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var neg bool
	if n < 0 {
		neg = true
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func newTraceID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// BusEmitter adapts bus.Bus to Emitter.
type BusEmitter struct {
	Bus *bus.Bus
}

func (e BusEmitter) Emit(name string, ev *message.Event) {
	if e.Bus != nil {
		e.Bus.Emit(name, ev)
	}
}

// Factory creates an adapter from bot config extras.
type Factory func(botID string, extra map[string]any) (Adapter, error)

var registry = map[string]Factory{}

func Register(typeName string, f Factory) {
	registry[typeName] = f
}

func Create(typeName, botID string, extra map[string]any) (Adapter, error) {
	f, ok := registry[typeName]
	if !ok {
		return nil, errString("unknown adapter type: " + typeName)
	}
	return f(botID, extra)
}

func Types() []string {
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	return out
}
