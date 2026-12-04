package logx

import (
	"encoding/json"
	"io"
	"os"
	"sync"
	"time"
)

type Level string

const (
	Debug Level = "debug"
	Info  Level = "info"
	Warn  Level = "warn"
	Error Level = "error"
)

type Entry struct {
	Time    time.Time      `json:"time"`
	Level   Level          `json:"level"`
	Message string         `json:"message"`
	Fields  map[string]any `json:"fields,omitempty"`
}

type Logger struct {
	mu       sync.Mutex
	out      io.Writer
	subs     []chan Entry
	ring     []Entry
	ringSize int
}

func New(out io.Writer) *Logger {
	if out == nil {
		out = os.Stdout
	}
	return &Logger{out: out, ringSize: 500}
}

func (l *Logger) Subscribe(buf int) <-chan Entry {
	if buf < 16 {
		buf = 16
	}
	ch := make(chan Entry, buf)
	l.mu.Lock()
	l.subs = append(l.subs, ch)
	l.mu.Unlock()
	return ch
}

func (l *Logger) Recent(n int) []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	if n <= 0 || n > len(l.ring) {
		n = len(l.ring)
	}
	out := make([]Entry, n)
	copy(out, l.ring[len(l.ring)-n:])
	return out
}

func (l *Logger) log(level Level, msg string, fields map[string]any) {
	e := Entry{Time: time.Now(), Level: level, Message: msg, Fields: fields}
	l.mu.Lock()
	l.ring = append(l.ring, e)
	if len(l.ring) > l.ringSize {
		l.ring = l.ring[len(l.ring)-l.ringSize:]
	}
	subs := append([]chan Entry{}, l.subs...)
	_ = json.NewEncoder(l.out).Encode(e)
	l.mu.Unlock()
	for _, ch := range subs {
		select {
		case ch <- e:
		default:
		}
	}
}

func (l *Logger) Info(msg string, fields ...map[string]any) {
	l.log(Info, msg, merge(fields...))
}
func (l *Logger) Warn(msg string, fields ...map[string]any) {
	l.log(Warn, msg, merge(fields...))
}
func (l *Logger) Error(msg string, fields ...map[string]any) {
	l.log(Error, msg, merge(fields...))
}
func (l *Logger) Debug(msg string, fields ...map[string]any) {
	l.log(Debug, msg, merge(fields...))
}

func merge(fs ...map[string]any) map[string]any {
	if len(fs) == 0 {
		return nil
	}
	out := map[string]any{}
	for _, f := range fs {
		for k, v := range f {
			out[k] = v
		}
	}
	return out
}
