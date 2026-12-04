package txtlex

// Template is a starter lexicon shown in the workshop.
type Template struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Desc  string `json:"desc"`
	Text  string `json:"text"`
}

// Templates are verified by TestTemplates: every one parses without
// warnings, only uses known commands and produces output when triggered.
var Templates = []Template{
	{
		ID:    "menu",
		Title: "菜单",
		Desc:  "发送「菜单」或「帮助」时回复功能列表",
		Text: `// 菜单：触发词用 | 分隔多个说法；段与段之间用空行隔开
// 文本行不会自动换行，要换行请在行末写 \\n
菜单|帮助
功能菜单\n
1. 签到\n
2. 抽签\n
3. 说 内容（让我复述）
`,
	},
	{
		ID:    "greet",
		Title: "问候（带变量）",
		Desc:  "使用 %昵称% 等内置变量",
		Text: `你好|在吗|在不在
你好呀，%昵称%\n
现在是 %时间HH%:%时间mm%，今天周%时间周%
`,
	},
	{
		ID:    "echo",
		Title: "正则捕获",
		Desc:  "触发词里写正则，用 %括号1% 取括号内容",
		Text: `说 (.+)
你让我说：%括号1%
`,
	},
	{
		ID:    "checkin",
		Title: "每日签到（读写存档）",
		Desc:  "用 $读$/$写$ 保存每个人的签到日期和积分，一天只能签一次",
		Text: `签到
d:%时间yyyy%-%时间MM%-%时间dd%
l:$读 签到 日期%QQ% 无$
如果:%l%==%d%
%昵称%，今天已经签到过了
中断
如果尾
p:$读 签到 积分%QQ% 0$
p:[%p%+10]
$写 签到 积分%QQ% %p%$
$写 签到 日期%QQ% %d%$
%昵称%，签到成功，积分 %p%
`,
	},
	{
		ID:    "draw",
		Title: "抽签（随机数与分支）",
		Desc:  "用 $随机数 最小 最大$ 配合 如果 分支",
		Text: `抽签
r:$随机数 1 3$
如果:%r%==1
上上签
中断
如果尾
如果:%r%==2
中平签
中断
如果尾
下下签，明天会更好
`,
	},
	{
		ID:    "hitokoto",
		Title: "访问接口",
		Desc:  "用 $访问 网址$ 取文本（会被风险扫描标为「网络访问」）",
		Text: `一言
t:$访问 https://v1.hitokoto.cn/?encode=text$
%t%
`,
	},
}
