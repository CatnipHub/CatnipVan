package qq

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"time"
)

func encPath(s string) string {
	return url.PathEscape(s)
}

func (a *Adapter) openapiCall(ctx context.Context, method, path string, body any, query map[string]any) (map[string]any, error) {
	var rdr io.Reader
	if body != nil && method != http.MethodGet && method != http.MethodDelete {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	u := openAPI + path
	if len(query) > 0 {
		q := url.Values{}
		for k, v := range query {
			if v == nil {
				continue
			}
			q.Set(k, fmt.Sprint(v))
		}
		if enc := q.Encode(); enc != "" {
			u += "?" + enc
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "QQBot "+a.accessToken)
	req.Header.Set("User-Agent", "CatnipVan/1.0")
	if body != nil && method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if len(raw) == 0 {
		if res.StatusCode >= 400 {
			return nil, fmt.Errorf("qq api http %d", res.StatusCode)
		}
		return map[string]any{"ok": true}, nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("qq api: invalid json: %s", string(raw))
	}
	if code, ok := out["code"].(float64); ok && int(code) != 0 {
		return nil, fmt.Errorf("qq api: %v", out["message"])
	}
	if res.StatusCode >= 400 {
		if out["message"] != nil {
			return nil, fmt.Errorf("qq api http %d: %v", res.StatusCode, out["message"])
		}
		return nil, fmt.Errorf("qq api http %d", res.StatusCode)
	}
	return out, nil
}

func (a *Adapter) openapi(ctx context.Context, method, path string, body any) (map[string]any, error) {
	return a.openapiCall(ctx, method, path, body, nil)
}

func (a *Adapter) openapiMultipart(ctx context.Context, method, apiPath string, fields map[string]string, fileField, fileName string, fileData []byte) (map[string]any, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if v == "" {
			continue
		}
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
	req, err := http.NewRequestWithContext(ctx, method, openAPI+apiPath, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "QQBot "+a.accessToken)
	req.Header.Set("User-Agent", "CatnipVan/1.0")
	req.Header.Set("Content-Type", w.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, fmt.Errorf("qq api: invalid json: %s", string(raw))
		}
	} else {
		out = map[string]any{}
	}
	if code, ok := out["code"].(float64); ok && int(code) != 0 {
		return nil, fmt.Errorf("qq api: %v", out["message"])
	}
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("qq api http %d: %v", res.StatusCode, out["message"])
	}
	return out, nil
}

func pickMemberIds(params map[string]any) []string {
	if v, ok := params["member_openids"].([]any); ok {
		out := make([]string, 0, len(v))
		for _, x := range v {
			out = append(out, fmt.Sprint(x))
		}
		return out
	}
	if v, ok := params["member_openids"].([]string); ok {
		return v
	}
	if s := fmt.Sprint(params["member_openid"]); s != "" && s != "<nil>" {
		return []string{s}
	}
	if s := fmt.Sprint(params["user_id"]); s != "" && s != "<nil>" {
		return []string{s}
	}
	return nil
}

func paramStr(params map[string]any, keys ...string) string {
	for _, k := range keys {
		if v := params[k]; v != nil && fmt.Sprint(v) != "" && fmt.Sprint(v) != "<nil>" {
			return fmt.Sprint(v)
		}
	}
	return ""
}

func muteOpAdd() string    { return "0" }
func muteOpUpdate() string { return "1" }
func muteOpDel() string    { return "2" }

func (a *Adapter) setGroupMute(ctx context.Context, params map[string]any, op string) (any, error) {
	gid := paramStr(params, "group_id", "group_openid")
	ids := pickMemberIds(params)
	if gid == "" || len(ids) == 0 {
		return nil, fmt.Errorf("qq: group mute needs group_id and member_openid(s)")
	}
	seconds := 600
	if v, ok := params["duration"].(float64); ok {
		seconds = int(v)
	} else if v, ok := params["mute_seconds"].(float64); ok {
		seconds = int(v)
	} else if v, ok := params["seconds"].(float64); ok {
		seconds = int(v)
	}
	var members []map[string]any
	for _, id := range ids {
		item := map[string]any{"op": op, "member_openid": id}
		if op != muteOpDel() {
			item["mute_expire_at"] = time.Now().Add(time.Duration(seconds) * time.Second).UTC().Format(time.RFC3339)
		} else {
			item["mute_expire_at"] = ""
		}
		members = append(members, item)
	}
	return a.openapi(ctx, http.MethodPost, "/v2/groups/"+encPath(gid)+"/restrict_chat_setting", map[string]any{"members": members})
}
