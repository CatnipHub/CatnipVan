package onebot11

import (
	"fmt"

	"github.com/Van-Zone/CatnipVan/internal/adapter/chainutil"
	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

func convertOb11Event(raw map[string]any, a *Adapter) {
	selfID := fmt.Sprint(raw["self_id"])
	userID := ""
	if sender, ok := raw["sender"].(map[string]any); ok {
		userID = fmt.Sprint(sender["user_id"])
	}
	if userID == "" || userID == "<nil>" {
		userID = fmt.Sprint(raw["user_id"])
	}
	groupID := ""
	if g, ok := raw["group_id"]; ok && g != nil {
		groupID = fmt.Sprint(g)
		if groupID == "0" || groupID == "undefined" {
			groupID = ""
		}
	}
	msg := chainutil.Normalize(raw["message"])
	if msg == nil {
		msg = chainutil.Normalize(raw["message_chain"])
	}
	ev := &message.Event{
		SelfID:  selfID,
		UserID:  userID,
		GroupID: groupID,
		Message: msg,
		Raw:     raw,
	}
	postType, _ := raw["post_type"].(string)
	var name string
	switch postType {
	case "message":
		mt, _ := raw["message_type"].(string)
		if mt == "group" {
			name = message.PostGroupMessage
			ev.MessageType = "group"
		} else {
			name = message.PostPrivateMessage
			ev.MessageType = "private"
		}
	case "notice":
		name = message.PostNotice
	case "meta_event":
		name = message.PostMeta
	case "message_sent":
		name = message.PostMessageSent
	default:
		if pt, ok := raw["postType"].(string); ok {
			name = pt
		}
	}
	if name == "" {
		return
	}
	ev.PostType = name
	if selfID != "" && a.SelfID() == "" {
		a.SetSelfID(selfID)
	}
	caps := a.ComputeCapabilities(ev)
	a.EmitEvent(name, ev, caps)
}

func computeOb11Caps(ev *message.Event) capability.Set {
	isGroup := ev.GroupID != "" && ev.GroupID != "0" && ev.GroupID != "undefined"
	role := ""
	if raw, ok := ev.Raw.(map[string]any); ok {
		if sender, ok := raw["sender"].(map[string]any); ok {
			role, _ = sender["role"].(string)
		}
	}
	caps := capability.Merge(capability.MediaBasic(), capability.Set{
		capability.Markdown: true, capability.Button: true,
		capability.Forward: true, capability.JSON: true,
	})
	if isGroup {
		caps[capability.CanMute] = true
		caps[capability.CanKick] = true
		if role == "admin" || role == "owner" {
			caps[capability.IsGroupAdmin] = true
		}
		if role == "owner" {
			caps[capability.IsGroupOwner] = true
		}
	}
	return caps
}
