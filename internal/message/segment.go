package message

import "github.com/Van-Zone/CatnipVan/internal/capability"

// Segment is a normalized message part.
type Segment struct {
	Type         string                 `json:"type"`
	Data         map[string]any         `json:"data"`
	Capabilities []capability.Cap       `json:"capabilities,omitempty"`
	Fallback     []Segment              `json:"fallback,omitempty"`
}

type Chain []Segment

func Text(s string) Segment {
	return Segment{Type: "text", Data: map[string]any{"text": s}, Capabilities: []capability.Cap{capability.Text}}
}

func Image(url string) Segment {
	return Segment{Type: "image", Data: map[string]any{"url": url}, Capabilities: []capability.Cap{capability.Image}}
}

func At(userID string) Segment {
	return Segment{Type: "at", Data: map[string]any{"qq": userID, "id": userID}, Capabilities: []capability.Cap{capability.At}}
}

func ReplyTo(msgID string) Segment {
	return Segment{Type: "reply", Data: map[string]any{"id": msgID}, Capabilities: []capability.Cap{capability.Reply}}
}

func Normalize(v any) Chain {
	switch t := v.(type) {
	case string:
		if t == "" {
			return nil
		}
		return Chain{Text(t)}
	case Segment:
		return Chain{t}
	case Chain:
		return t
	case []Segment:
		return Chain(t)
	default:
		return nil
	}
}

func (c Chain) ToText() string {
	var b []byte
	for _, s := range c {
		switch s.Type {
		case "text":
			if txt, ok := s.Data["text"].(string); ok {
				b = append(b, txt...)
			}
		case "at":
			b = append(b, '@')
			if id, ok := s.Data["id"].(string); ok {
				b = append(b, id...)
			} else if qq, ok := s.Data["qq"].(string); ok {
				b = append(b, qq...)
			}
		case "image":
			b = append(b, "[图片]"...)
		case "face":
			b = append(b, "[表情]"...)
		default:
			b = append(b, '[')
			b = append(b, s.Type...)
			b = append(b, ']')
		}
	}
	return string(b)
}

// ApplyFallback drops unsupported segments, preferring segment.Fallback.
func ApplyFallback(segs Chain, caps capability.Set) Chain {
	if caps == nil {
		return segs
	}
	out := make(Chain, 0, len(segs))
	for _, s := range segs {
		need := s.Capabilities
		if len(need) == 0 {
			out = append(out, s)
			continue
		}
		if caps.Has(need) {
			out = append(out, s)
			continue
		}
		if len(s.Fallback) > 0 {
			out = append(out, ApplyFallback(s.Fallback, caps)...)
			continue
		}
		// degrade media to text placeholder
		switch s.Type {
		case "image":
			out = append(out, Text("[图片]"))
		case "video":
			out = append(out, Text("[视频]"))
		case "record", "audio":
			out = append(out, Text("[语音]"))
		case "file":
			out = append(out, Text("[文件]"))
		case "at":
			out = append(out, Text("@"+strData(s, "id", "qq")))
		default:
			// drop unsupported without honest alternative
		}
	}
	return out
}

func strData(s Segment, keys ...string) string {
	for _, k := range keys {
		if v, ok := s.Data[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}
