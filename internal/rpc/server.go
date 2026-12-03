package rpc

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"sync"

	"github.com/Van-Zone/CatnipVan/internal/config"
	"github.com/Van-Zone/CatnipVan/internal/logx"
	"github.com/Van-Zone/CatnipVan/internal/message"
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

type Server struct {
	RT   *runtime.Runtime
	Log  *logx.Logger
	CfgPath string
	mu   sync.Mutex
	subs map[net.Conn]struct{}
}

func New(rt *runtime.Runtime, log *logx.Logger, cfgPath string) *Server {
	return &Server{RT: rt, Log: log, CfgPath: cfgPath, subs: make(map[net.Conn]struct{})}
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

	// fan-out log entries
	go func() {
		ch := s.Log.Subscribe(64)
		for {
			select {
			case <-ctx.Done():
				return
			case e := <-ch:
				s.broadcast(map[string]any{"method": "event.log", "params": e})
			}
		}
	}()
	s.RT.Bus.On("*", func(ev *message.Event) {
		s.broadcast(map[string]any{"method": "event.bot", "params": ev})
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
		s.mu.Lock()
		s.subs[conn] = struct{}{}
		s.mu.Unlock()
		go s.serveConn(ctx, conn)
	}
}

func (s *Server) serveConn(ctx context.Context, conn net.Conn) {
	defer func() {
		s.mu.Lock()
		delete(s.subs, conn)
		s.mu.Unlock()
		_ = conn.Close()
	}()
	dec := json.NewDecoder(conn)
	enc := json.NewEncoder(conn)
	for {
		var req Request
		if err := dec.Decode(&req); err != nil {
			return
		}
		res := s.handle(ctx, req)
		_ = enc.Encode(res)
	}
}

func (s *Server) handle(ctx context.Context, req Request) Response {
	switch req.Method {
	case "ping":
		return Response{ID: req.ID, Result: "pong"}
	case "status":
		return Response{ID: req.ID, Result: map[string]any{
			"bots":          s.RT.ListBots(),
			"adapterTypes":  s.RT.AdapterTypes(),
			"logs":          s.Log.Recent(100),
			"hostEnabled":   s.RT.Cfg.Host.Enable,
			"keyword":       s.RT.Cfg.Keyword,
			"txtlex":        s.RT.Cfg.TxtLex,
		}}
	case "config.get":
		return Response{ID: req.ID, Result: s.RT.Cfg}
	case "config.save":
		raw, _ := json.Marshal(req.Params["config"])
		tmp := s.CfgPath + ".tmp"
		if err := os.WriteFile(tmp, raw, 0o600); err != nil {
			return Response{ID: req.ID, Error: err.Error()}
		}
		cfg, err := config.Load(tmp)
		if err != nil {
			return Response{ID: req.ID, Error: err.Error()}
		}
		if err := cfg.Save(s.CfgPath); err != nil {
			return Response{ID: req.ID, Error: err.Error()}
		}
		_ = os.Remove(tmp)
		return Response{ID: req.ID, Result: true}
	case "bots.list":
		return Response{ID: req.ID, Result: s.RT.ListBots()}
	case "send":
		botID, _ := req.Params["botId"].(string)
		scene, _ := req.Params["scene"].(string)
		id, _ := req.Params["id"].(string)
		text, _ := req.Params["text"].(string)
		ad, ok := s.RT.GetBot(botID)
		if !ok {
			return Response{ID: req.ID, Error: "bot not found"}
		}
		res, err := ad.SendUnified(ctx, message.SendTarget{Scene: scene, ID: id}, message.Normalize(text), message.SendOptions{})
		if err != nil {
			return Response{ID: req.ID, Error: err.Error()}
		}
		return Response{ID: req.ID, Result: res}
	default:
		// plugin-specific methods registered via handlers map extension point
		if h, ok := methodHandlers[req.Method]; ok {
			v, err := h(ctx, s, req.Params)
			if err != nil {
				return Response{ID: req.ID, Error: err.Error()}
			}
			return Response{ID: req.ID, Result: v}
		}
		return Response{ID: req.ID, Error: fmt.Sprintf("unknown method: %s", req.Method)}
	}
}

type Handler func(ctx context.Context, s *Server, params map[string]any) (any, error)

var methodHandlers = map[string]Handler{}

func Register(method string, h Handler) {
	methodHandlers[method] = h
}

func (s *Server) broadcast(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	data = append(data, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.subs {
		_, _ = c.Write(data)
	}
}

