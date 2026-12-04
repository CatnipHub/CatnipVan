package hostbridge

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter"
	"github.com/Van-Zone/CatnipVan/internal/logx"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

type hostProcess interface {
	Stdin() io.Writer
	Stdout() io.Reader
	Wait() error
	Kill() error
}

type Session struct {
	BotID    string
	Engine   string
	DLL      string
	Plugin   manifestPlugin
	binary   string
	dataRoot string
	log      *logx.Logger
	ad       adapter.Adapter

	proc hostProcess
	idm  *IdMap
	aiqq string

	mu     sync.Mutex
	ready  bool
	inCh   chan map[string]any
	stopCh chan struct{}
}

func newSession(binary, dataRoot string, bind pluginBinding, ad adapter.Adapter, log *logx.Logger) *Session {
	return &Session{
		BotID:    bind.BotID,
		Engine:   bind.Engine,
		DLL:      bind.DLL,
		binary:   binary,
		dataRoot: dataRoot,
		log:      log,
		ad:       ad,
		inCh:     make(chan map[string]any, 32),
		stopCh:   make(chan struct{}),
		aiqq:     bind.QQ,
		Plugin:   manifestPlugin{File: filepath.Base(bind.DLL), Engine: bind.Engine, QQ: bind.QQ, Nick: bind.Nick, Data: bind.Data},
	}
}

func (s *Session) Start(ctx context.Context) error {
	if !hostAvailable() {
		return nil
	}
	qq := s.aiqq
	if qq == "" {
		qq = s.ad.SelfID()
	}
	if qq == "" {
		qq = hashToNumber("bot:" + s.BotID)
	}
	s.aiqq = qq

	idmapPath := filepath.Join(s.dataRoot, "idmap.json")
	idm, err := NewIdMap(idmapPath, qq)
	if err != nil {
		return err
	}
	s.idm = idm

	workDir := filepath.Join(s.dataRoot, "host", s.BotID, strings.TrimSuffix(filepath.Base(s.DLL), ".dll"))
	_ = os.MkdirAll(workDir, 0o755)

	args := []string{"--engine", s.Engine, "--plugin", s.DLL, "--qq", qq}
	if s.Plugin.Nick != "" {
		args = append(args, "--nick", s.Plugin.Nick)
	}
	if s.Engine == "xlz" {
		data := s.Plugin.Data
		if data == "" {
			data = filepath.Join(workDir, "xlz-data")
		}
		args = append(args, "--data", data)
	}

	proc, err := startHostProcess(ctx, s.binary, args, workDir)
	if err != nil {
		return err
	}
	s.proc = proc

	go s.readLoop(proc.Stdout())
	go s.writeLoop()
	go func() {
		_ = proc.Wait()
		close(s.stopCh)
	}()

	deadline := time.Now().Add(20 * time.Second)
	for !s.isReady() {
		if time.Now().After(deadline) {
			return fmt.Errorf("host not ready within 20s")
		}
		select {
		case <-s.stopCh:
			return fmt.Errorf("host exited before ready")
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil
}

func (s *Session) isReady() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ready
}

func (s *Session) readLoop(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue
		}
		s.handleHostLine(msg)
	}
}

func (s *Session) handleHostLine(msg map[string]any) {
	typ, _ := msg["type"].(string)
	switch typ {
	case "ready":
		s.mu.Lock()
		s.ready = true
		s.mu.Unlock()
		s.log.Info("native plugin ready", map[string]any{"botId": s.BotID, "dll": filepath.Base(s.DLL), "name": msg["name"]})
	case "log":
		s.log.Info("host plugin", map[string]any{"botId": s.BotID, "msg": msg["msg"]})
	case "send_group", "send_private", "send_temp", "api_call":
		go s.fulfill(msg)
	default:
	}
}

func (s *Session) fulfill(msg map[string]any) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	typ, _ := msg["type"].(string)
	reqID, _ := msg["id"].(string)
	result := map[string]any{"type": "api_result", "id": reqID, "ok": false}

	switch typ {
	case "send_group":
		grp := fmt.Sprint(msg["group"])
		scene, id, ok := s.idm.ToTarget(grp, "group")
		if !ok {
			scene, id = "group", grp
		}
		text := fmt.Sprint(msg["msg"])
		_, err := s.ad.SendUnified(ctx, message.SendTarget{Scene: scene, ID: id}, message.Normalize(text), message.SendOptions{})
		if err == nil {
			result["ok"] = true
			result["bool"] = true
		} else {
			result["error"] = err.Error()
		}
	case "send_private":
		usr := fmt.Sprint(msg["user"])
		scene, id, ok := s.idm.ToTarget(usr, "private")
		if !ok {
			scene, id = "private", usr
		}
		text := fmt.Sprint(msg["msg"])
		_, err := s.ad.SendUnified(ctx, message.SendTarget{Scene: scene, ID: id}, message.Normalize(text), message.SendOptions{})
		if err == nil {
			result["ok"] = true
			result["bool"] = true
		} else {
			result["error"] = err.Error()
		}
	case "send_temp":
		grp := fmt.Sprint(msg["group"])
		usr := fmt.Sprint(msg["user"])
		_, gid, _ := s.idm.ToTarget(grp, "group")
		if gid == "" {
			gid = grp
		}
		_, uid, _ := s.idm.ToTarget(usr, "private")
		if uid == "" {
			uid = usr
		}
		text := fmt.Sprint(msg["msg"])
		_ = gid
		_, err := s.ad.SendUnified(ctx, message.SendTarget{Scene: "private", ID: uid}, message.Normalize(text), message.SendOptions{})
		if err == nil {
			result["ok"] = true
			result["bool"] = true
		} else {
			result["error"] = err.Error()
		}
	case "api_call":
		apiName, _ := msg["api"].(string)
		params, _ := msg["params"].(map[string]any)
		ok, val, kind, err := s.dispatchAPI(ctx, apiName, params)
		result["ok"] = ok
		if err != nil {
			result["error"] = err.Error()
		}
		if ok {
			switch kind {
			case "bool":
				result["bool"] = val == "true"
			case "int":
				if n, e := strconv.ParseInt(val, 10, 64); e == nil {
					result["int"] = int(n)
				}
			case "int64":
				if n, e := strconv.ParseInt(val, 10, 64); e == nil {
					result["int64"] = n
				}
			default:
				if val != "" {
					result["str"] = val
					result["value"] = val
				}
			}
		}
	}
	if reqID != "" {
		s.writeJSON(result)
	}
}

