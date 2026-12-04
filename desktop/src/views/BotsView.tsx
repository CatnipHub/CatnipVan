import { useCallback, useEffect, useMemo, useState } from "react";
import { Icon } from "@/components/Icon";
import { SchemaForm, validateCfg } from "@/components/SchemaForm";
import { Card, Empty, Field, Modal, Notice, PageHead, Switch, Tabs } from "@/components/ui";
import { useApp } from "@/context/AppContext";
import { errText, rpc } from "@/hooks/useRpc";
import type { AdapterSchema, BotInfo } from "@/types/catnipvan";

type Cfg = Record<string, unknown>;
type AdapterType = { type: string; hasSchema: boolean };

const TYPE_LABEL: Record<string, string> = {
  qq: "QQ（OneBot / Napcat）",
  wechat: "微信",
  minecraft: "Minecraft",
  kuaishou_live: "快手直播",
  sandbox: "沙盒聊天",
  onebot11: "OneBot v11",
  milky: "Milky",
  satori: "Satori",
  telegram: "Telegram",
  discord: "Discord",
  kook: "KOOK",
  bilibili_live: "哔哩哔哩直播",
};

function Editor({
  type,
  initial,
  editingId,
  onSaved,
}: {
  type: string;
  initial: Cfg;
  editingId?: string;
  onSaved: (id: string) => void;
}) {
  const { toast, refresh } = useApp();
  const [schema, setSchema] = useState<AdapterSchema | null>(null);
  const [cfg, setCfg] = useState<Cfg>(initial);
  const [raw, setRaw] = useState(JSON.stringify(initial, null, 2));
  const [mode, setMode] = useState<"form" | "json">("form");
  const [adv, setAdv] = useState(false);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    setCfg(initial);
    setRaw(JSON.stringify(initial, null, 2));
    setErr("");
  }, [initial]);

  useEffect(() => {
    rpc<AdapterSchema>("adapters.schema", { type }).then(setSchema).catch(() => setSchema({ fallback: true }));
  }, [type]);

  const useJson = mode === "json" || schema?.fallback;

  const save = async () => {
    setErr("");
    let next = cfg;
    if (useJson) {
      try {
        next = JSON.parse(raw) as Cfg;
      } catch (e) {
        setErr(`JSON 解析失败：${errText(e)}`);
        return;
      }
    } else if (schema) {
      const problems = validateCfg(schema, cfg);
      if (!cfg.botId) problems.unshift("botId 不能为空");
      if (problems.length) {
        setErr(problems.join("；"));
        return;
      }
    }
    next = { ...next, type };
    setBusy(true);
    try {
      if (editingId) await rpc("bots.update", { botId: editingId, cfg: next });
      else await rpc("bots.add", { cfg: next });
      toast("ok", editingId ? "配置已保存" : "机器人已添加");
      await refresh();
      onSaved(String(next.botId));
    } catch (e) {
      setErr(errText(e));
    } finally {
      setBusy(false);
    }
  };

  const switchMode = (m: "form" | "json") => {
    if (m === "json") setRaw(JSON.stringify(cfg, null, 2));
    else {
      try {
        setCfg(JSON.parse(raw) as Cfg);
      } catch (e) {
        setErr(`JSON 解析失败，无法切换到表单：${errText(e)}`);
        return;
      }
    }
    setErr("");
    setMode(m);
  };

  if (!schema) return <div className="muted">加载表单…</div>;
  return (
    <div>
      {schema.fallback ? (
        <Notice kind="info">该适配器没有内置表单定义，请直接编辑 JSON 配置。</Notice>
      ) : (
        <div className="row" style={{ marginBottom: 10 }}>
          <button type="button" className={mode === "form" ? "btn-primary" : "btn-ghost"} onClick={() => switchMode("form")}>
            表单
          </button>
          <button type="button" className={mode === "json" ? "btn-primary" : "btn-ghost"} onClick={() => switchMode("json")}>
            JSON
          </button>
          {mode === "form" ? (
            <label className="row" style={{ marginLeft: "auto" }}>
              <input type="checkbox" checked={adv} onChange={(e) => setAdv(e.target.checked)} /> 显示高级选项
            </label>
          ) : null}
        </div>
      )}
      {err ? <Notice kind="error">{err}</Notice> : null}
      {useJson ? (
        <textarea className="editor" style={{ width: "100%", minHeight: 320 }} value={raw} onChange={(e) => setRaw(e.target.value)} spellCheck={false} />
      ) : (
        <SchemaForm schema={schema} cfg={cfg} onChange={setCfg} showAdvanced={adv} lockKeys={editingId ? ["botId"] : []} />
      )}
      <div className="row end" style={{ marginTop: 14 }}>
        <button type="button" className="btn-primary" disabled={busy} onClick={() => void save()}>
          <Icon name="save" size={14} /> {editingId ? "保存配置" : "添加机器人"}
        </button>
      </div>
    </div>
  );
}

