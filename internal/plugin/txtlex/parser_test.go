package txtlex

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMatchTriggerExact(t *testing.T) {
	text := "[群聊消息]签到\n\n菜单\n签到回复\n\n菜单配置\n菜单配置回复"
	lx := ParseLexicon(text, "test", "")
	hit := MatchTrigger(lx, "菜单")
	if hit == nil || hit.Sec.Name != "菜单" {
		t.Fatalf("expected 菜单 trigger, got %#v", hit)
	}
	if MatchTrigger(lx, "菜单配置") == nil {
		t.Fatal("expected 菜单配置 exact match")
	}
}

func TestMatchTriggerRegex(t *testing.T) {
	text := "存款金币 ([0-9]+)\n金额%括号1%"
	lx := ParseLexicon(text, "t", "")
	hit := MatchTrigger(lx, "存款金币 100")
	if hit == nil || len(hit.Captures) != 1 || hit.Captures[0] != "100" {
		t.Fatalf("regex capture mismatch: %#v", hit)
	}
}

func TestDecodeGBK(t *testing.T) {
	// minimal invalid utf8 triggers gbk path — smoke test round trip via utf8 valid
	s := decodeBuffer([]byte("hello"))
	if s != "hello" {
		t.Fatalf("utf8 decode: %q", s)
	}
}

func TestSplitAlternatives(t *testing.T) {
	got := SplitAlternatives("(开|关)|菜单")
	if len(got) != 2 || got[0] != "(开|关)" || got[1] != "菜单" {
		t.Fatalf("split: %#v", got)
	}
}

func TestIfPairing(t *testing.T) {
	text := "如果:1==1\n是\n如果尾\n否"
	lx := ParseLexicon(text, "t", "")
	if len(lx.Sections) != 1 {
		t.Fatalf("sections: %d", len(lx.Sections))
	}
	sec := lx.Sections[0]
	if len(sec.Body) < 2 {
		t.Fatal("missing body nodes")
	}
	if sec.Body[0].T != "if" || sec.Body[0].EndIdx == 0 {
		t.Fatalf("if pairing failed: %#v", sec.Body[0])
	}
}

func TestLoadLexiconFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.txt")
	if err := os.WriteFile(path, []byte("ping\npong"), 0o644); err != nil {
		t.Fatal(err)
	}
	lx, err := LoadLexiconFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if lx.Name != "demo" {
		t.Fatalf("name %q", lx.Name)
	}
}
