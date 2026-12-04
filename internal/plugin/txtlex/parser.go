package txtlex

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

var headerTypes = map[string]struct{}{
	"总处理": {}, "群聊消息": {}, "私聊消息": {}, "私聊通知": {}, "群通知": {},
	"系统消息": {}, "内部": {}, "好友消息": {}, "群事件": {},
}

var keywordNodes = map[string]string{
	"返回": "return", "中断": "break", "结束": "return", "如果尾": "ifend",
}

var regexMeta = regexp.MustCompile(`[\\^$.*+?()[\]{}]`)

var assignRE = regexp.MustCompile(`^([^\s:：%$[\]{}|]{1,3})[:：]([\s\S]*)$`)

var reservedNames = map[string]struct{}{
	"QQ": {}, "昵称": {}, "群号": {}, "群名": {}, "账号": {}, "Account": {}, "Robot": {},
	"MsgId": {}, "消息来源": {}, "AtUin": {}, "AtName": {}, "主人": {}, "群主QQ": {},
	"引擎目录": {}, "OpName": {}, "Name": {}, "Size": {}, "MD5": {}, "Id": {},
	"上线模式": {}, "上线次数": {}, "sxcs": {}, "cjsj": {}, "scxt": {}, "sqdq": {},
	"时间戳秒": {}, "时间戳": {},
}

// Node is a classified lexicon line.
type Node struct {
	T      string   `json:"t"`
	Line   int      `json:"line"`
	Raw    string   `json:"raw"`
	Name   string   `json:"name,omitempty"`
	Args   []string `json:"args,omitempty"`
	Rest   string   `json:"rest,omitempty"`
	Expr   string   `json:"expr,omitempty"`
	Value  string   `json:"value,omitempty"`
	EndIdx int      `json:"endIdx,omitempty"`
	Owner  int      `json:"owner,omitempty"`
}

// Section is a parsed lexicon section.
type Section struct {
	Kind         string           `json:"kind"`
	Type         string           `json:"type"`
	Name         string           `json:"name"`
	Line         int              `json:"line"`
	Body         []Node           `json:"body"`
	Alternatives []string         `json:"alternatives,omitempty"`
	Patterns     []TriggerPattern `json:"-"`
	ByLine       map[int]int      `json:"-"`
}

// TriggerPattern is a compiled trigger.
type TriggerPattern struct {
	Source string
	Re     *regexp.Regexp
	Exact  bool
}

// Lexicon is a parsed .txt lexicon file.
type Lexicon struct {
	Name      string              `json:"name"`
	File      string              `json:"file"`
	Sections  []*Section          `json:"sections"`
	Triggers  []*Section          `json:"-"`
	Internal  map[string]*Section `json:"-"`
	Events    map[string]*Section `json:"-"`
	Total     *Section            `json:"-"`
	Warnings  []string            `json:"warnings"`
	LineCount int                 `json:"lineCount"`
}

// MatchResult is a trigger hit.
type MatchResult struct {
	Sec      *Section
	Captures []string
	Matched  string
}

func decodeBuffer(buf []byte) string {
	if len(buf) == 0 {
		return ""
	}
	if len(buf) >= 3 && buf[0] == 0xef && buf[1] == 0xbb && buf[2] == 0xbf {
		buf = buf[3:]
	}
	s := string(buf)
	if utf8.ValidString(s) && !strings.Contains(s, "\uFFFD") {
		return s
	}
	dec := simplifiedchinese.GBK.NewDecoder()
	out, _, err := transform.Bytes(dec, buf)
	if err == nil {
		if utf8.ValidString(string(out)) {
			return string(out)
		}
	}
	return s
}

func readLexiconText(file string) (string, error) {
	buf, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	return decodeBuffer(buf), nil
}

func stripComment(line string) string {
	s := strings.TrimSuffix(line, "\r")
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "//") {
		return ""
	}
	i := strings.Index(s, "//")
	if i > 0 && s[i-1] != ':' && (s[i-1] == '$' || (i > 0 && (s[i-1] == ' ' || s[i-1] == '\t'))) {
		return s[:i]
	}
	return s
}

