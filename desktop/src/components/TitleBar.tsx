import "./TitleBar.css";

export function TitleBar() {
  return (
    <header className="title-bar" data-tauri-drag-region>
      <span className="title-bar-brand">CatnipVan</span>
      <div className="title-bar-controls">
        <button type="button" className="win-btn" onClick={() => window.catnipvan.windowMinimize()} aria-label="Minimize">
          ─
        </button>
        <button type="button" className="win-btn" onClick={() => window.catnipvan.windowMaximize()} aria-label="Maximize">
          ▢
        </button>
        <button type="button" className="win-btn close" onClick={() => window.catnipvan.windowClose()} aria-label="Close">
          ✕
        </button>
      </div>
    </header>
  );
}