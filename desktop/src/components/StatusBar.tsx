import { Icon } from "./Icon";
import type { NavSection } from "@/types/catnipvan";
import "./StatusBar.css";

type Props = {
  connection: string;
  onSync: () => void;
  syncing: boolean;
  section: NavSection;
  onSection: (s: NavSection) => void;
};

const QUICK: { id: NavSection; icon: Parameters<typeof Icon>[0]["name"]; title: string }[] = [
  { id: "messages", icon: "chat", title: "消息" },
  { id: "bots", icon: "bots", title: "机器人" },
  { id: "settings", icon: "settings", title: "设置" },
];

export function StatusBar({ connection, onSync, syncing, section, onSection }: Props) {
  const dot =
    connection === "connected" ? "ok" : connection === "connecting" ? "pending" : "err";
  const label =
    connection === "connected"
      ? "catnipvand 已连接"
      : connection === "connecting"
        ? "正在连接…"
        : "catnipvand 未连接";

  return (
    <footer className="status-bar">
      <div className="status-left">
        {QUICK.map((q) => (
          <button
            key={q.id}
            type="button"
            className={`status-nav${section === q.id ? " active" : ""}`}
            title={q.title}
            onClick={() => onSection(q.id)}
          >
            <Icon name={q.icon} size={14} />
          </button>
        ))}
      </div>
      <div className="status-center">
        <span className={`conn-dot ${dot}`} />
        <span className="status-label">{label}</span>
      </div>
      <button type="button" className="status-sync" onClick={onSync} disabled={syncing}>
        <Icon name="sync" size={14} />
        <span>{syncing ? "同步中…" : "Sync"}</span>
      </button>
    </footer>
  );
}