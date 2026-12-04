package rpc

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/logx"
	"github.com/Van-Zone/CatnipVan/internal/runtime"
)

type Request struct {
	ID     any            `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
}

type Response struct {
	ID     any    `json:"id"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

// client wraps a connection with a write lock so that responses and pushed
// events never interleave on the wire.
type client struct {
	conn net.Conn
	wmu  sync.Mutex
}

func (c *client) writeLine(b []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := c.conn.Write(append(b, '\n'))
	return err
}

type Server struct {
	RT      *runtime.Runtime
	Log     *logx.Logger
	CfgPath string
	mu      sync.Mutex
	subs    map[*client]struct{}
	started time.Time
}

func New(rt *runtime.Runtime, log *logx.Logger, cfgPath string) *Server {
	s := &Server{RT: rt, Log: log, CfgPath: cfgPath, subs: make(map[*client]struct{}), started: time.Now()}
	registerCore()
	return s
}

func (s *Server) ListenAndServe(ctx context.Context, listen string) error {
	ln, err := listenAddr(listen)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	s.Log.Info("rpc listening", map[string]any{"addr": listen})

	// fan-out log entries and message stream entries
	go func() {
		ch := s.Log.Subscribe(256)
		for {
			select {
			case <-ctx.Done():
				return
			case e := <-ch:
				s.broadcast(map[string]any{"method": "event.log", "params": e})
			}
		}
	}()
	s.RT.Messages.OnEntry(func(e runtime.MsgEntry) {
		s.broadcast(map[string]any{"method": "event.message", "params": e})
	})

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				return err
			}
		}
		c := &client{conn: conn}
		s.mu.Lock()
		s.subs[c] = struct{}{}
		s.mu.Unlock()
		go s.serveConn(ctx, c)
	}
}

func (s *Server) serveConn(ctx context.Context, c *client) {
	defer func() {
		s.mu.Lock()
		delete(s.subs, c)
		s.mu.Unlock()
		_ = c.conn.Close()
	}()
	r := bufio.NewReaderSize(c.conn, 1<<20)
	dec := json.NewDecoder(r)
	for {
		var req Request
		if err := dec.Decode(&req); err != nil {
			return
		}
		// Each request runs in its own goroutine: slow calls (AI, market
		// install) must not block the rest of the GUI.
		go func(req Request) {
			res := s.handle(ctx, req)
			if b, err := json.Marshal(res); err == nil {
				_ = c.writeLine(b)
			}
		}(req)
	}
}

func (s *Server) handle(ctx context.Context, req Request) (res Response) {
	defer func() {
		if r := recover(); r != nil {
			res = Response{ID: req.ID, Error: fmt.Sprintf("internal error: %v", r)}
		}
	}()
	if req.Params == nil {
		req.Params = map[string]any{}
	}
	hmu.RLock()
	h, ok := methodHandlers[req.Method]
	hmu.RUnlock()
	if !ok {
		return Response{ID: req.ID, Error: fmt.Sprintf("unknown method: %s", req.Method)}
	}
	v, err := h(ctx, s, req.Params)
	if err != nil {
		return Response{ID: req.ID, Error: err.Error()}
	}
	return Response{ID: req.ID, Result: v}
}

type Handler func(ctx context.Context, s *Server, params map[string]any) (any, error)

var (
	hmu            sync.RWMutex
	methodHandlers = map[string]Handler{}
)

// Register adds an RPC method (plugins call this from Start).
func Register(method string, h Handler) {
	hmu.Lock()
	methodHandlers[method] = h
	hmu.Unlock()
}

func (s *Server) broadcast(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.mu.Lock()
	cs := make([]*client, 0, len(s.subs))
	for c := range s.subs {
		cs = append(cs, c)
	}
	s.mu.Unlock()
	for _, c := range cs {
		_ = c.writeLine(append([]byte(nil), data...))
	}
}
