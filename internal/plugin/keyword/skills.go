package keyword

import (
	"fmt"
	"sync"
)

// SkillsRegistry stores lightweight named handlers for bracket tags like [skill.name].
type SkillsRegistry struct {
	mu    sync.RWMutex
	names map[string]string // name -> description
}

var globalSkills = &SkillsRegistry{names: map[string]string{
	"ping": "reply pong",
	"help": "admin command summary",
}}

func (r *SkillsRegistry) Register(name, desc string) error {
	if name == "" {
		return fmt.Errorf("skill name required")
	}
	r.mu.Lock()
	r.names[name] = desc
	r.mu.Unlock()
	return nil
}

func (r *SkillsRegistry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.names))
	for k := range r.names {
		out = append(out, k)
	}
	return out
}

func (r *SkillsRegistry) Describe(name string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.names[name]
}
