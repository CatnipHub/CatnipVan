package keyword

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/Van-Zone/CatnipVan/internal/runtime"
)

type taskRunner struct {
	rt    *runtime.Runtime
	store *storage
	mu    sync.Mutex
	jobs  map[string]context.CancelFunc
	cache map[string]string
}

func newTaskRunner(rt *runtime.Runtime, store *storage) *taskRunner {
	return &taskRunner{rt: rt, store: store, jobs: make(map[string]context.CancelFunc), cache: make(map[string]string)}
}

func (tr *taskRunner) restartAll(ctx context.Context) {
	tr.mu.Lock()
	for k, cancel := range tr.jobs {
		cancel()
		delete(tr.jobs, k)
	}
	tr.mu.Unlock()
	entries, err := os.ReadDir(tr.store.root())
	if err != nil {
		return
	}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		list := tr.store.readTasks(ent.Name())
		tr.startSelf(ctx, ent.Name(), list)
	}
}

func (tr *taskRunner) startSelf(ctx context.Context, selfID string, list TaskList) {
	for i, item := range list.Work {
		tr.schedule(ctx, selfID, i, item)
	}
}

func (tr *taskRunner) restartSelf(ctx context.Context, selfID string, list TaskList) {
	tr.mu.Lock()
	prefix := selfID + ":"
	for k, cancel := range tr.jobs {
		if strings.HasPrefix(k, prefix) {
			cancel()
			delete(tr.jobs, k)
		}
	}
	tr.mu.Unlock()
	tr.startSelf(ctx, selfID, list)
}

func (tr *taskRunner) schedule(ctx context.Context, selfID string, idx int, item TaskConfig) {
	key := fmt.Sprintf("%s:%d", selfID, idx)
	runCtx, cancel := context.WithCancel(ctx)
	tr.mu.Lock()
	tr.jobs[key] = cancel
	tr.mu.Unlock()

	interval, cronSpec, at, err := parseTime(item.Time)
	if err != nil {
		if tr.rt != nil {
			tr.rt.Log.Error("keyword task time parse", map[string]any{"time": item.Time, "err": err.Error()})
		}
		return
	}
	if at != nil {
		delay := time.Until(*at)
		if delay < 0 {
			return
		}
		time.AfterFunc(delay, func() {
			tr.fire(runCtx, item)
		})
		return
	}
	if interval > 0 {
		go func() {
			t := time.NewTicker(time.Duration(interval) * time.Second)
			defer t.Stop()
			for {
				select {
				case <-runCtx.Done():
					return
				case <-t.C:
					tr.fire(runCtx, item)
				}
			}
		}()
		return
	}
	if cronSpec != "" {
		go tr.cronLoop(runCtx, cronSpec, item)
	}
}

func (tr *taskRunner) cronLoop(ctx context.Context, spec string, item TaskConfig) {
	last := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(20 * time.Second):
			now := time.Now()
			key := now.Format("2006-01-02") + spec
			if key == last {
				continue
			}
			parts := strings.Split(spec, ":")
			if len(parts) < 2 {
				continue
			}
			h, _ := strconv.Atoi(parts[0])
			m, _ := strconv.Atoi(parts[1])
			if now.Hour() == h && now.Minute() == m {
				last = key
				tr.fire(ctx, item)
			}
		}
	}
}

func (tr *taskRunner) fire(ctx context.Context, item TaskConfig) {
	if !tr.rt.PluginEnabled("keyword") {
		return
	}
	ad, ok := tr.rt.GetBot(item.BotID)
	if !ok {
		return
	}
	chain := ParseBracket(item.Msg)
	if item.Cache {
		sig := chain.ToText()
		tr.mu.Lock()
		cacheKey := item.BotID + item.GroupID + item.UserID + item.Msg
		if tr.cache[cacheKey] == sig {
			tr.mu.Unlock()
			return
		}
		tr.cache[cacheKey] = sig
		tr.mu.Unlock()
	}
	target := message.SendTarget{Scene: "private", ID: item.UserID}
	if item.GroupID != "" && item.GroupID != "0" {
		target = message.SendTarget{Scene: "group", ID: item.GroupID}
	}
	_, _ = ad.SendUnified(ctx, target, chain, message.SendOptions{})
}

func parseTime(s string) (interval int, cron string, at *time.Time, err error) {
	s = strings.TrimSpace(s)
	if n, e := strconv.Atoi(s); e == nil && n > 0 {
		return n, "", nil, nil
	}
	if strings.Contains(s, ".") && strings.Contains(s, ":") {
		t, e := time.ParseInLocation("2006.01.02 15:04:05", s, time.Local)
		if e == nil {
			return 0, "", &t, nil
		}
	}
	if strings.Count(s, ":") >= 1 && strings.Count(s, ":") <= 2 && !strings.Contains(s, " ") {
		return 0, s, nil, nil
	}
	return 0, "", nil, fmt.Errorf("无法解析 time：%s", s)
}
