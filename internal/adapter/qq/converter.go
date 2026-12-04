package qq

import (
	"fmt"

	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

func convertQqDispatch(t string, d map[string]any, a *Adapter) {
	if d == nil {
		return
	}
	var ev *message.Event
	switch t {
	case "INTERACTION_CREATE":
		iid := fmt.Sprint(d["id"])
		if iid == "" {
			return
		}
		ev = &message.Event{
			UserID:   fmt.Sprint(d["user_openid"]),
			GroupID:  fmt.Sprint(d["group_openid"]),
			PostType: message.PostNotice,
			Message:  message.Chain{message.Text("[interaction]")},
			Raw: map[string]any{
				"notice_type":    "interaction",
				"interaction_id": iid,
				"payload":        d,
			},
		}
		a.EmitEvent(message.PostNotice, ev, a.ComputeCapabilities(ev))
		return
	case "GROUP_MEMBER_ADD", "GROUP_MEMBER_REMOVE":
		sub := "decrease"
		if t == "GROUP_MEMBER_ADD" {
			sub = "increase"
		}
		ev = &message.Event{
			GroupID:  fmt.Sprint(d["group_openid"]),
			UserID:   fmt.Sprint(d["member_openid"]),
			PostType: message.PostNotice,
			Message:  message.Chain{message.Text(t)},
			Raw: map[string]any{
				"notice_type": "group_member",
				"sub_type":    sub,
				"payload":     d,
			},
		}
		a.EmitEvent(message.PostNotice, ev, capability.MediaBasic())
		return
	case "GROUP_AT_MESSAGE_CREATE", "GROUP_MESSAGE_CREATE":
		author, _ := d["author"].(map[string]any)
		userID := ""
		if author != nil {
			userID = fmt.Sprint(author["member_openid"])
		}
		content, _ := d["content"].(string)
		ev = &message.Event{
			UserID:      userID,
			GroupID:     fmt.Sprint(d["group_openid"]),
			Message:     message.Chain{message.Text(content)},
			Raw:         d,
			PostType:    message.PostGroupMessage,
			MessageType: "group",
		}
	case "C2C_MESSAGE_CREATE":
		author, _ := d["author"].(map[string]any)
		userID := ""
		if author != nil {
			userID = fmt.Sprint(author["user_openid"])
		}
		content, _ := d["content"].(string)
		ev = &message.Event{
			UserID:      userID,
			Message:     message.Chain{message.Text(content)},
			Raw:         d,
			PostType:    message.PostPrivateMessage,
			MessageType: "private",
		}
	default:
		return
	}
	if raw, ok := ev.Raw.(map[string]any); ok {
		raw["chat_type"] = chatTypeFor(t)
	}
	if mid := fmt.Sprint(d["id"]); mid != "" {
		a.cacheMessage(mid, ev)
	}
	a.EmitEvent(ev.PostType, ev, a.ComputeCapabilities(ev))
}

func chatTypeFor(t string) int {
	switch t {
	case "GROUP_AT_MESSAGE_CREATE", "GROUP_MESSAGE_CREATE":
		return 1
	case "C2C_MESSAGE_CREATE":
		return 2
	default:
		return 0
	}
}

func segmentsToQqText(segs message.Chain) string {
	var b []byte
	for _, s := range segs {
		if s.Type == "text" || s.Type == "markdown" {
			if t, ok := s.Data["text"].(string); ok {
				b = append(b, t...)
			} else if c, ok := s.Data["content"].(string); ok {
				b = append(b, c...)
			}
		}
	}
	return string(b)
}
