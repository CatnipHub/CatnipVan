package bus

import (
	"fmt"
	"sync"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

type Handler func(ev *message.Event)

// Bus is a fail-soft synchronous event bus.
type Bus struct {
	mu       sync.RWMutex
	handlers map[string][]Handler
	all      []Handler
	errors   int64
	lastErr  string
}

func New() *Bus {
	return &Bus{handlers: make(map[string][]Handler)}
}

func (b *Bus) On(name string, h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if name == "*" {
		b.all = append(b.all, h)
		return
	}
	b.handlers[name] = append(b.handlers[name], h)
}

func (b *Bus) Emit(name string, ev *message.Event) {
	b.mu.RLock()
	hs := append([]Handler{}, b.handlers[name]...)
	all := append([]Handler{}, b.all...)
	b.mu.RUnlock()
	run := func(h Handler) {
		defer func() {
			if r := recover(); r != nil {
				b.mu.Lock()
				b.errors++
				b.lastErr = fmt.Sprint(r)
				b.mu.Unlock()
			}
		}()
		h(ev)
	}
	for _, h := range hs {
		run(h)
	}
	for _, h := range all {
		run(h)
	}
}

func (b *Bus) ErrorCount() int64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.errors
}

// LastError returns the text of the most recent recovered handler panic.
func (b *Bus) LastError() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.lastErr
}
