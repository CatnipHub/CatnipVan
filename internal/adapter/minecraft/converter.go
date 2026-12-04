package minecraft

import (
	"fmt"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

func mcChatToEvent(raw map[string]any, a *Adapter) {
	user := fmt.Sprint(raw["user"])
	if user == "" {
		user = fmt.Sprint(raw["username"])
	}
	text := fmt.Sprint(raw["text"])
	if text == "" {
		text = fmt.Sprint(raw["message"])
	}
	ev := &message.Event{
		UserID:      user,
		Message:     message.Chain{message.Text(text)},
		Raw:         raw,
		PostType:    message.PostGroupMessage,
		MessageType: "group",
		GroupID:     "minecraft",
	}
	a.EmitEvent(ev.PostType, ev, a.ComputeCapabilities(ev))
}
