import { app } from "electron";
import { EventEmitter } from "node:events";
import { spawn, type ChildProcess } from "node:child_process";
import fs from "node:fs";
import net from "node:net";
import path from "node:path";
import { getSettings } from "./settings";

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

const EXE = process.platform === "win32" ? "catnipvand.exe" : "catnipvand";
const TAIL_MAX = 300;

function repoRoot() {
  // desktop/ lives one level below the repository root in this monorepo.
  return path.resolve(app.getAppPath(), "..");
}

export function resolveBinary(): string {
  const s = getSettings().daemonPath.trim();
  const cands = [
    s,
    process.env.CATNIPVAND_PATH ?? "",
    path.join(process.resourcesPath ?? "", "bin", EXE),
    path.join(repoRoot(), "bin", EXE),
    path.join(repoRoot(), EXE),
  ].filter(Boolean);
  for (const c of cands) {
    try {
      if (fs.statSync(c).isFile()) return c;
    } catch {
      /* try next */
    }
  }
  return "";
}

export function resolveConfig(): string {
  const s = getSettings().configPath.trim();
  if (s) return s;
  return app.isPackaged
    ? path.join(app.getPath("userData"), "daemon", "config.json")
    : path.join(repoRoot(), "config.json");
}

function portOpen(port: number): Promise<boolean> {
  return new Promise((resolve) => {
    const sock = net.createConnection({ host: "127.0.0.1", port }, () => {
      sock.destroy();
      resolve(true);
    });
    sock.once("error", () => resolve(false));
    sock.setTimeout(800, () => {
      sock.destroy();
      resolve(false);
    });
  });
}

export class DaemonManager extends EventEmitter {
  private child: ChildProcess | null = null;
  private startedAt: number | null = null;
  private lastExit = "";
  private tail: string[] = [];
  private stopping = false;

  state(): DaemonState {
    const binary = resolveBinary();
    const config = resolveConfig();
    return {
      managed: binary !== "",
      running: this.child !== null,
      pid: this.child?.pid ?? null,
      startedAt: this.startedAt,
      binary,
      config,
      workDir: path.dirname(config),
      lastExit: this.lastExit,
      tail: this.tail,
    };
  }

  private push(chunk: Buffer | string) {
    const lines = chunk.toString("utf8").split(/\r?\n/).filter(Boolean);
    this.tail.push(...lines);
    if (this.tail.length > TAIL_MAX) this.tail.splice(0, this.tail.length - TAIL_MAX);
    this.emit("state", this.state());
  }

  async start(): Promise<DaemonState> {
    if (this.child) return this.state();
    const binary = resolveBinary();
    if (!binary) {
      this.lastExit = "未找到 catnipvand 可执行文件，请在设置中指定路径";
      this.emit("state", this.state());
      return this.state();
    }
    if (await portOpen(17888)) {
      this.lastExit = "127.0.0.1:17888 已有守护进程在运行（不是由本应用启动）";
      this.emit("state", this.state());
      return this.state();
    }
    const config = resolveConfig();
    const workDir = path.dirname(config);
    fs.mkdirSync(workDir, { recursive: true });
    this.stopping = false;
    this.lastExit = "";
    const child = spawn(binary, [`-config=${config}`], {
      cwd: workDir,
      stdio: ["ignore", "pipe", "pipe"],
      windowsHide: true,
    });
    this.child = child;
    this.startedAt = Date.now();
    child.stdout?.on("data", (d) => this.push(d));
    child.stderr?.on("data", (d) => this.push(d));
    child.once("error", (e) => {
      this.lastExit = `启动失败：${e.message}`;
      this.child = null;
      this.startedAt = null;
      this.emit("state", this.state());
    });
    child.once("exit", (code, signal) => {
      if (this.child === child) {
        this.child = null;
        this.startedAt = null;
      }
      this.lastExit = this.stopping ? "已停止" : `进程退出（code=${code ?? "-"}, signal=${signal ?? "-"}）`;
      this.emit("state", this.state());
    });
    this.emit("state", this.state());
    return this.state();
  }

  async stop(): Promise<DaemonState> {
    const child = this.child;
    if (!child) return this.state();
    this.stopping = true;
    await new Promise<void>((resolve) => {
      const timer = setTimeout(() => {
        child.kill("SIGKILL");
      }, 5000);
      child.once("exit", () => {
        clearTimeout(timer);
        resolve();
      });
      child.kill("SIGTERM");
    });
    return this.state();
  }

  async restart(): Promise<DaemonState> {
    await this.stop();
    return this.start();
  }
}
