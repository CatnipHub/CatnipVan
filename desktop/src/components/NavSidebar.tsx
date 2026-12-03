import { Icon } from "./Icon";
import type { NavSection } from "@/types/catnipvan";
import "./NavSidebar.css";

const ITEMS: { id: NavSection; label: string; icon: Parameters<typeof Icon>[0]["name"] }[] = [
  { id: "messages", label: "消息", icon: "mail" },
  { id: "bots", label: "机器人", icon: "smart_toy" },
  { id: "adapters", label: "适配器", icon: "extension" },
  { id: "keyword", label: "词库", icon: "menu_book" },
  { id: "txtlex", label: "TXT词库", icon: "description" },
  { id: "host", label: "宿主插件", icon: "folder" },
  { id: "settings", label: "设置", icon: "settings" },
];

type Props = {
  section: NavSection;
  onSection: (s: NavSection) => void;
};

export function NavSidebar({ section, onSection }: Props) {
  return (
    <nav className="nav-sidebar" aria-label="主导航">
      {ITEMS.map((item) => (
        <button
          key={item.id}
          type="button"
          className={`nav-item${section === item.id ? " active" : ""}`}
          onClick={() => onSection(item.id)}
        >
          <Icon name={item.icon} size={16} />
          <span>{item.label}</span>
        </button>
      ))}
    </nav>
  );
}