package telegram

import (
	"fmt"

	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

func convertTgUpdate(update map[string]any, a *Adapter) {
	var msg map[string]any
	if m, ok := update["message"].(map[string]any); ok {
		msg = m
	} else if m, ok := update["edited_message"].(map[string]any); ok {
		msg = m
	} else if m, ok := update["channel_post"].(map[string]any); ok {
		msg = m
	}
	if msg == nil {
		return
	}
	from, _ := msg["from"].(map[string]any)
	chat, _ := msg["chat"].(map[string]any)
	userID := ""
	if from != nil {
		userID = fmt.Sprint(from["id"])
	}
	chatID := ""
	chatType := ""
	if chat != nil {
		chatID = fmt.Sprint(chat["id"])
		chatType, _ = chat["type"].(string)
	}
	segs := tgToSegments(msg)
	ev := &message.Event{
		UserID:  userID,
		Message: segs,
		Raw:     msg,
	}
	if chatType == "private" {
		ev.PostType = message.PostPrivateMessage
		ev.MessageType = "private"
		ev.UserID = chatID
	} else {
		ev.PostType = message.PostGroupMessage
		ev.MessageType = "group"
		ev.GroupID = chatID
	}
	a.EmitEvent(ev.PostType, ev, a.ComputeCapabilities(ev))
}

func tgToSegments(msg map[string]any) message.Chain {
	var out message.Chain
	if text, ok := msg["text"].(string); ok && text != "" {
		out = append(out, message.Text(text))
	}
	if caption, ok := msg["caption"].(string); ok && caption != "" {
		out = append(out, message.Text(caption))
	}
	if photos, ok := msg["photo"].([]any); ok && len(photos) > 0 {
		last := photos[len(photos)-1].(map[string]any)
		fileID := fmt.Sprint(last["file_id"])
		out = append(out, message.Segment{Type: "image", Data: map[string]any{"file_id": fileID}})
	}
	if len(out) == 0 {
		out = append(out, message.Text("[消息]"))
	}
	return out
}

func tgCaps() capability.Set {
	return capability.Set{
		capability.Text: true, capability.Image: true, capability.Video: true,
		capability.Audio: true, capability.File: true,
		capability.At: true, capability.Markdown: true,
	}
}