// SplitAlternatives splits trigger alternatives on | outside parentheses.
func SplitAlternatives(line string) []string {
	var out []string
	depth := 0
	cur := strings.Builder{}
	for _, ch := range line {
		switch ch {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		}
		if ch == '|' && depth == 0 {
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteRune(ch)
	}
	out = append(out, strings.TrimSpace(cur.String()))
	filtered := make([]string, 0, len(out))
	for _, s := range out {
		if s != "" {
			filtered = append(filtered, s)
		}
	}
	return filtered
}

func escapeRe(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`.*+?^${}()|[\]\\`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// BuildTriggerPattern compiles one trigger alternative.
func BuildTriggerPattern(alt string) TriggerPattern {
	if !regexMeta.MatchString(alt) {
		return TriggerPattern{
			Source: alt,
			Re:     regexp.MustCompile("^" + escapeRe(alt) + "$"),
			Exact:  true,
		}
	}
	re, err := regexp.Compile("^" + alt)
	if err != nil {
		return TriggerPattern{
			Source: alt,
			Re:     regexp.MustCompile("^" + escapeRe(alt)),
			Exact:  false,
		}
	}
	return TriggerPattern{Source: alt, Re: re, Exact: false}
}

func isTriggerLike(s string) bool {
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "$") || strings.HasPrefix(s, "如果") {
		return false
	}
	if _, ok := keywordNodes[s]; ok {
		return false
	}
	if m := assignRE.FindStringSubmatch(s); m != nil {
		if _, reserved := reservedNames[m[1]]; !reserved {
			return false
		}
	}
	if len(s) > 0 {
		switch s[0] {
		case '=', '+', '-', '*', '/', '<', '>':
			return false
		}
	}
	return true
}

func classifyLine(raw string, line int) Node {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Node{T: "noop", Line: line, Raw: raw}
	}
	if strings.HasPrefix(s, "//") {
		return Node{T: "noop", Line: line, Raw: raw}
	}
	if len(s) >= 2 && strings.HasPrefix(s, "$") && strings.HasSuffix(s, "$") {
		inner := s[1 : len(s)-1]
		re := regexp.MustCompile(`^([^\s$]+)\s*([\s\S]*)$`)
		if m := re.FindStringSubmatch(inner); m != nil {
			name := m[1]
			rest := strings.TrimSpace(m[2])
			var args []string
			if rest != "" {
				args = strings.Fields(rest)
			}
			return Node{T: "cmd", Line: line, Raw: raw, Name: name, Args: args, Rest: rest}
		}
		return Node{T: "noop", Line: line, Raw: raw}
	}
	if m := regexp.MustCompile(`^如果[:：]([\s\S]*)$`).FindStringSubmatch(s); m != nil {
		return Node{T: "if", Line: line, Raw: raw, Expr: m[1]}
	}
	if kw, ok := keywordNodes[s]; ok {
		return Node{T: kw, Line: line, Raw: raw}
	}
	if m := assignRE.FindStringSubmatch(s); m != nil && !containsReserved(m[1]) {
		return Node{T: "assign", Line: line, Raw: raw, Name: m[1], Value: m[2]}
	}
	return Node{T: "text", Line: line, Raw: s}
}

func containsReserved(name string) bool {
	_, ok := reservedNames[name]
	return ok
}

// ParseLexicon parses lexicon text.
func ParseLexicon(text string, name, file string) *Lexicon {
	lines := strings.Split(text, "\n")
	lex := &Lexicon{
		Name:     name,
		File:     file,
		Internal: make(map[string]*Section),
		Events:   make(map[string]*Section),
	}
	if name == "" {
		lex.Name = "未命名词库"
	}
	lex.LineCount = len(lines)

	var cur *Section
	pendingBreak := true

	newSection := func(kind, typ, secName string, line int) *Section {
		sec := &Section{Kind: kind, Type: typ, Name: secName, Line: line, ByLine: make(map[int]int)}
		lex.Sections = append(lex.Sections, sec)
		cur = sec
		return sec
	}

	for idx, rawLine := range lines {
		line := idx + 1
		raw := stripComment(rawLine)
		s := strings.TrimSpace(raw)
		if s == "" {
			pendingBreak = true
			continue
		}
		if m := regexp.MustCompile(`^\[([^\]\n]{1,12})\][ \t]*([\s\S]*)$`).FindStringSubmatch(s); m != nil {
			typ := m[1]
			if _, ok := headerTypes[typ]; ok {
				subject := strings.TrimSpace(m[2])
				switch typ {
				case "总处理":
					newSection("total", typ, subjectOrDefault(subject, typ), line)
					lex.Total = cur
				case "内部":
					if subject == "" {
						lex.Warnings = append(lex.Warnings, fmt.Sprintf("第 %d 行：[内部] 段没有名字", line))
					}
					newSection("internal", typ, subject, line)
				default:
					newSection("event", typ, subjectOrDefault(subject, typ), line)
				}
				pendingBreak = false
				continue
			}
		}
		if pendingBreak && isTriggerLike(s) {
			sec := newSection("trigger", "触发词", s, line)
			sec.Alternatives = SplitAlternatives(s)
			pendingBreak = false
			continue
		}
		if cur == nil {
			cur = newSection("text", "文本", "（文件头）", line)
		}
		cur.Body = append(cur.Body, classifyLine(raw, line))
		pendingBreak = false
	}

	for _, sec := range lex.Sections {
		buildSectionIndex(sec, lex)
	}
	return buildLexiconIndex(lex)
}

func subjectOrDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func buildSectionIndex(sec *Section, lex *Lexicon) {
	nodes := sec.Body
	for i, n := range nodes {
		sec.ByLine[n.Line] = i
	}
	stack := []int{}
	for i := range nodes {
		n := &nodes[i]
		switch n.T {
		case "if":
			stack = append(stack, i)
		case "ifend":
			if len(stack) == 0 {
				lex.Warnings = append(lex.Warnings, fmt.Sprintf("第 %d 行：如果尾 没有对应的 如果", n.Line))
				n.T = "noop"
				continue
			}
			open := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			nodes[open].EndIdx = i
			n.T = "noop"
			n.Owner = open
		}
	}
	for _, open := range stack {
		nodes[open].EndIdx = len(nodes)
		lex.Warnings = append(lex.Warnings, fmt.Sprintf("第 %d 行：如果 没有 如果尾，按段尾处理", nodes[open].Line))
	}
	if sec.Kind == "trigger" {
		alts := sec.Alternatives
		if len(alts) == 0 {
			alts = []string{sec.Name}
		}
		for _, a := range alts {
			sec.Patterns = append(sec.Patterns, BuildTriggerPattern(a))
		}
		if len(sec.Body) == 0 {
			lex.Warnings = append(lex.Warnings, fmt.Sprintf("第 %d 行：触发词段「%s」没有内容", sec.Line, sec.Name))
		}
	}
}

func buildLexiconIndex(lex *Lexicon) *Lexicon {
	lex.Triggers = nil
	lex.Internal = make(map[string]*Section)
	lex.Events = make(map[string]*Section)
	for _, sec := range lex.Sections {
		switch sec.Kind {
		case "trigger":
			lex.Triggers = append(lex.Triggers, sec)
		case "internal":
			lex.Internal[sec.Name] = sec
		case "event":
			lex.Events[sec.Type+"|"+sec.Name] = sec
		}
	}
	return lex
}

// LoadLexiconFile loads and parses a .txt file.
func LoadLexiconFile(file string) (*Lexicon, error) {
	text, err := readLexiconText(file)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	return ParseLexicon(text, name, file), nil
}

// FindSectionByName finds a section by name.
func FindSectionByName(lex *Lexicon, name string) *Section {
	if name == "" {
		return nil
	}
	if sec, ok := lex.Internal[name]; ok {
		return sec
	}
	for _, sec := range lex.Sections {
		if sec.Kind == "trigger" && sec.Name == name {
			return sec
		}
		if sec.Kind == "event" && sec.Name == name {
			return sec
		}
	}
	return nil
}

// FindEventSection finds an event section.
func FindEventSection(lex *Lexicon, typ, subject string) *Section {
	return lex.Events[typ+"|"+subject]
}

// MatchTrigger matches message text against triggers.
func MatchTrigger(lex *Lexicon, text string) *MatchResult {
	s := strings.TrimSpace(text)
	if s == "" {
		return nil
	}
	variants := []string{s, s + " "}
	for _, sec := range lex.Triggers {
		for _, p := range sec.Patterns {
			for _, v := range variants {
				m := p.Re.FindStringSubmatch(v)
				if m != nil {
					caps := []string{}
					if len(m) > 1 {
						caps = append(caps, m[1:]...)
					}
					return &MatchResult{Sec: sec, Captures: caps, Matched: m[0]}
				}
			}
		}
	}
	return nil
}
