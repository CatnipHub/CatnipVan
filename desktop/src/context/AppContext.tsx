import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { rpc, useConnectionStatus, useRpcPush } from "@/hooks/useRpc";
import { Modal } from "@/components/ui";
import type {
  DaemonState,
  DesktopSettings,
  LogEntry,
  MsgEntry,
  NavSection,
  StatusResult,
} from "@/types/catnipvan";

type Toast = { id: number; kind: "ok" | "error" | "info"; text: string };

type Ctx = {
  connection: string;
  reconnect: () => Promise<void>;
  status: StatusResult | null;
  refresh: () => Promise<void>;
  settings: DesktopSettings | null;
  setSettings: (patch: Partial<DesktopSettings>) => Promise<void>;
  daemon: DaemonState | null;
  messages: MsgEntry[];
  logs: LogEntry[];
  clearLogs: () => void;
  section: NavSection;
  goto: (s: NavSection, arg?: string) => void;
  gotoArg: string | null;
  toast: (kind: Toast["kind"], text: string) => void;
  confirm: (text: string, opts?: { title?: string; danger?: boolean; ok?: string }) => Promise<boolean>;
};

const AppCtx = createContext<Ctx | null>(null);

export function useApp(): Ctx {
  const v = useContext(AppCtx);
  if (!v) throw new Error("AppContext missing");
  return v;
}

export function AppProvider({ children }: { children: ReactNode }) {
  const { status: connection, reconnect } = useConnectionStatus();
  const [status, setStatus] = useState<StatusResult | null>(null);
  const [settings, setSettingsState] = useState<DesktopSettings | null>(null);
  const [daemon, setDaemon] = useState<DaemonState | null>(null);
  const [messages, setMessages] = useState<MsgEntry[]>([]);
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [section, setSection] = useState<NavSection>("overview");
  const [gotoArg, setGotoArg] = useState<string | null>(null);
  const [toasts, setToasts] = useState<Toast[]>([]);
  const [ask, setAsk] = useState<{
    text: string;
    title: string;
    danger: boolean;
    ok: string;
    resolve: (v: boolean) => void;
  } | null>(null);
  const seq = useRef(1);

  const refresh = useCallback(async () => {
    try {
      setStatus(await rpc<StatusResult>("status"));
    } catch {
      setStatus(null);
    }
  }, []);

  useEffect(() => {
    if (connection !== "connected") {
      setStatus(null);
      return;
    }
    refresh();
    const t = setInterval(refresh, 3000);
    return () => clearInterval(t);
  }, [connection, refresh]);

  // History is loaded once per connection; live entries are appended from pushes.
  useEffect(() => {
    if (connection !== "connected") return;
    rpc<LogEntry[]>("logs.history").then((l) => setLogs(l ?? [])).catch(() => undefined);
    rpc<MsgEntry[]>("messages.history").then((m) => setMessages(m ?? [])).catch(() => undefined);
  }, [connection]);

  useRpcPush((p) => {
    if (p.method === "event.log") setLogs((l) => [...l.slice(-999), p.params as LogEntry]);
    else if (p.method === "event.message") setMessages((m) => [...m.slice(-499), p.params as MsgEntry]);
  });

  const clearLogs = useCallback(() => setLogs([]), []);

  useEffect(() => {
    window.catnipvan.app.getSettings().then(setSettingsState).catch(() => undefined);
    window.catnipvan.app.daemon().then(setDaemon).catch(() => undefined);
    const off = window.catnipvan.app.onDaemon(setDaemon);
    return () => off();
  }, []);

  useEffect(() => {
    document.documentElement.dataset.theme = settings?.theme ?? "dark";
  }, [settings?.theme]);

  const setSettings = useCallback(async (patch: Partial<DesktopSettings>) => {
    setSettingsState(await window.catnipvan.app.setSettings(patch));
  }, []);

  const toast = useCallback((kind: Toast["kind"], text: string) => {
    const id = seq.current++;
    setToasts((t) => [...t.slice(-3), { id, kind, text }]);
    setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), kind === "error" ? 6000 : 3000);
  }, []);

  // One silent update check per launch (if enabled); the user is only told about newer releases.
  const checked = useRef(false);
  useEffect(() => {
    if (!settings || checked.current || !settings.checkUpdates) return;
    if (settings.agreementVersion !== settings.requiredAgreement) return;
    checked.current = true;
    window.catnipvan.app
      .checkUpdate()
      .then((u) => {
        if (u.ok && u.newer) toast("info", `发现新版本 ${u.latest}（当前 ${u.current}），可在「设置 → 关于」查看`);
      })
      .catch(() => undefined);
  }, [settings, toast]);

  const confirm = useCallback<Ctx["confirm"]>(
    (text, opts) =>
      new Promise<boolean>((resolve) =>
        setAsk({
          text,
          title: opts?.title ?? "请确认",
          danger: opts?.danger ?? false,
          ok: opts?.ok ?? "确定",
          resolve,
        }),
      ),
    [],
  );

  const goto = useCallback((s: NavSection, arg?: string) => {
    setSection(s);
    setGotoArg(arg ?? null);
  }, []);

  const value = useMemo<Ctx>(
    () => ({
      connection,
      reconnect,
      status,
      refresh,
      settings,
      setSettings,
      daemon,
      messages,
      logs,
      clearLogs,
      section,
      goto,
      gotoArg,
      toast,
      confirm,
    }),
    [connection, reconnect, status, refresh, settings, setSettings, daemon, messages, logs, clearLogs, section, goto, gotoArg, toast, confirm],
  );

  const close = (v: boolean) => {
    ask?.resolve(v);
    setAsk(null);
  };

  return (
    <AppCtx.Provider value={value}>
      {children}
      <div className="toasts" aria-live="polite">
        {toasts.map((t) => (
          <div key={t.id} className={`toast ${t.kind}`}>
            {t.text}
          </div>
        ))}
      </div>
      {ask ? (
        <Modal
          title={ask.title}
          width={440}
          onClose={() => close(false)}
          footer={
            <>
              <button type="button" className="btn-ghost" onClick={() => close(false)}>
                取消
              </button>
              <button type="button" className={ask.danger ? "btn-danger" : "btn-primary"} onClick={() => close(true)}>
                {ask.ok}
              </button>
            </>
          }
        >
          <p style={{ whiteSpace: "pre-wrap" }}>{ask.text}</p>
        </Modal>
      ) : null}
    </AppCtx.Provider>
  );
}
