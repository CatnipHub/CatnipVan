// Package market implements the community registry client: listing,
// installing, updating and removing text lexicons and native plugins, with a
// local static risk scan before anything is written to disk.
package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Kinds of installable items.
const (
	KindTxtLex = "txtlex" // *.txt lexicons run by the txtlex plugin
	KindNative = "native" // MC / XLZ *.dll run by catnipvan-host
	KindTS     = "ts"     // legacy TS/JS items: cannot run on CatnipVan
)

// Entry is one registry record, normalised.
type Entry struct {
	Name         string   `json:"name"`
	Title        string   `json:"title,omitempty"`
	Description  string   `json:"description,omitempty"`
	Version      string   `json:"version,omitempty"`
	Author       string   `json:"author,omitempty"`
	Files        []string `json:"files"`
	Dependencies []string `json:"dependencies,omitempty"`
	Kind         string   `json:"kind"`
	Compatible   bool     `json:"compatible"`
	Reason       string   `json:"reason,omitempty"`
	Installed    bool     `json:"installed"`
	Builtin      bool     `json:"builtin,omitempty"`
	Raw          any      `json:"raw,omitempty"`
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9_\-\p{Han}][A-Za-z0-9_\-.\p{Han}]{0,63}$`)

// SafeName reports whether name is a plain file-name-like identifier.
func SafeName(name string) bool {
	return nameRe.MatchString(name) && !strings.Contains(name, "..")
}

// SafeJoin joins rel below root and refuses anything that escapes root.
func SafeJoin(root, rel string) (string, bool) {
	if rel == "" || strings.ContainsRune(rel, 0) || strings.Contains(rel, "\\") {
		return "", false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." {
			return "", false
		}
	}
	clean := path.Clean("/" + rel)
	full := filepath.Join(root, filepath.FromSlash(clean))
	r, err := filepath.Rel(root, full)
	if err != nil || r == "." || strings.HasPrefix(r, "..") {
		return "", false
	}
	return full, true
}

// Client talks to a registry.
type Client struct {
	HTTP *http.Client
}

func NewClient() *Client {
	return &Client{HTTP: &http.Client{Timeout: 30 * time.Second}}
}

func (c *Client) get(ctx context.Context, u string, limit int64) ([]byte, error) {
	if u == "" {
		return nil, errors.New("未配置市场源地址")
	}
	parsed, err := url.Parse(u)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("市场源地址必须是 http(s)")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "CatnipVan-Market")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("响应过大")
	}
	return b, nil
}

// ClassifyFiles decides the kind of an item from its file list.
func ClassifyFiles(files []string) (kind string, ok bool, reason string) {
	var txt, dll, ts int
	for _, f := range files {
		switch strings.ToLower(path.Ext(f)) {
		case ".txt":
			txt++
		case ".dll":
			dll++
		case ".ts", ".js", ".mjs", ".cjs":
			ts++
		}
	}
	switch {
	case dll > 0:
		return KindNative, true, ""
	case txt > 0 && ts == 0:
		return KindTxtLex, true, ""
	case ts > 0:
		return KindTS, false, "该条目为 TS/JS 实现，CatnipVan 不加载外部脚本插件（适配器已内置 11 种；扩展请使用文本词库或 MC/XLZ 原生 DLL）"
	default:
		return KindTS, false, "无法识别条目类型（仅支持 .txt 词库与 .dll 原生插件）"
	}
}

// ParseList normalises either a bare array or an object holding the array
// under key. Entries missing a usable name are dropped.
func ParseList(raw []byte, key string) ([]Entry, error) {
	var any0 any
	if err := json.Unmarshal(raw, &any0); err != nil {
		return nil, fmt.Errorf("清单不是有效 JSON：%w", err)
	}
	var list []any
	switch v := any0.(type) {
	case []any:
		list = v
	case map[string]any:
		if l, ok := v[key].([]any); ok {
			list = l
		}
	}
	out := make([]Entry, 0, len(list))
	for _, it := range list {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		if name == "" {
			continue
		}
		e := Entry{Name: name, Raw: m}
		e.Title, _ = m["title"].(string)
		e.Description, _ = m["description"].(string)
		e.Version, _ = m["version"].(string)
		e.Author, _ = m["author"].(string)
		if fs, ok := m["files"].([]any); ok {
			for _, f := range fs {
				if s, ok := f.(string); ok && s != "" {
					e.Files = append(e.Files, s)
				}
			}
		}
		if ds, ok := m["dependencies"].([]any); ok {
			for _, d := range ds {
				if s, ok := d.(string); ok {
					e.Dependencies = append(e.Dependencies, s)
				}
			}
		}
		e.Kind, e.Compatible, e.Reason = ClassifyFiles(e.Files)
		out = append(out, e)
	}
	return out, nil
}

// List fetches the registry list at api.
func (c *Client) List(ctx context.Context, api, key string) ([]Entry, error) {
	b, err := c.get(ctx, strings.TrimRight(strings.TrimSpace(api), "/"), 4<<20)
	if err != nil {
		return nil, err
	}
	return ParseList(b, key)
}

// Dirs are the install locations.
type Dirs struct {
	LexDir    string
	NativeDir string
}

// MarkInstalled fills Installed for each entry.
func (d Dirs) MarkInstalled(list []Entry) {
	for i := range list {
		list[i].Installed = d.installed(list[i])
	}
}

func (d Dirs) mainFile(e Entry) string {
	ext := ".txt"
	root := d.LexDir
	if e.Kind == KindNative {
		ext, root = ".dll", d.NativeDir
	}
	for _, f := range e.Files {
		if strings.EqualFold(path.Base(f), e.Name+ext) {
			if p, ok := SafeJoin(root, f); ok {
				return p
			}
		}
	}
	for _, f := range e.Files {
		if strings.EqualFold(path.Ext(f), ext) {
			if p, ok := SafeJoin(root, f); ok {
				return p
			}
		}
	}
	return ""
}

func (d Dirs) installed(e Entry) bool {
	if !e.Compatible {
		return false
	}
	p := d.mainFile(e)
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// InstalledItem is something present on disk.
type InstalledItem struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Size int64  `json:"size"`
}

// ListInstalled scans the install directories.
func (d Dirs) ListInstalled() []InstalledItem {
	var out []InstalledItem
	scan := func(dir, ext, kind string) {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range ents {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ext) || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			var size int64
			if fi, err := e.Info(); err == nil {
				size = fi.Size()
			}
			out = append(out, InstalledItem{Name: strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())), Kind: kind, Size: size})
		}
	}
	scan(d.LexDir, ".txt", KindTxtLex)
	scan(d.NativeDir, ".dll", KindNative)
	return out
}

// Result of an install attempt.
type Result struct {
	OK          bool    `json:"ok"`
	NeedConfirm bool    `json:"needConfirm,omitempty"`
	Message     string  `json:"message"`
	Report      *Report `json:"report,omitempty"`
	Kind        string  `json:"kind,omitempty"`
	Reload      string  `json:"reload,omitempty"`
}

type downloaded struct {
	rel  string
	data []byte
}

// Install downloads, scans and installs an entry. Nothing is written until
// every file has been fetched and the risk level has been accepted.
func (c *Client) Install(ctx context.Context, api string, e Entry, d Dirs, confirm, update bool) Result {
	if !SafeName(e.Name) {
		return Result{Message: "非法名称"}
	}
	if !e.Compatible {
		return Result{Message: e.Reason}
	}
	if len(e.Files) == 0 {
		return Result{Message: "清单缺少 files"}
	}
	root := d.LexDir
	if e.Kind == KindNative {
		root = d.NativeDir
	}
	was := d.installed(e)
	if was && !update {
		return Result{Message: fmt.Sprintf("%s 已安装，请使用更新", e.Name)}
	}
	if !was && update {
		return Result{Message: fmt.Sprintf("%s 未安装，无法更新", e.Name)}
	}
	base := strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(api), "/"), ".json")
	var files []downloaded
	var total int64
	for _, rel := range e.Files {
		if _, ok := SafeJoin(root, rel); !ok {
			return Result{Message: fmt.Sprintf("文件路径非法：%.120s", rel)}
		}
		ext := strings.ToLower(path.Ext(rel))
		if e.Kind == KindTxtLex && ext != ".txt" && ext != ".json" {
			return Result{Message: fmt.Sprintf("词库条目包含不支持的文件类型：%s", rel)}
		}
		if e.Kind == KindNative && ext != ".dll" && ext != ".json" && ext != ".txt" {
			return Result{Message: fmt.Sprintf("原生插件条目包含不支持的文件类型：%s", rel)}
		}
		parts := strings.Split(rel, "/")
		for i := range parts {
			parts[i] = url.PathEscape(parts[i])
		}
		u := base + "/" + url.PathEscape(e.Name) + "/" + strings.Join(parts, "/")
		data, err := c.get(ctx, u, 64<<20)
		if err != nil {
			return Result{Message: fmt.Sprintf("下载 %s 失败：%v", rel, err)}
		}
		if ext != ".html" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(string(head(data, 64)))), "<!doctype") {
			return Result{Message: fmt.Sprintf("下载 %s 失败：返回了 HTML", rel)}
		}
		total += int64(len(data))
		if total > 128<<20 {
			return Result{Message: "条目总大小超过 128MB"}
		}
		files = append(files, downloaded{rel: rel, data: data})
	}
	report := ScanEntry(e.Kind, func(yield func(string, []byte)) {
		for _, f := range files {
			yield(f.rel, f.data)
		}
	})
	if report.Risk != RiskLow && !confirm {
		verb := "安装"
		if update {
			verb = "更新"
		}
		return Result{NeedConfirm: true, Report: &report, Kind: e.Kind, Message: fmt.Sprintf("风险等级：%s，需要确认后%s", report.Risk, verb)}
	}
	for _, f := range files {
		p, _ := SafeJoin(root, f.rel)
		if err := writeAtomic(p, f.data); err != nil {
			return Result{Message: fmt.Sprintf("写入 %s 失败：%v", f.rel, err)}
		}
	}
	res := Result{OK: true, Report: &report, Kind: e.Kind}
	verb := "安装"
	if update {
		verb = "更新"
	}
	res.Message = fmt.Sprintf("%s %s成功（风险：%s）", e.Name, verb, report.Risk)
	if e.Kind == KindNative {
		res.Reload = "host"
		res.Message += "；需要在「插件」页重载原生宿主后生效"
	} else {
		res.Reload = "txtlex"
	}
	return res
}

func head(b []byte, n int) []byte {
	if len(b) > n {
		return b[:n]
	}
	return b
}

func writeAtomic(dest string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(dest), fmt.Sprintf(".%s.tmp-%d", filepath.Base(dest), time.Now().UnixNano()))
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Remove deletes an installed item by kind and name.
func (d Dirs) Remove(kind, name string) error {
	if !SafeName(name) {
		return errors.New("非法名称")
	}
	var p string
	switch kind {
	case KindTxtLex:
		p, _ = SafeJoin(d.LexDir, name+".txt")
	case KindNative:
		p, _ = SafeJoin(d.NativeDir, name+".dll")
	default:
		return errors.New("未知类型")
	}
	if p == "" {
		return errors.New("非法路径")
	}
	if _, err := os.Stat(p); err != nil {
		return errors.New("未安装")
	}
	return os.Remove(p)
}
