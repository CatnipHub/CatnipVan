import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AiConfig } from "@/components/AiConfig";
import { Icon } from "@/components/Icon";
import { Card, Empty, Field, FindingLevel, Modal, Notice, PageHead, Risk } from "@/components/ui";
import { useApp } from "@/context/AppContext";
import { errText, rpc } from "@/hooks/useRpc";
import type { AiStatus, CheckResult } from "@/types/catnipvan";

type LexRow = { name: string; size?: number; mtime?: string; sections?: number; lines?: number; warnings?: number };
type Tpl = { id: string; title: string; desc: string; text: string };
type Hist = { id: string; time: string; size: number };
type SaveRes = { ok: boolean; needConfirm?: boolean; message: string; check?: CheckResult; history?: Hist[] };
type AiRes = { ok: boolean; text?: string; note?: string; attempts?: number; check?: CheckResult; message?: string };

const LINE_H = 19.5;

export function WorkshopView() {
  const { toast, confirm, goto } = useApp();
  const [rows, setRows] = useState<LexRow[]>([]);
  const [tpls, setTpls] = useState<Tpl[]>([]);
  const [name, setName] = useState<string | null>(null);
  const [isNew, setIsNew] = useState(false);
  const [text, setText] = useState("");
  const [saved, setSaved] = useState("");
  const [hist, setHist] = useState<Hist[]>([]);
  const [chk, setChk] = useState<CheckResult | null>(null);
  const [needConfirm, setNeedConfirm] = useState<SaveRes | null>(null);
  const [showHist, setShowHist] = useState(false);
  const [showAi, setShowAi] = useState(false);
  const [showNew, setShowNew] = useState(false);
  const [busy, setBusy] = useState(false);
  const ta = useRef<HTMLTextAreaElement>(null);

  const dirty = text !== saved;

  const loadList = useCallback(async () => {
    try {
      setRows((await rpc<LexRow[]>("dev.list")) ?? []);
    } catch (e) {
      toast("error", errText(e));
    }
  }, [toast]);

  useEffect(() => {
    void loadList();
    rpc<Tpl[]>("dev.templates").then((t) => setTpls(t ?? [])).catch(() => undefined);
  }, [loadList]);

  // Debounced static check while editing.
  useEffect(() => {
    if (name === null) return;
    const t = setTimeout(() => {
      rpc<CheckResult>("dev.check", { text }).then(setChk).catch(() => undefined);
    }, 400);
    return () => clearTimeout(t);
  }, [text, name]);

  useEffect(() => {
    if (!dirty) return;
    const h = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", h);
    return () => window.removeEventListener("beforeunload", h);
  }, [dirty]);

  const guard = async () => !dirty || (await confirm("当前词库有未保存的修改，放弃修改吗？", { ok: "放弃修改", danger: true }));

  const open = async (n: string) => {
    if (n === name && !isNew) return;
    if (!(await guard())) return;
    try {
      const r = await rpc<{ text: string; history: Hist[] }>("dev.get", { name: n });
      setName(n);
      setIsNew(false);
      setText(r.text);
      setSaved(r.text);
      setHist(r.history ?? []);
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const create = async (n: string, tplText: string) => {
    if (!(await guard())) return;
    setName(n);
    setIsNew(true);
    setText(tplText);
    setSaved("");
    setHist([]);
    setShowNew(false);
  };

  const save = useCallback(
    async (confirmed = false) => {
      if (name === null) return;
      setBusy(true);
      try {
        const r = await rpc<SaveRes>("dev.save", { name, text, confirm: confirmed });
        if (r.needConfirm) {
          setNeedConfirm(r);
          return;
        }
        setNeedConfirm(null);
        if (r.ok) {
          setSaved(text);
          setIsNew(false);
          setHist(r.history ?? []);
          if (r.check) setChk(r.check);
          toast("ok", r.message);
          await loadList();
        } else {
          toast("error", r.message || "保存失败");
        }
      } catch (e) {
        toast("error", errText(e));
      } finally {
        setBusy(false);
      }
    },
    [name, text, toast, loadList],
  );

  useEffect(() => {
    const h = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s" && name !== null) {
        e.preventDefault();
        void save();
      }
    };
    window.addEventListener("keydown", h);
    return () => window.removeEventListener("keydown", h);
  }, [save, name]);

  const remove = async () => {
    if (name === null) return;
    if (isNew) {
      setName(null);
      setText("");
      setSaved("");
      return;
    }
    if (!(await confirm(`确定删除词库「${name}」？其历史备份也会一并删除。`, { danger: true, ok: "删除" }))) return;
    try {
      await rpc("dev.delete", { name });
      setName(null);
      setText("");
      setSaved("");
      setChk(null);
      await loadList();
      toast("ok", "已删除");
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const jump = (line: number) => {
    const el = ta.current;
    if (!el) return;
    const lines = text.split("\n");
    let start = 0;
    for (let i = 0; i < line - 1 && i < lines.length; i++) start += lines[i].length + 1;
    const end = start + (lines[line - 1]?.length ?? 0);
    el.focus();
    el.setSelectionRange(start, end);
    el.scrollTop = Math.max(0, (line - 3) * LINE_H);
  };

  const restore = async (h: Hist) => {
    if (name === null) return;
    try {
      const r = await rpc<{ text: string }>("dev.history.get", { name, id: h.id });
      setText(r.text);
      setShowHist(false);
      toast("info", "已载入备份，保存后才会生效");
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const list = useMemo(() => rows, [rows]);

  return (
    <div className="split">
      <aside className="split-pane-left">
        <div className="row" style={{ padding: 10, justifyContent: "space-between" }}>
          <b>文本词库</b>
          <button type="button" className="btn-primary" onClick={() => setShowNew(true)}>
            <Icon name="add" size={14} /> 新建
          </button>
        </div>
        <div style={{ overflow: "auto" }}>
          {list.length === 0 ? <Empty title="还没有词库" hint="点击「新建」，可从模板开始。" /> : null}
          {isNew && name ? (
            <div className="select-line active"><span>{name}</span><small className="dirty-mark">新建</small></div>
          ) : null}
          {list.map((r) => (
            <button key={r.name} type="button" className={`select-line${!isNew && name === r.name ? " active" : ""}`} onClick={() => void open(r.name)}>
              <Icon name="description" size={14} />
              <span>{r.name}</span>
              <small className="muted">{r.sections ?? 0} 段{r.warnings ? ` · ⚠${r.warnings}` : ""}</small>
            </button>
          ))}
        </div>
      </aside>

      <div className="page">
        {name === null ? (
          <>
            <PageHead title="词库工坊" sub="编写、检查并保存 txt 文本词库；也可让 AI 起草（不会自动保存）" />
            <Empty title="选择或新建一个词库" hint="保存时会做静态检查与风险扫描，并自动备份最近 5 个历史版本。" />
          </>
        ) : (
          <>
            <PageHead
              title={`${name}.txt`}
              sub={dirty ? <span className="dirty-mark">● 有未保存的修改</span> : "已保存"}
              actions={
                <>
                  <button type="button" className="btn-ghost" onClick={() => setShowAi(true)}>
                    <Icon name="sparkle" size={14} /> AI 生成
                  </button>
                  <button type="button" className="btn-ghost" onClick={() => goto("sandbox")}>
                    <Icon name="chat" size={14} /> 沙盒测试
                  </button>
                  <button type="button" className="btn-ghost" disabled={hist.length === 0} onClick={() => setShowHist(true)}>
                    <Icon name="history" size={14} /> 历史 {hist.length ? `(${hist.length})` : ""}
                  </button>
                  <button type="button" className="btn-danger" onClick={() => void remove()}>
                    <Icon name="delete" size={14} /> {isNew ? "放弃" : "删除"}
                  </button>
                  <button type="button" className="btn-primary" disabled={busy || (!dirty && !isNew)} onClick={() => void save()}>
                    <Icon name="save" size={14} /> 保存
                  </button>
                </>
              }
            />
            <div className="split" style={{ padding: 12, gap: 12 }}>
              <textarea
                ref={ta}
                className="editor"
                value={text}
                spellCheck={false}
                onChange={(e) => setText(e.target.value)}
                aria-label="词库内容"
              />
              <div style={{ width: 300, flexShrink: 0, overflow: "auto" }} className="grid">
                <Card title="检查结果" actions={chk ? <Risk level={chk.risk.risk} /> : null}>
                  {!chk ? (
                    <span className="muted">检查中…</span>
                  ) : (
                    <>
                      <div className="muted" style={{ marginBottom: 6 }}>{chk.sections.length} 段 · {chk.lines} 行</div>
                      {chk.errors.length === 0 && chk.warnings.length === 0 ? <Notice kind="ok">没有发现问题</Notice> : null}
                      {chk.errors.map((e, i) => <Notice key={`e${i}`} kind="error">{e}</Notice>)}
                      {chk.warnings.map((e, i) => <Notice key={`w${i}`} kind="warn">{e}</Notice>)}
                      {chk.risk.findings.length ? (
                        <table className="t">
                          <tbody>
                            {chk.risk.findings.map((f, i) => (
                              <tr key={i} style={{ cursor: "pointer" }} onClick={() => jump(f.line)}>
                                <td><FindingLevel level={f.level} /></td>
                                <td>{f.rule}</td>
                                <td className="muted">{f.line}</td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      ) : null}
                    </>
                  )}
                </Card>
                <Card title="大纲">
                  {chk?.sections.length ? (
                    chk.sections.map((s, i) => (
                      <button key={i} type="button" className="select-line" onClick={() => jump(s.line)}>
                        <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{s.name || s.type || s.kind}</span>
                        <small className="muted">{s.kind === "event" ? s.type : "触发"} · {s.line}</small>
                      </button>
                    ))
                  ) : (
                    <span className="muted">暂无</span>
                  )}
                </Card>
              </div>
            </div>
          </>
        )}
      </div>

      {showNew ? <NewDialog tpls={tpls} existing={rows.map((r) => r.name)} onClose={() => setShowNew(false)} onCreate={create} /> : null}

      {showHist ? (
        <Modal title="历史备份" onClose={() => setShowHist(false)} width={480}>
          <table className="t">
            <tbody>
              {hist.map((h) => (
                <tr key={h.id}>
                  <td>{new Date(h.time).toLocaleString()}</td>
                  <td className="muted">{h.size} B</td>
                  <td><button type="button" className="btn-ghost" onClick={() => void restore(h)}>载入</button></td>
                </tr>
              ))}
            </tbody>
          </table>
        </Modal>
      ) : null}

      {needConfirm ? (
        <Modal
          title="保存风险确认"
          onClose={() => setNeedConfirm(null)}
          width={620}
          footer={
            <>
              <button type="button" className="btn-ghost" onClick={() => setNeedConfirm(null)}>取消</button>
              <button type="button" className="btn-danger" onClick={() => void save(true)}>我已了解，继续保存</button>
            </>
          }
        >
          <Notice kind="warn">{needConfirm.message}</Notice>
          <table className="t">
            <tbody>
              {needConfirm.check?.risk.findings.map((f, i) => (
                <tr key={i}>
                  <td><FindingLevel level={f.level} /></td>
                  <td>{f.rule}</td>
                  <td className="muted">第 {f.line} 行</td>
                  <td><code>{f.code}</code></td>
                </tr>
              ))}
            </tbody>
          </table>
        </Modal>
      ) : null}

      {showAi ? (
        <AiDialog
          name={name ?? ""}
          current={text}
          onClose={() => setShowAi(false)}
          onUse={(t) => {
            setText(t);
            setShowAi(false);
            toast("info", "已放入编辑器，保存后才会生效");
          }}
        />
      ) : null}
    </div>
  );
}

function NewDialog({
  tpls,
  existing,
  onClose,
  onCreate,
}: {
  tpls: Tpl[];
  existing: string[];
  onClose: () => void;
  onCreate: (name: string, text: string) => void;
}) {
  const [n, setN] = useState("");
  const [tpl, setTpl] = useState("");
  const dup = existing.includes(n.trim());
  const bad = /[\\/:*?"<>|]|\.\./.test(n) || n.trim().startsWith(".");
  const t = tpls.find((x) => x.id === tpl);
  return (
    <Modal
      title="新建词库"
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn-ghost" onClick={onClose}>取消</button>
          <button type="button" className="btn-primary" disabled={!n.trim() || dup || bad} onClick={() => onCreate(n.trim(), t?.text ?? "")}>创建</button>
        </>
      }
    >
      <div className="grid">
        <Field label="文件名（不含 .txt）" help={dup ? "已存在同名词库" : bad ? "包含非法字符" : undefined} required>
          <input type="text" value={n} onChange={(e) => setN(e.target.value)} autoFocus />
        </Field>
        <Field label="从模板开始">
          <select value={tpl} onChange={(e) => setTpl(e.target.value)}>
            <option value="">空白</option>
            {tpls.map((x) => (
              <option key={x.id} value={x.id}>{x.title}</option>
            ))}
          </select>
        </Field>
        {t ? <div className="muted">{t.desc}</div> : null}
      </div>
    </Modal>
  );
}

function AiDialog({
  name,
  current,
  onClose,
  onUse,
}: {
  name: string;
  current: string;
  onClose: () => void;
  onUse: (text: string) => void;
}) {
  const [st, setSt] = useState<AiStatus | null>(null);
  const [instruction, setInstruction] = useState("");
  const [useCurrent, setUseCurrent] = useState(false);
  const [res, setRes] = useState<AiRes | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [cfg, setCfg] = useState(false);

  useEffect(() => {
    rpc<AiStatus>("dev.ai.get").then(setSt).catch(() => undefined);
  }, [cfg]);

  const gen = async () => {
    setBusy(true);
    setErr("");
    setRes(null);
    try {
      setRes(await rpc<AiRes>("dev.ai.generate", { name, instruction, current: useCurrent ? current : "" }));
    } catch (e) {
      setErr(errText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal title="AI 生成词库" onClose={onClose} width={720}>
      {!st?.configured || cfg ? (
        <>
          {!st?.configured ? <Notice kind="warn">AI 尚未配置：{st?.reason}</Notice> : null}
          <AiConfig onChange={(s) => setSt(s)} />
          {st?.configured ? (
            <div className="row end" style={{ marginTop: 10 }}>
              <button type="button" className="btn-ghost" onClick={() => setCfg(false)}>返回生成</button>
            </div>
          ) : null}
        </>
      ) : (
        <div className="grid">
          <div className="row" style={{ justifyContent: "space-between" }}>
            <span className="muted">{st.model} @ {st.baseUrl}</span>
            <button type="button" className="btn-ghost" onClick={() => setCfg(true)}>修改 AI 配置</button>
          </div>
          <Field label="描述你想要的词库功能">
            <textarea rows={4} value={instruction} onChange={(e) => setInstruction(e.target.value)} placeholder="例如：群里发「签到」每天只能签一次，记录连续天数并回复；发「一言」调用接口返回随机句子。" />
          </Field>
          <label className="row">
            <input type="checkbox" checked={useCurrent} onChange={(e) => setUseCurrent(e.target.checked)} /> 在当前编辑器内容基础上修改
          </label>
          {err ? <Notice kind="error">{err}</Notice> : null}
          <div className="row end">
            <button type="button" className="btn-primary" disabled={busy || !instruction.trim()} onClick={() => void gen()}>
              <Icon name="sparkle" size={14} /> {busy ? "生成中…" : "生成"}
            </button>
          </div>
          {res ? (
            <>
              {!res.ok ? <Notice kind="error">{res.message}</Notice> : null}
              {res.note ? <Notice kind="info">{res.note}</Notice> : null}
              {res.check ? (
                <Notice kind={res.check.errors.length ? "error" : res.check.warnings.length ? "warn" : "ok"}>
                  尝试 {res.attempts ?? 1} 次 · {res.check.errors.length} 个错误 · {res.check.warnings.length} 个警告 · 风险 {res.check.risk.risk}
                  {res.check.errors.map((e, i) => <div key={i}>{e}</div>)}
                </Notice>
              ) : null}
              {res.text ? (
                <>
                  <pre className="code" style={{ maxHeight: 280 }}>{res.text}</pre>
                  <div className="row end">
                    <button type="button" className="btn-primary" onClick={() => onUse(res.text!)}>放入编辑器</button>
                  </div>
                </>
              ) : null}
            </>
          ) : null}
        </div>
      )}
    </Modal>
  );
}
