import { useCallback, useEffect, useMemo, useState } from "react";
import { ListPane, type ListPaneItem } from "@/components/ListPane";
import { rpc } from "@/hooks/useRpc";
import type { BotInfo } from "@/types/catnipvan";

export function BotsView() {
  const [bots, setBots] = useState<BotInfo[]>([]);
  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      const list = await rpc<BotInfo[]>("bots.list");
      setBots(list);
      setSelectedId((cur) => cur ?? (list[0]?.botId ? String(list[0].botId) : null));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return bots.filter((b) => {
      const id = String(b.botId ?? "");
      return !q || id.toLowerCase().includes(q) || String(b.type ?? "").toLowerCase().includes(q);
    });
  }, [bots, search]);

  const items: ListPaneItem[] = filtered.map((b) => ({
    id: String(b.botId ?? ""),
    title: String(b.botId ?? "(未知)"),
    subtitle: String(b.type ?? ""),
  }));

  const selected = filtered.find((b) => String(b.botId) === selectedId) ?? null;

  return (
    <>
      <ListPane
        search={search}
        onSearch={setSearch}
        items={items}
        selectedId={selectedId}
        onSelect={setSelectedId}
        toolbar={
          <button type="button" className="btn-ghost" onClick={load}>
            刷新
          </button>
        }
      />
      <div className="editor-pane">
        <div className="panel-title">机器人状态</div>
        <div className="detail-scroll">
          {error ? <p className="error-text">{error}</p> : null}
          {selected ? (
            <pre className="mono">{JSON.stringify(selected, null, 2)}</pre>
          ) : (
            <p className="muted">从 RPC bots.list / status 加载机器人列表。</p>
          )}
        </div>
      </div>
    </>
  );
}