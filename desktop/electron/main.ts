import {
  app,
  BrowserWindow,
  clipboard,
  dialog,
  ipcMain,
  Menu,
  nativeImage,
  nativeTheme,
  shell,
  Tray,
  type IpcMainInvokeEvent,
} from "electron";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { DaemonManager } from "./daemon";
import { CatnipVanRpcClient } from "./rpcClient";
import { getSettings, patchSettings, type DesktopSettings } from "./settings";
import { checkUpdate } from "./updates";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

let mainWindow: BrowserWindow | null = null;
let tray: Tray | null = null;
let quitting = false;
let connectionStatus: "connected" | "disconnected" | "connecting" = "disconnected";

const rpc = new CatnipVanRpcClient();
const daemon = new DaemonManager();

// ---- helpers --------------------------------------------------------------------

function iconPath() {
  const candidates = [
    path.join(process.resourcesPath ?? "", "icon.png"),
    path.join(app.getAppPath(), "assets", "icon.png"),
  ];
  return candidates.find((p) => fs.existsSync(p)) ?? candidates[1];
}

function broadcast(channel: string, payload: unknown) {
  if (mainWindow && !mainWindow.isDestroyed()) mainWindow.webContents.send(channel, payload);
}

function trusted(e: IpcMainInvokeEvent) {
  return mainWindow !== null && e.sender === mainWindow.webContents;
}

function handle<T>(channel: string, fn: (...args: any[]) => T | Promise<T>) {
  ipcMain.handle(channel, (e, ...args) => {
    if (!trusted(e)) throw new Error("untrusted sender");
    return fn(...args);
  });
}

function showWindow() {
  if (!mainWindow) return createWindow();
  if (mainWindow.isMinimized()) mainWindow.restore();
  mainWindow.show();
  mainWindow.focus();
}

function applyTheme(s: DesktopSettings) {
  nativeTheme.themeSource = s.theme;
  mainWindow?.setBackgroundColor(s.theme === "dark" ? "#1e1e1e" : "#f3f3f3");
}

// Launch-at-login. Electron supports Windows/macOS natively; on Linux we manage the
// XDG autostart entry ourselves.
function applyAutostart(on: boolean) {
  if (process.platform === "linux") {
    const dir = path.join(os.homedir(), ".config", "autostart");
    const file = path.join(dir, "catnipvan.desktop");
    try {
      if (on) {
        fs.mkdirSync(dir, { recursive: true });
        const exec = process.env.APPIMAGE || process.execPath;
        fs.writeFileSync(
          file,
          `[Desktop Entry]\nType=Application\nName=CatnipVan\nExec="${exec}" --hidden\nIcon=catnipvan\nX-GNOME-Autostart-enabled=true\n`,
        );
      } else {
        fs.rmSync(file, { force: true });
      }
    } catch {
      /* best effort */
    }
    return;
  }
  app.setLoginItemSettings({ openAtLogin: on, args: on ? ["--hidden"] : [] });
}

function buildTray() {
  if (tray) return;
  const img = nativeImage.createFromPath(iconPath());
  tray = new Tray(img.isEmpty() ? img : img.resize({ width: 18, height: 18 }));
  tray.setToolTip("CatnipVan");
  const refresh = () => {
    const st = daemon.state();
    tray?.setContextMenu(
      Menu.buildFromTemplate([
        { label: "显示主窗口", click: showWindow },
        { type: "separator" },
        { label: st.running ? `守护进程运行中（PID ${st.pid}）` : "守护进程未运行", enabled: false },
        { label: "启动守护进程", enabled: !st.running && st.managed, click: () => void daemon.start() },
        { label: "停止守护进程", enabled: st.running, click: () => void daemon.stop() },
        { label: "重启守护进程", enabled: st.managed, click: () => void daemon.restart() },
        { type: "separator" },
        {
          label: "退出",
          click: () => {
            quitting = true;
            app.quit();
          },
        },
      ]),
    );
  };
  refresh();
  daemon.on("state", refresh);
  tray.on("click", showWindow);
}

// ---- window ------------------------------------------------------------------------

function createWindow(hidden = false) {
  const s = getSettings();
  mainWindow = new BrowserWindow({
    width: 1280,
    height: 800,
    minWidth: 960,
    minHeight: 580,
    frame: false,
    show: !hidden,
    backgroundColor: s.theme === "dark" ? "#1e1e1e" : "#f3f3f3",
    title: "CatnipVan",
    icon: iconPath(),
    webPreferences: {
      preload: path.join(__dirname, "preload.mjs"),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
    },
  });

  if (process.env.VITE_DEV_SERVER_URL) {
    mainWindow.loadURL(process.env.VITE_DEV_SERVER_URL);
  } else {
    mainWindow.loadFile(path.join(__dirname, "../dist/index.html"));
  }

  mainWindow.on("close", (e) => {
    if (!quitting && getSettings().closeToTray && tray) {
      e.preventDefault();
      mainWindow?.hide();
    }
  });
  mainWindow.on("closed", () => {
    mainWindow = null;
  });

  // External links open in the system browser; the app never navigates away itself.
  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    if (/^https?:\/\//i.test(url)) void shell.openExternal(url);
    return { action: "deny" };
  });
  mainWindow.webContents.on("will-navigate", (e, url) => {
    if (!url.startsWith("file://") && !url.startsWith(process.env.VITE_DEV_SERVER_URL ?? "\0")) e.preventDefault();
  });
}

