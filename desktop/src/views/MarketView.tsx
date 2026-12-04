import { useCallback, useEffect, useState } from "react";
import { Icon } from "@/components/Icon";
import { Card, Empty, Field, FindingLevel, Modal, Notice, PageHead, Risk, Tabs } from "@/components/ui";
import { useApp } from "@/context/AppContext";
import { errText, rpc } from "@/hooks/useRpc";
import type { MarketEntry, RiskReport } from "@/types/catnipvan";

type InstallResult = { ok: boolean; needConfirm?: boolean; message: string; report?: RiskReport; kind?: string };
type Sources = { adapterApi: string; pluginApi: string };

const KIND: Record<string, string> = { txtlex: "文本词库", native: "原生插件", ts: "TS 插件（不兼容）" };

export function MarketView() {
  const { toast, confirm, refresh } = useApp();
  const [tab, setTab] = useState<"plugins" | "adapters">("plugins");
  const [list, setList] = useState<MarketEntry[] | null>(null);
  const [err, setErr] = useState("");
  const [q, setQ] = useState("");
  const [src, setSrc] = useState<Sources>({ adapterApi: "", pluginApi: "" });
  const [showSrc, setShowSrc] = useState(false);
  const [detail, setDetail] = useState<MarketEntry | null>(null);
  const [risk, setRisk] = useState<{ entry: MarketEntry; res: InstallResult; update: boolean } | null>(null);
  const [busy, setBusy] = useState("");

  const load = useCallback(async () => {
    setList(null);
    setErr("");
    try {
      setList((await rpc<MarketEntry[]>(tab === "plugins" ? "market.plugins" : "market.adapters")) ?? []);
    } catch (e) {
      setList([]);
      setErr(errText(e));
    }
  }, [tab]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    rpc<Sources>("config.sources.get").then(setSrc).catch(() => undefined);
  }, []);

  const saveSrc = async () => {
    try {
      await rpc("config.sources.set", { adapterApi: src.adapterApi, pluginApi: src.pluginApi });
      toast("ok", "市场源已保存");
      setShowSrc(false);
      await load();
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const install = async (entry: MarketEntry, update: boolean, confirmed = false) => {
    setBusy(entry.name);
    try {
      const res = await rpc<InstallResult>("market.install", { name: entry.name, update, confirm: confirmed });
      if (res.needConfirm) {
        setRisk({ entry, res, update });
      } else if (res.ok) {
        toast("ok", res.message || "已安装");
        setRisk(null);
        await load();
        await refresh();
      } else {
        toast("error", res.message || "安装失败");
        setRisk(null);
      }
    } catch (e) {
      toast("error", errText(e));
    } finally {
      setBusy("");
    }
  };

  const remove = async (entry: MarketEntry) => {
    const kind = entry.kind === "native" ? "native" : "txtlex";
    if (!(await confirm(`确定移除「${entry.name}」？`, { danger: true, ok: "移除" }))) return;
    try {
      await rpc("market.remove", { kind, name: entry.name });
      toast("ok", "已移除");
      await load();
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const shown = (list ?? []).filter((e) => {
    const n = q.trim().toLowerCase();
    return !n || `${e.name} ${e.title ?? ""} ${e.description ?? ""} ${e.author ?? ""}`.toLowerCase().includes(n);
  });

  return (
    <div className="page">
      <PageHead
        title="市场"
        sub="从社区源安装文本词库与原生插件；安装前自动做风险扫描"
        actions={
          <>
            <input type="search" placeholder="搜索…" value={q} onChange={(e) => setQ(e.target.value)} />
            <button type="button" className="btn-ghost" onClick={() => void load()}>
              <Icon name="sync" size={14} /> 刷新
            </button>
            <button type="button" className="btn-ghost" onClick={() => setShowSrc(!showSrc)}>
              <Icon name="settings" size={14} /> 源设置
            </button>
          </>
        }
      />
      {showSrc ? (
        <div style={{ padding: "12px 20px", borderBottom: "1px solid var(--border)" }}>
          <div className="form-grid">
            <Field label="适配器清单地址" help="返回 JSON 数组或 {adapters:[…]}；文件地址为去掉 .json 后的目录">
              <input type="text" value={src.adapterApi} onChange={(e) => setSrc({ ...src, adapterApi: e.target.value })} />
            </Field>
            <Field label="插件清单地址">
              <input type="text" value={src.pluginApi} onChange={(e) => setSrc({ ...src, pluginApi: e.target.value })} />
            </Field>
          </div>
          <div className="row end" style={{ marginTop: 10 }}>
            <button type="button" className="btn-primary" onClick={() => void saveSrc()}>保存</button>
          </div>
        </div>
      ) : null}
      <Tabs tabs={[{ id: "plugins", label: "插件" }, { id: "adapters", label: "适配器" }]} value={tab} onChange={setTab} />
      <div className="page-body">
        {tab === "adapters" ? (
          <Notice kind="info">
            CatnipVan 内置 11 个适配器并不加载外部脚本。社区源中的适配器多为 TS 实现，这里仅供浏览；同名的内置适配器会标记为「已内置」。
          </Notice>
        ) : null}
        {err ? <Notice kind="error">{err}</Notice> : null}
        {list === null ? <div className="muted">加载中…</div> : shown.length === 0 && !err ? <Empty title="没有条目" hint="检查市场源地址是否正确。" /> : null}
        <div className="grid cols-3">
          {shown.map((e) => (
            <Card key={e.name}>
              <div className="row" style={{ justifyContent: "space-between", flexWrap: "nowrap" }}>
                <b>{e.title || e.name}</b>
                <span className="muted">{e.version}</span>
              </div>
              <div className="muted" style={{ margin: "4px 0 8px", minHeight: 36 }}>{e.description || "（无描述）"}</div>
              <div className="row" style={{ marginBottom: 8 }}>
                <span className="pill">{KIND[e.kind] ?? e.kind}</span>
                {e.builtin ? <span className="pill ok">已内置</span> : e.installed ? <span className="pill ok">已安装</span> : null}
                {!e.compatible && !e.builtin ? <span className="pill warn" title={e.reason}>不兼容</span> : null}
                {e.author ? <span className="muted">{e.author}</span> : null}
              </div>
              <div className="row">
                <button type="button" className="btn-ghost" onClick={() => setDetail(e)}>详情</button>
                {e.compatible && !e.installed ? (
                  <button type="button" className="btn-primary" disabled={busy === e.name} onClick={() => void install(e, false)}>
                    <Icon name="download" size={14} /> 安装
                  </button>
                ) : null}
                {e.compatible && e.installed ? (
                  <>
                    <button type="button" className="btn-ghost" disabled={busy === e.name} onClick={() => void install(e, true)}>更新</button>
                    <button type="button" className="btn-danger" onClick={() => void remove(e)}>移除</button>
                  </>
                ) : null}
              </div>
            </Card>
          ))}
        </div>
      </div>

      {detail ? (
        <Modal title={detail.title || detail.name} onClose={() => setDetail(null)} width={560}>
          <table className="t">
            <tbody>
              <tr><td className="muted">标识</td><td>{detail.name}</td></tr>
              <tr><td className="muted">版本</td><td>{detail.version || "-"}</td></tr>
              <tr><td className="muted">作者</td><td>{detail.author || "-"}</td></tr>
              <tr><td className="muted">类型</td><td>{KIND[detail.kind] ?? detail.kind}</td></tr>
              <tr><td className="muted">文件</td><td>{(detail.files ?? []).join("、") || "-"}</td></tr>
              {!detail.compatible ? <tr><td className="muted">兼容性</td><td>{detail.reason}</td></tr> : null}
            </tbody>
          </table>
          <p style={{ marginTop: 10 }}>{detail.description}</p>
        </Modal>
      ) : null}

      {risk ? (
        <Modal
          title="安装风险确认"
          onClose={() => setRisk(null)}
          width={640}
          footer={
            <>
              <button type="button" className="btn-ghost" onClick={() => setRisk(null)}>取消</button>
              <button type="button" className="btn-danger" onClick={() => void install(risk.entry, risk.update, true)}>
                我已了解风险，继续安装
              </button>
            </>
          }
        >
          <div className="row" style={{ marginBottom: 8 }}>
            <b>{risk.entry.title || risk.entry.name}</b>
            {risk.res.report ? <Risk level={risk.res.report.risk} /> : null}
          </div>
          <Notice kind="warn">{risk.res.message}</Notice>
          {risk.res.report ? (
            <table className="t">
              <thead><tr><th>等级</th><th>规则</th><th>位置</th><th>代码</th></tr></thead>
              <tbody>
                {risk.res.report.findings.map((f, i) => (
                  <tr key={i}>
                    <td><FindingLevel level={f.level} /></td>
                    <td>{f.rule}</td>
                    <td className="muted">{f.file ? `${f.file}:` : ""}{f.line}</td>
                    <td><code>{f.code}</code></td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : null}
        </Modal>
      ) : null}
    </div>
  );
}
