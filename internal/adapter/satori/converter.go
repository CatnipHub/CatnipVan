package satori

import (
	"fmt"

	"github.com/Van-Zone/CatnipVan/internal/adapter/chainutil"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

func convertSatoriEvent(raw map[string]any, a *Adapter) {
	typ, _ := raw["type"].(float64)
	if int(typ) == 0 && raw["type"] != nil {
		if ts, ok := raw["type"].(string); ok {
			_ = ts
		}
	}
	eventType, _ := raw["type"].(string)
	if eventType == "" {
		eventType = fmt.Sprint(raw["type"])
	}
	selfID := ""
	if login, ok := raw["login"].(map[string]any); ok {
		selfID = fmt.Sprint(login["self_id"])
	}
	userID := ""
	groupID := ""
	if ch, ok := raw["channel"].(map[string]any); ok {
		groupID = fmt.Sprint(ch["id"])
	}
	if user, ok := raw["user"].(map[string]any); ok {
		userID = fmt.Sprint(user["id"])
	}
	msg := chainutil.Normalize(raw["content"])
	ev := &message.Event{
		SelfID:  selfID,
		UserID:  userID,
		GroupID: groupID,
		Message: msg,
		Raw:     raw,
	}
	var name string
	switch eventType {
	case "message-created":
		if gid := ev.GroupID; gid != "" && gid != "0" {
			name = message.PostGroupMessage
			ev.MessageType = "group"
		} else {
			name = message.PostPrivateMessage
			ev.MessageType = "private"
		}
	case "notice":
		name = message.PostNotice
	default:
		if ev.GroupID != "" {
			name = message.PostGroupMessage
			ev.MessageType = "group"
		} else if len(msg) > 0 {
			name = message.PostPrivateMessage
			ev.MessageType = "private"
		} else {
			return
		}
	}
	ev.PostType = name
	if selfID != "" {
		a.SetSelfID(selfID)
	}
	a.EmitEvent(name, ev, a.ComputeCapabilities(ev))
}

func satoriCaps(ev *message.Event) capability.Set {
	isGroup := ev.GroupID != "" && ev.GroupID != "0"
	caps := capability.Merge(capability.MediaBasic(), capability.Set{
		capability.Markdown: true, capability.Forward: true,
		capability.JSON: true,
	})
	if isGroup {
		caps[capability.CanMute] = true
		caps[capability.CanKick] = true
	}
	return caps
}

func segmentsToSatoriContent(segs message.Chain) string {
	return chainutil.SegmentsToPlain(segs)
}
