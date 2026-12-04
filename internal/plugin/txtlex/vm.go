package txtlex

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/capability"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

const (
	maxSteps      = 4000
	maxDepth      = 12
	maxSleepTotal = 30_000
)

// VMIO is the runtime bridge for sends and APIs.
type VMIO interface {
	Send(ctx context.Context, chain message.Chain) error
	SendTo(ctx context.Context, scene, target string, chain message.Chain) error
	API(ctx context.Context, action string, params map[string]any) (any, error)
	Reload(ctx context.Context) error
	Groups() []string
	Members(ctx context.Context, groupID string) ([]MemberInfo, error)
}

// MemberInfo is a cached group member row.
type MemberInfo struct {
	Uin  string
	Nick string
	Role string
}

// VMEnv is the execution environment.
type VMEnv struct {
	Lex      *Lexicon
	Store    *LexiconStore
	IO       VMIO
	Builtins map[string]string
	Masters  []string
	Caps     capability.Set
	Text     string
	Segments message.Chain
	Captures []string
	Args     []string
	Random   func() float64
	Trace    bool
}

// World is per-invocation VM state.
type World struct {
	Env            VMEnv
	Vars           map[string]string
	Out            strings.Builder
	Aborted        bool
	Steps          int
	Depth          int
	SleepTotal     int
	Dispatched     bool
	Captures       []string
	Missing        map[string]int
	Unmatched      []string
	Errors         []string
	CurrentSection *Section
	Trace          []int
}

// RunReport is the VM result summary.
type RunReport struct {
	Dispatched bool             `json:"dispatched"`
	Aborted    bool             `json:"aborted"`
	Errors     []string         `json:"errors"`
	Unmatched  []string         `json:"unmatched"`
	Missing    []map[string]any `json:"missing"`
	Steps      int              `json:"steps"`
	Trace      []int            `json:"trace,omitempty"`
	Section    string           `json:"section"`
}

func newWorld(env VMEnv) *World {
	if env.Builtins == nil {
		env.Builtins = map[string]string{}
	}
	if env.Args == nil {
		env.Args = []string{env.Text}
	}
	if env.Random == nil {
		env.Random = rand.Float64
	}
	return &World{
		Env:      env,
		Vars:     make(map[string]string),
		Missing:  make(map[string]int),
		Captures: append([]string{}, env.Captures...),
		Trace:    nil,
	}
}

func (r *RunReport) fromWorld(w *World) {
	r.Dispatched = w.Dispatched
	r.Aborted = w.Aborted
	r.Errors = append([]string{}, w.Errors...)
	r.Unmatched = append([]string{}, w.Unmatched...)
	r.Steps = w.Steps
	r.Trace = w.Trace
	if w.CurrentSection != nil {
		r.Section = w.CurrentSection.Name
	}
	for name, cnt := range w.Missing {
		r.Missing = append(r.Missing, map[string]any{"name": name, "count": cnt})
	}
}

// HandleMessage runs total handling then trigger dispatch.
func HandleMessage(ctx context.Context, lex *Lexicon, env VMEnv) (*RunReport, error) {
	w := newWorld(env)
	w.Env.Lex = lex
	if env.Trace {
		w.Trace = []int{}
	}
	if lex.Total != nil {
		if err := runSection(ctx, w, lex.Total); err != nil {
			return nil, err
		}
		if w.Dispatched || w.Aborted {
			if err := flush(ctx, w); err != nil {
				w.Errors = append(w.Errors, err.Error())
			}
			rep := &RunReport{}
			rep.fromWorld(w)
			return rep, nil
		}
	}
	if !w.Aborted {
		if hit := MatchTrigger(lex, env.Text); hit != nil {
			w.Captures = hit.Captures
			w.Dispatched = true
			if err := runSection(ctx, w, hit.Sec); err != nil {
				return nil, err
			}
		}
	}
	if err := flush(ctx, w); err != nil {
		w.Errors = append(w.Errors, err.Error())
	}
	rep := &RunReport{}
	rep.fromWorld(w)
	return rep, nil
}