function SendTest({ botId }: { botId: string }) {
  const { toast } = useApp();
  const [scene, setScene] = useState("group");
  const [id, setId] = useState("");
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const send = async () => {
    setBusy(true);
    try {
      await rpc("bots.send", { botId, scene, id, text });
      toast("ok", "已发送");
    } catch (e) {
      toast("error", errText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card title="发送测试消息">
      <div className="grid" style={{ gridTemplateColumns: "120px 1fr" }}>
        <Field label="类型">
          <select value={scene} onChange={(e) => setScene(e.target.value)}>
            <option value="group">群聊</option>
            <option value="private">私聊</option>
          </select>
        </Field>
        <Field label={scene === "group" ? "群号" : "QQ 号 / 用户 ID"}>
          <input type="text" value={id} onChange={(e) => setId(e.target.value)} />
        </Field>
      </div>
      <div style={{ marginTop: 10 }}>
        <Field label="消息">
          <textarea rows={2} value={text} onChange={(e) => setText(e.target.value)} />
        </Field>
      </div>
      <div className="row end" style={{ marginTop: 10 }}>
        <button type="button" className="btn-primary" disabled={busy || !id.trim() || !text.trim()} onClick={() => void send()}>
          <Icon name="send" size={14} /> 发送
        </button>
      </div>
    </Card>
  );
}

export function BotsView() {
  const { status, refresh, toast, confirm, gotoArg } = useApp();
  const bots = status?.bots ?? [];
  const [sel, setSel] = useState<string | null>(null);
  const [tab, setTab] = useState<"overview" | "config">("overview");
  const [cfg, setCfg] = useState<Cfg | null>(null);
  const [adding, setAdding] = useState<{ type: string; botId: string } | null>(null);
  const [pick, setPick] = useState(false);
  const [types, setTypes] = useState<AdapterType[]>([]);
  const [tpl, setTpl] = useState<Cfg | null>(null);

  useEffect(() => {
    rpc<AdapterType[]>("adapters.types").then(setTypes).catch(() => undefined);
  }, []);

  useEffect(() => {
    if (gotoArg) setSel(gotoArg);
  }, [gotoArg]);

  const current: BotInfo | undefined = useMemo(
    () => bots.find((b) => b.botId === sel) ?? (adding ? undefined : bots[0]),
    [bots, sel, adding],
  );
  const curId = current?.botId ? String(current.botId) : null;

  const loadCfg = useCallback(async () => {
    if (!curId) return setCfg(null);
    try {
      const r = await rpc<{ cfg: Cfg }>("bots.get", { botId: curId });
      setCfg(r.cfg);
    } catch (e) {
      toast("error", errText(e));
    }
  }, [curId, toast]);

  useEffect(() => {
    void loadCfg();
  }, [loadCfg]);

  const startAdd = async (type: string, botId: string) => {
    try {
      setTpl(await rpc<Cfg>("adapters.template", { type, botId }));
      setAdding({ type, botId });
      setPick(false);
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const toggle = async (b: BotInfo, on: boolean) => {
    try {
      await rpc("bots.enable", { botId: b.botId, enable: on });
      await refresh();
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const remove = async (id: string) => {
    if (!(await confirm(`确定删除机器人「${id}」？此操作会写入配置文件。`, { danger: true, ok: "删除" }))) return;
    try {
      await rpc("bots.remove", { botId: id });
      setSel(null);
      await refresh();
      toast("ok", "已删除");
    } catch (e) {
      toast("error", errText(e));
    }
  };

  return (
    <div className="split">
      <aside className="split-pane-left">
        <div className="row" style={{ padding: 10, justifyContent: "space-between" }}>
          <b>机器人</b>
          <button type="button" className="btn-primary" onClick={() => setPick(true)}>
            <Icon name="add" size={14} /> 添加
          </button>
        </div>
        <div style={{ overflow: "auto" }}>
          {bots.length === 0 ? <Empty title="还没有机器人" hint="点击「添加」创建第一个。" /> : null}
          {bots.map((b) => (
            <button
              key={String(b.botId)}
              type="button"
              className={`select-line${!adding && curId === b.botId ? " active" : ""}`}
              onClick={() => {
                setAdding(null);
                setSel(String(b.botId));
              }}
            >
              <span className={`dot ${b.connected ? "ok" : b.error ? "err" : b.enabled ? "warn" : ""}`} />
              <span>{b.botId}</span>
              <small className="muted">{b.type}</small>
            </button>
          ))}
        </div>
      </aside>

      <div className="page">
        {adding && tpl ? (
          <>
            <PageHead
              title={`添加机器人 · ${TYPE_LABEL[adding.type] ?? adding.type}`}
              actions={<button type="button" className="btn-ghost" onClick={() => setAdding(null)}>取消</button>}
            />
            <div className="page-body">
              <Editor
                type={adding.type}
                initial={tpl}
                onSaved={(id) => {
                  setAdding(null);
                  setSel(id);
                }}
              />
            </div>
          </>
        ) : !current || !curId ? (
          <>
            <PageHead title="机器人" />
            <Empty title="未选择机器人" />
          </>
        ) : (
          <>
            <PageHead
              title={curId}
              sub={`${TYPE_LABEL[String(current.type)] ?? current.type}${current.selfId ? " · " + current.selfId : ""}`}
              actions={
                <>
                  <span className="muted">启用</span>
                  <Switch checked={!!current.enabled} onChange={(v) => void toggle(current, v)} label="启用" />
                  <button type="button" className="btn-danger" onClick={() => void remove(curId)}>
                    <Icon name="delete" size={14} /> 删除
                  </button>
                </>
              }
            />
            <Tabs
              tabs={[
                { id: "overview", label: "状态" },
                { id: "config", label: "配置" },
              ]}
              value={tab}
              onChange={setTab}
            />
            <div className="page-body">
              {tab === "overview" ? (
                <div className="grid">
                  {current.error ? <Notice kind="error">{current.error}</Notice> : null}
                  <Card title="运行状态">
                    <table className="t">
                      <tbody>
                        <tr><td className="muted">连接</td><td>{current.connected ? "已连接" : current.enabled ? "未连接" : "未启用"}</td></tr>
                        <tr><td className="muted">平台</td><td>{current.platform ?? "-"}</td></tr>
                        <tr><td className="muted">账号</td><td>{current.selfId ?? "-"}</td></tr>
                        <tr><td className="muted">接收 / 发送</td><td>{current.received ?? 0} / {current.sent ?? 0}</td></tr>
                        {current.port ? <tr><td className="muted">监听端口</td><td>{current.port}</td></tr> : null}
                      </tbody>
                    </table>
                  </Card>
                  <SendTest botId={curId} />
                </div>
              ) : cfg ? (
                <Editor key={curId} type={String(cfg.type ?? current.type)} initial={cfg} editingId={curId} onSaved={() => void loadCfg()} />
              ) : (
                <div className="muted">加载中…</div>
              )}
            </div>
          </>
        )}
      </div>

      {pick ? <PickType types={types} existing={bots.map((b) => String(b.botId))} onClose={() => setPick(false)} onPick={startAdd} /> : null}
    </div>
  );
}

function PickType({
  types,
  existing,
  onClose,
  onPick,
}: {
  types: AdapterType[];
  existing: string[];
  onClose: () => void;
  onPick: (type: string, botId: string) => void;
}) {
  const [type, setType] = useState(types[0]?.type ?? "");
  const [botId, setBotId] = useState("");
  const dup = existing.includes(botId.trim());
  const ok = type && botId.trim() && !dup && /^[\w\-.\u4e00-\u9fa5]+$/.test(botId.trim());
  return (
    <Modal
      title="添加机器人"
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn-ghost" onClick={onClose}>取消</button>
          <button type="button" className="btn-primary" disabled={!ok} onClick={() => onPick(type, botId.trim())}>下一步</button>
        </>
      }
    >
      <div className="grid">
        <Field label="适配器类型">
          <select value={type} onChange={(e) => setType(e.target.value)}>
            {types.map((t) => (
              <option key={t.type} value={t.type}>
                {TYPE_LABEL[t.type] ?? t.type}
              </option>
            ))}
          </select>
        </Field>
        <Field label="机器人 ID" help={dup ? "该 ID 已存在" : "字母、数字、下划线、连字符、点或中文"} required>
          <input type="text" value={botId} onChange={(e) => setBotId(e.target.value)} autoFocus />
        </Field>
      </div>
    </Modal>
  );
}
