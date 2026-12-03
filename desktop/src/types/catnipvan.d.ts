export type RpcPushPayload = {
  method: string;
  params?: unknown;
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
};

declare global {
  interface Window {
    catnipvan: CatnipVanAPI;
  }
}

export type NavSection =
  | "messages"
  | "bots"
  | "adapters"
  | "keyword"
  | "txtlex"
  | "host"
  | "settings";

export type BotInfo = {
  botId?: string;
  type?: string;
  enabled?: boolean;
  state?: string;
  [key: string]: unknown;
};

export type StatusResult = {
  bots: BotInfo[];
  adapterTypes: string[];
  logs?: unknown[];
  hostEnabled?: boolean;
  keyword?: { enable?: boolean; dataDir?: string };
  txtlex?: { enable?: boolean; lexDir?: string; dataDir?: string };
};

export type CatnipVanConfig = {
  rpc?: { listen?: string };
  host?: { enable?: boolean; binary?: string; pluginDir?: string };
  hotReload?: boolean;
  bots?: Array<{
    botId: string;
    type: string;
    enable?: boolean;
    ignoreSelf?: boolean;
    [key: string]: unknown;
  }>;
  keyword?: { enable?: boolean; dataDir?: string };
  txtlex?: { enable?: boolean; lexDir?: string; dataDir?: string };
  dataDir?: string;
};

export type LogEntry = {
  level?: string;
  msg?: string;
  time?: string;
  fields?: Record<string, unknown>;
  [key: string]: unknown;
};

export type BotEvent = {
  postType?: string;
  botId?: string;
  userId?: string;
  groupId?: string;
  rawText?: string;
  time?: string;
  traceId?: string;
  messageId?: string;
  [key: string]: unknown;
};