// HandleEventSection runs an event section.
func HandleEventSection(ctx context.Context, lex *Lexicon, env VMEnv, typ, subject string) (*RunReport, error) {
	sec := FindEventSection(lex, typ, subject)
	if sec == nil {
		return nil, nil
	}
	w := newWorld(env)
	w.Env.Lex = lex
	w.Dispatched = true
	if err := runSection(ctx, w, sec); err != nil {
		return nil, err
	}
	if err := flush(ctx, w); err != nil {
		w.Errors = append(w.Errors, err.Error())
	}
	rep := &RunReport{}
	rep.fromWorld(w)
	return rep, nil
}

func runSection(ctx context.Context, w *World, sec *Section) error {
	if sec == nil || w.Aborted {
		return nil
	}
	if w.Depth >= maxDepth {
		w.Errors = append(w.Errors, fmt.Sprintf("调用层级超过 %d：%s", maxDepth, sec.Name))
		return nil
	}
	w.Depth++
	prev := w.CurrentSection
	w.CurrentSection = sec
	defer func() {
		w.Depth--
		w.CurrentSection = prev
	}()

	body := sec.Body
	for i := 0; i < len(body); {
		if w.Aborted {
			break
		}
		w.Steps++
		if w.Steps > maxSteps {
			line := 0
			if i < len(body) {
				line = body[i].Line
			}
			w.Errors = append(w.Errors, fmt.Sprintf("步数超过 %d（%s 第 %d 行）", maxSteps, sec.Name, line))
			w.Aborted = true
			break
		}
		node := body[i]
		if w.Trace != nil {
			w.Trace = append(w.Trace, node.Line)
		}
		switch node.T {
		case "if":
			ok, err := evalCond(ctx, w, node.Expr)
			if err != nil {
				w.Errors = append(w.Errors, err.Error())
				i++
				continue
			}
			if ok {
				i++
			} else if node.EndIdx <= 0 || node.EndIdx >= len(body) {
				return nil
			} else {
				i = node.EndIdx + 1
			}
		case "return":
			return nil
		case "break":
			w.Aborted = true
			return nil
		case "noop":
			i++
		case "text":
			s, err := render(ctx, w, node.Raw)
			if err != nil {
				w.Errors = append(w.Errors, err.Error())
			}
			w.Out.WriteString(s)
			i++
		case "assign":
			v, err := render(ctx, w, node.Value)
			if err != nil {
				w.Errors = append(w.Errors, err.Error())
			}
			w.Vars[node.Name] = valLiteral(v)
			i++
		case "cmd":
			jump, extra, err := execCommand(ctx, w, node, false)
			if err != nil {
				w.Errors = append(w.Errors, err.Error())
				i++
				continue
			}
			if jump > 0 {
				idx := findLineIndex(body, jump)
				if idx < 0 {
					return nil
				}
				i = idx
				continue
			}
			if extra != "" {
				w.Out.WriteString(extra)
			}
			i++
		default:
			i++
		}
	}
	return nil
}

func findLineIndex(body []Node, line int) int {
	for i, n := range body {
		if n.Line >= line {
			return i
		}
	}
	return -1
}

func flush(ctx context.Context, w *World) error {
	out := strings.TrimSpace(w.Out.String())
	if out == "" {
		w.Out.Reset()
		return nil
	}
	chain := ToChain(out)
	w.Out.Reset()
	if w.Env.IO == nil {
		return nil
	}
	return w.Env.IO.Send(ctx, chain)
}

var segRe = regexp.MustCompile(`±(img|at)=([^±\n]+)±`)

// ToChain converts ± markers to message.Chain.
func ToChain(text string) message.Chain {
	s := strings.ReplaceAll(text, `\n`, "\n")
	var out message.Chain
	last := 0
	for _, loc := range segRe.FindAllStringSubmatchIndex(s, -1) {
		before := s[last:loc[0]]
		if strings.TrimSpace(before) != "" {
			out = append(out, message.Text(before))
		}
		kind := s[loc[2]:loc[3]]
		payload := strings.TrimSpace(s[loc[4]:loc[5]])
		switch kind {
		case "img":
			out = append(out, message.Image(payload))
		case "at":
			out = append(out, message.At(payload))
		}
		last = loc[1]
	}
	if tail := s[last:]; strings.TrimSpace(tail) != "" {
		out = append(out, message.Text(tail))
	}
	return out
}

