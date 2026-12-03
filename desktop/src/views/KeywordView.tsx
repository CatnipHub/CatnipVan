import { useCallback, useEffect, useMemo, useState } from "react";
import { ListPane, type ListPaneItem } from "@/components/ListPane";
import { Icon } from "@/components/Icon";
import { rpc } from "@/hooks/useRpc";
import type { StatusResult } from "@/types/catnipvan";

type LexEntry = { id: string; name: string; data: unknown };

async function tryListLexicons(): Promise<LexEntry[]> {
  for (const method of ["keyword.list", "keyword.lexicons.list"]) {
    try {
      const res = await rpc<unknown>(method);
      if (Array.isArray(res)) {
        return res.map((item, i) => {
          if (typeof item === "string") {
            return { id: item, name: item, data: {} };
          }
          const o = item as Record<string, unknown>;
          const id = String(o.id ?? o.name ?? i);
          return { id, name: String(o.name ?? id), data: item };
        });
      }
      if (res && typeof res === "object") {
        return Object.entries(res as Record<string, unknown>).map(([k, v]) => ({
          id: k,
          name: k,
          data: v,
        }));
      }
    } catch {
      /* method missing */
    }
  }
  return [{ id: "default", name: "default.json", data: { rules: [] } }];
}

export function KeywordView() {
  const [lexicons, setLexicons] = useState<LexEntry[]>([]);
  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [editor, setEditor] = useState("");
  const [meta, setMeta] = useState<StatusResult["keyword"] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setError(null);
    try {
      const status = await rpc<StatusResult>("status");
      setMeta(status.keyword ?? null);
      const list = await tryListLexicons();
      setLexicons(list);
      const pick = selectedId && list.find((l) => l.id === selectedId) ? selectedId : list[0]?.id ?? null;
      setSelectedId(pick);
      const sel = list.find((l) => l.id === pick);
      if (sel) setEditor(JSON.stringify(sel.data, null, 2));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, [selectedId]);

  useEffect(() => {
    load();
  }, []);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return lexicons.filter((l) => !q || l.name.toLowerCase().includes(q));
  }, [lexicons, search]);

  const items: ListPaneItem[] = filtered.map((l) => ({ id: l.id, title: l.name }));

  const onSelect = (id: string) => {
    setSelectedId(id);
    const sel = lexicons.find((l) => l.id === id);
    if (sel) setEditor(JSON.stringify(sel.data, null, 2));
  };

  const save = async () => {
    if (!selectedId) return;
    setSaving(true);
    setError(null);
    try {
      const parsed = JSON.parse(editor);
      await rpc("keyword.save", { id: selectedId, lexicon: parsed });
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <ListPane
        search={search}
        onSearch={setSearch}
        items={items}
        selectedId={selectedId}
        onSelect={onSelect}
        toolbar={
          <>
            <button type="button" className="btn-ghost" onClick={load}>
              <Icon name="sync" size={14} /> 刷新
            </button>
          </>
        }
      />
      <div className="editor-pane">
        <div className="panel-title">
          词库 JSON
          {meta ? <span className="muted"> · {meta.dataDir}</span> : null}
        </div>
        <div className="detail-scroll">
          {error ? <p className="error-text">{error}</p> : null}
          <textarea value={editor} onChange={(e) => setEditor(e.target.value)} spellCheck={false} rows={24} />
          <div style={{ marginTop: 8, display: "flex", gap: 8 }}>
            <button type="button" className="btn-primary" onClick={save} disabled={saving}>
              保存 (keyword.save)
            </button>
          </div>
        </div>
      </div>
    </>
  );
}