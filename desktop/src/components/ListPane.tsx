import { Icon } from "./Icon";
import "./ListPane.css";

export type ListPaneItem = {
  id: string;
  title: string;
  subtitle?: string;
};

type Props = {
  search: string;
  onSearch: (v: string) => void;
  placeholder?: string;
  items: ListPaneItem[];
  selectedId: string | null;
  onSelect: (id: string) => void;
  toolbar?: React.ReactNode;
};

export function ListPane({
  search,
  onSearch,
  placeholder = "搜索…",
  items,
  selectedId,
  onSelect,
  toolbar,
}: Props) {
  return (
    <aside className="list-pane">
      <div className="list-search">
        <Icon name="search" size={16} className="search-icon" />
        <input
          type="search"
          value={search}
          onChange={(e) => onSearch(e.target.value)}
          placeholder={placeholder}
          aria-label="搜索"
        />
      </div>
      {toolbar ? <div className="list-toolbar">{toolbar}</div> : null}
      <ul className="list-items" role="listbox">
        {items.length === 0 ? (
          <li className="list-empty muted">无匹配项</li>
        ) : (
          items.map((item) => (
            <li key={item.id}>
              <button
                type="button"
                role="option"
                aria-selected={selectedId === item.id}
                className={`list-item${selectedId === item.id ? " active" : ""}`}
                onClick={() => onSelect(item.id)}
              >
                <span>{item.title}</span>
                {item.subtitle ? <small className="muted">{item.subtitle}</small> : null}
              </button>
            </li>
          ))
        )}
      </ul>
    </aside>
  );
}