func render(ctx context.Context, w *World, s string) (string, error) {
	if s == "" {
		return "", nil
	}
	out := s
	if strings.Contains(out, "$") {
		var err error
		out, err = renderInline(ctx, w, out)
		if err != nil {
			return "", err
		}
	}
	out = substVars(w, out)
	if strings.Contains(out, "[") {
		out = expandArith(out)
	}
	if strings.Contains(out, "[") && len(w.Vars) > 0 {
		out = expandIndex(w, out)
	}
	if strings.Contains(out, "%") {
		out = substVars(w, out)
	}
	return out, nil
}

func renderInline(ctx context.Context, w *World, s string) (string, error) {
	var b strings.Builder
	i := 0
	for i < len(s) {
		a := strings.Index(s[i:], "$")
		if a < 0 {
			b.WriteString(s[i:])
			break
		}
		a += i
		b.WriteString(s[i:a])
		bb := strings.Index(s[a+1:], "$")
		if bb < 0 {
			b.WriteString(s[a:])
			break
		}
		bb = a + 1 + bb
		inner := s[a+1 : bb]
		v, err := evalInline(ctx, w, inner)
		if err != nil {
			return "", err
		}
		b.WriteString(v)
		i = bb + 1
	}
	return b.String(), nil
}

func evalInline(ctx context.Context, w *World, inner string) (string, error) {
	node := parseCommand(inner)
	if node == nil {
		return "", nil
	}
	_, extra, err := execCommand(ctx, w, *node, true)
	if err != nil {
		return "", err
	}
	return extra, nil
}

func parseCommand(inner string) *Node {
	t := strings.TrimSpace(inner)
	if t == "" {
		return nil
	}
	re := regexp.MustCompile(`^([^\s$]+)\s*([\s\S]*)$`)
	m := re.FindStringSubmatch(t)
	if m == nil {
		return nil
	}
	rest := strings.TrimSpace(m[2])
	var args []string
	if rest != "" {
		args = strings.Fields(rest)
	}
	return &Node{T: "cmd", Name: m[1], Args: args, Rest: rest}
}

func substVars(w *World, s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	t := strings.ReplaceAll(s, "%%", "%")
	re := regexp.MustCompile(`%([^%\n]{1,24})%`)
	return re.ReplaceAllStringFunc(t, func(m string) string {
		name := m[1 : len(m)-1]
		return resolveVar(w, name)
	})
}

func pad2(n int) string {
	return fmt.Sprintf("%02d", n)
}

func resolveVar(w *World, name string) string {
	now := time.Now()
	switch name {
	case "时间戳秒":
		return strconv.FormatInt(now.Unix(), 10)
	case "时间戳":
		return strconv.FormatInt(now.UnixMilli(), 10)
	}
	if strings.HasPrefix(name, "时间") {
		f := strings.TrimPrefix(name, "时间")
		switch f {
		case "yyyy", "YYYY":
			return strconv.Itoa(now.Year())
		case "MM":
			return pad2(int(now.Month()))
		case "dd":
			return pad2(now.Day())
		case "HH":
			return pad2(now.Hour())
		case "mm":
			return pad2(now.Minute())
		case "ss":
			return pad2(now.Second())
		case "周":
			return string([]rune("日一二三四五六")[now.Weekday()])
		default:
			return fmt.Sprintf("%s:%s:%s", pad2(now.Hour()), pad2(now.Minute()), pad2(now.Second()))
		}
	}
	if m := regexp.MustCompile(`^随机数(\d+)-(\d+)$`).FindStringSubmatch(name); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		if b < a {
			a, b = b, a
		}
		return strconv.Itoa(a + int(w.Env.Random()*float64(b-a+1)))
	}
	if m := regexp.MustCompile(`^括号(\d+)$`).FindStringSubmatch(name); m != nil {
		i, _ := strconv.Atoi(m[1])
		if i > 0 && i <= len(w.Captures) {
			return w.Captures[i-1]
		}
		return ""
	}
	if m := regexp.MustCompile(`^参数-(\d+)$`).FindStringSubmatch(name); m != nil {
		i, _ := strconv.Atoi(m[1])
		if i > 0 && i <= len(w.Env.Args) {
			return w.Env.Args[i-1]
		}
		return ""
	}
	if v, ok := w.Vars[name]; ok {
		return v
	}
	if v, ok := w.Env.Builtins[name]; ok {
		return v
	}
	return ""
}

