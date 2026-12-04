import { Icon } from "./Icon";
import { useApp } from "@/context/AppContext";
import { fmtDuration } from "./ui";
import "./StatusBar.css";

export function StatusBar() {
  const { connection, reconnect, status, daemon, goto } = useApp();
  const dot = connection === "connected" ? "ok" : connection === "connecting" ? "pending" : "err";
  const label =
    connection === "connected" ? "catnipvand 已连接" : connection === "connecting" ? "正在连接…" : "catnipvand 未连接";
  const online = status?.bots.filter((b) => b.connected).length ?? 0;
  const total = status?.bots.length ?? 0;

  return (
    <footer className="status-bar">
      <div className="status-left">
        <span className="status-item" title="已连接机器人 / 总数">
          <Icon name="smart_toy" size={13} />
          {online}/{total}
        </span>
        {status ? (
          <span className="status-item" title="守护进程运行时长">
            <Icon name="schedule" size={13} />
            {fmtDuration(status.system.processUptime)}
          </span>
        ) : null}
        {status?.warnings.length ? (
          <button type="button" className="status-nav" title="查看警告" onClick={() => goto("overview")}>
            <Icon name="warning" size={13} />
            {status.warnings.length}
          </button>
        ) : null}
      </div>
      <div className="status-center">
        <span className={`conn-dot ${dot}`} />
        <span className="status-label">{label}</span>
        {daemon?.managed && daemon.running && daemon.pid ? <span>PID {daemon.pid}</span> : null}
      </div>
      <button type="button" className="status-sync" onClick={() => void reconnect()}>
        <Icon name="sync" size={14} />
        <span>重新连接</span>
      </button>
    </footer>
  );
}
