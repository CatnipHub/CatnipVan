import { useCallback, useEffect, useMemo, useState } from "react";
import { ListPane, type ListPaneItem } from "@/components/ListPane";
import { rpc } from "@/hooks/useRpc";
import type { StatusResult } from "@/types/catnipvan";

export function AdaptersView() {
  const [types, setTypes] = useState<string[]>([]);
  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [bots, setBots] = useState<StatusResult["bots"]>([]);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      const status = await rpc<StatusResult>("status");
      setTypes(status.adapterTypes ?? []);
      setBots(status.bots ?? []);
      setSelectedId((cur) => cur ?? status.adapterTypes?.[0] ?? null);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return types.filter((t) => !q || t.toLowerCase().includes(q));
  }, [types, search]);

  const items: ListPaneItem[] = filtered.map((t) => ({
    id: t,
    title: t,
    subtitle: `${bots.filter((b) => b.type === t).length} 实例`,
  }));

  const using = bots.filter((b) => String(b.type) === selectedId);

  return (
    <>
      <ListPane
        search={search}
        onSearch={setSearch}
        placeholder="搜索适配器类型"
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
        <div className="panel-title">adapterTypes · status</div>
        <div className="detail-scroll">
          {error ? <p className="error-text">{error}</p> : null}
          {selectedId ? (
            <>
              <p style={{ marginBottom: 8 }}>
                类型 <strong>{selectedId}</strong> 的已配置机器人：
              </p>
              <pre className="mono">{JSON.stringify(using, null, 2)}</pre>
            </>
          ) : (
            <p className="muted">status.adapterTypes 列出内置适配器工厂名称。</p>
          )}
        </div>
      </div>
    </>
  );
}