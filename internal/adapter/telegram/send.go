package telegram

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

func (a *Adapter) sendChainMessage(ctx context.Context, chatID string, chain message.Chain) (map[string]any, error) {
	var last map[string]any
	pending := ""

	flushText := func() error {
		if pending == "" {
			return nil
		}
		resp, err := a.apiCall(ctx, "sendMessage", map[string]any{
			"chat_id": chatID,
			"text":    pending,
		}, 20*time.Second)
		if err != nil {
			return err
		}
		if err := checkTgResp(resp); err != nil {
			return err
		}
		last = resp
		pending = ""
		return nil
	}

	for _, seg := range chain {
		typ := seg.Type
		data := seg.Data
		switch typ {
		case "text":
			pending += fmt.Sprint(data["text"])
		case "at":
			if n, ok := data["name"].(string); ok && n != "" {
				pending += "@" + n + " "
			} else {
				pending += "@" + fmt.Sprint(data["qq"]) + " "
			}
		case "face":
			pending += fmt.Sprintf("[表情%s]", data["id"])
		case "markdown":
			if c, ok := data["content"].(string); ok {
				pending += c
			} else {
				pending += fmt.Sprint(data["text"])
			}
		case "button":
			pending += fmt.Sprintf("[%s]", data["text"])
		case "image", "record", "audio", "video", "file":
			if pending != "" {
				resp, err := a.sendMedia(ctx, chatID, typ, data, pending)
				if err != nil {
					return nil, err
				}
				last = resp
				pending = ""
				continue
			}
			resp, err := a.sendMedia(ctx, chatID, typ, data, "")
			if err != nil {
				return nil, err
			}
			last = resp
		default:
			return nil, fmt.Errorf("telegram: unsupported segment type %s", typ)
		}
	}
	if err := flushText(); err != nil {
		return nil, err
	}
	if last == nil {
		return nil, fmt.Errorf("telegram: empty message")
	}
	return last, nil
}

func (a *Adapter) sendMedia(ctx context.Context, chatID, typ string, data map[string]any, caption string) (map[string]any, error) {
	method := ""
	field := ""
	switch typ {
	case "image":
		method, field = "sendPhoto", "photo"
	case "record", "audio":
		method, field = "sendVoice", "voice"
	case "video":
		method, field = "sendVideo", "video"
	case "file":
		method, field = "sendDocument", "document"
	default:
		return nil, fmt.Errorf("telegram: unknown media %s", typ)
	}
	media := resolveTgMedia(data)
	fields := map[string]string{"chat_id": chatID}
	if caption != "" {
		fields["caption"] = caption
	}
	switch media.kind {
	case "base64":
		if len(media.buf) == 0 {
			return nil, fmt.Errorf("telegram: empty base64 media")
		}
		return a.apiMultipart(ctx, method, fields, field, media.fileName, media.buf)
	case "file_id", "url":
		if media.value == "" {
			return nil, fmt.Errorf("telegram: missing media source")
		}
		params := map[string]any{"chat_id": chatID, field: media.value}
		if caption != "" {
			params["caption"] = caption
		}
		resp, err := a.apiCall(ctx, method, params, 30*time.Second)
		if err != nil {
			return nil, err
		}
		if err := checkTgResp(resp); err != nil {
			return nil, err
		}
		return resp, nil
	default:
		return nil, fmt.Errorf("telegram: unsupported media source")
	}
}

type tgMedia struct {
	kind     string
	value    string
	buf      []byte
	fileName string
}

func resolveTgMedia(data map[string]any) tgMedia {
	source := ""
	for _, k := range []string{"file_id", "file", "url", "path"} {
		if v, ok := data[k].(string); ok && v != "" {
			source = v
			break
		}
	}
	if strings.HasPrefix(source, "base64://") {
		buf, err := base64.StdEncoding.DecodeString(source[len("base64://"):])
		if err != nil {
			return tgMedia{kind: "base64", buf: nil}
		}
		name := fmt.Sprint(data["name"])
		if name == "" {
			name = "file.bin"
		}
		return tgMedia{kind: "base64", buf: buf, fileName: name}
	}
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		return tgMedia{kind: "url", value: source}
	}
	if source != "" {
		return tgMedia{kind: "file_id", value: source}
	}
	return tgMedia{kind: ""}
}

func checkTgResp(resp map[string]any) error {
	if ok, _ := resp["ok"].(bool); ok {
		return nil
	}
	return fmt.Errorf("telegram api: %v (%v)", resp["description"], resp["error_code"])
}

func (a *Adapter) apiMultipart(ctx context.Context, method string, fields map[string]string, fileField, fileName string, fileData []byte) (map[string]any, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	fw, err := w.CreateFormFile(fileField, fileName)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(fileData); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tgAPI+"/bot"+a.token+"/"+method, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	client := &http.Client{Timeout: 60 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	if err := checkTgResp(out); err != nil {
		return nil, err
	}
	return out, nil
}