func (s *Session) dispatchAPI(ctx context.Context, name string, params map[string]any) (ok bool, val, kind string, err error) {
	if params == nil {
		params = map[string]any{}
	}
	switch name {
	case "禁言群成员":
		gid := pickInt64(params, "1", "group")
		uid := pickInt64(params, "0", "user")
		mins := pickInt(params, "2", "duration")
		_, err = s.ad.CallAPI(ctx, "set_group_ban", map[string]any{
			"group_id": gid, "user_id": uid, "duration": mins * 60,
		})
		return err == nil, "", "bool", err
	case "全群禁言":
		gid := pickInt64(params, "0", "group")
		on := pickInt(params, "1", "enable") != 0
		_, err = s.ad.CallAPI(ctx, "set_group_whole_ban", map[string]any{"group_id": gid, "enable": on})
		return err == nil, "", "bool", err
	case "删除群成员", "批量踢人":
		gid := pickInt64(params, "0", "group")
		uid := pickInt64(params, "1", "user")
		_, err = s.ad.CallAPI(ctx, "set_group_kick", map[string]any{"group_id": gid, "user_id": uid})
		return err == nil, "", "bool", err
	case "撤回群聊消息":
		gid := pickInt64(params, "0", "group")
		_ = gid
		mid := pickInt64(params, "2", "message_id")
		_, err = s.ad.CallAPI(ctx, "delete_msg", map[string]any{"message_id": mid})
		if err == nil {
			return true, "1", "str", nil
		}
		return false, "0", "str", err
	case "撤回私聊消息":
		mid := pickInt64(params, "1", "message_id")
		_, err = s.ad.CallAPI(ctx, "delete_msg", map[string]any{"message_id": mid})
		if err == nil {
			return true, "1", "str", nil
		}
		return false, "0", "str", err
	case "取昵称":
		qq := pickString(params, "0", "user_id")
		v, err := s.ad.CallAPI(ctx, "get_stranger_info", map[string]any{"user_id": qq})
		if err != nil {
			return false, "", "str", err
		}
		if m, ok := v.(map[string]any); ok {
			if n, ok := m["nickname"].(string); ok {
				return true, n, "str", nil
			}
		}
		return false, "", "str", fmt.Errorf("unsupported")
	case "取群名称":
		gid := pickString(params, "0", "group_id")
		v, err := s.ad.CallAPI(ctx, "get_group_info", map[string]any{"group_id": gid})
		if err != nil {
			return false, "", "str", err
		}
		if m, ok := v.(map[string]any); ok {
			if n, ok := m["group_name"].(string); ok {
				return true, n, "str", nil
			}
		}
		return false, "", "str", fmt.Errorf("unsupported")
	default:
		return false, "", "", fmt.Errorf("unsupported")
	}
}

func pickString(p map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := p[k]; ok {
			return fmt.Sprint(v)
		}
	}
	return ""
}

func pickInt64(p map[string]any, keys ...string) int64 {
	s := pickString(p, keys...)
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func pickInt(p map[string]any, keys ...string) int {
	s := pickString(p, keys...)
	n, _ := strconv.Atoi(s)
	return n
}

func (s *Session) writeLoop() {
	for {
		select {
		case <-s.stopCh:
			return
		case msg := <-s.inCh:
			s.writeJSON(msg)
		}
	}
}

func (s *Session) writeJSON(v map[string]any) {
	if s.proc == nil {
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	_, _ = io.WriteString(s.proc.Stdin(), string(data)+"\n")
}

func (s *Session) PushEvent(ev *message.Event) {
	if !s.isReady() {
		return
	}
	var payload map[string]any
	switch ev.PostType {
	case message.PostGroupMessage:
		payload = map[string]any{
			"type":      "group_msg",
			"group":     s.idm.ToNumber("group", ev.GroupID),
			"user":      s.idm.ToNumber("private", ev.UserID),
			"msg":       ev.RawText,
			"card":      ev.UserID,
			"groupname": ev.GroupID,
			"random":    time.Now().UnixNano(),
		}
		if payload["msg"] == "" && len(ev.Message) > 0 {
			payload["msg"] = segmentsToCQText(ev.Message, s.idm)
		}
	case message.PostPrivateMessage:
		payload = map[string]any{
			"type":   "friend_msg",
			"user":   s.idm.ToNumber("private", ev.UserID),
			"msg":    ev.RawText,
			"random": time.Now().UnixNano(),
		}
		if payload["msg"] == "" && len(ev.Message) > 0 {
			payload["msg"] = segmentsToCQText(ev.Message, s.idm)
		}
	default:
		return
	}
	select {
	case s.inCh <- payload:
	default:
	}
}

func (s *Session) Stop() {
	if s.proc != nil {
		_ = s.proc.Kill()
	}
}

func (s *Session) Info() map[string]any {
	return map[string]any{
		"botId":  s.BotID,
		"engine": s.Engine,
		"dll":    filepath.Base(s.DLL),
		"ready":  s.isReady(),
		"qq":     s.aiqq,
	}
}
