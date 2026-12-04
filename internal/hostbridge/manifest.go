package hostbridge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type manifestPlugin struct {
	File   string   `json:"file"`
	Engine string   `json:"engine"` // mc | xlz
	Bots   []string `json:"bots,omitempty"`
	QQ     string   `json:"qq,omitempty"`
	Nick   string   `json:"nick,omitempty"`
	Data   string   `json:"dataDir,omitempty"`
}

type manifestFile struct {
	Plugins []manifestPlugin `json:"plugins"`
}

type pluginBinding struct {
	DLL    string
	Engine string
	BotID  string
	QQ     string
	Nick   string
	Data   string
}

func detectEngine(name string) string {
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, "xlz_") {
		return "xlz"
	}
	if strings.HasPrefix(lower, "mc_") {
		return "mc"
	}
	return ""
}

func listBindings(pluginDir string, enabledBots []string) ([]pluginBinding, error) {
	var out []pluginBinding
	mPath := filepath.Join(pluginDir, "manifest.json")
	if raw, err := os.ReadFile(mPath); err == nil {
		var mf manifestFile
		if err := json.Unmarshal(raw, &mf); err != nil {
			return nil, err
		}
		for _, p := range mf.Plugins {
			engine := p.Engine
			if engine == "" {
				engine = detectEngine(p.File)
			}
			bots := p.Bots
			if len(bots) == 0 {
				bots = enabledBots
			}
			dll := p.File
			if !filepath.IsAbs(dll) {
				dll = filepath.Join(pluginDir, dll)
			}
			for _, b := range bots {
				out = append(out, pluginBinding{
					DLL: dll, Engine: engine, BotID: b, QQ: p.QQ, Nick: p.Nick, Data: p.Data,
				})
			}
		}
		return out, nil
	}

	entries, err := os.ReadDir(pluginDir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".dll") {
			continue
		}
		engine := detectEngine(e.Name())
		if engine == "" {
			engine = "mc"
		}
		dll := filepath.Join(pluginDir, e.Name())
		for _, b := range enabledBots {
			out = append(out, pluginBinding{DLL: dll, Engine: engine, BotID: b})
		}
	}
	return out, nil
}
