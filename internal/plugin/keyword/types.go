package keyword

type LexRule struct {
	R []string `json:"r"`
	S int      `json:"s"`
}

type LexEntry map[string]any // id + one keyword key

type LexRoot struct {
	Work    []map[string]any `json:"work"`
	Recycle []map[string]any `json:"recycle"`
	MaxID   int              `json:"maxId"`
}

type LexMatch struct {
	ReplyList []string `json:"replyList"`
	Capture   []string `json:"capture,omitempty"`
	Exact     bool     `json:"exact"`
	Fuzzy     bool     `json:"fuzzy"`
	ID        int      `json:"id"`
	Keyword   string   `json:"keyword"`
}

type TaskConfig struct {
	BotID   string `json:"botId"`
	GroupID string `json:"groupId"`
	UserID  string `json:"userId"`
	Msg     string `json:"msg"`
	Time    string `json:"time"`
	Cache   bool   `json:"cache"`
}

type TaskList struct {
	Work []TaskConfig `json:"work"`
}

type CoinItem struct {
	Group  string `json:"group"`
	Type   string `json:"type"`
	User   string `json:"user"`
	Data   string `json:"data"`
	Note   string `json:"note,omitempty"`
	Uptime string `json:"uptime"`
}

type CoinStorage struct {
	Work []CoinItem `json:"work"`
}

type PluginConfig struct {
	OWNER_LIST []string       `json:"OWNER_LIST"`
	Value      map[string]any `json:"value"`
}
