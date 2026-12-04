import { useCallback, useEffect, useMemo, useState } from "react";
import { ListPane, type ListPaneItem } from "@/components/ListPane";
import { Icon } from "@/components/Icon";
import { rpc } from "@/hooks/useRpc";
import type { StatusResult } from "@/types/catnipvan";

type TxtFile = { id: string; name: string; subtitle: string };

async function listTxtFiles(): Promise<TxtFile[]> {
  const res = (await rpc<Array<Record<string, unknown>> | null>("txtlex.list")) ?? [];
  return res
    .map((x) => {
      const name = String(x.name ?? "");
      const sections = Number(x.sections ?? 0);
      const warnings = Number(x.warnings ?? 0);
      return {
        id: name,
        name,
        subtitle: `${sections} 段${warnings > 0 ? ` · ${warnings} 条警告` : ""}`,
      };
    })
    .sort((l, r) => l.name.localeCompare(r.name));
}

async function loadFile(name: string): Promise<string> {
  const res = await rpc<{ name: string; text: string }>("txtlex.get", { name });
  return res.text ?? "";
}

export function TxtlexView() {
  const [files, setFiles] = useState<TxtFile[]>([]);
  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [text, setText] = useState("");
  const [meta, setMeta] = useState<StatusResult["txtlex"] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const loadList = useCallback(async (keep?: string | null) => {
    setError(null);
    try {
      const status = await rpc<StatusResult>("status");
      setMeta(status.txtlex ?? null);
      const list = await listTxtFiles();
      setFiles(list);
      const want = keep ?? selectedId;
      const pick = want && list.find((f) => f.id === want) ? want : list[0]?.id ?? null;
      setSelectedId(pick);
      if (pick) setText(await loadFile(pick));
      else setText("");
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, [selectedId]);

  useEffect(() => {
    loadList();
  }, []);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return files.filter((f) => !q || f.name.toLowerCase().includes(q));
  }, [files, search]);

  const items: ListPaneItem[] = filtered.map((f) => ({ id: f.id, title: f.name, subtitle: f.subtitle }));

  const onSelect = async (id: string) => {
    setSelectedId(id);
    setError(null);
    setNotice(null);
    try {
      setText(await loadFile(id));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  };

  const create = async () => {
    const name = window.prompt("新词库名称（不含 .txt）");
    if (!name) return;
    if (!/^[^\\/:*?"<>|]+$/.test(name)) {
      setError("名称包含非法字符");
      return;
    }
    if (files.some((f) => f.name === name)) {
      setError("词库已存在");
      return;
    }
    try {
      await rpc("txtlex.save", { name, text: `# ${name}\n` });
      setSelectedId(name);
      await loadList(name);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  };

  const save = async () => {
    if (!selectedId) return;
    setSaving(true);
    setError(null);
    try {
      await rpc("txtlex.save", { name: selectedId, text });
      setNotice("已保存");
      await loadList(selectedId);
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
        placeholder="搜索 TXT 词库"
        items={items}
        selectedId={selectedId}
        onSelect={onSelect}
        toolbar={
          <>
            <button type="button" className="btn-ghost" onClick={() => loadList()}>
              <Icon name="sync" size={14} /> 刷新
            </button>
            <button type="button" className="btn-ghost" onClick={create}>
              <Icon name="add" size={14} /> 新建
            </button>
          </>
        }
      />
      <div className="editor-pane">
        <div className="panel-title">
          文本词库
          {meta ? (
            <span className="muted">
              {" "}
              · {meta.lexDir} / {meta.dataDir}
            </span>
          ) : null}
        </div>
        <div className="detail-scroll">
          {error ? <p className="error-text">{error}</p> : null}
          {notice ? <p className="muted">{notice}</p> : null}
          <textarea value={text} onChange={(e) => setText(e.target.value)} spellCheck={false} rows={24} className="mono" />
          <div style={{ marginTop: 8 }}>
            <button type="button" className="btn-primary" onClick={save} disabled={saving || !selectedId}>
              保存
            </button>
          </div>
        </div>
      </div>
    </>
  );
}