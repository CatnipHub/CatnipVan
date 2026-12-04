import { useMemo, useState } from "react";
import { Icon } from "@/components/Icon";
import { ListPane } from "@/components/ListPane";
import { Card, Empty, PageHead, SegmentView } from "@/components/ui";
import { useApp } from "@/context/AppContext";
import type { MsgEntry } from "@/types/catnipvan";

const TYPE_LABEL: Record<string, string> = {
  group_message: "群消息",
  private_message: "私聊",
  message_sent: "已发送",
  notice: "通知",
};

function when(t: number) {
  return new Date(t * 1000).toLocaleString();
}

export function MessagesView() {
  const { messages } = useApp();
  const [q, setQ] = useState("");
  const [bot, setBot] = useState("");
  const [dir, setDir] = useState("");
  const [sel, setSel] = useState<number | null>(null);

  const bots = useMemo(() => Array.from(new Set(messages.map((m) => m.botId))), [messages]);
  const rows = useMemo(() => {
    const n = q.trim().toLowerCase();
    return messages
      .filter((m) => (!bot || m.botId === bot) && (!dir || m.direction === dir))
      .filter((m) => !n || `${m.content} ${m.userId} ${m.groupId ?? ""}`.toLowerCase().includes(n))
      .slice()
      .reverse();
  }, [messages, q, bot, dir]);

  const current: MsgEntry | undefined = rows.find((m) => m.id === sel) ?? rows[0];

  return (
    <div className="split">
      <ListPane
        search={q}
        onSearch={setQ}
        placeholder="搜索消息 / QQ / 群号…"
        selectedId={current ? String(current.id) : null}
        onSelect={(id) => setSel(Number(id))}
        items={rows.map((m) => ({
          id: String(m.id),
          title: `${m.direction === "out" ? "→" : "←"} ${m.content.slice(0, 40) || "（空）"}`,
          subtitle: `${new Date(m.time * 1000).toTimeString().slice(0, 8)} · ${m.botId} · ${m.groupId ? "群 " + m.groupId : m.userId}`,
        }))}
        toolbar={
          <div className="row" style={{ padding: "0 8px 6px" }}>
            <select value={bot} onChange={(e) => setBot(e.target.value)} aria-label="机器人">
              <option value="">全部机器人</option>
              {bots.map((b) => (
                <option key={b}>{b}</option>
              ))}
            </select>
            <select value={dir} onChange={(e) => setDir(e.target.value)} aria-label="方向">
              <option value="">全部方向</option>
              <option value="in">仅接收</option>
              <option value="out">仅发送</option>
            </select>
          </div>
        }
      />
      <div className="page">
        <PageHead title="消息流" sub={`内存中保留最近 ${messages.length} 条（上限 500）`} />
        <div className="page-body">
          {!current ? (
            <Empty title="暂无消息" hint="机器人收发消息后会实时显示在这里。" />
          ) : (
            <div className="grid">
              <Card title="消息内容">
                <SegmentView segments={current.segments} />
              </Card>
              <Card
                title="详情"
                actions={
                  <button
                    type="button"
                    className="btn-ghost"
                    onClick={() => void window.catnipvan.app.copy(JSON.stringify(current, null, 2))}
                  >
                    <Icon name="copy" size={14} /> 复制 JSON
                  </button>
                }
              >
                <table className="t">
                  <tbody>
                    <tr><td className="muted">时间</td><td>{when(current.time)}</td></tr>
                    <tr><td className="muted">机器人</td><td>{current.botId}</td></tr>
                    <tr><td className="muted">类型</td><td>{TYPE_LABEL[current.type] ?? current.type}</td></tr>
                    <tr><td className="muted">方向</td><td>{current.direction === "out" ? "发送" : "接收"}</td></tr>
                    <tr><td className="muted">用户</td><td>{current.userId || "-"}</td></tr>
                    {current.groupId ? <tr><td className="muted">群</td><td>{current.groupId}</td></tr> : null}
                  </tbody>
                </table>
              </Card>
              {current.raw !== undefined ? (
                <Card title="原始数据">
                  <pre className="code">{JSON.stringify(current.raw, null, 2)}</pre>
                </Card>
              ) : null}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
