import { useEffect, useRef, type ReactNode } from "react";
import { Icon } from "./Icon";
import type { Segment } from "@/types/catnipvan";
import "./ui.css";

export function Switch({
  checked,
  onChange,
  disabled,
  label,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
  label?: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      className={`switch${checked ? " on" : ""}`}
      onClick={() => onChange(!checked)}
    >
      <span className="switch-knob" />
    </button>
  );
}

export function Modal({
  title,
  onClose,
  children,
  footer,
  width = 560,
}: {
  title: string;
  onClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
  width?: number;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    ref.current?.focus();
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  return (
    <div className="modal-mask" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal" style={{ width }} ref={ref} tabIndex={-1} role="dialog" aria-label={title}>
        <div className="modal-head">
          <span>{title}</span>
          <button type="button" className="icon-btn" onClick={onClose} aria-label="关闭">
            <Icon name="close" size={14} />
          </button>
        </div>
        <div className="modal-body">{children}</div>
        {footer ? <div className="modal-foot">{footer}</div> : null}
      </div>
    </div>
  );
}

export function Notice({
  kind = "info",
  children,
}: {
  kind?: "info" | "warn" | "error" | "ok";
  children: ReactNode;
}) {
  return (
    <div className={`notice ${kind}`}>
      <Icon name={kind === "ok" ? "check" : kind === "info" ? "info" : "warning"} size={14} />
      <div>{children}</div>
    </div>
  );
}

export function Card({
  title,
  actions,
  children,
  className = "",
}: {
  title?: string;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={`card ${className}`}>
      {title ? (
        <header className="card-head">
          <span>{title}</span>
          <div className="card-actions">{actions}</div>
        </header>
      ) : null}
      <div className="card-body">{children}</div>
    </section>
  );
}

export function Tabs<T extends string>({
  tabs,
  value,
  onChange,
}: {
  tabs: { id: T; label: string; badge?: string | number }[];
  value: T;
  onChange: (v: T) => void;
}) {
  return (
    <div className="tabs" role="tablist">
      {tabs.map((t) => (
        <button
          key={t.id}
          type="button"
          role="tab"
          aria-selected={value === t.id}
          className={`tab${value === t.id ? " active" : ""}`}
          onClick={() => onChange(t.id)}
        >
          {t.label}
          {t.badge !== undefined ? <span className="tab-badge">{t.badge}</span> : null}
        </button>
      ))}
    </div>
  );
}

export function Empty({ title, hint }: { title: string; hint?: string }) {
  return (
    <div className="empty">
      <b>{title}</b>
      {hint ? <span>{hint}</span> : null}
    </div>
  );
}

export function Field({
  label,
  help,
  required,
  children,
}: {
  label: string;
  help?: string;
  required?: boolean;
  children: ReactNode;
}) {
  return (
    <label className="field">
      <span className="field-label">
        {label}
        {required ? <i className="req">*</i> : null}
      </span>
      {children}
      {help ? <small className="field-help">{help}</small> : null}
    </label>
  );
}

export function PageHead({
  title,
  sub,
  actions,
}: {
  title: string;
  sub?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <div className="page-head">
      <div>
        <h1>{title}</h1>
        {sub ? <p className="muted">{sub}</p> : null}
      </div>
      <div className="page-actions">{actions}</div>
    </div>
  );
}

export function Risk({ level }: { level: string }) {
  const cls = level === "高" ? "high" : level === "中" ? "mid" : "low";
  return <span className={`risk ${cls}`}>风险 {level}</span>;
}

// Renders message segments without ever loading remote resources.
export function SegmentView({ segments }: { segments?: Segment[] }) {
  if (!segments || segments.length === 0) return <span className="muted">（无消息段）</span>;
  return (
    <div className="segs">
      {segments.map((s, i) => {
        const d = s.data ?? {};
        const url = String(d.url ?? d.file ?? "");
        switch (s.type) {
          case "text":
            return (
              <span key={i} className="seg-text">
                {String(d.text ?? "")}
              </span>
            );
          case "at":
            return (
              <span key={i} className="seg-chip">
                @{String(d.name ?? d.qq ?? d.id ?? "")}
              </span>
            );
          case "image":
            return url.startsWith("data:image/") ? (
              <img key={i} className="seg-img" src={url} alt="image" />
            ) : (
              <span key={i} className="seg-chip" title={url}>
                [图片] {url.slice(0, 48)}
              </span>
            );
          case "reply":
            return (
              <span key={i} className="seg-chip">
                [引用 {String(d.id ?? "")}]
              </span>
            );
          default:
            return (
              <span key={i} className="seg-chip" title={JSON.stringify(d)}>
                [{s.type}]
              </span>
            );
        }
      })}
    </div>
  );
}

// ---- tiny SVG charts ---------------------------------------------------------

export function Bars({ data }: { data: { label: string; a: number; b: number }[] }) {
  const max = Math.max(1, ...data.map((d) => Math.max(d.a, d.b)));
  const W = 560;
  const H = 120;
  const bw = W / Math.max(1, data.length);
  return (
    <svg className="chart" viewBox={`0 0 ${W} ${H + 18}`} preserveAspectRatio="none" role="img" aria-label="每小时收发统计">
      {data.map((d, i) => {
        const ha = (d.a / max) * H;
        const hb = (d.b / max) * H;
        const x = i * bw;
        return (
          <g key={d.label}>
            <rect x={x + bw * 0.12} y={H - ha} width={bw * 0.36} height={ha} className="bar-a">
              <title>{`${d.label} 接收 ${d.a}`}</title>
            </rect>
            <rect x={x + bw * 0.52} y={H - hb} width={bw * 0.36} height={hb} className="bar-b">
              <title>{`${d.label} 发送 ${d.b}`}</title>
            </rect>
            {i % Math.ceil(data.length / 8 || 1) === 0 ? (
              <text x={x + bw / 2} y={H + 13} textAnchor="middle" className="chart-label">
                {d.label}
              </text>
            ) : null}
          </g>
        );
      })}
    </svg>
  );
}

export function Donut({ online, total }: { online: number; total: number }) {
  const R = 38;
  const C = 2 * Math.PI * R;
  const frac = total ? online / total : 0;
  return (
    <svg viewBox="0 0 100 100" className="donut" role="img" aria-label={`在线 ${online}/${total}`}>
      <circle cx="50" cy="50" r={R} className="donut-bg" />
      <circle
        cx="50"
        cy="50"
        r={R}
        className="donut-fg"
        strokeDasharray={`${C * frac} ${C}`}
        transform="rotate(-90 50 50)"
      />
      <text x="50" y="49" textAnchor="middle" className="donut-num">
        {online}/{total}
      </text>
      <text x="50" y="64" textAnchor="middle" className="donut-sub">
        在线
      </text>
    </svg>
  );
}

export function Meter({ value, label }: { value: number; label: string }) {
  const v = Math.max(0, Math.min(100, value));
  return (
    <div className="meter" title={`${label} ${v.toFixed(1)}%`}>
      <div className="meter-fill" style={{ width: `${v}%` }} />
    </div>
  );
}

export function fmtBytes(n: number) {
  if (!n) return "0 B";
  const u = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.min(u.length - 1, Math.floor(Math.log(n) / Math.log(1024)));
  return `${(n / 1024 ** i).toFixed(i ? 1 : 0)} ${u[i]}`;
}

export function fmtDuration(sec: number) {
  const s = Math.max(0, Math.floor(sec));
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  const m = Math.floor((s % 3600) / 60);
  if (d) return `${d}天${h}时${m}分`;
  if (h) return `${h}时${m}分`;
  if (m) return `${m}分${s % 60}秒`;
  return `${s}秒`;
}

export function FindingLevel({ level }: { level: string }) {
  const cls = level === "danger" ? "high" : level === "warn" ? "mid" : "low";
  const text = level === "danger" ? "高" : level === "warn" ? "中" : "低";
  return <span className={`risk ${cls}`}>{text}</span>;
}
