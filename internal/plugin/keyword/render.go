package keyword

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/fogleman/gg"
)

// RenderJSONText renders JSON as indented text.
func RenderJSONText(raw string) string {
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return raw
	}
	return stringifyJSON(v, 0)
}

func stringifyJSON(v any, indent int) string {
	pad := strings.Repeat("  ", indent)
	switch t := v.(type) {
	case map[string]any:
		if len(t) == 0 {
			return pad + "{}"
		}
		var b strings.Builder
		for k, val := range t {
			b.WriteString(pad)
			b.WriteString(k)
			b.WriteString(": ")
			b.WriteString(strings.TrimPrefix(stringifyJSON(val, indent+1), pad))
			b.WriteString("\n")
		}
		return b.String()
	case []any:
		if len(t) == 0 {
			return pad + "[]"
		}
		var b strings.Builder
		for _, item := range t {
			b.WriteString(pad)
			b.WriteString("- ")
			b.WriteString(strings.TrimSpace(stringifyJSON(item, indent+1)))
			b.WriteString("\n")
		}
		return b.String()
	default:
		return fmt.Sprintf("%v", v)
	}
}

// RenderJSONImage renders simple JSON trees to a PNG data URL; complex shapes degrade to text in callers.
func RenderJSONImage(raw string) (string, error) {
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return "", err
	}
	text := RenderJSONText(raw)
	const w, h = 640, 480
	dc := gg.NewContext(w, h)
	dc.SetRGB(0.97, 0.97, 0.98)
	dc.Clear()
	dc.SetRGB(0.2, 0.2, 0.2)
	if err := dc.LoadFontFace("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", 14); err != nil {
		return "", fmt.Errorf("font: %w", err)
	}
	lines := strings.Split(text, "\n")
	y := 24.0
	for _, line := range lines {
		if y > float64(h)-20 {
			break
		}
		dc.DrawStringAnchored(line, 16, y, 0, 0)
		y += 18
	}
	var buf bytes.Buffer
	if err := dc.EncodePNG(&buf); err != nil {
		return "", err
	}
	return "base64://" + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
