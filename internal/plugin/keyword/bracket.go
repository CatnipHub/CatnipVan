package keyword

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

var bracketRE = regexp.MustCompile(`\[([^\[\]]+)\]`)

// ParseBracket parses reply templates into message segments.
func ParseBracket(input string) message.Chain {
	input = strings.ReplaceAll(input, "\\n", "\n")
	if strings.Contains(input, "[or]") {
		parts := strings.Split(input, "[or]")
		input = parts[rand.Intn(len(parts))]
	}
	var chain message.Chain
	last := 0
	for _, loc := range bracketRE.FindAllStringSubmatchIndex(input, -1) {
		if loc[0] > last {
			if t := strings.TrimSpace(input[last:loc[0]]); t != "" {
				chain = append(chain, message.Text(t))
			}
		}
		inner := input[loc[2]:loc[3]]
		seg := buildTag(inner)
		if seg.Type != "" {
			chain = append(chain, seg)
		}
		last = loc[1]
	}
	if last < len(input) {
		if t := strings.TrimSpace(input[last:]); t != "" {
			chain = append(chain, message.Text(t))
		}
	}
	if len(chain) == 0 && strings.TrimSpace(input) != "" {
		chain = message.Chain{message.Text(input)}
	}
	return chain
}

func buildTag(inner string) message.Segment {
	parts := strings.Split(inner, ".")
	if len(parts) == 0 {
		return message.Segment{}
	}
	key := parts[0]
	rest := strings.Join(parts[1:], ".")
	switch key {
	case "at":
		return message.At(rest)
	case "image", "img":
		src := mediaSource(rest)
		if src == "" {
			return message.Text("[图片]")
		}
		return message.Image(src)
	case "video":
		src := mediaSource(rest)
		if src == "" {
			return message.Text("[视频]")
		}
		return message.Segment{Type: "video", Data: map[string]any{"file": src, "url": src}}
	case "record", "audio":
		src := mediaSource(rest)
		if src == "" {
			return message.Text("[语音]")
		}
		return message.Segment{Type: "record", Data: map[string]any{"file": src, "url": src}}
	case "face":
		return message.Segment{Type: "face", Data: map[string]any{"id": rest}}
	case "reply":
		return message.ReplyTo(rest)
	case "skill":
		if d := globalSkills.Describe(rest); d != "" {
			return message.Text(d)
		}
		return message.Text("[skill:" + rest + "]")
	case "tag":
		return message.Segment{Type: "tag", Data: map[string]any{"name": rest}}
	case "delay":
		return message.Segment{Type: "delay", Data: map[string]any{"ms": rest}}
	case "newline":
		return message.Text("\n")
	case "convert":
		if strings.HasPrefix(rest, "image.") {
			img, err := RenderJSONImage(strings.TrimPrefix(rest, "image."))
			if err != nil {
				return message.Text(RenderJSONText(strings.TrimPrefix(rest, "image.")))
			}
			return message.Image(img)
		}
		if strings.HasPrefix(rest, "text.") {
			return message.Text(RenderJSONText(strings.TrimPrefix(rest, "text.")))
		}
		return message.Text("[convert]")
	default:
		if rest == "" {
			return message.Segment{}
		}
		return message.Text("[" + inner + "]")
	}
}

func mediaSource(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(s), "file://") {
		return strings.TrimPrefix(s, "file://")
	}
	return s
}

func applyCapture(reply string, capture []string) string {
	if len(capture) == 0 {
		return reply
	}
	out := reply
	for i, c := range capture {
		out = strings.ReplaceAll(out, fmt.Sprintf("[n.%d]", i), c)
		out = strings.ReplaceAll(out, fmt.Sprintf("[n.%d.t]", i), c)
	}
	return out
}

func pickRandomReply(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[rand.Intn(len(list))]
}
