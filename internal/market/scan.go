package market

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// Risk levels (kept as the Chinese labels the GUI shows).
const (
	RiskLow  = "低"
	RiskMid  = "中"
	RiskHigh = "高"
)

// Finding is one scan hit.
type Finding struct {
	Level string `json:"level"` // danger | warn | info
	Rule  string `json:"rule"`
	File  string `json:"file,omitempty"`
	Line  int    `json:"line"`
	Code  string `json:"code,omitempty"`
}

// Report is the scan outcome.
type Report struct {
	Risk     string    `json:"risk"`
	Summary  string    `json:"summary"`
	Findings []Finding `json:"findings"`
}

type lexRule struct {
	level string
	rule  string
	re    *regexp.Regexp
}

// Lexicon commands are written $名称 参数$ (inline or as a whole line).
func cmdRe(names string) *regexp.Regexp {
	return regexp.MustCompile(`\$(?:` + names + `)(?:\s|\$)`)
}

var lexRules = []lexRule{
	{"danger", "群管理操作（禁言/踢人）", cmdRe("禁|踢")},
	{"warn", "撤回消息", cmdRe("撤回")},
	{"warn", "网络访问（访问/提交）", cmdRe("访问|提交")},
	{"warn", "删除存档数据", cmdRe("删除")},
	{"info", "主动发送消息", cmdRe("发送")},
	{"info", "触发词库重载", cmdRe("词库重载")},
	{"info", "休眠（会占用处理线程）", cmdRe("休眠")},
}

// ScanLexicon scans a txt lexicon.
func ScanLexicon(file, text string) []Finding {
	var out []Finding
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") {
			continue
		}
		for _, r := range lexRules {
			if r.re.MatchString(line) {
				out = append(out, Finding{Level: r.level, Rule: r.rule, File: file, Line: i + 1, Code: clip(t, 160)})
			}
		}
	}
	return out
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// ScanEntry builds a report for a whole item. Native DLLs cannot be analysed
// statically, so they are always rated high and need explicit confirmation.
func ScanEntry(kind string, each func(yield func(rel string, data []byte))) Report {
	var findings []Finding
	each(func(rel string, data []byte) {
		switch strings.ToLower(path.Ext(rel)) {
		case ".txt":
			findings = append(findings, ScanLexicon(rel, string(data))...)
		case ".dll":
			findings = append(findings, Finding{Level: "danger", Rule: "原生代码（以本机进程权限运行，无法静态审查）", File: rel})
		}
	})
	return buildReport(findings)
}

func buildReport(findings []Finding) Report {
	if findings == nil {
		findings = []Finding{}
	}
	danger, warn := 0, 0
	for _, f := range findings {
		switch f.Level {
		case "danger":
			danger++
		case "warn":
			warn++
		}
	}
	risk := RiskLow
	switch {
	case danger > 0:
		risk = RiskHigh
	case warn >= 2:
		risk = RiskMid
	}
	sum := "未发现明显风险"
	if len(findings) > 0 {
		sum = fmt.Sprintf("%d 项发现（高危 %d，警告 %d）", len(findings), danger, warn)
	}
	return Report{Risk: risk, Summary: sum, Findings: findings}
}

// ScanText scans a single lexicon text (used for AI output and manual saves).
func ScanText(text string) Report {
	return buildReport(ScanLexicon("", text))
}
