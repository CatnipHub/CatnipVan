export type RpcPushPayload = {
  method: string;
  params?: unknown;
};

export type DesktopSettings = {
  theme: "dark" | "light";
  autoStartDaemon: boolean;
  openAtLogin: boolean;
  closeToTray: boolean;
  checkUpdates: boolean;
  daemonPath: string;
  configPath: string;
  agreementVersion: string;
  requiredAgreement: string;
};

export type DaemonState = {
  managed: boolean;
  running: boolean;
  pid: number | null;
  startedAt: number | null;
  binary: string;
  config: string;
  workDir: string;
  lastExit: string;
  tail: string[];
};

export type UpdateInfo = {
  ok: boolean;
  current: string;
  latest?: string;
  newer?: boolean;
  url?: string;
  notes?: string;
  error?: string;
};

export type CatnipVanAPI = {
  rpc: <T = unknown>(method: string, params?: Record<string, unknown>) => Promise<T>;
  onPush: (cb: (payload: RpcPushPayload) => void) => () => void;
  connectionStatus: () => Promise<string>;
  reconnect: () => Promise<void>;
  windowMinimize: () => void;
  windowMaximize: () => void;
  windowClose: () => void;
  onConnection: (cb: (status: string) => void) => () => void;
  app: {
    version: () => Promise<string>;
    getSettings: () => Promise<DesktopSettings>;
    setSettings: (patch: Partial<DesktopSettings>) => Promise<DesktopSettings>;
    daemon: () => Promise<DaemonState>;
    daemonStart: () => Promise<DaemonState>;
    daemonStop: () => Promise<DaemonState>;
    daemonRestart: () => Promise<DaemonState>;
    onDaemon: (cb: (s: DaemonState) => void) => () => void;
    checkUpdate: () => Promise<UpdateInfo>;
    license: () => Promise<string>;
    openExternal: (url: string) => Promise<void>;
    openPath: (p: string) => Promise<string>;
    copy: (text: string) => Promise<void>;
    saveText: (name: string, content: string) => Promise<string | null>;
    pickFile: (title: string) => Promise<string | null>;
    quit: () => void;
  };
};

declare global {
  interface Window {
    catnipvan: CatnipVanAPI;
  }
}

export type NavSection =
  | "overview"
  | "messages"
  | "logs"
  | "bots"
  | "plugins"
  | "market"
  | "workshop"
  | "sandbox"
  | "keyword"
  | "settings";

export type BotInfo = {
  botId?: string;
  type?: string;
  enabled?: boolean;
  connected?: boolean;
  platform?: string;
  selfId?: string;
  received?: number;
  sent?: number;
  error?: string;
  port?: number;
  [key: string]: unknown;
};

export type PluginRow = {
  name: string;
  title?: string;
  description?: string;
  enabled: boolean;
  loaded?: boolean;
  source?: string;
  error?: string;
};

export type SystemInfo = {
  version: string;
  platform: string;
  arch: string;
  goVersion: string;
  pid: number;
  processUptime: number;
  cpuUsage: number;
  cpuScope: string;
  memUsage: number;
  memTotal: number;
  memUsed: number;
  processMem: number;
  goroutines: number;
};

export type StatusResult = {
  system: SystemInfo;
  bots: BotInfo[];
  plugins: PluginRow[];
  adapterTypes: string[];
  warnings: string[];
  events: { total: number; lastText: string };
  hostEnabled?: boolean;
  keyword?: { enable?: boolean; dataDir?: string };
  txtlex?: { enable?: boolean; lexDir?: string; dataDir?: string };
};

export type CatnipVanConfig = {
  rpc?: { listen?: string };
  host?: { enable?: boolean; binary?: string; pluginDir?: string };
  hotReload?: boolean;
  bots?: Array<{ botId: string; type: string; enable?: boolean; [key: string]: unknown }>;
  keyword?: { enable?: boolean; dataDir?: string };
  txtlex?: { enable?: boolean; lexDir?: string; dataDir?: string };
  dataDir?: string;
  adapterApi?: string;
  pluginApi?: string;
  ai?: Record<string, unknown>;
  [key: string]: unknown;
};

export type LogEntry = {
  level: string;
  message: string;
  time: string;
  fields?: Record<string, unknown>;
};

export type Segment = {
  type: string;
  data?: Record<string, unknown>;
};

export type MsgEntry = {
  id: number;
  time: number;
  botId: string;
  type: string;
  direction: string;
  userId?: string;
  groupId?: string;
  scene?: string;
  content: string;
  segments?: Segment[];
  raw?: unknown;
};

export type HourStat = { hour: string; received: number; sent: number };

export type SchemaField = {
  key: string;
  label: string;
  type: "text" | "secret" | "number" | "boolean" | "select";
  group?: string;
  required?: boolean;
  default?: unknown;
  placeholder?: string;
  help?: string;
  pattern?: string;
  min?: number;
  max?: number;
  advanced?: boolean;
  multiline?: boolean;
  options?: { value: string; label: string }[];
};

export type AdapterSchema = {
  fallback: boolean;
  version?: number;
  groups?: { key: string; label: string }[];
  fields?: SchemaField[];
};

export type CheckResult = {
  ok: boolean;
  errors: string[];
  warnings: string[];
  sections: { kind: string; type: string; name: string; line: number }[];
  lines: number;
  risk: RiskReport;
};

export type RiskReport = {
  risk: string;
  summary: string;
  findings: { level: string; rule: string; file?: string; line: number; code?: string }[];
};

export type MarketEntry = {
  name: string;
  title?: string;
  description?: string;
  version?: string;
  author?: string;
  files: string[];
  kind: string;
  compatible: boolean;
  reason?: string;
  installed: boolean;
  builtin?: boolean;
};

export type AiStatus = {
  configured: boolean;
  enabled: boolean;
  baseUrl: string;
  model: string;
  maxAttempts: number;
  timeoutMs: number;
  keySet: boolean;
  reason: string;
  presets: { id: string; name: string; baseUrl: string; model: string; note: string }[];
};
