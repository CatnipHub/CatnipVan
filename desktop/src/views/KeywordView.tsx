import { useCallback, useEffect, useMemo, useState } from "react";
import { Icon } from "@/components/Icon";
import { Empty, Field, Modal, Notice, PageHead, Tabs } from "@/components/ui";
import { useApp } from "@/context/AppContext";
import { errText, rpc } from "@/hooks/useRpc";

type Raw = Record<string, unknown>;
type LexRoot = { work: Raw[]; recycle: Raw[]; maxId: number };
type Row = { id: number; kw: string; mode: number; replies: string[]; rule: Raw };
type Task = { botId: string; groupId: string; userId: string; msg: string; time: string; cache: boolean };
type Coin = { group: string; type: string; user: string; data: string; note?: string; uptime: string };
type Tab = "lex" | "tags" | "data" | "tasks";

const kwOf = (it: Raw) => Object.keys(it).find((k) => k !== "id") ?? "";

function toRow(it: Raw): Row {
  const kw = kwOf(it);
  const rule = (it[kw] as Raw) ?? {};
  const r = Array.isArray(rule.r) ? (rule.r as unknown[]).map(String) : [];
  return { id: Number(it.id ?? -1), kw, mode: Number(rule.s ?? 1), replies: r, rule };
}

function fromRow(r: Row): Raw {
  return { id: r.id, [r.kw]: { ...r.rule, s: r.mode, r: r.replies } };
}

export function KeywordView() {
  const { toast, confirm, status } = useApp();
  const [selfIds, setSelfIds] = useState<string[]>([]);
  const [selfId, setSelfId] = useState("");
  const [tab, setTab] = useState<Tab>("lex");

  useEffect(() => {
    rpc<string[]>("keyword.selfIds")
      .then((l) => {
        setSelfIds(l ?? []);
        setSelfId((cur) => cur || l?.[0] || "");
      })
      .catch((e) => toast("error", errText(e)));
  }, [toast]);

  const enabled = status?.plugins.find((p) => p.name === "keyword")?.enabled;

  return (
    <div className="page">
      <PageHead
        title="关键词"
        sub="按机器人账号管理关键词词库、标签、数据与定时任务"
        actions={
          <>
            <span className="muted">账号</span>
            <select value={selfId} onChange={(e) => setSelfId(e.target.value)} aria-label="账号">
              {selfIds.length === 0 ? <option value="">（暂无账号）</option> : null}
              {selfIds.map((s) => (
                <option key={s}>{s}</option>
              ))}
            </select>
          </>
        }
      />
      <Tabs
        tabs={[
          { id: "lex", label: "词库" },
          { id: "tags", label: "标签" },
          { id: "data", label: "数据" },
          { id: "tasks", label: "任务" },
        ]}
        value={tab}
        onChange={setTab}
      />
      <div className="page-body">
        {enabled === false ? <Notice kind="warn">关键词插件已停用，规则不会生效。可在「插件」页启用。</Notice> : null}
        {tab === "tags" ? (
          <Tags toast={toast} />
        ) : !selfId ? (
          <Empty title="没有可用账号" hint="添加机器人并连接后，账号会出现在这里。" />
        ) : tab === "lex" ? (
          <Lexicons key={selfId} selfId={selfId} toast={toast} confirm={confirm} />
        ) : tab === "data" ? (
          <Data key={selfId} selfId={selfId} toast={toast} />
        ) : (
          <Tasks key={selfId} selfId={selfId} toast={toast} confirm={confirm} />
        )}
      </div>
    </div>
  );
}

type Toast = (k: "ok" | "error" | "info", t: string) => void;
type Confirm = (t: string, o?: { title?: string; danger?: boolean; ok?: string }) => Promise<boolean>;