var arithRe = regexp.MustCompile(`\[([^[\]\n]{1,48})\]`)

func expandArith(s string) string {
	return arithRe.ReplaceAllStringFunc(s, func(all string) string {
		inner := arithRe.FindStringSubmatch(all)
		if inner == nil {
			return all
		}
		t := strings.TrimSpace(inner[1])
		if t == "" || !regexp.MustCompile(`^[-+*/%().\d\s]+$`).MatchString(t) {
			return all
		}
		n := evalExpr(t)
		if math.IsNaN(n) {
			return all
		}
		r := math.Round(n*1e6) / 1e6
		return strconv.FormatFloat(r, 'f', -1, 64)
	})
}

// EvalExpr parses a numeric expression.
func EvalExpr(input string) float64 {
	return evalExpr(strings.ReplaceAll(input, " ", ""))
}

func evalExpr(s string) float64 {
	if s == "" || !regexp.MustCompile(`^[-+*/%().\d]+$`).MatchString(s) {
		return math.NaN()
	}
	// shunting-yard lite via recursive descent from JS port
	i := 0
	var parseExpr func() float64
	var parseTerm func() float64
	var parsePrimary func() float64
	peek := func() byte {
		if i >= len(s) {
			return 0
		}
		return s[i]
	}
	parsePrimary = func() float64 {
		if peek() == '(' {
			i++
			v := parseExpr()
			if peek() == ')' {
				i++
			}
			return v
		}
		if peek() == '+' || peek() == '-' {
			op := s[i]
			i++
			v := parsePrimary()
			if op == '-' {
				return -v
			}
			return v
		}
		start := i
		for i < len(s) && (s[i] == '.' || (s[i] >= '0' && s[i] <= '9')) {
			i++
		}
		v, err := strconv.ParseFloat(s[start:i], 64)
		if err != nil {
			return math.NaN()
		}
		return v
	}
	parseTerm = func() float64 {
		v := parsePrimary()
		for peek() == '*' || peek() == '/' || peek() == '%' {
			op := s[i]
			i++
			r := parsePrimary()
			switch op {
			case '*':
				v *= r
			case '/':
				v /= r
			case '%':
				v = math.Mod(v, r)
			}
		}
		return v
	}
	parseExpr = func() float64 {
		v := parseTerm()
		for peek() == '+' || peek() == '-' {
			op := s[i]
			i++
			r := parseTerm()
			if op == '+' {
				v += r
			} else {
				v -= r
			}
		}
		return v
	}
	v := parseExpr()
	if i != len(s) {
		return math.NaN()
	}
	return v
}

func expandIndex(w *World, s string) string {
	re := regexp.MustCompile(`([\p{Han}A-Za-z_]{1,4})\[([^[\]\n]{0,24})\](?:\[([^[\]\n]{1,24})\])?`)
	out := s
	for round := 0; round < 3; round++ {
		next := re.ReplaceAllStringFunc(out, func(all string) string {
			m := re.FindStringSubmatch(all)
			if m == nil {
				return all
			}
			name, idx, field := m[1], m[2], ""
			if len(m) > 3 {
				field = m[3]
			}
			raw, ok := w.Vars[name]
			if !ok {
				return all
			}
			var data any
			if err := json.Unmarshal([]byte(raw), &data); err != nil {
				return all
			}
			var cur any
			if arr, ok := data.([]any); ok {
				if n, err := strconv.Atoi(idx); err == nil && n >= 0 && n < len(arr) {
					cur = arr[n]
				}
			} else if obj, ok := data.(map[string]any); ok {
				cur = obj[idx]
			}
			if field != "" {
				if mobj, ok := cur.(map[string]any); ok {
					cur = mobj[field]
				} else {
					return ""
				}
			}
			if cur == nil {
				return ""
			}
			switch t := cur.(type) {
			case string:
				return t
			case float64:
				return strconv.FormatFloat(t, 'f', -1, 64)
			default:
				b, _ := json.Marshal(cur)
				return string(b)
			}
		})
		if next == out {
			break
		}
		out = next
	}
	return out
}

