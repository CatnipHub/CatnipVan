package market

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func registry(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/plugins.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"plugins":[
		 {"name":"hello","files":["hello.txt"],"description":"d"},
		 {"name":"admin","files":["admin.txt"]},
		 {"name":"old","files":["old.ts"]},
		 {"name":"evil","files":["../x.txt"]}
		]}`))
	})
	mux.HandleFunc("/plugins/hello/hello.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("【群聊消息】\n你好 $发送 群 1 hi$\n"))
	})
	mux.HandleFunc("/plugins/admin/admin.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("【群聊消息】\n踢我\n$踢 1 123$\n"))
	})
	return httptest.NewServer(mux)
}

func find(list []Entry, name string) Entry {
	for _, e := range list {
		if e.Name == name {
			return e
		}
	}
	return Entry{}
}

func TestInstallFlow(t *testing.T) {
	srv := registry(t)
	defer srv.Close()
	api := srv.URL + "/plugins.json"
	c := NewClient()
	d := Dirs{LexDir: filepath.Join(t.TempDir(), "lex"), NativeDir: filepath.Join(t.TempDir(), "native")}
	list, err := c.List(context.Background(), api, "plugins")
	if err != nil || len(list) != 4 {
		t.Fatalf("list: %v %d", err, len(list))
	}
	if find(list, "old").Compatible {
		t.Fatal("ts must be incompatible")
	}
	hello := find(list, "hello")
	if hello.Kind != KindTxtLex {
		t.Fatalf("kind %q", hello.Kind)
	}
	r := c.Install(context.Background(), api, hello, d, false, false)
	if !r.OK || r.Report.Risk != RiskLow {
		t.Fatalf("install hello: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(d.LexDir, "hello.txt")); err != nil {
		t.Fatal(err)
	}
	if r := c.Install(context.Background(), api, hello, d, false, false); r.OK {
		t.Fatal("duplicate install must fail")
	}
	if r := c.Install(context.Background(), api, hello, d, false, true); !r.OK {
		t.Fatalf("update: %+v", r)
	}
	d.MarkInstalled(list)
	if !find(list, "hello").Installed {
		t.Fatal("installed flag")
	}
	admin := find(list, "admin")
	r = c.Install(context.Background(), api, admin, d, false, false)
	if r.OK || !r.NeedConfirm || r.Report.Risk != RiskHigh {
		t.Fatalf("admin needs confirm: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(d.LexDir, "admin.txt")); err == nil {
		t.Fatal("must not write before confirm")
	}
	if r := c.Install(context.Background(), api, admin, d, true, false); !r.OK {
		t.Fatalf("confirmed install: %+v", r)
	}
	if r := c.Install(context.Background(), api, find(list, "evil"), d, true, false); r.OK {
		t.Fatalf("traversal must fail: %+v", r)
	}
	if err := d.Remove(KindTxtLex, "hello"); err != nil {
		t.Fatal(err)
	}
	if err := d.Remove(KindTxtLex, "../hello"); err == nil {
		t.Fatal("unsafe name must fail")
	}
	if got := len(d.ListInstalled()); got != 1 {
		t.Fatalf("installed %d", got)
	}
}
