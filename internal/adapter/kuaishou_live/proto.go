package kuaishou_live

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
)

const (
	payloadCSHeartbeat   = 1
	payloadCSEnterRoom   = 200
	payloadSCEnterAck    = 300
	payloadSCFeedPush    = 310
	compressNone         = 1
	compressGzip         = 2
)

type pbField struct {
	wire  int
	value []byte
	valInt uint64
	isInt bool
}

type pbMessage map[int][]pbField

func readVarint(buf []byte, off int) (uint64, int, error) {
	var result uint64
	var shift uint
	i := off
	for i < len(buf) {
		b := buf[i]
		result |= uint64(b&0x7f) << shift
		i++
		if b&0x80 == 0 {
			return result, i, nil
		}
		shift += 7
		if shift > 70 {
			return 0, i, io.ErrUnexpectedEOF
		}
	}
	return 0, i, io.ErrUnexpectedEOF
}

func decodePb(buf []byte) pbMessage {
	out := pbMessage{}
	i := 0
	for i < len(buf) {
		tag, ni, err := readVarint(buf, i)
		if err != nil || tag == 0 {
			break
		}
		i = ni
		field := int(tag >> 3)
		wire := int(tag & 7)
		var f pbField
		f.wire = wire
		switch wire {
		case 0:
			v, ni, err := readVarint(buf, i)
			if err != nil {
				return out
			}
			i = ni
			f.valInt = v
			f.isInt = true
		case 2:
			ln, ni, err := readVarint(buf, i)
			if err != nil {
				return out
			}
			i = ni
			end := i + int(ln)
			if end > len(buf) {
				return out
			}
			f.value = append([]byte(nil), buf[i:end]...)
			i = end
		default:
			return out
		}
		out[field] = append(out[field], f)
	}
	return out
}

func pbString(m pbMessage, field int) string {
	fs := m[field]
	if len(fs) == 0 || fs[0].wire != 2 {
		return ""
	}
	return string(fs[0].value)
}

func pbUint(m pbMessage, field int) int {
	fs := m[field]
	if len(fs) == 0 {
		return 0
	}
	if fs[0].isInt {
		return int(fs[0].valInt)
	}
	return 0
}

func pbMsg(m pbMessage, field int) pbMessage {
	fs := m[field]
	if len(fs) == 0 || fs[0].wire != 2 {
		return nil
	}
	return decodePb(fs[0].value)
}

func pbMsgs(m pbMessage, field int) []pbMessage {
	var out []pbMessage
	for _, f := range m[field] {
		if f.wire == 2 {
			out = append(out, decodePb(f.value))
		}
	}
	return out
}

func writeVarint(v uint64) []byte {
	var b []byte
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	b = append(b, byte(v))
	return b
}

func encString(field int, s string) []byte {
	b := []byte(s)
	var out []byte
	out = append(out, writeVarint(uint64(field<<3|2))...)
	out = append(out, writeVarint(uint64(len(b)))...)
	return append(out, b...)
}

func encVarint(field int, v uint64) []byte {
	var out []byte
	out = append(out, writeVarint(uint64(field<<3|0))...)
	out = append(out, writeVarint(v)...)
	return out
}

func encBytes(field int, b []byte) []byte {
	var out []byte
	out = append(out, writeVarint(uint64(field<<3|2))...)
	out = append(out, writeVarint(uint64(len(b)))...)
	return append(out, b...)
}

func encodeSocketMessage(payloadType int, payload []byte, compression int) []byte {
	inner := append(encVarint(1, uint64(payloadType)), encVarint(2, uint64(compression))...)
	inner = append(inner, encBytes(3, payload)...)
	return inner
}

func encodeEnterRoom(token, liveStreamID, pageID string) []byte {
	parts := [][]byte{
		encString(1, token),
		encString(2, liveStreamID),
		encVarint(3, 0),
		encVarint(4, 0),
		encString(7, pageID),
	}
	return bytes.Join(parts, nil)
}

func encodeHeartbeat(ts int64) []byte {
	return encVarint(1, uint64(ts))
}

type socketMessage struct {
	PayloadType       int
	CompressionType   int
	Payload           []byte
}

func decodeSocketMessage(buf []byte) socketMessage {
	m := decodePb(buf)
	return socketMessage{
		PayloadType:     pbUint(m, 1),
		CompressionType: pbUint(m, 2),
		Payload:         firstBytes(m, 3),
	}
}

func firstBytes(m pbMessage, field int) []byte {
	fs := m[field]
	if len(fs) == 0 || fs[0].wire != 2 {
		return nil
	}
	return fs[0].value
}

func inflatePayload(sm socketMessage) ([]byte, error) {
	switch sm.CompressionType {
	case compressNone, 0:
		return sm.Payload, nil
	case compressGzip:
		r, err := gzip.NewReader(bytes.NewReader(sm.Payload))
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(r)
	}
	return nil, nil
}

type commentFeed struct {
	ID      string
	UserID  string
	UserName string
	Content string
}

func decodeCommentFeed(m pbMessage) commentFeed {
	user := pbMsg(m, 2)
	return commentFeed{
		ID:       pbString(m, 1),
		UserID:   pbString(user, 1),
		UserName: pbString(user, 2),
		Content:  pbString(m, 3),
	}
}

func decodeFeedPush(buf []byte) []commentFeed {
	m := decodePb(buf)
	var out []commentFeed
	for _, cm := range pbMsgs(m, 5) {
		out = append(out, decodeCommentFeed(cm))
	}
	return out
}

func decodeEnterRoomAck(buf []byte) int {
	m := decodePb(buf)
	v := pbUint(m, 3)
	if v <= 0 {
		v = 20000
	}
	return v
}

func genPageID() string {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(binary.BigEndian.Uint64(b[:])^uint64(1)))
	return "catnipvan"
}