func valLiteral(v string) string {
	if m := regexp.MustCompile(`^\[([\s\S]*)\]$`).FindStringSubmatch(strings.TrimSpace(v)); m != nil {
		inner := strings.TrimSpace(m[1])
		if inner != "" && regexp.MustCompile(`^[-+*/%().\d\s]+$`).MatchString(inner) {
			n := evalExpr(strings.ReplaceAll(inner, " ", ""))
			if !math.IsNaN(n) {
				return strconv.FormatFloat(n, 'f', -1, 64)
			}
		}
	}
	return v
}

func truthy(v string) bool {
	s := strings.TrimSpace(v)
	if s == "" || s == "0" {
		return false
	}
	lower := strings.ToLower(s)
	if lower == "false" || lower == "no" || s == "关" || s == "假" || s == "没有" || s == "无" {
		return false
	}
	return true
}

func compareClause(w *World, clause string) bool {
	c := strings.TrimSpace(clause)
	if c == "" {
		return false
	}
	re := regexp.MustCompile(`^(.*?)(==|!=|>=|<=|>|<)([\s\S]*)$`)
	m := re.FindStringSubmatch(c)
	if m == nil {
		return truthy(c)
	}
	l, op, r := strings.TrimSpace(m[1]), m[2], strings.TrimSpace(m[3])
	ln, lerr := strconv.ParseFloat(l, 64)
	rn, rerr := strconv.ParseFloat(r, 64)
	bothNum := l != "" && r != "" && lerr == nil && rerr == nil
	switch op {
	case "==":
		if bothNum {
			return ln == rn
		}
		return l == r
	case "!=":
		if bothNum {
			return ln != rn
		}
		return l != r
	case ">":
		if bothNum {
			return ln > rn
		}
		return l > r
	case "<":
		if bothNum {
			return ln < rn
		}
		return l < r
	case ">=":
		if bothNum {
			return ln >= rn
		}
		return l >= r
	case "<=":
		if bothNum {
			return ln <= rn
		}
		return l <= r
	}
	return false
}

