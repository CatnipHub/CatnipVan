import { useCallback, useEffect, useMemo, useState } from "react";
import { ListPane, type ListPaneItem } from "@/components/ListPane";
import { Icon } from "@/components/Icon";
import { rpc } from "@/hooks/useRpc";
import type { StatusResult } from "@/types/catnipvan";

type TxtFile = { id: string; name: string };

async function listTxtFiles(): Promise<TxtFile[]> {
  for (const method of ["txtlex.list", "txtlex.files.list"]) {
    try {
      const res = await rpc<unknown>(method);
      if (Array.isArray(res)) {
        return res.map((x) => {
          const name = typeof x === "string" ? x : String((x as Record<string, unknown>).name ?? x);
          return { id: name, name };
        });
      }
    } catch {
      /* missing */
    }
  }
  return [{ id: "sample.txt", name: "sample.txt" }];
}

async function loadFile(name: string): Promise<string> {
  for (const method of ["txtlex.get", "txtlex.file.get"]) {
    try {
      const res = await rpc<string | { content?: string }>(method, { name, file: name });
      if (typeof res === "string") return res;
      if (res && typeof res === "object" && "content" in res) return String(res.content ?? "");
    } catch {
      /* missing */
    }
  }
  return `# ${name}\n（等待 catnipvand 提供 txtlex.* RPC）\n`;
}

export function TxtlexView() {
  const [files, setFiles] = useState<TxtFile[]>([]);
  const [search, setSearch] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [text, setText] = useState("");
  const [meta, setMeta] = useState<StatusResult["txtlex"] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const loadList = useCallback(async () => {
    setError(null);
    try {
      const status = await rpc<StatusResult>("status");
      setMeta(status.txtlex ?? null);
      const list = await listTxtFiles();
      setFiles(list);
      const pick = selectedId && list.find((f) => f.id === selectedId) ? selectedId : list[0]?.id ?? null;
      setSelectedId(pick);
      if (pick) setText(await loadFile(pick));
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

  const items: ListPaneItem[] = filtered.map((f) => ({ id: f.id, title: f.name }));

  const onSelect = async (id: string) => {
    setSelectedId(id);
    setText(await loadFile(id));
  };

  const save = async () => {
    if (!selectedId) return;
    setSaving(true);
    setError(null);
    try {
      await rpc("txtlex.save", { name: selectedId, content: text });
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
          <button type="button" className="btn-ghost" onClick={loadList}>
            <Icon name="folder" size={14} /> 刷新
          </button>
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
          <textarea value={text} onChange={(e) => setText(e.target.value)} spellCheck={false} rows={24} className="mono" />
          <div style={{ marginTop: 8 }}>
            <button type="button" className="btn-primary" onClick={save} disabled={saving}>
              保存 (txtlex.save)
            </button>
          </div>
        </div>
      </div>
    </>
  );
}