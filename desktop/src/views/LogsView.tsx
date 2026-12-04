import { useEffect, useMemo, useRef, useState } from "react";
import { Icon } from "@/components/Icon";
import { Modal, PageHead } from "@/components/ui";
import { useApp } from "@/context/AppContext";
import type { LogEntry } from "@/types/catnipvan";

const LEVELS = ["all", "debug", "info", "warn", "error"] as const;
type Level = (typeof LEVELS)[number];

const BLOCK = /[█▀▄▌▐▓▒░]/;

// Returns multi-line block-art text (QR codes printed by adapters) if present.
function artOf(e: LogEntry): string | null {
  const cands = [e.message, ...Object.values(e.fields ?? {}).filter((v): v is string => typeof v === "string")];
  for (const c of cands) {
    if (c.includes("\n") && BLOCK.test(c)) return c;
  }
  return null;
}

function lvClass(l: string) {
  const v = l.toLowerCase();
  if (v.startsWith("err")) return "lv-error";
  if (v.startsWith("warn")) return "lv-warn";
  if (v.startsWith("debug")) return "lv-debug";
  return "lv-info";
}

function fmt(e: LogEntry) {
  const f = e.fields && Object.keys(e.fields).length ? " " + JSON.stringify(e.fields) : "";
  return `${e.time} [${e.level}] ${e.message}${f}`;
}

export function LogsView() {
  const { logs, clearLogs, toast } = useApp();
  const [level, setLevel] = useState<Level>("all");
  const [q, setQ] = useState("");
  const [auto, setAuto] = useState(true);
  const [paused, setPaused] = useState<LogEntry[] | null>(null);
  const [view, setView] = useState<LogEntry | null>(null);
  const [art, setArt] = useState<string | null>(null);
  const box = useRef<HTMLDivElement>(null);

  const source = paused ?? logs;
  const rows = useMemo(() => {
    const needle = q.trim().toLowerCase();
    return source.filter((e) => {
      if (level !== "all") {
        const l = e.level.toLowerCase();
        if (level === "error" ? !l.startsWith("err") : level === "warn" ? !l.startsWith("warn") : !l.startsWith(level)) return false;
      }
      return !needle || fmt(e).toLowerCase().includes(needle);
    });
  }, [source, level, q]);

  useEffect(() => {
    if (auto && box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [rows, auto]);

  const exportLogs = async () => {
    const name = `catnipvan-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-")}.log`;
    const p = await window.catnipvan.app.saveText(name, rows.map(fmt).join("\n"));
    if (p) toast("ok", `已导出到 ${p}`);
  };

  return (
    <div className="page">
      <PageHead
        title="日志"
        sub={`共 ${logs.length} 条，当前显示 ${rows.length} 条`}
        actions={
          <>
            <button type="button" className="btn-ghost" onClick={() => setPaused(paused ? null : [...logs])}>
              <Icon name={paused ? "play_arrow" : "stop"} size={14} /> {paused ? "继续" : "暂停"}
            </button>
            <label className="row">
              <input type="checkbox" checked={auto} onChange={(e) => setAuto(e.target.checked)} /> 自动滚动
            </label>
            <button type="button" className="btn-ghost" onClick={() => void exportLogs()} disabled={!rows.length}>
              <Icon name="download" size={14} /> 导出
            </button>
            <button type="button" className="btn-ghost" onClick={() => { clearLogs(); setPaused(null); }}>
              <Icon name="delete" size={14} /> 清空
            </button>
          </>
        }
      />
      <div className="row" style={{ padding: "8px 20px", borderBottom: "1px solid var(--border)" }}>
        {LEVELS.map((l) => (
          <button
            key={l}
            type="button"
            className={level === l ? "btn-primary" : "btn-ghost"}
            onClick={() => setLevel(l)}
          >
            {l === "all" ? "全部" : l}
          </button>
        ))}
        <input className="grow" type="search" placeholder="按关键词过滤…" value={q} onChange={(e) => setQ(e.target.value)} />
      </div>
      <div ref={box} style={{ flex: 1, overflow: "auto", padding: "6px 0" }}>
        {rows.length === 0 ? (
          <div className="empty">没有符合条件的日志</div>
        ) : (
          rows.map((e, i) => {
            const a = artOf(e);
            const first = e.message.split("\n")[0];
            return (
              <div key={i} className="log-line">
                <span className="muted">{e.time.slice(11, 19)}</span>
                <span className={lvClass(e.level)}>{e.level.toUpperCase()}</span>
                <span className={lvClass(e.level)} style={{ display: "flex", gap: 6, minWidth: 0 }}>
                  <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap", flex: 1 }}>
                    {first}
                    {e.fields && Object.keys(e.fields).length ? (
                      <span className="muted"> {JSON.stringify(e.fields)}</span>
                    ) : null}
                  </span>
                  {a ? (
                    <button type="button" className="icon-btn" title="查看二维码/字符画" onClick={() => setArt(a)}>
                      <Icon name="qr" size={14} />
                    </button>
                  ) : null}
                  <button type="button" className="icon-btn" title="查看完整内容" onClick={() => setView(e)}>
                    <Icon name="description" size={14} />
                  </button>
                  <button
                    type="button"
                    className="icon-btn"
                    title="复制"
                    onClick={() => void window.catnipvan.app.copy(fmt(e)).then(() => toast("ok", "已复制"))}
                  >
                    <Icon name="copy" size={14} />
                  </button>
                </span>
              </div>
            );
          })
        )}
      </div>
      {view ? (
        <Modal title="日志详情" onClose={() => setView(null)} width={720}>
          <pre className="code">{fmt(view)}</pre>
        </Modal>
      ) : null}
      {art ? (
        <Modal title="字符画 / 二维码" onClose={() => setArt(null)} width={520}>
          <pre className="qr">{art}</pre>
        </Modal>
      ) : null}
    </div>
  );
}
