import { Icon } from "@/components/Icon";

export function HostPluginsView() {
  return (
    <div className="editor-pane" style={{ width: "100%" }}>
      <div className="panel-title">宿主原生插件 (Host Bridge)</div>
      <div className="detail-scroll">
        <p style={{ marginBottom: 12, maxWidth: 640 }}>
          <code className="mono">catnipvan-host</code> 通过 stdio JSON 加载{" "}
          <code className="mono">plugins/native</code> 下的插件 DLL。
        </p>
        <ul style={{ marginLeft: 18, color: "var(--muted)", lineHeight: 1.6, maxWidth: 640 }}>
          <li>
            <strong>Windows</strong>：MC（stdcall）与 XLZ（.NET CLR）均可
          </li>
          <li>
            <strong>Linux</strong>：仅 MC — 用{" "}
            <code className="mono">taviso/loadlibrary</code> 载入 Win32 PE（
            <code className="mono">make -C native/host -f Makefile.linux</code>，需 gcc-multilib）
          </li>
          <li>
            <strong>macOS</strong>：无原生宿主
          </li>
          <li>设置里打开 host.enable，binary 填 <code className="mono">catnipvan-host</code></li>
          <li>manifest 见 <code className="mono">plugins/native/manifest.example.json</code></li>
        </ul>
        <p style={{ marginTop: 16, display: "flex", alignItems: "center", gap: 8 }}>
          <Icon name="extension" size={18} />
          <span className="muted">插件 DLL / SDK 需自行准备，发行包不附带。</span>
        </p>
      </div>
    </div>
  );
}