function Lexicons({ selfId, toast, confirm }: { selfId: string; toast: Toast; confirm: Confirm }) {
  const [names, setNames] = useState<string[]>([]);
  const [lex, setLex] = useState("");
  const [root, setRoot] = useState<LexRoot>({ work: [], recycle: [], maxId: 0 });
  const [saved, setSaved] = useState("");
  const [q, setQ] = useState("");
  const [showRecycle, setShowRecycle] = useState(false);
  const [newName, setNewName] = useState<string | null>(null);

  const snapshot = (r: LexRoot) => JSON.stringify(r);
  const dirty = snapshot(root) !== saved;

  const load = useCallback(
    async (id: string) => {
      try {
        const r = await rpc<Partial<LexRoot>>("keyword.getLexicon", { selfId, lexiconId: id });
        const next = { work: r.work ?? [], recycle: r.recycle ?? [], maxId: r.maxId ?? 0 };
        setRoot(next);
        setSaved(snapshot(next));
      } catch (e) {
        toast("error", errText(e));
      }
    },
    [selfId, toast],
  );

  useEffect(() => {
    rpc<string[]>("keyword.listLexicons", { selfId })
      .then((l) => {
        const list = l?.length ? l : ["default"];
        setNames(list);
        setLex(list[0]);
      })
      .catch((e) => toast("error", errText(e)));
  }, [selfId, toast]);

  useEffect(() => {
    if (lex) void load(lex);
  }, [lex, load]);

  const rows = useMemo(() => root.work.map(toRow), [root.work]);
  const shown = rows.filter((r) => {
    const n = q.trim().toLowerCase();
    return !n || r.kw.toLowerCase().includes(n) || r.replies.some((x) => x.toLowerCase().includes(n));
  });

  const setRows = (next: Row[]) => setRoot({ ...root, work: next.map(fromRow) });
  const update = (id: number, patch: Partial<Row>) => setRows(rows.map((r) => (r.id === id ? { ...r, ...patch } : r)));

  const add = () => {
    const id = root.maxId + 1;
    setRoot({ ...root, maxId: id, work: [...root.work, fromRow({ id, kw: "", mode: 1, replies: [""], rule: {} })] });
  };

  const del = (r: Row) => {
    setRoot({
      ...root,
      work: root.work.filter((x) => entryId(x) !== r.id),
      recycle: [...root.recycle, fromRow(r)],
    });
  };

  const save = async () => {
    const bad = rows.find((r) => !r.kw.trim() || r.kw === "id");
    if (bad) return toast("error", `条目 #${bad.id} 的关键词为空或使用了保留字 id`);
    const dup = rows.find((r, i) => rows.findIndex((x) => x.kw === r.kw) !== i);
    if (dup) return toast("error", `关键词重复：${dup.kw}`);
    const clean = {
      ...root,
      work: rows.map((r) => fromRow({ ...r, replies: r.replies.filter((x) => x !== "") })),
    };
    if (rows.some((r) => r.replies.every((x) => x === ""))) return toast("error", "每个关键词至少需要一条回复");
    try {
      await rpc("keyword.saveLexicon", { selfId, lexiconId: lex, data: clean });
      toast("ok", "词库已保存");
      await load(lex);
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const createLex = async (n: string) => {
    try {
      await rpc("keyword.saveLexicon", { selfId, lexiconId: n, data: { work: [], recycle: [], maxId: 0 } });
      setNames((l) => [...l, n]);
      setLex(n);
      setNewName(null);
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const pick = async (n: string) => {
    if (dirty && !(await confirm("当前词库有未保存的修改，放弃吗？", { danger: true, ok: "放弃" }))) return;
    setLex(n);
  };

  return (
    <div className="grid">
      <div className="row">
        <select value={lex} onChange={(e) => void pick(e.target.value)} aria-label="词库">
          {names.map((n) => (
            <option key={n}>{n}</option>
          ))}
        </select>
        <button type="button" className="btn-ghost" onClick={() => setNewName("")}>
          <Icon name="add" size={14} /> 新建词库
        </button>
        <input className="grow" type="search" placeholder="搜索关键词或回复…" value={q} onChange={(e) => setQ(e.target.value)} />
        <span className="muted">
          {rows.length} 条 · 回收站 {root.recycle.length}
        </span>
        <button type="button" className="btn-ghost" onClick={() => setShowRecycle(true)} disabled={!root.recycle.length}>
          回收站
        </button>
        <button type="button" className="btn-ghost" onClick={add}>
          <Icon name="add" size={14} /> 添加条目
        </button>
        <button type="button" className="btn-primary" disabled={!dirty} onClick={() => void save()}>
          <Icon name="save" size={14} /> 保存{dirty ? " ●" : ""}
        </button>
      </div>
      <table className="t">
        <thead>
          <tr>
            <th style={{ width: 50 }}>ID</th>
            <th style={{ width: "28%" }}>关键词</th>
            <th style={{ width: 110 }}>匹配</th>
            <th>回复（每行一条，随机选一条）</th>
            <th style={{ width: 40 }} />
          </tr>
        </thead>
        <tbody>
          {shown.map((r) => (
            <tr key={r.id}>
              <td className="muted">{r.id}</td>
              <td>
                <input type="text" value={r.kw} onChange={(e) => update(r.id, { kw: e.target.value })} placeholder="可用 [n.1] 作为通配" />
              </td>
              <td>
                <select value={r.mode} onChange={(e) => update(r.id, { mode: Number(e.target.value) })}>
                  <option value={1}>精确</option>
                  <option value={0}>模糊</option>
                </select>
              </td>
              <td>
                <textarea rows={Math.min(5, Math.max(1, r.replies.length))} value={r.replies.join("\n")} onChange={(e) => update(r.id, { replies: e.target.value.split("\n") })} />
              </td>
              <td>
                <button type="button" className="icon-btn" title="移入回收站" onClick={() => del(r)}>
                  <Icon name="delete" size={15} />
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {shown.length === 0 ? <Empty title="没有条目" hint="点击「添加条目」创建第一条关键词。" /> : null}

      {showRecycle ? (
        <Modal title="回收站" onClose={() => setShowRecycle(false)} width={600}>
          <table className="t">
            <tbody>
              {root.recycle.map((it, i) => {
                const r = toRow(it);
                return (
                  <tr key={i}>
                    <td>{r.kw}</td>
                    <td className="muted">{r.replies.join(" / ").slice(0, 60)}</td>
                    <td>
                      <button
                        type="button"
                        className="btn-ghost"
                        onClick={() =>
                          setRoot({
                            ...root,
                            recycle: root.recycle.filter((_, j) => j !== i),
                            work: root.work.some((w) => kwOf(w) === r.kw) ? root.work : [...root.work, it],
                          })
                        }
                      >
                        恢复
                      </button>
                    </td>
                    <td>
                      <button type="button" className="icon-btn" title="彻底删除" onClick={() => setRoot({ ...root, recycle: root.recycle.filter((_, j) => j !== i) })}>
                        <Icon name="close" size={14} />
                      </button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          <div className="muted" style={{ marginTop: 8 }}>恢复或彻底删除后需点「保存」才会写入。</div>
        </Modal>
      ) : null}

      {newName !== null ? (
        <Modal
          title="新建词库"
          onClose={() => setNewName(null)}
          footer={
            <>
              <button type="button" className="btn-ghost" onClick={() => setNewName(null)}>取消</button>
              <button type="button" className="btn-primary" disabled={!/^[\w\u4e00-\u9fa5-]{1,32}$/.test(newName) || names.includes(newName)} onClick={() => void createLex(newName)}>创建</button>
            </>
          }
        >
          <Field label="词库名" help="字母、数字、下划线、连字符或中文，最长 32 个字符">
            <input type="text" value={newName} onChange={(e) => setNewName(e.target.value)} autoFocus />
          </Field>
        </Modal>
      ) : null}
    </div>
  );
}

const entryId = (it: Raw) => Number(it.id ?? -1);

function Tags({ toast }: { toast: Toast }) {
  type TagRow = { key: string; value: string; json: boolean };
  const [rows, setRows] = useState<TagRow[]>([]);
  const [dirty, setDirty] = useState(false);

  useEffect(() => {
    rpc<Raw>("keyword.getTags")
      .then((v) =>
        setRows(
          Object.entries(v ?? {}).map(([key, val]) =>
            typeof val === "string" ? { key, value: val, json: false } : { key, value: JSON.stringify(val), json: true },
          ),
        ),
      )
      .catch((e) => toast("error", errText(e)));
  }, [toast]);

  const edit = (i: number, patch: Partial<TagRow>) => {
    setRows(rows.map((r, j) => (i === j ? { ...r, ...patch } : r)));
    setDirty(true);
  };

  const save = async () => {
    const value: Raw = {};
    for (const r of rows) {
      const k = r.key.trim();
      if (!k) return toast("error", "标签名不能为空");
      if (k in value) return toast("error", `标签重复：${k}`);
      if (r.json) {
        try {
          value[k] = JSON.parse(r.value);
        } catch {
          return toast("error", `标签「${k}」的值不是合法 JSON`);
        }
      } else value[k] = r.value;
    }
    try {
      await rpc("keyword.saveTags", { value });
      setDirty(false);
      toast("ok", "标签已保存");
    } catch (e) {
      toast("error", errText(e));
    }
  };

  return (
    <div className="grid">
      <div className="row end">
        <button type="button" className="btn-ghost" onClick={() => { setRows([...rows, { key: "", value: "", json: false }]); setDirty(true); }}>
          <Icon name="add" size={14} /> 添加标签
        </button>
        <button type="button" className="btn-primary" disabled={!dirty} onClick={() => void save()}>
          <Icon name="save" size={14} /> 保存
        </button>
      </div>
      {rows.length === 0 ? <Empty title="没有标签" /> : (
        <table className="t">
          <thead><tr><th style={{ width: "30%" }}>标签</th><th>值</th><th style={{ width: 40 }} /></tr></thead>
          <tbody>
            {rows.map((r, i) => (
              <tr key={i}>
                <td><input type="text" value={r.key} onChange={(e) => edit(i, { key: e.target.value })} /></td>
                <td><textarea rows={1} value={r.value} onChange={(e) => edit(i, { value: e.target.value })} />{r.json ? <small className="muted">JSON 值</small> : null}</td>
                <td><button type="button" className="icon-btn" onClick={() => { setRows(rows.filter((_, j) => j !== i)); setDirty(true); }}><Icon name="delete" size={15} /></button></td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}

function Data({ selfId, toast }: { selfId: string; toast: Toast }) {
  const [rows, setRows] = useState<Coin[]>([]);
  const [dirty, setDirty] = useState(false);

  useEffect(() => {
    rpc<{ work: Coin[] }>("keyword.getData", { selfId })
      .then((r) => setRows(r.work ?? []))
      .catch((e) => toast("error", errText(e)));
  }, [selfId, toast]);

  const edit = (i: number, patch: Partial<Coin>) => {
    setRows(rows.map((r, j) => (i === j ? { ...r, ...patch } : r)));
    setDirty(true);
  };

  const save = async () => {
    try {
      await rpc("keyword.saveData", { selfId, data: { work: rows } });
      setDirty(false);
      toast("ok", "数据已保存");
    } catch (e) {
      toast("error", errText(e));
    }
  };

  return (
    <div className="grid">
      <div className="row end">
        <button type="button" className="btn-ghost" onClick={() => { setRows([...rows, { group: "", type: "", user: "", data: "", uptime: new Date().toISOString() }]); setDirty(true); }}>
          <Icon name="add" size={14} /> 添加
        </button>
        <button type="button" className="btn-primary" disabled={!dirty} onClick={() => void save()}>
          <Icon name="save" size={14} /> 保存
        </button>
      </div>
      {rows.length === 0 ? <Empty title="暂无数据" hint="词库命令写入的数据（如积分、签到）会显示在这里。" /> : (
        <table className="t">
          <thead><tr><th>群</th><th>类型</th><th>用户</th><th>数据</th><th>备注</th><th>更新时间</th><th style={{ width: 40 }} /></tr></thead>
          <tbody>
            {rows.map((r, i) => (
              <tr key={i}>
                <td><input type="text" value={r.group} onChange={(e) => edit(i, { group: e.target.value })} /></td>
                <td><input type="text" value={r.type} onChange={(e) => edit(i, { type: e.target.value })} /></td>
                <td><input type="text" value={r.user} onChange={(e) => edit(i, { user: e.target.value })} /></td>
                <td><input type="text" value={r.data} onChange={(e) => edit(i, { data: e.target.value })} /></td>
                <td><input type="text" value={r.note ?? ""} onChange={(e) => edit(i, { note: e.target.value })} /></td>
                <td className="muted">{r.uptime ? new Date(r.uptime).toLocaleString() : "-"}</td>
                <td><button type="button" className="icon-btn" onClick={() => { setRows(rows.filter((_, j) => j !== i)); setDirty(true); }}><Icon name="delete" size={15} /></button></td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}

function Tasks({ selfId, toast, confirm }: { selfId: string; toast: Toast; confirm: Confirm }) {
  const [tasks, setTasks] = useState<Task[]>([]);
  const [draft, setDraft] = useState<Task | null>(null);

  const load = useCallback(async () => {
    try {
      const r = await rpc<{ work?: Task[] }>("keyword.listTasks", { selfId });
      setTasks(r?.work ?? []);
    } catch (e) {
      toast("error", errText(e));
    }
  }, [selfId, toast]);

  useEffect(() => {
    void load();
  }, [load]);

  const del = async (i: number) => {
    if (!(await confirm("确定删除该定时任务？", { danger: true, ok: "删除" }))) return;
    try {
      await rpc("keyword.deleteTask", { selfId, index: i });
      await load();
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const add = async () => {
    if (!draft) return;
    if (!draft.botId.trim() || !draft.msg.trim() || !draft.time.trim()) return toast("error", "机器人、时间和消息不能为空");
    if (!draft.groupId.trim() && !draft.userId.trim()) return toast("error", "群号和用户至少填一个");
    try {
      await rpc("keyword.saveTasks", { selfId, work: [...tasks, draft] });
      setDraft(null);
      await load();
      toast("ok", "任务已添加");
    } catch (e) {
      toast("error", errText(e));
    }
  };

  return (
    <div className="grid">
      <div className="row end">
        <button type="button" className="btn-primary" onClick={() => setDraft({ botId: selfId, groupId: "", userId: "", msg: "", time: "", cache: false })}>
          <Icon name="add" size={14} /> 添加任务
        </button>
      </div>
      {tasks.length === 0 ? <Empty title="没有定时任务" /> : (
        <table className="t">
          <thead><tr><th>机器人</th><th>目标</th><th>时间</th><th>消息</th><th style={{ width: 40 }} /></tr></thead>
          <tbody>
            {tasks.map((t, i) => (
              <tr key={i}>
                <td>{t.botId}</td>
                <td>{t.groupId ? `群 ${t.groupId}` : `用户 ${t.userId}`}</td>
                <td><span className="pill"><Icon name="schedule" size={12} /> {t.time}</span></td>
                <td style={{ whiteSpace: "pre-wrap" }}>{t.msg}</td>
                <td><button type="button" className="icon-btn" onClick={() => void del(i)}><Icon name="delete" size={15} /></button></td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {draft ? (
        <Modal
          title="添加定时任务"
          onClose={() => setDraft(null)}
          footer={
            <>
              <button type="button" className="btn-ghost" onClick={() => setDraft(null)}>取消</button>
              <button type="button" className="btn-primary" onClick={() => void add()}>添加</button>
            </>
          }
        >
          <div className="form-grid">
            <Field label="机器人 ID" required><input type="text" value={draft.botId} onChange={(e) => setDraft({ ...draft, botId: e.target.value })} /></Field>
            <Field label="时间" required help="秒数间隔（如 3600）、每日时刻（08:30 或 08:30:00）或一次性（2026.12.31 23:59:00）">
              <input type="text" value={draft.time} onChange={(e) => setDraft({ ...draft, time: e.target.value })} />
            </Field>
            <Field label="群号"><input type="text" value={draft.groupId} onChange={(e) => setDraft({ ...draft, groupId: e.target.value })} /></Field>
            <Field label="用户（私聊）"><input type="text" value={draft.userId} onChange={(e) => setDraft({ ...draft, userId: e.target.value })} /></Field>
          </div>
          <div style={{ marginTop: 10 }}>
            <Field label="消息" required><textarea rows={3} value={draft.msg} onChange={(e) => setDraft({ ...draft, msg: e.target.value })} /></Field>
          </div>
        </Modal>
      ) : null}
    </div>
  );
}
