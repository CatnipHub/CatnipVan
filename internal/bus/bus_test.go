package bus

import (
	"testing"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

func TestBusEmitAll(t *testing.T) {
	b := New()
	n := 0
	b.On("*", func(ev *message.Event) { n++ })
	b.On(message.PostPrivateMessage, func(ev *message.Event) { n++ })
	b.Emit(message.PostPrivateMessage, &message.Event{PostType: message.PostPrivateMessage})
	if n != 2 {
		t.Fatalf("expected 2 handlers, got %d", n)
	}
}

func TestBusFailSoft(t *testing.T) {
	b := New()
	ok := false
	b.On("*", func(ev *message.Event) { panic("boom") })
	b.On("*", func(ev *message.Event) { ok = true })
	b.Emit("x", &message.Event{})
	if !ok {
		t.Fatal("second handler should still run")
	}
	if b.ErrorCount() < 1 {
		t.Fatal("expected error count")
	}
}
