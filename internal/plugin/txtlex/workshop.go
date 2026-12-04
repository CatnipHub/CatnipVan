package txtlex

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/ai"
	"github.com/Van-Zone/CatnipVan/internal/market"
	"github.com/Van-Zone/CatnipVan/internal/rpc"
)

const (
	maxLexBytes    = 512 << 10
	historyKeep    = 5
	instructionMax = 4000
)

// safeLexName guards file names coming from the GUI.
func safeLexName(name string) bool {
	if name == "" || len([]rune(name)) > 64 || strings.HasPrefix(name, ".") {
		return false
	}
	return !strings.ContainsAny(name, "/\\\x00:*?\"<>|") && !strings.Contains(name, "..")
}

// SectionInfo summarises one parsed section for the workshop outline.
type SectionInfo struct {
	Kind string `json:"kind"`
	Type string `json:"type"`
	Name string `json:"name"`
	Line int    `json:"line"`
}

// CheckResult is the workshop's static check of a lexicon text.
type CheckResult struct {
	OK       bool          `json:"ok"`
	Errors   []string      `json:"errors"`
	Warnings []string      `json:"warnings"`
	Sections []SectionInfo `json:"sections"`
	Lines    int           `json:"lines"`
	Risk     market.Report `json:"risk"`
}

var inlineCmdRe = regexp.MustCompile(`\$([^\s$]+)(?:[ \t][^$\n]*)?\$`)

// Check parses text and reports problems without executing anything.
func Check(text string) CheckResult {
	lx := ParseLexicon(text, "check", "")
	res := CheckResult{Errors: []string{}, Warnings: append([]string{}, lx.Warnings...), Lines: lx.LineCount, Sections: []SectionInfo{}}
	for _, s := range lx.Sections {
		res.Sections = append(res.Sections, SectionInfo{Kind: s.Kind, Type: s.Type, Name: s.Name, Line: s.Line})
	}
	if len(lx.Sections) == 0 {
		res.Errors = append(res.Errors, "词库里没有任何段（至少需要一个触发词段或事件段）")
	}
	known := CommandNames()
	seen := map[string]bool{}
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "//") {
			continue
		}
		for _, m := range inlineCmdRe.FindAllStringSubmatch(line, -1) {
			if known[m[1]] {
				continue
			}
			key := fmt.Sprintf("%d:%s", i+1, m[1])
			if !seen[key] {
				seen[key] = true
				res.Errors = append(res.Errors, fmt.Sprintf("第 %d 行：未知命令 $%s$（运行时会被忽略）", i+1, m[1]))
			}
		}
	}
	// Calls to internal sections that do not exist.
	for _, s := range lx.Sections {
		for _, n := range s.Body {
			if n.T != "cmd" || n.Name != "调用" || len(n.Args) == 0 {
				continue
			}
			target := n.Args[0]
			if regexp.MustCompile(`^\d+$`).MatchString(target) && len(n.Args) > 1 {
				target = n.Args[1]
			}
			if strings.Contains(target, "%") {
				continue
			}
			if FindSectionByName(lx, target) == nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("第 %d 行：$调用 %s$ 找不到同名段", n.Line, target))
			}
		}
	}
	res.Risk = market.ScanText(text)
	res.OK = len(res.Errors) == 0
	return res
}

func (p *Plugin) historyDir(name string) string {
	return filepath.Join(p.rt.Snapshot().DataDir, "txt-history", name)
}

// HistoryItem is one backup.
type HistoryItem struct {
	ID   string `json:"id"`
	Time string `json:"time"`
	Size int64  `json:"size"`
}

func (p *Plugin) history(name string) []HistoryItem {
	ents, err := os.ReadDir(p.historyDir(name))
	if err != nil {
		return []HistoryItem{}
	}
	out := []HistoryItem{}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".txt")
		ns, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			continue
		}
		var size int64
		if fi, err := e.Info(); err == nil {
			size = fi.Size()
		}
		out = append(out, HistoryItem{ID: id, Time: time.Unix(0, ns).Format(time.RFC3339), Size: size})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out
}

