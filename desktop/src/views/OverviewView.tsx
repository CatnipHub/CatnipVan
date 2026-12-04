import { useEffect, useMemo, useState } from "react";
import { Bars, Card, Donut, Meter, Notice, PageHead, SegmentView, fmtBytes, fmtDuration } from "@/components/ui";
import { Icon } from "@/components/Icon";
import { useApp } from "@/context/AppContext";
import { rpc } from "@/hooks/useRpc";
import type { HourStat } from "@/types/catnipvan";

function hhmm(t: number) {
  const d = new Date(t * 1000);
  return d.toTimeString().slice(0, 8);
}

export function OverviewView() {
  const { status, messages, goto, connection } = useApp();
  const [hours, setHours] = useState<HourStat[]>([]);

  useEffect(() => {
    if (connection !== "connected") return;
    let stop = false;
    const load = () =>
      rpc<HourStat[]>("stats.hourly")
        .then((h) => !stop && setHours(h ?? []))
        .catch(() => undefined);
    load();
    const t = setInterval(load, 15000);
    return () => {
      stop = true;
      clearInterval(t);
    };
  }, [connection]);

  const bars = useMemo(
    () => hours.slice(-24).map((h) => ({ label: h.hour.slice(11, 13) || h.hour, a: h.received, b: h.sent })),
    [hours],
  );
  const totals = useMemo(
    () => hours.slice(-24).reduce((acc, h) => ({ r: acc.r + h.received, s: acc.s + h.sent }), { r: 0, s: 0 }),
    [hours],
  );

  if (!status) return <div className="page"><PageHead title="概览" /></div>;
  const sys = status.system;
  const online = status.bots.filter((b) => b.connected).length;
  const enabled = status.bots.filter((b) => b.enabled).length;
  const recent = messages.slice(-14).reverse();

  return (
    <div className="page">
      <PageHead
        title="概览"
        sub={`CatnipVan ${sys.version} · ${sys.platform}/${sys.arch} · ${sys.goVersion}`}
      />
      <div className="page-body">
        {status.warnings.map((w, i) => (
          <Notice key={i} kind="warn">
            {w}
          </Notice>
        ))}

        <div className="grid cols-4">
          <Card>
            <div className="kpi">
              <div className="k">运行时长</div>
              <div className="v">{fmtDuration(sys.processUptime)}</div>
              <div className="s">PID {sys.pid} · {sys.goroutines} 协程</div>
            </div>
          </Card>
          <Card>
            <div className="row">
              <Donut online={online} total={status.bots.length} />
              <div className="kpi">
                <div className="k">机器人</div>
                <div className="s">已启用 {enabled}</div>
                <div className="s">在线 {online}</div>
              </div>
            </div>
          </Card>
          <Card>
            <div className="kpi">
              <div className="k">近 24 小时消息</div>
              <div className="v">{totals.r + totals.s}</div>
              <div className="s">接收 {totals.r} · 发送 {totals.s}</div>
            </div>
          </Card>
          <Card>
            <div className="kpi">
              <div className="k">累计事件</div>
              <div className="v">{status.events.total}</div>
              <div className="s" title={status.events.lastText}>
                {status.events.lastText ? status.events.lastText.slice(0, 28) : "暂无"}
              </div>
            </div>
          </Card>
        </div>

        <div className="grid cols-2" style={{ marginTop: 12 }}>
          <Card title="系统资源">
            <div className="grid" style={{ gap: 10 }}>
              <div>
                <div className="row" style={{ justifyContent: "space-between" }}>
                  <span>CPU（{sys.cpuScope === "process" ? "本进程" : "系统"}）</span>
                  <span className="muted">{sys.cpuUsage.toFixed(1)}%</span>
                </div>
                <Meter value={sys.cpuUsage} label="CPU" />
              </div>
              <div>
                <div className="row" style={{ justifyContent: "space-between" }}>
                  <span>内存</span>
                  <span className="muted">
                    {fmtBytes(sys.memUsed)} / {fmtBytes(sys.memTotal)}（本进程 {fmtBytes(sys.processMem)}）
                  </span>
                </div>
                <Meter value={sys.memUsage} label="内存" />
              </div>
            </div>
          </Card>
          <Card title="每小时消息">
            <div className="legend" style={{ marginBottom: 6 }}>
              <span><i className="bar-a" style={{ background: "var(--accent)" }} />接收</span>
              <span><i style={{ background: "var(--muted)" }} />发送</span>
            </div>
            {bars.length ? <Bars data={bars} /> : <div className="empty">暂无统计</div>}
          </Card>
        </div>

        <div className="grid cols-2" style={{ marginTop: 12 }}>
          <Card
            title="实时消息"
            actions={
              <button type="button" className="btn-ghost" onClick={() => goto("messages")}>
                全部
              </button>
            }
          >
            {recent.length === 0 ? (
              <div className="empty">暂无消息</div>
            ) : (
              <div className="grid" style={{ gap: 6 }}>
                {recent.map((m) => (
                  <div key={m.id} className="row" style={{ flexWrap: "nowrap", alignItems: "flex-start" }}>
                    <span className="muted" style={{ flexShrink: 0 }}>{hhmm(m.time)}</span>
                    <span className={`pill ${m.direction === "out" ? "ok" : ""}`}>{m.direction === "out" ? "发" : "收"}</span>
                    <span className="muted" style={{ flexShrink: 0 }}>{m.botId}</span>
                    <div className="grow"><SegmentView segments={m.segments?.length ? m.segments : undefined} />
                      {!m.segments?.length ? <span>{m.content}</span> : null}</div>
                  </div>
                ))}
              </div>
            )}
          </Card>
          <Card title="机器人与插件">
            <table className="t">
              <tbody>
                {status.bots.map((b) => (
                  <tr key={String(b.botId)}>
                    <td><span className={`dot ${b.connected ? "ok" : b.enabled ? "warn" : ""}`} /></td>
                    <td>{b.botId}</td>
                    <td className="muted">{b.type}</td>
                    <td className="muted">{b.error ? <span className="lv-error" title={b.error}>异常</span> : b.enabled ? (b.connected ? "在线" : "连接中") : "未启用"}</td>
                  </tr>
                ))}
                {status.bots.length === 0 ? (
                  <tr><td colSpan={4} className="muted">尚无机器人，前往「机器人」添加。</td></tr>
                ) : null}
                {status.plugins.map((p) => (
                  <tr key={p.name}>
                    <td><Icon name="extension" size={14} /></td>
                    <td>{p.title || p.name}</td>
                    <td className="muted">内置插件</td>
                    <td className="muted">{p.enabled ? "已启用" : "已停用"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        </div>
      </div>
    </div>
  );
}
