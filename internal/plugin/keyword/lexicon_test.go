package keyword

import "testing"

func TestMatchTemplate(t *testing.T) {
	cap := matchTemplate("存款金币 [n.1]", "存款金币 88")
	if cap == nil || cap[1] != "88" {
		t.Fatalf("capture: %#v", cap)
	}
}

func TestLexiconExact(t *testing.T) {
	store := newStorage(t.TempDir())
	m := newLexiconManager(store)
	self := "bot1"
	root, _ := store.loadLex(self, "default")
	item := map[string]any{"id": 1}
	item["ping"] = map[string]any{"r": []any{"pong"}, "s": 1}
	root.Work = append(root.Work, item)
	_ = store.saveLex(self, "default", root)
	hit, err := m.Get(self, "default", "ping")
	if err != nil || hit == nil || hit.Keyword != "ping" {
		t.Fatalf("hit: %#v err=%v", hit, err)
	}
}
