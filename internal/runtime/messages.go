package runtime

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

const (
	maxMessages   = 500
	segFieldLimit = 400
	rawLimit      = 4000
	maxSegments   = 40
)

// MsgEntry is one row of the live message stream (inbound, outbound, notice).
type MsgEntry struct {
	ID        int64             `json:"id"`
	Time      int64             `json:"time"`
	BotID     string            `json:"botId"`
	Type      string            `json:"type"`      // group_message | private_message | notice | message_sent | ...
	Direction string            `json:"direction"` // in | out
	UserID    string            `json:"userId"`
	GroupID   string            `json:"groupId,omitempty"`
	Scene     string            `json:"scene,omitempty"`
	Content   string            `json:"content"`
	Segments  []message.Segment `json:"segments"`
	Raw       any               `json:"raw,omitempty"`
}

// HourStat aggregates traffic per local hour.
type HourStat struct {
	Hour     string `json:"hour"`
	Received int    `json:"received"`
	Sent     int    `json:"sent"`
}

// MessageLog keeps the recent message ring and hourly counters.
type MessageLog struct {
	mu      sync.RWMutex
	seq     int64
	ring    []MsgEntry
	hours   map[string]*HourStat
	onEntry []func(MsgEntry)
}

func newMessageLog() *MessageLog {
	return &MessageLog{hours: map[string]*HourStat{}}
}

// OnEntry registers a callback invoked (outside locks) for every new entry.
func (m *MessageLog) OnEntry(fn func(MsgEntry)) {
	m.mu.Lock()
	m.onEntry = append(m.onEntry, fn)
	m.mu.Unlock()
}

// Recent returns up to n newest entries, oldest first.
func (m *MessageLog) Recent(n int) []MsgEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if n <= 0 || n > len(m.ring) {
		n = len(m.ring)
	}
	out := make([]MsgEntry, n)
	copy(out, m.ring[len(m.ring)-n:])
	return out
}

// Hourly returns hourly stats sorted ascending.
func (m *MessageLog) Hourly() []HourStat {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]HourStat, 0, len(m.hours))
	for _, h := range m.hours {
		out = append(out, *h)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hour < out[j].Hour })
	return out
}

func hourKey(t time.Time) string {
	return t.Format("2006-01-02 15:00")
}

// record converts a bus event to an entry, updates counters and notifies.
func (m *MessageLog) record(ev *message.Event) {
	if ev == nil {
		return
	}
	// Heartbeat-style meta events are noise in a message stream.
	if ev.PostType == message.PostMeta {
		return
	}
	out := ev.PostType == message.PostMessageSent
	t := ev.Time
	if t.IsZero() {
		t = time.Now()
	}
	typ := ev.PostType
	if typ == "" {
		typ = "event"
	}
	scene := ev.MessageType
	if scene == "" {
		if ev.GroupID != "" {
			scene = "group"
		} else if ev.UserID != "" {
			scene = "private"
		}
	}
	m.mu.Lock()
	m.seq++
	e := MsgEntry{
		ID: m.seq, Time: t.Unix(), BotID: ev.BotID, Type: typ, Direction: "in",
		UserID: ev.UserID, GroupID: ev.GroupID, Scene: scene,
		Content: eventSummary(ev), Segments: clipSegments(ev.Message), Raw: clipRaw(ev.Raw),
	}
	if out {
		e.Direction = "out"
	}
	m.ring = append(m.ring, e)
	if len(m.ring) > maxMessages {
		m.ring = m.ring[len(m.ring)-maxMessages:]
	}
	if out || ev.PostType == message.PostGroupMessage || ev.PostType == message.PostPrivateMessage {
		k := hourKey(t)
		h := m.hours[k]
		if h == nil {
			h = &HourStat{Hour: k}
			m.hours[k] = h
		}
		if out {
			h.Sent++
		} else {
			h.Received++
		}
		// keep at most 7 days of buckets
		if len(m.hours) > 24*7+4 {
			keys := make([]string, 0, len(m.hours))
			for kk := range m.hours {
				keys = append(keys, kk)
			}
			sort.Strings(keys)
			for _, kk := range keys[:len(keys)-24*7] {
				delete(m.hours, kk)
			}
		}
	}
	subs := append([]func(MsgEntry){}, m.onEntry...)
	m.mu.Unlock()
	for _, fn := range subs {
		fn(e)
	}
}

// eventSummary renders a one-line, human-readable summary of an event.
func eventSummary(ev *message.Event) string {
	var parts []string
	for _, s := range ev.Message {
		switch s.Type {
		case "text":
			parts = append(parts, fmt.Sprint(s.Data["text"]))
		case "image":
			parts = append(parts, "[image]")
		case "voice", "audio", "record":
			parts = append(parts, "[voice]")
		case "video":
			parts = append(parts, "[video]")
		case "file":
			parts = append(parts, fmt.Sprintf("[file:%v]", orEmpty(s.Data["name"])))
		case "emoji", "face":
			parts = append(parts, fmt.Sprintf("[face:%v]", firstNonNil(s.Data["id"], s.Data["text"])))
		case "at":
			parts = append(parts, fmt.Sprintf("@%v", firstNonNil(s.Data["qq"], s.Data["id"], s.Data["name"])))
		case "reply":
			parts = append(parts, "[reply]")
		case "forward", "node":
			parts = append(parts, "[forward]")
		case "button":
			parts = append(parts, fmt.Sprintf("[button:%v]", firstNonNil(s.Data["text"], s.Data["label"])))
		default:
			parts = append(parts, "["+s.Type+"]")
		}
	}
	if text := strings.Join(parts, ""); text != "" {
		return text
	}
	if ev.RawText != "" {
		return ev.RawText
	}
	if ev.PostType == message.PostNotice {
		nt, st := "notice", ""
		if raw, ok := ev.Raw.(map[string]any); ok {
			if v, ok := raw["notice_type"].(string); ok && v != "" {
				nt = v
			}
			if v, ok := raw["sub_type"].(string); ok {
				st = v
			}
		}
		if st != "" {
			return fmt.Sprintf("[notice/%s/%s]", nt, st)
		}
		return fmt.Sprintf("[notice/%s]", nt)
	}
	return "(空)"
}

func orEmpty(v any) any {
	if v == nil {
		return ""
	}
	return v
}

func firstNonNil(vs ...any) any {
	for _, v := range vs {
		if v != nil && v != "" {
			return v
		}
	}
	return ""
}

// clipSegments keeps the segment array shape but replaces oversized string
// fields (e.g. base64 images) with a truncation marker.
func clipSegments(chain message.Chain) []message.Segment {
	if len(chain) > maxSegments {
		chain = chain[:maxSegments]
	}
	out := make([]message.Segment, 0, len(chain))
	for _, s := range chain {
		data := make(map[string]any, len(s.Data))
		for k, v := range s.Data {
			if str, ok := v.(string); ok && len(str) > segFieldLimit {
				data[k] = map[string]any{"__truncated": true, "chars": len(str), "preview": str[:160]}
			} else {
				data[k] = v
			}
		}
		out = append(out, message.Segment{Type: s.Type, Data: data, Capabilities: s.Capabilities})
	}
	return out
}

// clipRaw bounds the raw payload size; oversized payloads are replaced by a
// marker with a prefix so the GUI never presents a truncated blob as complete.
func clipRaw(v any) any {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	if len(b) <= rawLimit {
		return v
	}
	return map[string]any{"__truncated": true, "chars": len(b), "preview": string(b[:rawLimit])}
}
