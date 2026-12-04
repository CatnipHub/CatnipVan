// Package ai is a minimal OpenAI-compatible chat client for the lexicon
// workshop. The API key is only ever used server-side and never returned.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/config"
)

// Preset is a suggestion shown in the GUI; nothing is hard-wired.
type Preset struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	BaseURL string `json:"baseUrl"`
	Model   string `json:"model"`
	Note    string `json:"note"`
}

var Presets = []Preset{
	{"deepseek", "DeepSeek", "https://api.deepseek.com/v1", "deepseek-chat", "便宜、代码质量稳"},
	{"zhipu", "智谱 BigModel", "https://open.bigmodel.cn/api/paas/v4", "glm-4.5", "国内直连、速度快"},
	{"openai", "OpenAI", "https://api.openai.com/v1", "gpt-4o-mini", "需要能访问 api.openai.com"},
}

// Pasted URLs often carry zero-width characters that silently break requests.
var invisible = strings.NewReplacer("\u200b", "", "\u200c", "", "\u200d", "", "\u2060", "", "\ufeff", "", "\u00a0", "", "\u200e", "", "\u200f", "")

func clean(s string) string { return strings.TrimSpace(invisible.Replace(s)) }

// Status describes the AI config for the GUI (no key material).
type Status struct {
	Configured  bool     `json:"configured"`
	Enabled     bool     `json:"enabled"`
	BaseURL     string   `json:"baseUrl"`
	Model       string   `json:"model"`
	MaxAttempts int      `json:"maxAttempts"`
	TimeoutMs   int      `json:"timeoutMs"`
	KeySet      bool     `json:"keySet"`
	Reason      string   `json:"reason"`
	Presets     []Preset `json:"presets"`
}

func attempts(c config.AIConfig) int {
	if c.MaxAttempts != nil && *c.MaxAttempts >= 0 && *c.MaxAttempts <= 5 {
		return *c.MaxAttempts
	}
	return 2
}

func timeout(c config.AIConfig) time.Duration {
	if c.TimeoutMs >= 3000 {
		return time.Duration(c.TimeoutMs) * time.Millisecond
	}
	return 60 * time.Second
}

func keyOK(k string) bool { return k != "" && !strings.HasPrefix(k, "${") }

// Describe summarises c.
func Describe(c config.AIConfig) Status {
	base, model, key := clean(c.BaseURL), clean(c.Model), clean(c.APIKey)
	enabled := c.Enable == nil || *c.Enable
	var missing []string
	if base == "" {
		missing = append(missing, "baseUrl")
	}
	if model == "" {
		missing = append(missing, "model")
	}
	if !keyOK(key) {
		missing = append(missing, "apiKey")
	}
	st := Status{
		Configured: len(missing) == 0, Enabled: enabled, BaseURL: base, Model: model,
		MaxAttempts: attempts(c), TimeoutMs: int(timeout(c) / time.Millisecond),
		KeySet: keyOK(key), Presets: Presets,
	}
	switch {
	case len(missing) > 0:
		st.Reason = "还没配置：缺 " + strings.Join(missing, "、")
	case !enabled:
		st.Reason = "AI 写词库已关闭"
	default:
		st.Reason = "已配置"
	}
	return st
}

