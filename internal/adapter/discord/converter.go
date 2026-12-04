package discord

import (
	"fmt"
	"strings"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

func convertDiscordMessage(msg map[string]any, a *Adapter) {
	author, _ := msg["author"].(map[string]any)
	userID := ""
	if author != nil {
		userID = fmt.Sprint(author["id"])
	}
	guildID, _ := msg["guild_id"].(string)
	channelID := fmt.Sprint(msg["channel_id"])
	segs := discordToSegments(msg)
	ev := &message.Event{
		UserID:  userID,
		Message: segs,
		Raw:     msg,
	}
	if guildID != "" {
		ev.GroupID = channelID
		ev.PostType = message.PostGroupMessage
		ev.MessageType = "group"
	} else {
		ev.UserID = userID
		ev.GroupID = channelID
		ev.PostType = message.PostPrivateMessage
		ev.MessageType = "private"
		a.cacheDM(userID, channelID)
	}
	a.EmitEvent(ev.PostType, ev, a.ComputeCapabilities(ev))
}

func discordToSegments(msg map[string]any) message.Chain {
	var segs message.Chain
	content, _ := msg["content"].(string)
	if content != "" {
		segs = append(segs, message.Text(content))
	}
	if atts, ok := msg["attachments"].([]any); ok {
		for _, item := range atts {
			att, ok := item.(map[string]any)
			if !ok {
				continue
			}
			ct, _ := att["content_type"].(string)
			u := fmt.Sprint(att["url"])
			typ := "file"
			if strings.HasPrefix(ct, "image/") {
				typ = "image"
			} else if strings.HasPrefix(ct, "video/") {
				typ = "video"
			} else if strings.HasPrefix(ct, "audio/") {
				typ = "record"
			}
			segs = append(segs, message.Segment{Type: typ, Data: map[string]any{"url": u, "file": u}})
		}
	}
	if len(segs) == 0 {
		segs = append(segs, message.Text("[消息]"))
	}
	return segs
}

func segmentsToDiscordText(segs message.Chain) string {
	var b strings.Builder
	for _, s := range segs {
		if s.Type == "text" || s.Type == "markdown" {
			if t, ok := s.Data["text"].(string); ok {
				b.WriteString(t)
			}
		}
	}
	return b.String()
}