func (p *Plugin) backup(name string, old []byte) {
	dir := p.historyDir(name)
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, strconv.FormatInt(time.Now().UnixNano(), 10)+".txt"), old, 0o644)
	items := p.history(name)
	for i := historyKeep; i < len(items); i++ {
		_ = os.Remove(filepath.Join(dir, items[i].ID+".txt"))
	}
}

func (p *Plugin) lexPath(name string) (string, error) {
	if !safeLexName(name) {
		return "", fmt.Errorf("词库名称不合法")
	}
	return filepath.Join(p.cfg.LexDir, name+".txt"), nil
}

func strParam(params map[string]any, k string) string {
	v, _ := params[k].(string)
	return strings.TrimSpace(v)
}

func (p *Plugin) registerWorkshop() {
	rpc.Register("dev.templates", func(ctx context.Context, _ *rpc.Server, _ map[string]any) (any, error) {
		return Templates, nil
	})
	rpc.Register("dev.list", func(ctx context.Context, _ *rpc.Server, _ map[string]any) (any, error) {
		ents, err := os.ReadDir(p.cfg.LexDir)
		out := []map[string]any{}
		if err != nil {
			return out, nil
		}
		p.mu.RLock()
		defer p.mu.RUnlock()
		for _, e := range ents {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".txt") || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			row := map[string]any{"name": name}
			if fi, err := e.Info(); err == nil {
				row["size"], row["mtime"] = fi.Size(), fi.ModTime().Format(time.RFC3339)
			}
			if lx, ok := p.lex[name]; ok {
				row["sections"], row["lines"], row["warnings"] = len(lx.Sections), lx.LineCount, len(lx.Warnings)
			}
			out = append(out, row)
		}
		sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) < out[j]["name"].(string) })
		return out, nil
	})
	rpc.Register("dev.get", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		path, err := p.lexPath(strParam(params, "name"))
		if err != nil {
			return nil, err
		}
		text, err := readLexiconText(path)
		if err != nil {
			return nil, fmt.Errorf("词库不存在")
		}
		return map[string]any{"name": strParam(params, "name"), "text": text, "history": p.history(strParam(params, "name"))}, nil
	})
	rpc.Register("dev.check", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		text, _ := params["text"].(string)
		return Check(text), nil
	})
	rpc.Register("dev.save", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		name := strParam(params, "name")
		path, err := p.lexPath(name)
		if err != nil {
			return nil, err
		}
		text, _ := params["text"].(string)
		if len(text) > maxLexBytes {
			return nil, fmt.Errorf("词库超过 %d KB", maxLexBytes>>10)
		}
		chk := Check(text)
		confirm, _ := params["confirm"].(bool)
		if chk.Risk.Risk != market.RiskLow && !confirm {
			return map[string]any{"ok": false, "needConfirm": true, "check": chk,
				"message": fmt.Sprintf("风险等级：%s，需要确认后保存", chk.Risk.Risk)}, nil
		}
		if err := os.MkdirAll(p.cfg.LexDir, 0o755); err != nil {
			return nil, err
		}
		if old, err := os.ReadFile(path); err == nil && string(old) != text {
			p.backup(name, old)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return nil, err
		}
		if err := p.reloadAll(); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "check": chk, "history": p.history(name),
			"message": fmt.Sprintf("已保存并加载 %s（%d 段）", name, len(chk.Sections))}, nil
	})
	rpc.Register("dev.delete", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		name := strParam(params, "name")
		path, err := p.lexPath(name)
		if err != nil {
			return nil, err
		}
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("词库不存在")
		}
		_ = os.RemoveAll(p.historyDir(name))
		return map[string]any{"ok": true}, p.reloadAll()
	})
	rpc.Register("dev.history.get", func(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
		name, id := strParam(params, "name"), strParam(params, "id")
		if !safeLexName(name) || !regexp.MustCompile(`^\d+$`).MatchString(id) {
			return nil, fmt.Errorf("参数不合法")
		}
		raw, err := os.ReadFile(filepath.Join(p.historyDir(name), id+".txt"))
		if err != nil {
			return nil, fmt.Errorf("备份不存在")
		}
		return map[string]any{"text": string(raw)}, nil
	})
	rpc.Register("dev.sandbox", func(ctx context.Context, _ *rpc.Server, _ map[string]any) (any, error) {
		out := []map[string]any{}
		for _, b := range p.rt.ListBots() {
			if b["type"] == "sandbox" {
				row := map[string]any{"botId": b["botId"], "enabled": b["enabled"], "connected": b["connected"], "port": b["port"]}
				if port, ok := b["port"]; ok && port != nil {
					row["url"] = fmt.Sprintf("http://127.0.0.1:%v/", port)
				}
				out = append(out, row)
			}
		}
		return out, nil
	})
	rpc.Register("dev.ai.generate", p.aiGenerate)
}

