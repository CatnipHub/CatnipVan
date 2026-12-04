package wsjson

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/coder/websocket"
)

type Conn struct {
	mu sync.Mutex
	c  *websocket.Conn
}

func Wrap(c *websocket.Conn) *Conn {
	return &Conn{c: c}
}

func (w *Conn) WriteJSON(ctx context.Context, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.c.Write(ctx, websocket.MessageText, b)
}

func (w *Conn) ReadJSON(ctx context.Context, v any) error {
	_, b, err := w.c.Read(ctx)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (w *Conn) Close(code websocket.StatusCode, reason string) {
	w.c.Close(code, reason)
}

func (w *Conn) Raw() *websocket.Conn { return w.c }
