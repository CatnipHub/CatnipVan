package bilibili_live

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"fmt"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

type biliPacket struct {
	Version int
	Op      int
	Seq     int
	Body    []byte
}

func encodePacket(op int, body []byte, version int) []byte {
	if version == 0 {
		version = 1
	}
	header := make([]byte, 16)
	total := 16 + len(body)
	binary.BigEndian.PutUint32(header[0:], uint32(total))
	binary.BigEndian.PutUint16(header[4:], 16)
	binary.BigEndian.PutUint16(header[6:], uint16(version))
	binary.BigEndian.PutUint32(header[8:], uint32(op))
	binary.BigEndian.PutUint32(header[12:], 1)
	return append(header, body...)
}

func decodePackets(frame []byte) []biliPacket {
	var packets []biliPacket
	offset := 0
	for offset+16 <= len(frame) {
		packetLen := int(binary.BigEndian.Uint32(frame[offset:]))
		headerLen := int(binary.BigEndian.Uint16(frame[offset+4:]))
		version := int(binary.BigEndian.Uint16(frame[offset+6:]))
		op := int(binary.BigEndian.Uint32(frame[offset+8:]))
		seq := int(binary.BigEndian.Uint32(frame[offset+12:]))
		if packetLen < headerLen || offset+packetLen > len(frame) {
			break
		}
		body := frame[offset+headerLen : offset+packetLen]
		offset += packetLen
		if version == 2 {
			r, err := zlib.NewReader(bytes.NewReader(body))
			if err == nil {
				var inflated bytes.Buffer
				_, _ = inflated.ReadFrom(r)
				_ = r.Close()
				packets = append(packets, decodePackets(inflated.Bytes())...)
			}
			continue
		}
		packets = append(packets, biliPacket{Version: version, Op: op, Seq: seq, Body: body})
	}
	return packets
}

func convertBiliDanmaku(info []any, roomID int, a *Adapter) {
	if len(info) < 3 {
		return
	}
	content := fmt.Sprint(info[1])
	var uid float64
	if len(info) > 2 {
		if arr, ok := info[2].([]any); ok && len(arr) > 0 {
			if u, ok := arr[0].(float64); ok {
				uid = u
			}
		}
	}
	ev := &message.Event{
		UserID:      fmt.Sprintf("%.0f", uid),
		GroupID:     fmt.Sprint(roomID),
		Message:     message.Chain{message.Text(content)},
		Raw:         map[string]any{"info": info},
		PostType:    message.PostGroupMessage,
		MessageType: "group",
	}
	a.EmitEvent(ev.PostType, ev, a.ComputeCapabilities(ev))
}

func parseBiliCmd(body []byte, roomID int, a *Adapter) {
	var msg struct {
		Cmd  string `json:"cmd"`
		Info []any  `json:"info"`
	}
	if err := json.Unmarshal(body, &msg); err != nil {
		return
	}
	if msg.Cmd == "DANMU_MSG" {
		convertBiliDanmaku(msg.Info, roomID, a)
	}
}

func segmentsToDanmaku(segs message.Chain) string {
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
