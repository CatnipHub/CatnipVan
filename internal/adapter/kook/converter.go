package kook

import (
	"fmt"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

func convertKookEvent(p map[string]any, a *Adapter) {
	d, _ := p["d"].(map[string]any)
	if d == nil {
		return
	}
	extra, _ := d["extra"].(map[string]any)
	channelType := 0.0
	if extra != nil {
		channelType, _ = extra["type"].(float64)
	}
	authorID := ""
	if author, ok := d["author_id"].(string); ok {
		authorID = author
	}
	content, _ := d["content"].(string)
	channelID := fmt.Sprint(d["target_id"])
	ev := &message.Event{
		UserID:  authorID,
		Message: message.Chain{message.Text(content)},
		Raw:     d,
	}
	if int(channelType) == 1 {
		ev.GroupID = channelID
		ev.PostType = message.PostGroupMessage
		ev.MessageType = "group"
	} else {
		ev.UserID = channelID
		ev.PostType = message.PostPrivateMessage
		ev.MessageType = "private"
	}
	a.EmitEvent(ev.PostType, ev, a.ComputeCapabilities(ev))
}

func segmentsToKookText(segs message.Chain) string {
	var b []byte
	for _, s := range segs {
		if s.Type == "text" {
			if t, ok := s.Data["text"].(string); ok {
				b = append(b, t...)
			}
		}
	}
	return string(b)
}
