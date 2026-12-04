package message

import (
	"time"

	"github.com/Van-Zone/CatnipVan/internal/capability"
)

// Event is the unified inbound bot event.
type Event struct {
	PostType      string         `json:"postType"`
	MessageType   string         `json:"messageType,omitempty"`
	BotID         string         `json:"botId"`
	SelfID        string         `json:"selfId"`
	UserID        string         `json:"userId,omitempty"`
	GroupID       string         `json:"groupId,omitempty"`
	MessageID     string         `json:"messageId,omitempty"`
	Message       Chain          `json:"message,omitempty"`
	RawText       string         `json:"rawText,omitempty"`
	Time          time.Time      `json:"time"`
	TraceID       string         `json:"traceId"`
	Platform      string         `json:"platform,omitempty"`
	Capabilities  capability.Set `json:"capabilities,omitempty"`
	Raw           any            `json:"raw,omitempty"`
	PlatformExtra map[string]any `json:"platformExtra,omitempty"`
}

const (
	PostGroupMessage   = "group_message"
	PostPrivateMessage = "private_message"
	PostNotice         = "notice"
	PostMessageSent    = "message_sent"
	PostMeta           = "meta"
)

type SendTarget struct {
	Scene string `json:"scene"` // group | private
	ID    string `json:"id"`
}

type SendResult struct {
	MessageID string `json:"messageId"`
	Platform  string `json:"platform"`
	Raw       any    `json:"raw,omitempty"`
}

type PassiveOpts struct {
	MsgID   string `json:"msgId,omitempty"`
	EventID string `json:"eventId,omitempty"`
}

type SendOptions struct {
	Capabilities capability.Set `json:"-"`
	Passive      *PassiveOpts   `json:"passive,omitempty"`
}
