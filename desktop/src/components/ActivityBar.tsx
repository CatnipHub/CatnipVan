import "./ActivityBar.css";
import { Icon, type IconName } from "./Icon";
import { useApp } from "@/context/AppContext";
import type { NavSection } from "@/types/catnipvan";

const TOP: { id: NavSection; icon: IconName; label: string }[] = [
  { id: "overview", icon: "dashboard", label: "概览" },
  { id: "messages", icon: "forum", label: "消息" },
  { id: "logs", icon: "list", label: "日志" },
  { id: "bots", icon: "smart_toy", label: "机器人" },
  { id: "plugins", icon: "extension", label: "插件" },
  { id: "market", icon: "store", label: "市场" },
  { id: "workshop", icon: "edit", label: "工坊" },
  { id: "sandbox", icon: "chat", label: "沙盒" },
  { id: "keyword", icon: "tag", label: "关键词" },
];

export function ActivityBar() {
  const { section, goto } = useApp();
  const item = (n: { id: NavSection; icon: IconName; label: string }) => (
    <button
      key={n.id}
      type="button"
      className={`nav-item${section === n.id ? " active" : ""}`}
      title={n.label}
      aria-current={section === n.id ? "page" : undefined}
      onClick={() => goto(n.id)}
    >
      <Icon name={n.icon} size={20} />
      <span>{n.label}</span>
    </button>
  );
  return (
    <nav className="activity-bar" aria-label="主导航">
      <div className="nav-group">{TOP.map(item)}</div>
      <div className="nav-group">{item({ id: "settings", icon: "settings", label: "设置" })}</div>
    </nav>
  );
}
