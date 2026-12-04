import { useCallback, useEffect, useMemo, useState } from "react";
import { ListPane, type ListPaneItem } from "@/components/ListPane";
import { Icon } from "@/components/Icon";
import { rpc } from "@/hooks/useRpc";
import type { BotInfo, StatusResult } from "@/types/catnipvan";

// Lexicons are stored per bot account; the plugin matches on ev.SelfID and falls back to botId.
const selfKey = (b: BotInfo) => String(b.selfId || b.botId || "");

const EMPTY_LEXICON = { work: [], recycle: [], maxId: 0 };

export function KeywordView() {
  const [bots, setBots] = useState<BotInfo[]>([]);
  const [selfId, setSelfId] = useState("");
  const [lexicons, setLexicons] = useState<string[]>([]);
  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [editor, setEditor] = useState("");
  const [meta, setMeta] = useState<StatusResult["keyword"] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const openLexicon = useCallback(
    async (self: string, lexId: string) => {
      setError(null);
      setNotice(null);
      setSelectedId(lexId);
      try {
        const data = await rpc<unknown>("keyword.getLexicon", { selfId: self, lexiconId: lexId });
        setEditor(JSON.stringify(data, null, 2));
      } catch (e) {
        setError(e instanceof Error ? e.message : String(e));
      }
    },
    [],
  );

  const loadLexicons = useCallback(
    async (self: string, keep?: string | null) => {
      if (!self) {
        setLexicons([]);
        setSelectedId(null);
        setEditor("");
        return;
      }
      setError(null);
      try {
        const list = (await rpc<string[] | null>("keyword.listLexicons", { selfId: self })) ?? [];
        setLexicons(list);
        const pick = keep && list.includes(keep) ? keep : list[0] ?? null;
        if (pick) await openLexicon(self, pick);
        else {
          setSelectedId(null);
          setEditor("");
        }
      } catch (e) {
        setError(e instanceof Error ? e.message : String(e));
      }
    },
    [openLexicon],
  );

  const init = useCallback(async () => {
    setError(null);
    try {
      const status = await rpc<StatusResult>("status");
      setMeta(status.keyword ?? null);
      const list = await rpc<BotInfo[]>("bots.list");
      setBots(list);
      const first = list[0] ? selfKey(list[0]) : "";
      const self = selfId && list.some((b) => selfKey(b) === selfId) ? selfId : first;
      setSelfId(self);
      await loadLexicons(self, selectedId);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, [selfId, selectedId, loadLexicons]);

  useEffect(() => {
    init();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return lexicons.filter((l) => !q || l.toLowerCase().includes(q));
  }, [lexicons, search]);

  const items: ListPaneItem[] = filtered.map((l) => ({ id: l, title: l }));

  const onBotChange = async (id: string) => {
    setSelfId(id);
    setSelectedId(null);
    await loadLexicons(id, null);
  };

  const save = async () => {
    if (!selfId || !selectedId) return;
    setSaving(true);
    setError(null);
    setNotice(null);
    try {
      const parsed = JSON.parse(editor);
      await rpc("keyword.saveLexicon", { selfId, lexiconId: selectedId, data: parsed });
      setNotice("已保存");
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  };

  const create = async () => {
    const name = window.prompt("新词库名称（仅字母、数字、下划线、连字符）");
    if (!name) return;
    if (!/^[\w-]+$/.test(name)) {
      setError("词库名称只能包含字母、数字、下划线和连字符");
      return;
    }
    if (lexicons.includes(name)) {
      setError("词库已存在");
      return;
    }
    try {
      await rpc("keyword.saveLexicon", { selfId, lexiconId: name, data: EMPTY_LEXICON });
      await loadLexicons(selfId, name);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  };

  return (
    <>
      <ListPane
        search={search}
        onSearch={setSearch}
        items={items}
        selectedId={selectedId}
        onSelect={(id) => openLexicon(selfId, id)}
        toolbar={
          <>
            <select value={selfId} onChange={(e) => onBotChange(e.target.value)} aria-label="机器人">
              {bots.length === 0 ? <option value="">无机器人</option> : null}
              {bots.map((b) => (
                <option key={String(b.botId)} value={selfKey(b)}>
                  {String(b.botId)}
                  {b.selfId && b.selfId !== b.botId ? ` (${String(b.selfId)})` : ""}
                </option>
              ))}
            </select>
            <button type="button" className="btn-ghost" onClick={init}>
              <Icon name="sync" size={14} /> 刷新
            </button>
            <button type="button" className="btn-ghost" onClick={create} disabled={!selfId}>
              <Icon name="add" size={14} /> 新建
            </button>
          </>
        }
      />
      <div className="editor-pane">
        <div className="panel-title">
          词库 JSON{selectedId ? ` · ${selectedId}` : ""}
          {meta ? <span className="muted"> · {meta.dataDir}</span> : null}
        </div>
        <div className="detail-scroll">
          {error ? <p className="error-text">{error}</p> : null}
          {notice ? <p className="muted">{notice}</p> : null}
          <textarea value={editor} onChange={(e) => setEditor(e.target.value)} spellCheck={false} rows={24} />
          <div style={{ marginTop: 8, display: "flex", gap: 8 }}>
            <button type="button" className="btn-primary" onClick={save} disabled={saving || !selectedId}>
              保存
            </button>
          </div>
        </div>
      </div>
    </>
  );
}
