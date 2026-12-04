package txtlex

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStorePathJail(t *testing.T) {
	root := t.TempDir()
	s, err := NewLexiconStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Resolve(`../../etc/passwd`); err == nil {
		t.Fatal("expected jail rejection for traversal")
	}
	outside := filepath.Join(filepath.Dir(root), "escape.txt")
	if _, err := s.Resolve(outside); err == nil {
		t.Fatal("expected jail rejection for absolute outside path")
	}
}

func TestStoreReadWrite(t *testing.T) {
	root := t.TempDir()
	s, err := NewLexiconStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write("数据/设置.txt", "群号", "123"); err != nil {
		t.Fatal(err)
	}
	v, err := s.Read("数据/设置.txt", "群号", "")
	if err != nil || v != "123" {
		t.Fatalf("read: %q err=%v", v, err)
	}
	p, err := s.Resolve("数据/设置.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	keys, err := s.Keys("数据/设置.txt")
	if err != nil || len(keys) != 1 {
		t.Fatalf("keys: %#v err=%v", keys, err)
	}
}

func TestStoreListOps(t *testing.T) {
	s, err := NewLexiconStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = s.ListAdd("bad.db", "a")
	_, _ = s.ListAdd("bad.db", "b")
	c, _ := s.ListCount("bad.db")
	if c != 2 {
		t.Fatalf("count %d", c)
	}
	ok, _ := s.ListDel("bad.db", "a")
	if !ok {
		t.Fatal("delete failed")
	}
	has, _ := s.ListHas("bad.db", "b", true)
	if !has {
		t.Fatal("missing b")
	}
}
