package txtlex

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

type fakeIO struct {
	mu   sync.Mutex
	sent []string
}

func (f *fakeIO) Send(ctx context.Context, c message.Chain) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, c.ToText())
	return nil
}
func (f *fakeIO) SendTo(ctx context.Context, scene, target string, c message.Chain) error {
	return f.Send(ctx, c)
}
func (f *fakeIO) API(ctx context.Context, a string, p map[string]any) (any, error) { return nil, nil }
func (f *fakeIO) Reload(ctx context.Context) error                                 { return nil }
func (f *fakeIO) Groups() []string                                                 { return nil }
func (f *fakeIO) Members(ctx context.Context, g string) ([]MemberInfo, error)      { return nil, nil }

func TestTemplates(t *testing.T) {
	inputs := map[string]string{
		"menu": "菜单", "greet": "你好", "echo": "说 哈哈", "checkin": "签到", "draw": "抽签",
	}
	for _, tpl := range Templates {
		chk := Check(tpl.Text)
		if !chk.OK || len(chk.Warnings) != 0 {
			t.Errorf("%s: errors=%v warnings=%v", tpl.ID, chk.Errors, chk.Warnings)
			continue
		}
		in, ok := inputs[tpl.ID]
		if !ok {
			continue // hitokoto needs network
		}
		lx := ParseLexicon(tpl.Text, tpl.ID, "")
		store, err := NewLexiconStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		io := &fakeIO{}
		hit := MatchTrigger(lx, in)
		if hit == nil {
			t.Errorf("%s: trigger %q did not match", tpl.ID, in)
			continue
		}
		env := VMEnv{Lex: lx, Store: store, IO: io, Text: in, Captures: hit.Captures,
			Builtins: map[string]string{"QQ": "10001", "昵称": "小明"}, Random: func() float64 { return 0 }}
		w := newWorld(env)
		w.Env.Lex = lx
		if err := runSection(context.Background(), w, hit.Sec); err != nil {
			t.Fatal(err)
		}
		if err := flush(context.Background(), w); err != nil {
			t.Fatal(err)
		}
		if len(io.sent) == 0 || strings.TrimSpace(io.sent[0]) == "" {
			t.Errorf("%s: no output (errors=%v)", tpl.ID, w.Errors)
			continue
		}
		t.Logf("%s => %q", tpl.ID, io.sent)
		if tpl.ID == "checkin" {
			// second sign-in on the same day must be refused
			io2 := &fakeIO{}
			env.IO = io2
			w2 := newWorld(env)
			w2.Env.Lex = lx
			_ = runSection(context.Background(), w2, hit.Sec)
			_ = flush(context.Background(), w2)
			if len(io2.sent) == 0 || !strings.Contains(io2.sent[0], "已经签到") {
				t.Errorf("checkin repeat: %v", io2.sent)
			}
		}
	}
}

func TestCheckFindsUnknownCommand(t *testing.T) {
	chk := Check("测试\n$不存在 1 2$\n")
	if chk.OK || len(chk.Errors) != 1 {
		t.Fatalf("%+v", chk)
	}
	chk = Check("")
	if chk.OK {
		t.Fatal("empty lexicon must fail")
	}
	chk = Check("a\n$禁 1 2 60$\n")
	if chk.Risk.Risk != "高" {
		t.Fatalf("risk %v", chk.Risk)
	}
}

func TestExtractLexicon(t *testing.T) {
	text, note := extractLexicon("<think>x {}</think>\nNOTE: 打招呼\n```txt\n你好\n嗨\n```\n")
	if note != "打招呼" || text != "你好\n嗨\n" {
		t.Fatalf("%q %q", text, note)
	}
}

func TestSafeLexName(t *testing.T) {
	for _, bad := range []string{"", "../a", "a/b", ".hid", `a\b`, "a..b"} {
		if safeLexName(bad) {
			t.Errorf("%q should be unsafe", bad)
		}
	}
	if !safeLexName("我的词库_1") {
		t.Fatal("good name rejected")
	}
}