func evalCond(ctx context.Context, w *World, expr string) (bool, error) {
	s, err := render(ctx, w, expr)
	if err != nil {
		return false, err
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return false, nil
	}
	for _, orPart := range strings.Split(s, "|") {
		ok := true
		for _, andPart := range strings.Split(orPart, "&") {
			if !compareClause(w, andPart) {
				ok = false
				break
			}
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

func execCommand(ctx context.Context, w *World, node Node, inline bool) (jumpLine int, extra string, err error) {
	initCommands()
	args := make([]string, 0, len(node.Args))
	for _, raw := range node.Args {
		s, e := render(ctx, w, raw)
		if e != nil {
			return 0, "", e
		}
		args = append(args, valLiteral(s))
	}
	rendered := node
	rendered.Args = args

	fn := commands[node.Name]
	if fn == nil {
		w.Missing[node.Name]++
		return 0, "", nil
	}
	return fn(ctx, w, rendered, inline)
}

type cmdFn func(ctx context.Context, w *World, node Node, inline bool) (jumpLine int, extra string, err error)

var commands map[string]cmdFn

var cmdOnce sync.Once

func initCommands() { cmdOnce.Do(initCommandsOnce) }

// CommandNames returns the names of all built-in $命令$.
func CommandNames() map[string]bool {
	initCommands()
	out := make(map[string]bool, len(commands))
	for k := range commands {
		out[k] = true
	}
	return out
}

func initCommandsOnce() {
	if commands != nil {
		return
	}
	commands = map[string]cmdFn{
		"读": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			if len(n.Args) < 2 {
				return 0, "", nil
			}
			def := strings.Join(n.Args[2:], " ")
			v, err := w.Env.Store.Read(n.Args[0], n.Args[1], def)
			return 0, v, err
		},
		"写": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			if len(n.Args) < 2 {
				return 0, "", nil
			}
			err := w.Env.Store.Write(n.Args[0], n.Args[1], strings.Join(n.Args[2:], " "))
			return 0, "", err
		},
		"存在": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			if len(n.Args) < 2 {
				return 0, "false", nil
			}
			hay, needle := n.Args[0], n.Args[1]
			if needle == "" {
				return 0, "false", nil
			}
			if hay == needle {
				return 0, "true", nil
			}
			var data any
			if json.Unmarshal([]byte(hay), &data) == nil {
				switch t := data.(type) {
				case []any:
					for _, x := range t {
						switch item := x.(type) {
						case map[string]any:
							for _, k := range []string{"Uin", "uin", "id"} {
								if v, ok := item[k]; ok && fmt.Sprint(v) == needle {
									return 0, "true", nil
								}
							}
						default:
							if fmt.Sprint(x) == needle {
								return 0, "true", nil
							}
						}
					}
				case map[string]any:
					if _, ok := t[needle]; ok {
						return 0, "true", nil
					}
				}
			}
			for _, part := range regexp.MustCompile(`[\s,，|、]+`).Split(hay, -1) {
				if part == needle {
					return 0, "true", nil
				}
			}
			return 0, "false", nil
		},
		"删除": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			if len(n.Args) <= 1 {
				ok, err := w.Env.Store.DelFile(n.Args[0])
				if err != nil {
					return 0, "", err
				}
				if ok {
					return 0, "1", nil
				}
				return 0, "0", nil
			}
			ok, err := w.Env.Store.Del(n.Args[0], n.Args[1])
			if err != nil {
				return 0, "", err
			}
			if ok {
				return 0, "1", nil
			}
			return 0, "0", nil
		},
		"键列表": cmdKeyList,
		"调用":  cmdCall,
		"回调":  cmdCallback,
		"中断": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			w.Aborted = true
			return 0, "", nil
		},
		"跳转": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			step, _ := strconv.Atoi(n.Args[0])
			if step == 0 {
				return 0, "", nil
			}
			return n.Line + step, "", nil
		},
		"休眠": cmdSleep,
		"图片": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			return 0, "±img=" + strings.Join(n.Args, " ") + "±", nil
		},
		"图": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			return 0, "±img=" + strings.Join(n.Args, " ") + "±", nil
		},
		"艾特": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			if len(n.Args) == 0 {
				return 0, "", nil
			}
			return 0, "±at=" + n.Args[0] + "±", nil
		},
		"艾特全体成员": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			return 0, "±at=all±", nil
		},
		"发送": cmdSend,
		"禁":  cmdMute,
		"踢":  cmdKick,
		"撤回": cmdRecall,
		"访问": cmdHTTPGet,
		"提交": cmdHTTPPost,
		"主人": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			if len(n.Args) == 0 {
				return 0, "0", nil
			}
			for _, m := range w.Env.Masters {
				if m == n.Args[0] {
					return 0, "1", nil
				}
			}
			return 0, "0", nil
		},
		"随机数": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			lo, _ := strconv.Atoi(n.Args[0])
			hi, _ := strconv.Atoi(n.Args[1])
			if hi < lo {
				lo, hi = hi, lo
			}
			return 0, strconv.Itoa(lo + int(w.Env.Random()*float64(hi-lo+1))), nil
		},
		"替换": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			if len(n.Args) < 2 {
				return 0, "", nil
			}
			src, find := n.Args[0], n.Args[1]
			rep := strings.Join(n.Args[2:], " ")
			if find == "" {
				return 0, src, nil
			}
			out := strings.ReplaceAll(src, find, rep)
			if find == `\n` || find == "n" {
				out = strings.ReplaceAll(src, "\n", rep)
			}
			return 0, out, nil
		},
		"取变量": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			if len(n.Args) == 0 {
				return 0, "", nil
			}
			return 0, w.Vars[n.Args[0]], nil
		},
		"词库重载": func(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
			if w.Env.IO != nil {
				_ = w.Env.IO.Reload(ctx)
			}
			return 0, "", nil
		},
	}
}