// Patch applies a GUI submission to c after validating it. Unset fields in
// raw are left untouched; an empty apiKey keeps the stored key.
func Patch(c config.AIConfig, raw map[string]any) (config.AIConfig, error) {
	changed := false
	if v, ok := raw["enable"].(bool); ok {
		c.Enable = &v
		changed = true
	}
	if v, ok := raw["baseUrl"]; ok {
		s, isStr := v.(string)
		if !isStr {
			return c, errors.New("baseUrl 必须是字符串")
		}
		s = strings.TrimRight(clean(s), "/")
		if s == "" {
			return c, errors.New("baseUrl 不能为空（例：https://api.deepseek.com/v1）")
		}
		if !regexp.MustCompile(`(?i)^https?://\S+$`).MatchString(s) {
			return c, errors.New("baseUrl 必须以 http:// 或 https:// 开头")
		}
		c.BaseURL, changed = s, true
	}
	if v, ok := raw["model"]; ok {
		s, isStr := v.(string)
		if !isStr {
			return c, errors.New("model 必须是字符串")
		}
		s = clean(s)
		if s == "" {
			return c, errors.New("model 不能为空（例：deepseek-chat）")
		}
		if len([]rune(s)) > 100 {
			return c, errors.New("model 太长（最多 100 个字符）")
		}
		c.Model, changed = s, true
	}
	if v, ok := raw["apiKey"]; ok {
		s, isStr := v.(string)
		if !isStr {
			return c, errors.New("apiKey 必须是字符串")
		}
		s = clean(s)
		if s != "" && s != "********" {
			if len(s) > 400 {
				return c, errors.New("apiKey 太长（最多 400 个字符）")
			}
			if regexp.MustCompile(`\s`).MatchString(s) {
				return c, errors.New("apiKey 里不能有空格或换行")
			}
			c.APIKey, changed = s, true
		}
	}
	if v, ok := raw["maxAttempts"].(float64); ok {
		n := int(v)
		if float64(n) != v || n < 0 || n > 5 {
			return c, errors.New("maxAttempts 只能是 0-5 的整数")
		}
		c.MaxAttempts, changed = &n, true
	}
	if v, ok := raw["timeoutMs"].(float64); ok {
		n := int(v)
		if float64(n) != v || n < 3000 || n > 300000 {
			return c, errors.New("timeoutMs 只能是 3000-300000 的整数")
		}
		c.TimeoutMs, changed = n, true
	}
	if !changed {
		return c, errors.New("没有要保存的字段")
	}
	return c, nil
}

// Message is a chat message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func endpoint(base string) string {
	b := strings.TrimRight(clean(base), "/")
	if strings.HasSuffix(b, "/chat/completions") {
		return b
	}
	return b + "/chat/completions"
}

var (
	thinkRe  = regexp.MustCompile(`(?is)<think[^>]*>.*?</think>`)
	reasonRe = regexp.MustCompile(`(?is)<reasoning[^>]*>.*?</reasoning>`)
)

// StripThinking removes reasoning sections some models inline in content.
func StripThinking(s string) string {
	t := thinkRe.ReplaceAllString(s, "")
	t = reasonRe.ReplaceAllString(t, "")
	if i := strings.LastIndex(t, "</think>"); i >= 0 {
		t = t[i+len("</think>"):]
	}
	return strings.TrimSpace(t)
}

var httpClient = &http.Client{}

// Chat performs one non-streaming completion.
func Chat(ctx context.Context, c config.AIConfig, msgs []Message, limit time.Duration) (string, error) {
	st := Describe(c)
	if !st.Configured {
		return "", errors.New(st.Reason)
	}
	if limit <= 0 {
		limit = timeout(c)
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	body, _ := json.Marshal(map[string]any{
		"model": st.Model, "messages": msgs, "temperature": 0.2, "stream": false,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint(st.BaseURL), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+clean(c.APIKey))
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", redact(err.Error(), c.APIKey)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error any `json:"error"`
	}
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode/100 != 2 {
		detail := strings.TrimSpace(string(raw))
		if m, ok := out.Error.(map[string]any); ok {
			if s, ok := m["message"].(string); ok {
				detail = s
			}
		} else if s, ok := out.Error.(string); ok {
			detail = s
		}
		if r := []rune(detail); len(r) > 200 {
			detail = string(r[:200])
		}
		return "", redact(fmt.Sprintf("HTTP %d：%s", resp.StatusCode, detail), c.APIKey)
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", errors.New("模型返回了空内容")
	}
	return out.Choices[0].Message.Content, nil
}

func redact(msg, key string) error {
	if k := clean(key); len(k) >= 6 {
		msg = strings.ReplaceAll(msg, k, "***")
	}
	return errors.New(msg)
}
