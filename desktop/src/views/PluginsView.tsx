import { useCallback, useEffect, useState } from "react";
import { Icon } from "@/components/Icon";
import { Card, Empty, Notice, PageHead, Switch } from "@/components/ui";
import { useApp } from "@/context/AppContext";
import { errText, rpc } from "@/hooks/useRpc";

type Installed = { name: string; kind: string; size: number };
type HostSession = { botId: string; engine: string; dll: string; ready: boolean; qq?: string };

const KIND: Record<string, string> = { txtlex: "文本词库", native: "原生插件 DLL" };

export function PluginsView() {
  const { status, refresh, toast, confirm, goto } = useApp();
  const [installed, setInstalled] = useState<Installed[]>([]);
  const [hosts, setHosts] = useState<HostSession[]>([]);
  const [busy, setBusy] = useState("");

  const load = useCallback(async () => {
    try {
      setInstalled((await rpc<Installed[]>("market.installed")) ?? []);
      setHosts((await rpc<HostSession[]>("host.list")) ?? []);
    } catch (e) {
      toast("error", errText(e));
    }
  }, [toast]);

  useEffect(() => {
    void load();
    const t = setInterval(() => void load(), 5000);
    return () => clearInterval(t);
  }, [load]);

  const toggle = async (name: string, on: boolean) => {
    setBusy(name);
    try {
      await rpc("plugins.enable", { name, enable: on });
      await refresh();
      await load();
    } catch (e) {
      toast("error", errText(e));
    } finally {
      setBusy("");
    }
  };

  const reloadHost = async () => {
    try {
      await rpc("host.reload");
      toast("ok", "已重载原生宿主");
      await load();
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const remove = async (it: Installed) => {
    if (!(await confirm(`确定移除「${it.name}」？文件会从磁盘删除。`, { danger: true, ok: "移除" }))) return;
    try {
      await rpc("market.remove", { kind: it.kind, name: it.name });
      toast("ok", "已移除");
      await load();
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const plugins = status?.plugins ?? [];
  return (
    <div className="page">
      <PageHead
        title="插件"
        sub="内置插件开关、原生宿主会话与已安装的社区插件"
        actions={
          <button type="button" className="btn-primary" onClick={() => goto("market")}>
            <Icon name="store" size={14} /> 浏览市场
          </button>
        }
      />
      <div className="page-body grid">
        <Card title="内置插件">
          <table className="t">
            <tbody>
              {plugins.map((p) => (
                <tr key={p.name}>
                  <td style={{ width: 52 }}>
                    <Switch checked={p.enabled} disabled={busy === p.name} onChange={(v) => void toggle(p.name, v)} label={p.title || p.name} />
                  </td>
                  <td>
                    <b>{p.title || p.name}</b>
                    <div className="muted">{p.description}</div>
                    {p.error ? <div className="lv-error">{p.error}</div> : null}
                  </td>
                  <td className="muted" style={{ width: 90 }}>{p.enabled ? (p.loaded ? "运行中" : "加载失败") : "已停用"}</td>
                  <td style={{ width: 90 }}>
                    {p.name === "keyword" ? <button type="button" className="btn-ghost" onClick={() => goto("keyword")}>管理</button> : null}
                    {p.name === "txtlex" ? <button type="button" className="btn-ghost" onClick={() => goto("workshop")}>打开工坊</button> : null}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Card>

        <Card
          title="原生宿主会话（MC / XLZ）"
          actions={<button type="button" className="btn-ghost" onClick={() => void reloadHost()}><Icon name="restart" size={14} /> 重载</button>}
        >
          {hosts.length === 0 ? (
            <>
              {status && status.hostEnabled === false ? (
                <Notice kind="info">原生宿主未启用（配置 <code>host.enable</code>）。仅 Windows 或 Linux（loadlibrary）可用。</Notice>
              ) : null}
              <Empty title="没有运行中的宿主会话" hint="启用机器人并在插件目录放置 MC / XLZ 的 DLL 后会出现在这里。" />
            </>
          ) : (
            <table className="t">
              <thead><tr><th>机器人</th><th>引擎</th><th>DLL</th><th>QQ</th><th>状态</th></tr></thead>
              <tbody>
                {hosts.map((h, i) => (
                  <tr key={i}>
                    <td>{h.botId}</td>
                    <td>{h.engine}</td>
                    <td>{h.dll}</td>
                    <td>{h.qq || "-"}</td>
                    <td><span className={`pill ${h.ready ? "ok" : "warn"}`}>{h.ready ? "就绪" : "启动中"}</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Card>

        <Card title="已安装的词库与原生插件">
          {installed.length === 0 ? (
            <Empty title="暂无" hint="在「市场」安装文本词库或原生插件后显示在这里。" />
          ) : (
            <table className="t">
              <tbody>
                {installed.map((it) => (
                  <tr key={`${it.kind}/${it.name}`}>
                    <td>{it.name}</td>
                    <td className="muted">{KIND[it.kind] ?? it.kind}</td>
                    <td className="muted">{(it.size / 1024).toFixed(1)} KB</td>
                    <td style={{ width: 70 }}>
                      <button type="button" className="icon-btn" title="移除" onClick={() => void remove(it)}>
                        <Icon name="delete" size={15} />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Card>
      </div>
    </div>
  );
}