func cmdKeyList(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
	if len(n.Args) == 0 {
		return 0, "", nil
	}
	file := n.Args[0]
	mode := ""
	if len(n.Args) > 1 {
		mode = n.Args[1]
	}
	switch mode {
	case "数量":
		c, err := w.Env.Store.ListCount(file)
		return 0, strconv.Itoa(c), err
	case "清空":
		return 0, "", w.Env.Store.ListClear(file)
	case "列表":
		arg := strings.Join(n.Args[2:], " ")
		if arg == "" {
			return 0, "", nil
		}
		items, err := w.Env.Store.List(file)
		if err != nil {
			return 0, "", err
		}
		if regexp.MustCompile(`\[(序|键|值|名)\]`).MatchString(arg) {
			var lines []string
			for i, k := range items {
				line := arg
				line = strings.ReplaceAll(line, "[序]", strconv.Itoa(i+1))
				line = strings.ReplaceAll(line, "[键]", k)
				line = strings.ReplaceAll(line, "[值]", k)
				line = strings.ReplaceAll(line, "[名]", k)
				lines = append(lines, line)
			}
			return 0, strings.Join(lines, "\n"), nil
		}
		if regexp.MustCompile(`^[^\s[\]{}]{1,12}$`).MatchString(arg) {
			b, _ := json.Marshal(items)
			w.Vars[arg] = string(b)
		}
		return 0, "", nil
	}
	if matched, _ := regexp.MatchString(`^(添加|加入|增加|拉|拉黑)$`, mode); matched {
		_, _ = w.Env.Store.ListAdd(file, strings.Join(n.Args[2:], " "))
		return 0, "", nil
	}
	if matched, _ := regexp.MatchString(`^(删除|移除|删|取消拉黑|解除)$`, mode); matched {
		_, _ = w.Env.Store.ListDel(file, strings.Join(n.Args[2:], " "))
		return 0, "", nil
	}
	if strings.HasPrefix(mode, "列表存在") {
		exact := strings.Contains(mode, "精确")
		ok, err := w.Env.Store.ListHas(file, strings.Join(n.Args[2:], " "), exact)
		if err != nil {
			return 0, "", err
		}
		if ok {
			return 0, "1", nil
		}
		return 0, "0", nil
	}
	if mode == "存在" {
		ok, err := w.Env.Store.ListHas(file, strings.Join(n.Args[2:], " "), true)
		if err != nil {
			return 0, "", err
		}
		if ok {
			return 0, "1", nil
		}
		return 0, "0", nil
	}
	return 0, "", nil
}

func cmdCall(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
	delay := 0
	name := ""
	var extra []string
	if len(n.Args) > 0 && regexp.MustCompile(`^\d+$`).MatchString(n.Args[0]) {
		delay, _ = strconv.Atoi(n.Args[0])
		if len(n.Args) > 1 {
			name = n.Args[1]
			extra = n.Args[2:]
		}
	} else if len(n.Args) > 0 {
		name = n.Args[0]
		extra = n.Args[1:]
	}
	if delay > 0 {
		use := delay
		if w.SleepTotal+use > maxSleepTotal {
			use = maxSleepTotal - w.SleepTotal
		}
		if use > 0 {
			w.SleepTotal += use
			select {
			case <-ctx.Done():
				return 0, "", ctx.Err()
			case <-time.After(time.Duration(use) * time.Millisecond):
			}
		}
	}
	if err := callSection(ctx, w, name, extra); err != nil {
		return 0, "", err
	}
	return 0, "", nil
}

func cmdCallback(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
	name := ""
	var extra []string
	if len(n.Args) > 0 && regexp.MustCompile(`^\d+$`).MatchString(n.Args[0]) {
		if len(n.Args) > 1 {
			name = n.Args[1]
			extra = n.Args[2:]
		}
	} else if len(n.Args) > 0 {
		name = n.Args[0]
		extra = n.Args[1:]
	}
	return 0, "", callSection(ctx, w, name, extra)
}

func cmdSleep(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
	ms, _ := strconv.Atoi(n.Args[0])
	if ms <= 0 {
		return 0, "", nil
	}
	if w.SleepTotal+ms > maxSleepTotal {
		ms = maxSleepTotal - w.SleepTotal
	}
	if ms <= 0 {
		return 0, "", nil
	}
	w.SleepTotal += ms
	select {
	case <-ctx.Done():
		return 0, "", ctx.Err()
	case <-time.After(time.Duration(ms) * time.Millisecond):
	}
	return 0, "", nil
}

