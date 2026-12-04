package keyword

import (
	"context"
	"strconv"
	"strings"

	"github.com/Van-Zone/CatnipVan/internal/message"
	"github.com/Van-Zone/CatnipVan/internal/runtime"
)

func handleOwnerCmd(ctx context.Context, rt *runtime.Runtime, ev *message.Event, store *storage, lex *LexiconManager, text string, owners []string) bool {
	if ev.UserID == "" || !contains(owners, ev.UserID) {
		return false
	}
	selfID := ev.SelfID
	if selfID == "" {
		selfID = ev.BotID
	}
	lexID := activeLexicon(store, selfID)

	reply := func(msg string) {
		chain := message.Chain{message.Text(msg)}
		_, _ = rt.Reply(ctx, ev, chain)
	}

	switch {
	case text == "#词条列表" || text == "#词库列表":
		out, err := lex.Look(selfID, lexID, "")
		if err != nil {
			reply("读取失败: " + err.Error())
			return true
		}
		reply(out)
		return true
	case strings.HasPrefix(text, "#添加词条 "):
		parts := strings.SplitN(strings.TrimPrefix(text, "#添加词条 "), "|", 3)
		if len(parts) < 2 {
			reply("用法：#添加词条 触发词|回复|1")
			return true
		}
		mode := 1
		if len(parts) > 2 {
			mode, _ = strconv.Atoi(parts[2])
		}
		if err := lex.Add(selfID, lexID, parts[0], parts[1], mode); err != nil {
			reply("添加失败: " + err.Error())
		} else {
			reply("添加成功")
		}
		return true
	case strings.HasPrefix(text, "#删除词条 "):
		q := strings.TrimSpace(strings.TrimPrefix(text, "#删除词条 "))
		msg, err := lex.Remove(selfID, lexID, q)
		if err != nil {
			reply("删除失败: " + err.Error())
		} else {
			reply(msg)
		}
		return true
	case text == "#重载词库" || text == "#reload":
		if err := lex.Reload(selfID, lexID); err != nil {
			reply("重载失败: " + err.Error())
		} else {
			reply("词库已重载")
		}
		return true
	case strings.HasPrefix(text, "#切换词库 "):
		name := strings.TrimSpace(strings.TrimPrefix(text, "#切换词库 "))
		_, _ = store.coinsOp(selfID, "0", selfID, "0", "USED", name)
		reply("已切换词库: " + name)
		return true
	case strings.HasPrefix(text, "#词条查询 "):
		q := strings.TrimSpace(strings.TrimPrefix(text, "#词条查询 "))
		out, err := lex.Look(selfID, lexID, q)
		if err != nil {
			reply("查询失败: " + err.Error())
		} else {
			reply(out)
		}
		return true
	case text == "#技能列表":
		reply(strings.Join(globalSkills.List(), ", "))
		return true
	case strings.HasPrefix(text, "#设置别名 "):
		parts := strings.Fields(strings.TrimPrefix(text, "#设置别名 "))
		if len(parts) < 2 {
			reply("用法：#设置别名 触发词 别名")
			return true
		}
		_, _ = store.coinsOp(selfID, "0", parts[0], "0", "ALIAS", parts[1])
		reply("别名已设置")
		return true
	case strings.HasPrefix(text, "#删除别名 "):
		q := strings.TrimSpace(strings.TrimPrefix(text, "#删除别名 "))
		_, _ = store.coinsOp(selfID, "0", q, "0", "ALIAS", "")
		reply("别名已删除")
		return true
	}
	return false
}

func activeLexicon(store *storage, selfID string) string {
	v, _ := store.coinsOp(selfID, "0", selfID, "0", "USED", "")
	if v == "" || v == "0" {
		return "default"
	}
	return v
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
