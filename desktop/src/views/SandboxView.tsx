import { useCallback, useEffect, useState } from "react";
import { Icon } from "@/components/Icon";
import { Empty, Notice, PageHead } from "@/components/ui";
import { useApp } from "@/context/AppContext";
import { errText, rpc } from "@/hooks/useRpc";

type Box = { botId: string; enabled: boolean; connected: boolean; port?: number; url?: string };

export function SandboxView() {
  const { toast, refresh } = useApp();
  const [boxes, setBoxes] = useState<Box[] | null>(null);
  const [sel, setSel] = useState("");
  const [nonce, setNonce] = useState(0);

  const load = useCallback(async () => {
    try {
      const l = (await rpc<Box[]>("dev.sandbox")) ?? [];
      setBoxes(l);
      setSel((cur) => (cur && l.some((b) => b.botId === cur) ? cur : l.find((b) => b.url)?.botId ?? l[0]?.botId ?? ""));
    } catch (e) {
      toast("error", errText(e));
    }
  }, [toast]);

  useEffect(() => {
    void load();
  }, [load]);

  const create = async () => {
    try {
      const cfg = await rpc<Record<string, unknown>>("adapters.template", { type: "sandbox", botId: "Sandbox" });
      await rpc("bots.add", { cfg });
      await refresh();
      toast("ok", "已创建沙盒机器人");
      setTimeout(() => void load(), 800);
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const enable = async (id: string) => {
    try {
      await rpc("bots.enable", { botId: id, enable: true });
      await refresh();
      setTimeout(() => void load(), 800);
    } catch (e) {
      toast("error", errText(e));
    }
  };

  const cur = boxes?.find((b) => b.botId === sel);

  return (
    <div className="page">
      <PageHead
        title="沙盒"
        sub="本机模拟聊天环境：不连接真实 QQ，用来测试词库与关键词"
        actions={
          cur?.url ? (
            <>
              {boxes && boxes.length > 1 ? (
                <select value={sel} onChange={(e) => setSel(e.target.value)} aria-label="沙盒机器人">
                  {boxes.map((b) => (
                    <option key={b.botId}>{b.botId}</option>
                  ))}
                </select>
              ) : null}
              <button type="button" className="btn-ghost" onClick={() => setNonce(nonce + 1)}>
                <Icon name="sync" size={14} /> 刷新
              </button>
              <button type="button" className="btn-ghost" onClick={() => void window.catnipvan.app.openExternal(cur.url!)}>
                <Icon name="external" size={14} /> 在浏览器中打开
              </button>
            </>
          ) : null
        }
      />
      {boxes === null ? null : boxes.length === 0 ? (
        <div className="page-body">
          <Empty title="还没有沙盒机器人" hint="创建后即可在这里模拟群聊与私聊。" />
          <div className="row" style={{ justifyContent: "center" }}>
            <button type="button" className="btn-primary" onClick={() => void create()}>
              <Icon name="add" size={14} /> 创建沙盒机器人
            </button>
          </div>
        </div>
      ) : !cur?.url ? (
        <div className="page-body">
          <Notice kind="warn">沙盒机器人「{cur?.botId}」{cur?.enabled ? "正在启动，尚未监听端口" : "未启用"}。</Notice>
          {cur && !cur.enabled ? (
            <button type="button" className="btn-primary" onClick={() => void enable(cur.botId)}>
              启用
            </button>
          ) : (
            <button type="button" className="btn-ghost" onClick={() => void load()}>
              重新检测
            </button>
          )}
        </div>
      ) : (
        <iframe
          key={`${cur.url}-${nonce}`}
          title="沙盒聊天"
          src={cur.url}
          style={{ flex: 1, border: "none", background: "#fff", minHeight: 0 }}
          sandbox="allow-scripts allow-same-origin allow-forms allow-downloads allow-modals"
        />
      )}
    </div>
  );
}