const aiSystemPrompt = `你是 CatnipVan 的「文本词库」作者。文本词库是纯文本脚本，不是代码，必须严格按下面的语法写，写出能直接加载运行的词库。

【结构】
1. 词库由「段」组成，段与段之间用一个空行隔开；同一段内部不要出现空行（空行后的下一行会被当成新的触发词）。
2. 触发段：空行后的第一行是触发词，之后各行是这个触发词的处理内容，直到下一个空行。
   - 触发词用 | 分隔多个说法，例如：菜单|帮助
   - 触发词里出现正则符号（括号、.、*、+、? 等）就按正则处理，括号捕获用 %括号1% %括号2% 取出，例如：说 (.+)
3. 事件段：以 [类型] 名称 开头的一行，类型只能是：总处理、群聊消息、私聊消息、私聊通知、群通知、系统消息、内部、好友消息、群事件。
   - [总处理] 段对每条消息先执行；[内部] 名称 是可复用子段，用 $调用 名称$ 调用。
4. 以 // 开头的行是注释。

【段内每一行可以是】
- 普通文本：直接作为回复内容输出；多行文本不会自动换行，需要换行就在行末写 \\n（反斜杠加 n 两个字符）。注意：不要写成「1到3个字符+冒号」开头的文本（会被当成变量赋值），例如「签到：成功」要写成「签到成功」或加空格。
- 变量赋值：名字:值    名字是 1-3 个字符（不含空白和 : % $ [ ] { } |），引用用 %名字%。
- 条件：
    如果:左==右   （支持 == != > < >= <=，单个值按真假判断；0、空、false、假、无 为假）
    …若成立执行的行…
    如果尾
- 中断：停止当前段；返回：返回上一层。
- 算术：用 [表达式]，例如 p:[%p%+10]（支持 + - * / % 与括号）。
- 命令：$命令名 参数1 参数2$，可以单独成行，也可以嵌在文本里取返回值，参数用空格分隔。

【只能使用这些命令，不要发明别的】
$读 文件名 键 默认值$ 读取存档；$写 文件名 键 值$ 写入存档；$删除 文件名 [键]$；$存在 集合 值$；$键列表 文件名 [数量|清空|列表]$
$随机数 最小 最大$；$替换 原文 查找 替换为$；$取变量 名字$；$主人 QQ号$（是主人返回 1）
$图片 地址$ 或 $图 地址$；$艾特 QQ号$；$艾特全体成员$
$发送$ 立即发送目前已累积的回复；$发送 群|私聊 文本|img 目标号 内容$ 向指定目标主动发送
$撤回 消息ID$；$禁 群号 QQ号 秒数$；$踢 群号 QQ号$（管理类命令只在用户明确要求时使用）
$访问 网址$ GET 取文本；$提交 网址 内容$ POST
$调用 [延迟毫秒] 段名$；$回调 ...$；$跳转 行数$；$休眠 毫秒$；$词库重载$

【内置变量】%QQ% %昵称% %群号% %群名% %Account% %MsgId% %AtUin% %AtName% %消息来源%（群聊消息/私聊消息）%时间yyyy% %时间MM% %时间dd% %时间HH% %时间mm% %时间ss% %时间周% %时间戳% %时间戳秒% %随机数1-100% %括号N% %参数-N%

【输出格式（必须照做）】
第 1 行写：NOTE: 一句话说明这个词库做了什么
然后给出一个代码块，里面是完整词库文本：

` + "```txt" + `
触发词
回复内容
` + "```" + `

要求：只输出 NOTE 行和一个代码块；不要解释、不要省略号；不要使用上面没列出的命令；涉及禁言、踢人、撤回、访问网络等高影响操作时，必须是用户明确要求的。`

