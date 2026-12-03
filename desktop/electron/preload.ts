import { contextBridge, ipcRenderer } from "electron";

export type RpcPushPayload = {
  method: string;
  params?: unknown;
};

contextBridge.exposeInMainWorld("catnipvan", {
  rpc: (method: string, params?: Record<string, unknown>) =>
    ipcRenderer.invoke("rpc:call", method, params),
  onPush: (cb: (payload: RpcPushPayload) => void) => {
    const listener = (_: Electron.IpcRendererEvent, payload: RpcPushPayload) => cb(payload);
    ipcRenderer.on("rpc:push", listener);
    return () => ipcRenderer.removeListener("rpc:push", listener);
  },
  connectionStatus: () => ipcRenderer.invoke("rpc:status") as Promise<string>,
  reconnect: () => ipcRenderer.invoke("rpc:reconnect") as Promise<void>,
  windowMinimize: () => ipcRenderer.send("window:minimize"),
  windowMaximize: () => ipcRenderer.send("window:maximize"),
  windowClose: () => ipcRenderer.send("window:close"),
  onConnection: (cb: (status: string) => void) => {
    const listener = (_: Electron.IpcRendererEvent, status: string) => cb(status);
    ipcRenderer.on("rpc:connection", listener);
    return () => ipcRenderer.removeListener("rpc:connection", listener);
  },
});