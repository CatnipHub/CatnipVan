import { useCallback, useEffect, useMemo, useState } from "react";
import { ListPane, type ListPaneItem } from "@/components/ListPane";
import { useRpcPush, rpc } from "@/hooks/useRpc";
import type { BotEvent, LogEntry, RpcPushPayload } from "@/types/catnipvan";

type Line = {
  id: string;
  kind: "log" | "bot";
  title: string;
  body: string;
  raw: unknown;
};

function formatLog(e: LogEntry): Line {
  const msg = String(e.msg ?? e.message ?? JSON.stringify(e));
  const lvl = e.level ? `[${e.level}] ` : "";
  return {
    id: `log-${msg}-${Math.random()}`,
    kind: "log",
    title: `${lvl}${msg}`.slice(0, 120),
    body: JSON.stringify(e, null, 2),
    raw: e,
  };
}

function formatBot(e: BotEvent): Line {
  const title = `${e.postType ?? "event"} · ${e.botId ?? ""} · ${e.rawText ?? ""}`.slice(0, 120);
  return {
    id: `bot-${e.traceId ?? e.messageId ?? Math.random()}`,
    kind: "bot",
    title,
    body: JSON.stringify(e, null, 2),
    raw: e,
  };
}

export function MessagesView() {
  const [lines, setLines] = useState<Line[]>([]);
  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const status = await rpc<{ logs?: LogEntry[] }>("status");
      const initial = (status.logs ?? []).map(formatLog).reverse();
      setLines((prev) => [...initial, ...prev].slice(-500));
    } catch {
      /* offline */
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  useRpcPush(
    useCallback((p: RpcPushPayload) => {
      if (p.method === "event.log") {
        setLines((prev) => [...prev, formatLog(p.params as LogEntry)].slice(-500));
      }
      if (p.method === "event.bot") {
        setLines((prev) => [...prev, formatBot(p.params as BotEvent)].slice(-500));
      }
    }, [])
  );

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return lines;
    return lines.filter((l) => l.title.toLowerCase().includes(q) || l.body.toLowerCase().includes(q));
  }, [lines, search]);

  const items: ListPaneItem[] = filtered.map((l) => ({
    id: l.id,
    title: l.title,
    subtitle: l.kind === "log" ? "log" : "bot",
  }));

  const selected = filtered.find((l) => l.id === selectedId) ?? filtered[filtered.length - 1] ?? null;

  useEffect(() => {
    if (!selectedId && filtered.length) setSelectedId(filtered[filtered.length - 1].id);
  }, [filtered, selectedId]);

  return (
    <>
      <ListPane
        search={search}
        onSearch={setSearch}
        placeholder="搜索消息 / 日志"
        items={items}
        selectedId={selected?.id ?? null}
        onSelect={setSelectedId}
      />
      <div className="editor-pane">
        <div className="panel-title">消息详情</div>
        <div className="detail-scroll">
          {selected ? (
            <pre className="mono">{selected.body}</pre>
          ) : (
            <p className="muted">等待 catnipvand 推送 event.log / event.bot…</p>
          )}
        </div>
      </div>
    </>
  );
}