import { useEffect, useState } from "react";
import { TitleBar } from "@/components/TitleBar";
import { useApp } from "@/context/AppContext";

export function Agreement() {
  const { settings, setSettings } = useApp();
  const [license, setLicense] = useState("");
  const [checked, setChecked] = useState(false);

  useEffect(() => {
    window.catnipvan.app.license().then(setLicense).catch(() => setLicense(""));
  }, []);

  return (
    <div className="app-shell">
      <TitleBar />
      <div className="page" style={{ maxWidth: 820, margin: "0 auto", width: "100%" }}>
        <div className="page-head">
          <div>
            <h1>使用前请阅读</h1>
            <p className="muted">CatnipVan · 首次启动</p>
          </div>
        </div>
        <div className="page-body">
          <div className="notice warn" style={{ display: "block" }}>
            <p>
              CatnipVan 是 <b>Van-Zone/VanBot</b> 的分支（主项目：github.com/Van-Zone/VanBot），按 <b>GNU AGPL-3.0</b>
              发布。你可以自由使用、修改和再分发，但修改后的版本（包括通过网络提供服务）必须以相同许可证公开对应源码。
            </p>
            <p style={{ marginTop: 8 }}>
              本软件按「现状」提供，不附带任何担保。机器人接入的第三方平台（QQ、微信、快手直播、Minecraft 等）各有其服务条款，
              请自行确认你的使用方式合规；因使用本软件产生的账号风险与后果由使用者自行承担。
            </p>
            <p style={{ marginTop: 8 }}>
              社区市场安装的词库与原生插件由第三方编写。原生插件（DLL）以本机进程权限运行，无法静态审查，请只安装你信任的来源。
            </p>
          </div>
          <pre className="code" style={{ maxHeight: 320, marginTop: 12 }}>{license || "正在读取许可证…"}</pre>
        </div>
        <div className="modal-foot" style={{ justifyContent: "space-between" }}>
          <label className="row">
            <input type="checkbox" checked={checked} onChange={(e) => setChecked(e.target.checked)} />
            我已阅读并同意以上内容与 AGPL-3.0 许可证
          </label>
          <div className="row">
            <button type="button" className="btn-ghost" onClick={() => window.catnipvan.app.quit()}>不同意并退出</button>
            <button
              type="button"
              className="btn-primary"
              disabled={!checked}
              onClick={() => void setSettings({ agreementVersion: settings?.requiredAgreement })}
            >
              同意并继续
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
