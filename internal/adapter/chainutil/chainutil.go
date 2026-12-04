package chainutil

import (
	"encoding/json"
	"strings"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

func Normalize(v any) message.Chain {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case string:
		return message.Normalize(t)
	case message.Chain:
		return t
	case []message.Segment:
		return message.Chain(t)
	case []any:
		out := make(message.Chain, 0, len(t))
		for _, item := range t {
			if m, ok := item.(map[string]any); ok {
				typ, _ := m["type"].(string)
				data, _ := m["data"].(map[string]any)
				if typ != "" {
					out = append(out, message.Segment{Type: typ, Data: data})
				}
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return message.Normalize(v)
}

func ToText(chain message.Chain) string {
	if len(chain) == 0 {
		return ""
	}
	return chain.ToText()
}

func ParamsChain(params map[string]any) message.Chain {
	if params == nil {
		return nil
	}
	return Normalize(params["message"])
}

func SegmentsToPlain(segs message.Chain) string {
	var b strings.Builder
	for _, s := range segs {
		switch s.Type {
		case "text", "markdown":
			if txt, ok := s.Data["text"].(string); ok {
				b.WriteString(txt)
			} else if c, ok := s.Data["content"].(string); ok {
				b.WriteString(c)
			}
		case "at":
			b.WriteString("@")
			if n, ok := s.Data["name"].(string); ok && n != "" {
				b.WriteString(n)
			} else if id, ok := s.Data["id"].(string); ok {
				b.WriteString(id)
			}
		case "face":
			b.WriteString("[表情]")
		case "image":
			b.WriteString("[图片]")
		case "video":
			b.WriteString("[视频]")
		case "record", "audio":
			b.WriteString("[语音]")
		case "file":
			b.WriteString("[文件]")
		default:
			b.WriteString("[")
			b.WriteString(s.Type)
			b.WriteString("]")
		}
	}
	return b.String()
}

func ChainToOB11Message(segs message.Chain) any {
	if len(segs) == 0 {
		return ""
	}
	if len(segs) == 1 && segs[0].Type == "text" {
		if t, ok := segs[0].Data["text"].(string); ok {
			return t
		}
	}
	arr := make([]map[string]any, 0, len(segs))
	for _, s := range segs {
		arr = append(arr, map[string]any{"type": s.Type, "data": s.Data})
	}
	return arr
}

func AnyJSON(v any, out any) bool {
	b, err := json.Marshal(v)
	if err != nil {
		return false
	}
	return json.Unmarshal(b, out) == nil
}