func cmdSend(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
	if n.Rest == "" {
		if err := flush(ctx, w); err != nil {
			return 0, "", err
		}
		return 0, "", nil
	}
	line, err := render(ctx, w, n.Rest)
	if err != nil {
		return 0, "", err
	}
	parts := strings.Fields(line)
	if len(parts) < 3 {
		return 0, "", nil
	}
	scene := "group"
	if parts[0] == "私聊" {
		scene = "private"
	}
	kind := parts[1]
	target := parts[2]
	payload := strings.Join(parts[3:], " ")
	var chain message.Chain
	if kind == "img" || kind == "image" {
		chain = message.Chain{message.Image(payload)}
	} else {
		chain = message.Chain{message.Text(payload)}
	}
	if w.Env.IO != nil {
		_ = w.Env.IO.SendTo(ctx, scene, target, chain)
	}
	return 0, "", nil
}

func cmdMute(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
	if w.Env.Caps == nil || !w.Env.Caps[capability.CanMute] {
		return 0, "", nil
	}
	if w.Env.IO == nil || len(n.Args) < 2 {
		return 0, "", nil
	}
	dur := 60
	if len(n.Args) > 2 {
		dur, _ = strconv.Atoi(n.Args[2])
	}
	_, err := w.Env.IO.API(ctx, "set_group_ban", map[string]any{
		"group_id": n.Args[0], "user_id": n.Args[1], "duration": dur,
	})
	return 0, "", err
}

func cmdKick(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
	if w.Env.Caps == nil || !w.Env.Caps[capability.CanKick] {
		return 0, "", nil
	}
	if w.Env.IO == nil || len(n.Args) < 2 {
		return 0, "", nil
	}
	_, err := w.Env.IO.API(ctx, "set_group_kick", map[string]any{
		"group_id": n.Args[0], "user_id": n.Args[1],
	})
	return 0, "", err
}

func cmdRecall(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
	if w.Env.IO == nil {
		return 0, "", nil
	}
	msgID := ""
	if len(n.Args) >= 3 {
		msgID = n.Args[2]
	} else if len(n.Args) > 0 {
		msgID = n.Args[0]
	}
	if msgID == "" {
		return 0, "", nil
	}
	_, err := w.Env.IO.API(ctx, "delete_msg", map[string]any{"message_id": msgID})
	return 0, "", err
}

func cmdHTTPGet(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
	url := strings.Join(n.Args, " ")
	if !regexp.MustCompile(`(?i)^https?://`).MatchString(url) {
		return 0, "", nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		w.Errors = append(w.Errors, fmt.Sprintf("$访问 失败：%s %v", url, err))
		return 0, "", nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2000))
	return 0, string(body), nil
}

func cmdHTTPPost(ctx context.Context, w *World, n Node, inline bool) (int, string, error) {
	if len(n.Args) < 2 {
		return 0, "", nil
	}
	url := n.Args[0]
	payload := strings.Join(n.Args[1:], " ")
	if !regexp.MustCompile(`(?i)^https?://`).MatchString(url) {
		return 0, "", nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(payload))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		w.Errors = append(w.Errors, fmt.Sprintf("$提交 失败：%s %v", url, err))
		return 0, "", nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2000))
	return 0, string(body), nil
}

func callSection(ctx context.Context, w *World, name string, extra []string) error {
	if name == "" {
		return nil
	}
	target := FindSectionByName(w.Env.Lex, name)
	if target == nil {
		if hit := MatchTrigger(w.Env.Lex, name); hit != nil {
			target = hit.Sec
			if len(hit.Captures) > 0 {
				w.Captures = hit.Captures
			}
		}
	}
	if target == nil {
		w.Unmatched = append(w.Unmatched, name)
		return nil
	}
	if target.Kind == "trigger" || target.Kind == "event" {
		w.Dispatched = true
	}
	prev := w.Env.Args
	if len(extra) > 0 {
		w.Env.Args = extra
	}
	err := runSection(ctx, w, target)
	w.Env.Args = prev
	return err
}
