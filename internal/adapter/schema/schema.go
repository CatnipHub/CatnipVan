// Package schema embeds the per-adapter configuration manifests that drive the
// GUI's form-based bot editor and the server-side validation of bot configs.
//
// A manifest is plain data (files/<type>.json); loading it never executes any
// adapter code.
package schema

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
)

//go:embed files/*.json
var files embed.FS

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// UnmarshalJSON accepts both "ws" and {"value":"ws","label":"..."}.
func (o *Option) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		o.Value, o.Label = s, s
		return nil
	}
	type plain Option
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*o = Option(p)
	if o.Label == "" {
		o.Label = o.Value
	}
	return nil
}

type Field struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"` // text | secret | number | boolean | select | list
	Group       string   `json:"group,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Default     any      `json:"default,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Help        string   `json:"help,omitempty"`
	Pattern     string   `json:"pattern,omitempty"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	Advanced    bool     `json:"advanced,omitempty"`
	Options     []Option `json:"options,omitempty"`
}

type Group struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type Manifest struct {
	Version int     `json:"version"`
	Groups  []Group `json:"groups"`
	Fields  []Field `json:"fields"`
}

var (
	once  sync.Once
	cache map[string]*Manifest
)

func load() {
	cache = map[string]*Manifest{}
	ents, _ := files.ReadDir("files")
	for _, e := range ents {
		name := strings.TrimSuffix(e.Name(), ".json")
		raw, err := files.ReadFile("files/" + e.Name())
		if err != nil {
			continue
		}
		var m Manifest
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		cache[name] = &m
	}
}

// Get returns the manifest for an adapter type (nil if there is none).
func Get(adapterType string) *Manifest {
	once.Do(load)
	return cache[adapterType]
}

// Types lists adapter types that ship a manifest, sorted.
func Types() []string {
	once.Do(load)
	out := make([]string, 0, len(cache))
	for k := range cache {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Validate checks a bot config against its manifest and returns human-readable
// problems (empty slice = ok). ${ENV} placeholders are not format-checked.
func Validate(cfg map[string]any) []string {
	t, _ := cfg["type"].(string)
	m := Get(t)
	if m == nil {
		return nil
	}
	var problems []string
	for _, f := range m.Fields {
		label := f.Label
		if label == "" {
			label = f.Key
		}
		v, present := cfg[f.Key]
		if !present || v == nil || v == "" {
			if f.Required {
				problems = append(problems, label+" 必填")
			}
			continue
		}
		if list, ok := v.([]any); ok && len(list) == 0 {
			if f.Required {
				problems = append(problems, label+" 必填")
			}
			continue
		}
		if s, ok := v.(string); ok && strings.Contains(s, "${") {
			continue
		}
		switch f.Type {
		case "number":
			n, ok := toFloat(v)
			if !ok {
				problems = append(problems, label+" 必须是数字")
				continue
			}
			if f.Min != nil && n < *f.Min {
				problems = append(problems, fmt.Sprintf("%s 不能小于 %v", label, *f.Min))
			}
			if f.Max != nil && n > *f.Max {
				problems = append(problems, fmt.Sprintf("%s 不能大于 %v", label, *f.Max))
			}
		case "boolean":
			if _, ok := v.(bool); !ok {
				problems = append(problems, label+" 必须是布尔值")
			}
		case "select":
			if len(f.Options) > 0 {
				s := fmt.Sprint(v)
				found := false
				for _, o := range f.Options {
					if o.Value == s {
						found = true
						break
					}
				}
				if !found {
					vals := make([]string, 0, len(f.Options))
					for _, o := range f.Options {
						vals = append(vals, o.Value)
					}
					problems = append(problems, fmt.Sprintf("%s 只能是 %s", label, strings.Join(vals, " / ")))
				}
			}
		}
		if s, ok := v.(string); ok && f.Pattern != "" && len(f.Pattern) <= 200 && len(s) <= 10000 {
			if re, err := regexp.Compile(f.Pattern); err == nil && !re.MatchString(s) {
				problems = append(problems, fmt.Sprintf("%s 格式不符（应匹配 %s）", label, f.Pattern))
			}
		}
	}
	return problems
}

func toFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case string:
		var f float64
		if _, err := fmt.Sscanf(strings.TrimSpace(t), "%g", &f); err == nil {
			return f, true
		}
	}
	return 0, false
}
