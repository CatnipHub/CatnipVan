import { contextBridge, ipcRenderer } from "electron";

export type RpcPushPayload = {
  method: string;
  params?: unknown;
};

const invoke = <T>(channel: string, ...args: unknown[]) => ipcRenderer.invoke(channel, ...args) as Promise<T>;

function subscribe<T>(channel: string, cb: (v: T) => void) {
  const listener = (_: Electron.IpcRendererEvent, v: T) => cb(v);
  ipcRenderer.on(channel, listener);
  return () => ipcRenderer.removeListener(channel, listener);
}

contextBridge.exposeInMainWorld("catnipvan", {
  rpc: (method: string, params?: Record<string, unknown>) => invoke("rpc:call", method, params),
  onPush: (cb: (payload: RpcPushPayload) => void) => subscribe("rpc:push", cb),
  connectionStatus: () => invoke<string>("rpc:status"),
  reconnect: () => invoke<void>("rpc:reconnect"),
  windowMinimize: () => ipcRenderer.send("window:minimize"),
  windowMaximize: () => ipcRenderer.send("window:maximize"),
  windowClose: () => ipcRenderer.send("window:close"),
  onConnection: (cb: (status: string) => void) => subscribe("rpc:connection", cb),
  app: {
    version: () => invoke<string>("app:version"),
    getSettings: () => invoke("app:getSettings"),
    setSettings: (patch: unknown) => invoke("app:setSettings", patch),
    daemon: () => invoke("app:daemon"),
    daemonStart: () => invoke("app:daemonStart"),
    daemonStop: () => invoke("app:daemonStop"),
    daemonRestart: () => invoke("app:daemonRestart"),
    onDaemon: (cb: (s: unknown) => void) => subscribe("app:daemon", cb),
    checkUpdate: () => invoke("app:checkUpdate"),
    license: () => invoke<string>("app:license"),
    openExternal: (url: string) => invoke<void>("app:openExternal", url),
    openPath: (p: string) => invoke<string>("app:openPath", p),
    copy: (text: string) => invoke<void>("app:copy", text),
    saveText: (name: string, content: string) => invoke<string | null>("app:saveText", name, content),
    pickFile: (title: string) => invoke<string | null>("app:pickFile", title),
    quit: () => ipcRenderer.send("app:quit"),
  },
});
