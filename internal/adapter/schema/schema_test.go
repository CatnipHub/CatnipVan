package schema

import "testing"

func TestAllManifestsLoad(t *testing.T) {
	types := Types()
	if len(types) < 12 {
		t.Fatalf("expected 12 manifests, got %v", types)
	}
	for _, ty := range types {
		m := Get(ty)
		if m == nil || len(m.Fields) == 0 {
			t.Fatalf("manifest %s empty", ty)
		}
		for _, f := range m.Fields {
			if f.Key == "" || f.Type == "" {
				t.Fatalf("%s: bad field %+v", ty, f)
			}
		}
	}
}

func TestValidate(t *testing.T) {
	bad := Validate(map[string]any{"type": "qq", "botId": "x"})
	if len(bad) == 0 {
		t.Fatal("qq without appId must fail")
	}
	ok := Validate(map[string]any{"type": "qq", "botId": "x", "appId": "123456", "mode": "ws"})
	for _, p := range ok {
		t.Logf("problem: %s", p)
	}
	if got := Validate(map[string]any{"type": "qq", "appId": "abc"}); len(got) == 0 {
		t.Fatal("non-numeric appId must fail pattern")
	}
	if got := Validate(map[string]any{"type": "qq", "appId": "${QQ_APPID}"}); len(got) != 0 {
		t.Fatalf("env placeholder must pass: %v", got)
	}
}
