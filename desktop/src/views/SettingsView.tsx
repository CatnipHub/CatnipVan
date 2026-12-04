import { useCallback, useEffect, useState } from "react";
import { AiConfig } from "@/components/AiConfig";
import { Icon } from "@/components/Icon";
import { Card, Field, Modal, Notice, PageHead, Switch, Tabs, fmtDuration } from "@/components/ui";
import { useApp } from "@/context/AppContext";
import { errText, rpc } from "@/hooks/useRpc";
import type { CatnipVanConfig, UpdateInfo } from "@/types/catnipvan";

type Tab = "daemon" | "app" | "ai" | "config" | "about";

export function SettingsView() {
  const [tab, setTab] = useState<Tab>("daemon");
  return (
    <div className="page">
      <PageHead title="设置" />
      <Tabs
        tabs={[
          { id: "daemon", label: "守护进程" },
          { id: "app", label: "应用" },
          { id: "ai", label: "AI" },
          { id: "config", label: "配置文件" },
          { id: "about", label: "关于" },
        ]}
        value={tab}
        onChange={setTab}
      />
      <div className="page-body">
        {tab === "daemon" ? <Daemon /> : tab === "app" ? <AppSettings /> : tab === "ai" ? <Card title="AI 配置（用于词库工坊）"><AiConfig /></Card> : tab === "config" ? <RawConfig /> : <About />}
      </div>
    </div>
  );
}

function Daemon() {
  const { daemon, connection, toast } = useApp();
  const [now, setNow] = useState(Date.now());
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);

  const act = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    try {
      await fn();
    } catch (e) {
      toast("error", errText(e));
    } finally {
      setBusy(false);
    }
  };

  if (!daemon) return <div className="muted">读取中…</div>;
  const up = daemon.running && daemon.startedAt ? (now - daemon.startedAt) / 1000 : 0;
  const app = window.catnipvan.app;

  return (
    <div className="grid">
      {!daemon.managed ? (
        <Notice kind="warn">
          没有找到 catnipvand 可执行文件，无法由本应用管理。请在「应用」页指定路径，或自行启动守护进程
          {connection === "connected" ? "（当前已连接到一个外部守护进程）" : ""}。
        </Notice>
      ) : null}
      {daemon.lastExit && !daemon.running ? <Notice kind="info">{daemon.lastExit}</Notice> : null}
      <Card
        title="状态"
        actions={
          <>
            <button type="button" className="btn-primary" disabled={busy || !daemon.managed || daemon.running} onClick={() => void act(app.daemonStart)}>
              <Icon name="play_arrow" size={14} /> 启动
            </button>
            <button type="button" className="btn-ghost" disabled={busy || !daemon.running} onClick={() => void act(app.daemonStop)}>
              <Icon name="stop" size={14} /> 停止
            </button>
            <button type="button" className="btn-ghost" disabled={busy || !daemon.managed} onClick={() => void act(app.daemonRestart)}>
              <Icon name="restart" size={14} /> 重启
            </button>
          </>
        }
      >
        <table className="t">
          <tbody>
            <tr><td className="muted" style={{ width: 120 }}>进程</td><td><span className={`pill ${daemon.running ? "ok" : ""}`}>{daemon.running ? "运行中（本应用启动）" : "未运行"}</span></td></tr>
            <tr><td className="muted">RPC 连接</td><td><span className={`pill ${connection === "connected" ? "ok" : "warn"}`}>{connection === "connected" ? "已连接" : "未连接"}</span></td></tr>
            <tr><td className="muted">PID</td><td>{daemon.pid ?? "-"}</td></tr>
            <tr><td className="muted">运行时长</td><td>{daemon.running ? fmtDuration(up) : "-"}</td></tr>
            <tr><td className="muted">可执行文件</td><td>{daemon.binary || "未找到"}</td></tr>
            <tr>
              <td className="muted">配置文件</td>
              <td>
                {daemon.config}{" "}
                <button type="button" className="icon-btn" title="打开所在目录" onClick={() => void app.openPath(daemon.workDir)}>
                  <Icon name="folder" size={14} />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </Card>
      <Card title="守护进程输出（最近 300 行）">
        <pre className="code" style={{ maxHeight: 320 }}>{daemon.tail.length ? daemon.tail.join("\n") : "（暂无输出；仅记录由本应用启动的进程）"}</pre>
      </Card>
    </div>
  );
}

