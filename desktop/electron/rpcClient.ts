import net from "node:net";
import { EventEmitter } from "node:events";
import { spawn, type ChildProcess } from "node:child_process";
import path from "node:path";
import fs from "node:fs";

export type RpcRequest = {
  id: number | string;
  method: string;
  params?: Record<string, unknown>;
};

export type RpcResponse = {
  id?: number | string;
  result?: unknown;
  error?: string;
};

export type RpcPush = {
  method: string;
  params?: unknown;
};

const DEFAULT_HOST = "127.0.0.1";
const DEFAULT_PORT = 17888;

export class CatnipVanRpcClient extends EventEmitter {
  private socket: net.Socket | null = null;
  private buffer = "";
  private nextId = 1;
  private pending = new Map<
    number | string,
    {
      resolve: (v: unknown) => void;
      reject: (e: Error) => void;
    }
  >();
  private catnipvand: ChildProcess | null = null;
  private connecting: Promise<void> | null = null;

  get connected(): boolean {
    return this.socket !== null && !this.socket.destroyed;
  }

  async connect(spawnDaemon = true): Promise<void> {
    if (this.connected) return;
    if (this.connecting) return this.connecting;

    this.connecting = this.doConnect(spawnDaemon).finally(() => {
      this.connecting = null;
    });
    return this.connecting;
  }

  private async doConnect(spawnDaemon: boolean): Promise<void> {
    try {
      await this.tryTcp();
      return;
    } catch {
      /* not running */
    }

    if (spawnDaemon) {
      const child = this.spawnCatnipVand();
      if (child) {
        await this.waitForPort(8000);
        await this.tryTcp();
        return;
      }
    }

    throw new Error("Cannot connect to catnipvand on 127.0.0.1:17888");
  }

  private tryTcp(): Promise<void> {
    return new Promise((resolve, reject) => {
      const sock = net.createConnection({ host: DEFAULT_HOST, port: DEFAULT_PORT }, () => {
        this.socket = sock;
        sock.setEncoding("utf8");
        sock.on("data", (chunk: Buffer | string) =>
          this.onData(typeof chunk === "string" ? chunk : chunk.toString("utf8"))
        );
        sock.on("close", () => this.onDisconnect());
        sock.on("error", (err) => this.emit("error", err));
        this.emit("connection", "connected");
        resolve();
      });
      sock.once("error", reject);
    });
  }

  private onData(chunk: string) {
    this.buffer += chunk;
    let idx: number;
    while ((idx = this.buffer.indexOf("\n")) >= 0) {
      const line = this.buffer.slice(0, idx).trim();
      this.buffer = this.buffer.slice(idx + 1);
      if (!line) continue;
      try {
        const msg = JSON.parse(line) as RpcResponse & RpcPush;
        if (msg.id !== undefined && (msg.result !== undefined || msg.error !== undefined)) {
          const p = this.pending.get(msg.id);
          if (p) {
            this.pending.delete(msg.id);
            if (msg.error) p.reject(new Error(msg.error));
            else p.resolve(msg.result);
          }
        } else if (msg.method) {
          this.emit("push", msg as RpcPush);
          this.emit(msg.method, msg.params);
        }
      } catch (e) {
        this.emit("parse-error", e);
      }
    }
  }

  private onDisconnect() {
    this.socket = null;
    for (const [, p] of this.pending) {
      p.reject(new Error("RPC connection closed"));
    }
    this.pending.clear();
    this.emit("connection", "disconnected");
  }

  call<T = unknown>(method: string, params?: Record<string, unknown>): Promise<T> {
    if (!this.socket) {
      return Promise.reject(new Error("Not connected"));
    }
    const id = this.nextId++;
    const req: RpcRequest = { id, method, params };
    const payload = JSON.stringify(req) + "\n";
    return new Promise<T>((resolve, reject) => {
      this.pending.set(id, {
        resolve: (v) => resolve(v as T),
        reject,
      });
      this.socket!.write(payload, (err) => {
        if (err) {
          this.pending.delete(id);
          reject(err);
        }
      });
    });
  }

  disconnect() {
    if (this.socket) {
      this.socket.destroy();
      this.socket = null;
    }
    if (this.catnipvand) {
      this.catnipvand.kill();
      this.catnipvand = null;
    }
  }

  private spawnCatnipVand(): ChildProcess | null {
    const envBin = process.env.CATNIPVAND_PATH;
    const candidates = [
      envBin,
      path.resolve(process.cwd(), "../catnipvand"),
      path.resolve(process.cwd(), "../../catnipvand"),
    ].filter(Boolean) as string[];

    for (const bin of candidates) {
      if (fs.existsSync(bin)) {
        const cfg =
          process.env.CATNIPVAN_CONFIG ||
          path.resolve(process.cwd(), "../configs/config.example.json");
        this.catnipvand = spawn(bin, [`-config=${cfg}`], {
          cwd: path.dirname(bin),
          stdio: "pipe",
        });
        this.catnipvand.on("exit", () => {
          this.catnipvand = null;
        });
        return this.catnipvand;
      }
    }

    const goMod = path.resolve(process.cwd(), "../cmd/catnipvand");
    if (fs.existsSync(path.join(goMod, "main.go"))) {
      this.catnipvand = spawn(
        "go",
        [
          "run",
          "./cmd/catnipvand",
          `-config=${path.resolve(process.cwd(), "../configs/config.example.json")}`,
        ],
        { cwd: path.resolve(process.cwd(), ".."), stdio: "pipe" }
      );
      return this.catnipvand;
    }
    return null;
  }

  private waitForPort(ms: number): Promise<void> {
    const start = Date.now();
    return new Promise((resolve, reject) => {
      const tick = () => {
        this.tryTcp()
          .then(resolve)
          .catch(() => {
            if (Date.now() - start > ms) {
              reject(new Error("catnipvand did not start in time"));
            } else {
              setTimeout(tick, 250);
            }
          });
      };
      tick();
    });
  }
}