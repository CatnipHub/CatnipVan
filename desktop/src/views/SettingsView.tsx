import { useCallback, useEffect, useState } from "react";
import { rpc } from "@/hooks/useRpc";
import type { CatnipVanConfig } from "@/types/catnipvan";

export function SettingsView() {
  const [cfg, setCfg] = useState<CatnipVanConfig | null>(null);
  const [raw, setRaw] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setError(null);
    try {
      const c = await rpc<CatnipVanConfig>("config.get");
      setCfg(c);
      setRaw(JSON.stringify(c, null, 2));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const save = async () => {
    setSaving(true);
    setError(null);
    try {
      const parsed = JSON.parse(raw) as CatnipVanConfig;
      await rpc("config.save", { config: parsed });
      setCfg(parsed);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  };

  const patchRpcListen = (listen: string) => {
    const next = { ...(cfg ?? {}), rpc: { ...(cfg?.rpc ?? {}), listen } };
    setCfg(next);
    setRaw(JSON.stringify(next, null, 2));
  };

  return (
    <div className="editor-pane" style={{ width: "100%" }}>
      <div className="panel-title">配置 · config.get / config.save</div>
      <div className="detail-scroll">
        {error ? <p className="error-text">{error}</p> : null}
        <div style={{ marginBottom: 12, display: "flex", flexWrap: "wrap", gap: 8, alignItems: "center" }}>
          <label className="muted">rpc.listen</label>
          <input
            type="text"
            style={{ minWidth: 280, padding: "4px 8px" }}
            value={cfg?.rpc?.listen ?? "tcp://127.0.0.1:17888"}
            onChange={(e) => patchRpcListen(e.target.value)}
          />
          <button type="button" className="btn-ghost" onClick={load}>
            重新加载
          </button>
          <button type="button" className="btn-primary" onClick={save} disabled={saving}>
            保存全部
          </button>
        </div>
        <textarea value={raw} onChange={(e) => setRaw(e.target.value)} spellCheck={false} rows={28} className="mono" />
      </div>
    </div>
  );
}