function Row({ title, help, children }: { title: string; help?: string; children: React.ReactNode }) {
  return (
    <tr>
      <td>
        <b>{title}</b>
        {help ? <div className="muted">{help}</div> : null}
      </td>
      <td style={{ width: 360 }}>{children}</td>
    </tr>
  );
}

function AppSettings() {
  const { settings, setSettings, toast } = useApp();
  const [dPath, setDPath] = useState("");
  const [cPath, setCPath] = useState("");

  useEffect(() => {
    if (settings) {
      setDPath(settings.daemonPath);
      setCPath(settings.configPath);
    }
  }, [settings]);

  if (!settings) return null;
  const set = (patch: Parameters<typeof setSettings>[0]) => setSettings(patch).catch((e) => toast("error", errText(e)));
  const pick = async (title: string, apply: (p: string) => void) => {
    const p = await window.catnipvan.app.pickFile(title);
    if (p) apply(p);
  };

  return (
    <div className="grid">
      <Card title="外观与行为">
        <table className="t">
          <tbody>
            <Row title="主题">
              <select value={settings.theme} onChange={(e) => void set({ theme: e.target.value as "dark" | "light" })}>
                <option value="dark">深色</option>
                <option value="light">浅色</option>
              </select>
            </Row>
            <Row title="启动应用时自动启动守护进程"><Switch checked={settings.autoStartDaemon} onChange={(v) => void set({ autoStartDaemon: v })} /></Row>
            <Row title="开机自启" help="登录系统时自动启动本应用（最小化到托盘）"><Switch checked={settings.openAtLogin} onChange={(v) => void set({ openAtLogin: v })} /></Row>
            <Row title="关闭窗口时最小化到托盘" help="关闭后守护进程继续运行；从托盘菜单退出"><Switch checked={settings.closeToTray} onChange={(v) => void set({ closeToTray: v })} /></Row>
            <Row title="启动时检查更新"><Switch checked={settings.checkUpdates} onChange={(v) => void set({ checkUpdates: v })} /></Row>
          </tbody>
        </table>
      </Card>
      <Card title="框架路径">
        <div className="grid">
          <Field label="catnipvand 可执行文件" help="留空则自动查找（安装目录 / 仓库 bin/）。修改后需重启守护进程">
            <div className="row" style={{ flexWrap: "nowrap" }}>
              <input className="grow" type="text" value={dPath} onChange={(e) => setDPath(e.target.value)} />
              <button type="button" className="btn-ghost" onClick={() => void pick("选择 catnipvand", setDPath)}>浏览</button>
              <button type="button" className="btn-primary" onClick={() => void set({ daemonPath: dPath.trim() })}>应用</button>
            </div>
          </Field>
          <Field label="配置文件 config.json" help="留空使用默认位置（应用数据目录）。守护进程的相对路径以配置文件所在目录为基准">
            <div className="row" style={{ flexWrap: "nowrap" }}>
              <input className="grow" type="text" value={cPath} onChange={(e) => setCPath(e.target.value)} />
              <button type="button" className="btn-ghost" onClick={() => void pick("选择 config.json", setCPath)}>浏览</button>
              <button type="button" className="btn-primary" onClick={() => void set({ configPath: cPath.trim() })}>应用</button>
            </div>
          </Field>
        </div>
      </Card>
    </div>
  );
}

