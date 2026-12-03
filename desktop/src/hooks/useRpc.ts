import { useCallback, useEffect, useState } from "react";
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

export function useRpcPush(handler: (p: RpcPushPayload) => void) {
  useEffect(() => {
    const off = window.catnipvan?.onPush(handler);
    return () => off?.();
  }, [handler]);
}

export async function rpc<T = unknown>(
  method: string,
  params?: Record<string, unknown>
): Promise<T> {
  return window.catnipvan.rpc<T>(method, params);
}