// ---- rpc connection ----------------------------------------------------------------

function setConnection(next: typeof connectionStatus) {
  if (next === connectionStatus) return;
  connectionStatus = next;
  broadcast("rpc:connection", next);
}

function wireRpc() {
  rpc.on("error", () => undefined);
  rpc.on("connection", (st: string) => setConnection(st === "connected" ? "connected" : "disconnected"));
  rpc.on("push", (p: { method: string; params?: unknown }) => broadcast("rpc:push", p));

  const tick = async () => {
    if (rpc.connected) return;
    try {
      await rpc.connect();
    } catch {
      setConnection("disconnected");
    }
  };
  void tick();
  setInterval(() => void tick(), 2000);
}

// ---- ipc ---------------------------------------------------------------------------

function licenseText(): string {
  const cands = [
    path.join(process.resourcesPath ?? "", "LICENSE"),
    path.join(app.getAppPath(), "..", "LICENSE"),
    path.join(app.getAppPath(), "LICENSE"),
  ];
  for (const c of cands) {
    try {
      return fs.readFileSync(c, "utf8");
    } catch {
      /* next */
    }
  }
  return "未找到 LICENSE 文件。本项目以 GNU AGPL-3.0 发布，全文见 https://www.gnu.org/licenses/agpl-3.0.html";
}

function registerIpc() {
  handle("rpc:call", async (method: string, params?: Record<string, unknown>) => {
    if (typeof method !== "string" || method.length > 128) throw new Error("bad method");
    if (!rpc.connected) {
      try {
        await rpc.connect();
      } catch {
        throw new Error("未连接到 catnipvand（127.0.0.1:17888）");
      }
    }
    return rpc.call(method, params);
  });
  handle("rpc:status", () => connectionStatus);
  handle("rpc:reconnect", async () => {
    rpc.disconnect();
    setConnection("connecting");
    try {
      await rpc.connect();
    } catch {
      setConnection("disconnected");
    }
  });

  ipcMain.on("window:minimize", (e) => trusted(e as unknown as IpcMainInvokeEvent) && mainWindow?.minimize());
  ipcMain.on("window:maximize", (e) => {
    if (!trusted(e as unknown as IpcMainInvokeEvent)) return;
    if (mainWindow?.isMaximized()) mainWindow.unmaximize();
    else mainWindow?.maximize();
  });
  ipcMain.on("window:close", (e) => trusted(e as unknown as IpcMainInvokeEvent) && mainWindow?.close());
  ipcMain.on("app:quit", (e) => {
    if (!trusted(e as unknown as IpcMainInvokeEvent)) return;
    quitting = true;
    app.quit();
  });

  handle("app:version", () => app.getVersion());
  handle("app:getSettings", () => getSettings());
  handle("app:setSettings", (patch: Partial<DesktopSettings>) => {
    const before = getSettings();
    const next = patchSettings(patch ?? {});
    if (next.theme !== before.theme) applyTheme(next);
    if (next.openAtLogin !== before.openAtLogin) applyAutostart(next.openAtLogin);
    return next;
  });
  handle("app:daemon", () => daemon.state());
  handle("app:daemonStart", () => daemon.start());
  handle("app:daemonStop", () => daemon.stop());
  handle("app:daemonRestart", () => daemon.restart());
  handle("app:checkUpdate", () => checkUpdate());
  handle("app:license", () => licenseText());
  handle("app:openExternal", async (url: string) => {
    if (typeof url !== "string" || !/^https?:\/\//i.test(url)) throw new Error("only http(s) links can be opened");
    await shell.openExternal(url);
  });
  handle("app:openPath", (p: string) => {
    if (typeof p !== "string" || !path.isAbsolute(p)) throw new Error("absolute path required");
    return shell.openPath(p);
  });
  handle("app:copy", (text: string) => clipboard.writeText(String(text)));
  handle("app:saveText", async (name: string, content: string) => {
    const r = await dialog.showSaveDialog(mainWindow!, {
      defaultPath: path.join(app.getPath("documents"), path.basename(String(name))),
    });
    if (r.canceled || !r.filePath) return null;
    fs.writeFileSync(r.filePath, String(content), "utf8");
    return r.filePath;
  });
  handle("app:pickFile", async (title: string) => {
    const r = await dialog.showOpenDialog(mainWindow!, { title: String(title), properties: ["openFile"] });
    return r.canceled ? null : (r.filePaths[0] ?? null);
  });

  daemon.on("state", (s) => broadcast("app:daemon", s));
}

// ---- lifecycle ---------------------------------------------------------------------

if (!app.requestSingleInstanceLock()) {
  app.quit();
} else {
  app.on("second-instance", showWindow);

  app.whenReady().then(async () => {
    const s = getSettings();
    applyTheme(s);
    registerIpc();
    wireRpc();
    buildTray();
    createWindow(process.argv.includes("--hidden") && s.closeToTray);
    if (s.autoStartDaemon && s.agreementVersion === s.requiredAgreement) void daemon.start();
  });

  app.on("before-quit", () => {
    quitting = true;
    rpc.disconnect();
    void daemon.stop();
  });

  app.on("window-all-closed", () => {
    // Closing the window only hides it while the tray is active.
    if (!tray && process.platform !== "darwin") app.quit();
  });

  app.on("activate", showWindow);
}
