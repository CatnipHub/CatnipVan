package milky

import (
	"fmt"

	"github.com/Van-Zone/CatnipVan/internal/adapter/chainutil"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

func convertMilkyEvent(raw map[string]any, a *Adapter) {
	eventType, _ := raw["event_type"].(string)
	data, _ := raw["data"].(map[string]any)
	if data == nil {
		data = map[string]any{}
	}
	selfID := fmt.Sprint(raw["self_id"])
	userID := fmt.Sprint(data["sender_id"])
	groupID := ""
	if g, ok := data["group"].(map[string]any); ok {
		groupID = fmt.Sprint(g["group_id"])
	}
	segs := milkySegments(data["segments"])
	ev := &message.Event{
		SelfID:  selfID,
		UserID:  userID,
		GroupID: groupID,
		Message: segs,
		Raw:     raw,
	}
	var name string
	switch eventType {
	case "message_receive":
		scene, _ := data["message_scene"].(string)
		if scene == "group" {
			name = message.PostGroupMessage
			ev.MessageType = "group"
		} else {
			name = message.PostPrivateMessage
			ev.MessageType = "private"
		}
	case "notify":
		name = message.PostNotice
	case "meta":
		name = message.PostMeta
	default:
		return
	}
	ev.PostType = name
	if selfID != "" {
		a.SetSelfID(selfID)
	}
	a.EmitEvent(name, ev, a.ComputeCapabilities(ev))
}

func milkySegments(v any) message.Chain {
	arr, ok := v.([]any)
	if !ok {
		return chainutil.Normalize(v)
	}
	out := make(message.Chain, 0, len(arr))
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := m["type"].(string)
		data, _ := m["data"].(map[string]any)
		if typ == "image" && data != nil {
			if data["url"] == nil && data["temp_url"] != nil {
				data["url"] = data["temp_url"]
			}
		}
		out = append(out, message.Segment{Type: typ, Data: data})
	}
	return out
}

func milkyCaps(ev *message.Event) capability.Set {
	isGroup := ev.GroupID != "" && ev.GroupID != "0"
	caps := capability.Merge(capability.MediaBasic(), capability.Set{
		capability.Markdown: true, capability.Button: true,
		capability.Forward: true, capability.JSON: true,
	})
	if isGroup {
		caps[capability.CanMute] = true
		caps[capability.CanKick] = true
	}
	return caps
}