var fenceRe = regexp.MustCompile("(?s)```[^\\n`]*\\r?\\n(.*?)```")
var noteRe = regexp.MustCompile(`(?im)^\s*(?:NOTE|备注|说明)\s*[:：]\s*(.+)$`)

// extractLexicon pulls the lexicon text and note out of a model reply.
func extractLexicon(reply string) (text, note string) {
	t := ai.StripThinking(reply)
	if m := noteRe.FindStringSubmatch(t); m != nil {
		note = strings.TrimSpace(m[1])
		if r := []rune(note); len(r) > 300 {
			note = string(r[:300])
		}
	}
	if m := fenceRe.FindStringSubmatch(t); m != nil {
		return strings.TrimSpace(m[1]) + "\n", note
	}
	return strings.TrimSpace(noteRe.ReplaceAllString(t, "")) + "\n", note
}

func (p *Plugin) aiGenerate(ctx context.Context, _ *rpc.Server, params map[string]any) (any, error) {
	cfg := p.rt.Snapshot().AI
	st := ai.Describe(cfg)
	if !st.Configured {
		return nil, fmt.Errorf("%s", st.Reason)
	}
	if !st.Enabled {
		return nil, fmt.Errorf("%s", st.Reason)
	}
	instruction := strParam(params, "instruction")
	if instruction == "" {
		return nil, fmt.Errorf("请先写下需求")
	}
	if len([]rune(instruction)) > instructionMax {
		return nil, fmt.Errorf("需求太长（最多 %d 字）", instructionMax)
	}
	name := strParam(params, "name")
	current, _ := params["current"].(string)
	if len(current) > 60<<10 {
		current = current[:60<<10]
	}
	var feedback []string
	var text, note string
	var chk CheckResult
	total := st.MaxAttempts + 1
	for attempt := 1; attempt <= total; attempt++ {
		user := []string{fmt.Sprintf("词库名：%s", name), "需求：" + instruction}
		if strings.TrimSpace(current) != "" {
			user = append(user, "当前词库内容（需要时在此基础上修改，并输出完整词库）：\n"+current)
		}
		if len(feedback) > 0 {
			user = append(user, "上次生成没有通过校验，请修正这些问题后重新输出完整词库：\n- "+strings.Join(feedback, "\n- "))
		}
		reply, err := ai.Chat(ctx, cfg, []ai.Message{
			{Role: "system", Content: aiSystemPrompt},
			{Role: "user", Content: strings.Join(user, "\n\n")},
		}, 0)
		if err != nil {
			return nil, err
		}
		text, note = extractLexicon(reply)
		chk = Check(text)
		problems := append(append([]string{}, chk.Errors...), chk.Warnings...)
		if len(problems) == 0 {
			return map[string]any{"ok": true, "text": text, "note": note, "attempts": attempt, "check": chk}, nil
		}
		feedback = problems
		if len(feedback) > 12 {
			feedback = feedback[:12]
		}
	}
	// Out of attempts: hand the draft back so the user can fix it by hand.
	return map[string]any{"ok": false, "text": text, "note": note, "attempts": total, "check": chk,
		"message": "模型输出未能通过自动校验，已返回最后一版草稿，请手动修改后再保存"}, nil
}
