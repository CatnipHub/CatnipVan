import { useCallback, useEffect, useRef, useState } from "react";
import type { RpcPushPayload } from "@/types/catnipvan";

export function useConnectionStatus() {
  const [status, setStatus] = useState<string>("connecting");

  useEffect(() => {
    window.catnipvan?.connectionStatus().then(setStatus).catch(() => setStatus("disconnected"));
    const off = window.catnipvan?.onConnection(setStatus);
    return () => off?.();
  }, []);

  const reconnect = useCallback(async () => {
    setStatus("connecting");
    await window.catnipvan.reconnect();
  }, []);

  return { status, reconnect };
}

// The handler is kept in a ref so callers can pass inline functions without
// re-subscribing on every render.
export function useRpcPush(handler: (p: RpcPushPayload) => void) {
  const ref = useRef(handler);
  ref.current = handler;
  useEffect(() => {
    const off = window.catnipvan?.onPush((p) => ref.current(p));
    return () => off?.();
  }, []);
}

export async function rpc<T = unknown>(
  method: string,
  params?: Record<string, unknown>,
): Promise<T> {
  return window.catnipvan.rpc<T>(method, params);
}

export function errText(e: unknown): string {
  return e instanceof Error ? e.message.replace(/^Error invoking remote method '[^']+': (Error: )?/, "") : String(e);
}

// Poll an RPC method while the component is mounted and the daemon is up.
export function usePoll<T>(method: string, params: Record<string, unknown> | undefined, ms: number, active = true) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<string | null>(null);
  const key = JSON.stringify(params ?? {});
  const reload = useCallback(async () => {
    try {
      setData(await rpc<T>(method, JSON.parse(key)));
      setError(null);
    } catch (e) {
      setError(errText(e));
    }
  }, [method, key]);
  useEffect(() => {
    if (!active) return;
    let stop = false;
    const tick = async () => {
      if (!stop) await reload();
    };
    tick();
    const t = setInterval(tick, ms);
    return () => {
      stop = true;
      clearInterval(t);
    };
  }, [reload, ms, active]);
  return { data, error, reload };
}
