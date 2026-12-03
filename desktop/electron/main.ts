import {
  app,
  BrowserWindow,
  ipcMain,
  shell,
} from "electron";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { CatnipVanRpcClient } from "./rpcClient";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

let mainWindow: BrowserWindow | null = null;
const rpc = new CatnipVanRpcClient();
let connectionStatus: "connected" | "disconnected" | "connecting" = "disconnected";

function broadcast(channel: string, payload: unknown) {
  if (mainWindow && !mainWindow.isDestroyed()) {
    mainWindow.webContents.send(channel, payload);
  }
}

function wireRpcEvents() {
  rpc.on("connection", (status: string) => {
    connectionStatus = status === "connected" ? "connected" : "disconnected";
    broadcast("rpc:connection", connectionStatus);
  });
  rpc.on("push", (push: { method: string; params?: unknown }) => {
    broadcast("rpc:push", push);
  });
}

async function ensureRpc() {
  connectionStatus = "connecting";
  broadcast("rpc:connection", connectionStatus);
  try {
    await rpc.connect(true);
    connectionStatus = "connected";
  } catch {
    connectionStatus = "disconnected";
  }
  broadcast("rpc:connection", connectionStatus);
}

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 1280,
    height: 800,
    minWidth: 900,
    minHeight: 560,
    frame: false,
    backgroundColor: "#1e1e1e",
    title: "CatnipVan",
    webPreferences: {
      preload: path.join(__dirname, "preload.mjs"),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
    },
  });

  if (process.env.VITE_DEV_SERVER_URL) {
    mainWindow.loadURL(process.env.VITE_DEV_SERVER_URL);
    mainWindow.webContents.openDevTools({ mode: "detach" });
  } else {
    mainWindow.loadFile(path.join(__dirname, "../dist/index.html"));
  }

  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    shell.openExternal(url);
    return { action: "deny" };
  });
}

app.whenReady().then(async () => {
  wireRpcEvents();
  createWindow();
  await ensureRpc();

  ipcMain.handle("rpc:call", async (_e, method: string, params?: Record<string, unknown>) => {
    if (!rpc.connected) {
      try {
        await rpc.connect(false);
      } catch {
        throw new Error("CatnipVan daemon not connected");
      }
    }
    return rpc.call(method, params);
  });

  ipcMain.handle("rpc:status", () => connectionStatus);
  ipcMain.handle("rpc:reconnect", async () => {
    rpc.disconnect();
    await ensureRpc();
  });

  ipcMain.on("window:minimize", () => mainWindow?.minimize());
  ipcMain.on("window:maximize", () => {
    if (mainWindow?.isMaximized()) mainWindow.unmaximize();
    else mainWindow?.maximize();
  });
  ipcMain.on("window:close", () => mainWindow?.close());
});

app.on("window-all-closed", () => {
  rpc.disconnect();
  if (process.platform !== "darwin") app.quit();
});

app.on("activate", () => {
  if (BrowserWindow.getAllWindows().length === 0) createWindow();
});