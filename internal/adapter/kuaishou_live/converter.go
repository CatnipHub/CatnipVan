package kuaishou_live

import (
	"github.com/Van-Zone/CatnipVan/internal/message"
)

type convertCtx struct {
	roomID        string
	liveStreamID  string
}

func commentToEvent(feed commentFeed, c convertCtx, a *Adapter) {
	ev := &message.Event{
		UserID:  feed.UserID,
		GroupID: c.roomID,
		Message: message.Chain{message.Text(feed.Content)},
		Raw: map[string]any{
			"platform":        "kuaishou_live",
			"room_id":           c.roomID,
			"live_stream_id":    c.liveStreamID,
			"message_id":        feed.ID,
			"sender_nickname":   feed.UserName,
		},
		PostType:    message.PostGroupMessage,
		MessageType: "group",
	}
	a.EmitEvent(ev.PostType, ev, a.ComputeCapabilities(ev))
}