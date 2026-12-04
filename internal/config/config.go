package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Config struct {
	RPC       RPCConfig     `json:"rpc"`
	Host      HostConfig    `json:"host"`
	HotReload bool          `json:"hotReload"`
	Bots      []BotConfig   `json:"bots"`
	Keyword   KeywordConfig `json:"keyword"`
	TxtLex    TxtLexConfig  `json:"txtlex"`
	DataDir   string        `json:"dataDir"`
	// Market sources (JSON catalog URLs); empty = not configured.
	AdapterAPI string   `json:"adapterApi,omitempty"`
	PluginAPI  string   `json:"pluginApi,omitempty"`
	AI         AIConfig `json:"ai"`
}

// AIConfig configures the OpenAI-compatible endpoint used by the workshop's
// "AI generate" feature. APIKey is never returned to the GUI.
type AIConfig struct {
	Enable      *bool  `json:"enable,omitempty"`
	BaseURL     string `json:"baseUrl,omitempty"`
	Model       string `json:"model,omitempty"`
	APIKey      string `json:"apiKey,omitempty"`
	MaxAttempts *int   `json:"maxAttempts,omitempty"`
	TimeoutMs   int    `json:"timeoutMs,omitempty"`
}

type RPCConfig struct {
	// Listen: unix:///path or tcp://127.0.0.1:17888 or pipe:\\.\pipe\catnipvan (windows)
	Listen string `json:"listen"`
}

type HostConfig struct {
	Enable    bool   `json:"enable"`
	Binary    string `json:"binary"` // path to catnipvan-host.exe
	PluginDir string `json:"pluginDir"`
}

type BotConfig struct {
	BotID      string         `json:"botId"`
	Type       string         `json:"type"`
	Enable     bool           `json:"enable"`
	IgnoreSelf bool           `json:"ignoreSelf"`
	Extra      map[string]any `json:"-"`
}

type KeywordConfig struct {
	Enable  bool   `json:"enable"`
	DataDir string `json:"dataDir"`
}

type TxtLexConfig struct {
	Enable  bool   `json:"enable"`
	LexDir  string `json:"lexDir"`
	DataDir string `json:"dataDir"`
}

var envPattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

func Default() *Config {
	return &Config{
		RPC:       RPCConfig{Listen: defaultListen()},
		Host:      HostConfig{Enable: false, Binary: "catnipvan-host", PluginDir: "plugins/native"},
		HotReload: true,
		Bots: []BotConfig{{
			BotID: "Sandbox", Type: "sandbox", Enable: true, IgnoreSelf: true,
			Extra: map[string]any{"port": float64(7799)},
		}},
		Keyword: KeywordConfig{Enable: true, DataDir: "data/keyword"},
		TxtLex:  TxtLexConfig{Enable: true, LexDir: "data/txt", DataDir: "data/txt-store"},
		DataDir: "data",
	}
}

func defaultListen() string {
	// TCP loopback works for Electron GUI on all platforms (incl. Windows).
	return "tcp://127.0.0.1:17888"
}

func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	expanded := expandEnv(string(raw))
	var root map[string]json.RawMessage
	if err := json.Unmarshal([]byte(expanded), &root); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	cfg := Default()
	if err := json.Unmarshal([]byte(expanded), cfg); err != nil {
		return nil, err
	}
	// Preserve per-bot unknown fields into Extra
	var botRaws []json.RawMessage
	if br, ok := root["bots"]; ok {
		_ = json.Unmarshal(br, &botRaws)
		for i := range cfg.Bots {
			if i >= len(botRaws) {
				break
			}
			var m map[string]any
			_ = json.Unmarshal(botRaws[i], &m)
			delete(m, "botId")
			delete(m, "type")
			delete(m, "enable")
			delete(m, "ignoreSelf")
			cfg.Bots[i].Extra = m
			if _, ok := m["ignoreSelf"]; !ok {
				cfg.Bots[i].IgnoreSelf = true
			}
		}
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "data"
	}
	if cfg.RPC.Listen == "" {
		cfg.RPC.Listen = defaultListen()
	}
	return cfg, nil
}

func (c *Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Merge Extra back into bots for round-trip
	type outBot map[string]any
	bots := make([]outBot, 0, len(c.Bots))
	for _, b := range c.Bots {
		m := outBot{}
		for k, v := range b.Extra {
			m[k] = v
		}
		m["botId"] = b.BotID
		m["type"] = b.Type
		m["enable"] = b.Enable
		m["ignoreSelf"] = b.IgnoreSelf
		bots = append(bots, m)
	}
	out := map[string]any{
		"rpc":       c.RPC,
		"host":      c.Host,
		"hotReload": c.HotReload,
		"bots":      bots,
		"keyword":   c.Keyword,
		"txtlex":    c.TxtLex,
		"dataDir":   c.DataDir,
		"ai":        c.AI,
	}
	if c.AdapterAPI != "" {
		out["adapterApi"] = c.AdapterAPI
	}
	if c.PluginAPI != "" {
		out["pluginApi"] = c.PluginAPI
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

func expandEnv(s string) string {
	return envPattern.ReplaceAllStringFunc(s, func(m string) string {
		sub := envPattern.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		if v, ok := os.LookupEnv(sub[1]); ok {
			// JSON-escape
			b, _ := json.Marshal(v)
			return strings.Trim(string(b), `"`)
		}
		return m
	})
}

func EnsureExample(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	cfg := Default()
	return cfg.Save(path)
}