function RawConfig() {
  const { toast, refresh } = useApp();
  const [text, setText] = useState("");
  const [orig, setOrig] = useState("");
  const [err, setErr] = useState("");

  const load = useCallback(async () => {
    try {
      const c = await rpc<CatnipVanConfig>("config.get");
      const t = JSON.stringify(c, null, 2);
      setText(t);
      setOrig(t);
      setErr("");
    } catch (e) {
      setErr(errText(e));
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const save = async () => {
    let cfg: unknown;
    try {
      cfg = JSON.parse(text);
    } catch (e) {
      setErr(`JSON 解析失败：${errText(e)}`);
      return;
    }
    try {
      await rpc("config.save", { config: cfg });
      toast("ok", "配置已保存；部分项（监听地址、原生宿主路径）需重启守护进程生效");
      await load();
      await refresh();
    } catch (e) {
      setErr(errText(e));
    }
  };

  return (
    <div className="grid">
      <Notice kind="info">
        机器人请在「机器人」页管理（这里保存时会保留现有机器人）。AI 密钥显示为 ******** 并在保存时保持不变。
      </Notice>
      {err ? <Notice kind="error">{err}</Notice> : null}
      <textarea className="editor" style={{ minHeight: 420 }} value={text} onChange={(e) => setText(e.target.value)} spellCheck={false} />
      <div className="row end">
        <button type="button" className="btn-ghost" onClick={() => void load()}>重新载入</button>
        <button type="button" className="btn-primary" disabled={text === orig} onClick={() => void save()}>
          <Icon name="save" size={14} /> 保存
        </button>
      </div>
    </div>
  );
}

function About() {
  const [version, setVersion] = useState("");
  const [upd, setUpd] = useState<UpdateInfo | null>(null);
  const [busy, setBusy] = useState(false);
  const [license, setLicense] = useState<string | null>(null);
  const app = window.catnipvan.app;

  useEffect(() => {
    app.version().then(setVersion).catch(() => undefined);
  }, [app]);

  const check = async () => {
    setBusy(true);
    try {
      setUpd(await app.checkUpdate());
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="grid">
      <Card title="CatnipVan">
        <table className="t">
          <tbody>
            <tr><td className="muted" style={{ width: 120 }}>版本</td><td>{version}</td></tr>
            <tr><td className="muted">许可证</td><td>GNU AGPL-3.0 <button type="button" className="btn-ghost" onClick={() => void app.license().then(setLicense)}>查看全文</button></td></tr>
            <tr>
              <td className="muted">项目</td>
              <td>
                <button type="button" className="btn-ghost" onClick={() => void app.openExternal("https://github.com/CatnipHub/CatnipVan")}>CatnipHub/CatnipVan</button>{" "}
                <button type="button" className="btn-ghost" onClick={() => void app.openExternal("https://github.com/Van-Zone/VanBot")}>主项目 Van-Zone/VanBot</button>
              </td>
            </tr>
          </tbody>
        </table>
        <p className="muted" style={{ marginTop: 10 }}>
          本项目是 Van-Zone/VanBot 的分支，特别感谢 VanBot 的全部开发者。
        </p>
      </Card>
      <Card
        title="检查更新"
        actions={<button type="button" className="btn-primary" disabled={busy} onClick={() => void check()}>{busy ? "检查中…" : "检查更新"}</button>}
      >
        {!upd ? (
          <span className="muted">点击右上角检查 GitHub 上是否有新版本。</span>
        ) : !upd.ok ? (
          <Notice kind="error">检查失败：{upd.error}</Notice>
        ) : upd.newer ? (
          <>
            <Notice kind="ok">发现新版本 {upd.latest}（当前 {upd.current}）</Notice>
            {upd.notes ? <pre className="code" style={{ maxHeight: 200 }}>{upd.notes}</pre> : null}
            <div className="row end" style={{ marginTop: 8 }}>
              <button type="button" className="btn-primary" onClick={() => void app.openExternal(upd.url!)}>
                <Icon name="external" size={14} /> 打开下载页
              </button>
            </div>
          </>
        ) : (
          <Notice kind="ok">已是最新版本（{upd.current}）{upd.notes ? ` · ${upd.notes}` : ""}</Notice>
        )}
      </Card>
      {license !== null ? (
        <Modal title="GNU AGPL-3.0" onClose={() => setLicense(null)} width={760}>
          <pre className="code" style={{ maxHeight: 480 }}>{license}</pre>
        </Modal>
      ) : null}
    </div>
  );
}
