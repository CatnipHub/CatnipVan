import { useEffect, useState } from "react";
import { Icon } from "./Icon";
import { Field, Notice, Switch } from "./ui";
import { useApp } from "@/context/AppContext";
import { errText, rpc } from "@/hooks/useRpc";
import type { AiStatus } from "@/types/catnipvan";

export function AiConfig({ onChange }: { onChange?: (s: AiStatus) => void }) {
  const { toast } = useApp();
  const [st, setSt] = useState<AiStatus | null>(null);
  const [baseUrl, setBaseUrl] = useState("");
  const [model, setModel] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [attempts, setAttempts] = useState(2);
  const [timeoutMs, setTimeoutMs] = useState(60000);
  const [enable, setEnable] = useState(true);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const apply = (s: AiStatus) => {
    setSt(s);
    setBaseUrl(s.baseUrl);
    setModel(s.model);
    setAttempts(s.maxAttempts);
    setTimeoutMs(s.timeoutMs);
    setEnable(s.enabled);
    onChange?.(s);
  };

  useEffect(() => {
    rpc<AiStatus>("dev.ai.get").then(apply).catch((e) => setMsg({ ok: false, text: errText(e) }));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const save = async () => {
    setBusy(true);
    setMsg(null);
    try {
      const patch: Record<string, unknown> = { enable, baseUrl, model, maxAttempts: attempts, timeoutMs };
      if (apiKey.trim()) patch.apiKey = apiKey.trim();
      apply(await rpc<AiStatus>("dev.ai.config", patch));
      setApiKey("");
      toast("ok", "AI 配置已保存");
    } catch (e) {
      setMsg({ ok: false, text: errText(e) });
    } finally {
      setBusy(false);
    }
  };

  const test = async () => {
    setBusy(true);
    setMsg(null);
    try {
      const r = await rpc<{ ok: boolean; message: string; latencyMs: number }>("dev.ai.test");
      setMsg({ ok: r.ok, text: `${r.message}（${r.latencyMs} ms）` });
    } catch (e) {
      setMsg({ ok: false, text: errText(e) });
    } finally {
      setBusy(false);
    }
  };

  if (!st) return <div className="muted">加载中…</div>;
  return (
    <div className="grid">
      <div className="row">
        <Switch checked={enable} onChange={setEnable} label="启用 AI" />
        <span>启用 AI 生成</span>
        <span className={`pill ${st.configured ? "ok" : "warn"}`}>{st.configured ? "已配置" : st.reason || "未配置"}</span>
      </div>
      <div className="row">
        <span className="muted">预设</span>
        {st.presets.map((p) => (
          <button
            key={p.id}
            type="button"
            className="btn-ghost"
            title={p.note}
            onClick={() => {
              setBaseUrl(p.baseUrl);
              setModel(p.model);
            }}
          >
            {p.name}
          </button>
        ))}
      </div>
      <div className="form-grid">
        <Field label="接口地址（OpenAI 兼容）" required>
          <input type="text" value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder="https://api.deepseek.com/v1" />
        </Field>
        <Field label="模型" required>
          <input type="text" value={model} onChange={(e) => setModel(e.target.value)} placeholder="deepseek-chat" />
        </Field>
        <Field label="API Key" help={st.keySet ? "已保存，留空则保持不变；密钥不会回传到界面" : "仅保存在本机配置文件中"}>
          <input type="password" autoComplete="off" value={apiKey} onChange={(e) => setApiKey(e.target.value)} placeholder={st.keySet ? "********" : ""} />
        </Field>
        <Field label="校验失败后自动重试次数（0-5）">
          <input type="number" min={0} max={5} value={attempts} onChange={(e) => setAttempts(Number(e.target.value))} />
        </Field>
        <Field label="超时（毫秒）">
          <input type="number" min={3000} max={300000} step={1000} value={timeoutMs} onChange={(e) => setTimeoutMs(Number(e.target.value))} />
        </Field>
      </div>
      {msg ? <Notice kind={msg.ok ? "ok" : "error"}>{msg.text}</Notice> : null}
      <div className="row end">
        <button type="button" className="btn-ghost" disabled={busy} onClick={() => void test()}>
          <Icon name="check" size={14} /> 测试连接
        </button>
        <button type="button" className="btn-primary" disabled={busy} onClick={() => void save()}>
          <Icon name="save" size={14} /> 保存
        </button>
      </div>
    </div>
  );
}
