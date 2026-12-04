import { app } from "electron";

export type UpdateInfo = {
  ok: boolean;
  current: string;
  latest?: string;
  newer?: boolean;
  url?: string;
  notes?: string;
  error?: string;
};

const REPO = "CatnipHub/CatnipVan";

function parse(v: string): number[] {
  return v
    .replace(/^v/i, "")
    .split(/[.+-]/)
    .map((x) => parseInt(x, 10))
    .map((n) => (Number.isFinite(n) ? n : 0));
}

export function isNewer(latest: string, current: string): boolean {
  const a = parse(latest);
  const b = parse(current);
  for (let i = 0; i < Math.max(a.length, b.length, 3); i++) {
    const d = (a[i] ?? 0) - (b[i] ?? 0);
    if (d !== 0) return d > 0;
  }
  return false;
}

export async function checkUpdate(): Promise<UpdateInfo> {
  const current = app.getVersion();
  try {
    const ctl = new AbortController();
    const t = setTimeout(() => ctl.abort(), 10000);
    const res = await fetch(`https://api.github.com/repos/${REPO}/releases/latest`, {
      headers: { Accept: "application/vnd.github+json", "User-Agent": `CatnipVan/${current}` },
      signal: ctl.signal,
    });
    clearTimeout(t);
    if (res.status === 404) return { ok: true, current, newer: false, notes: "仓库还没有发布版本" };
    if (!res.ok) return { ok: false, current, error: `GitHub 返回 ${res.status}` };
    const j = (await res.json()) as { tag_name?: string; html_url?: string; body?: string };
    const latest = String(j.tag_name ?? "");
    if (!latest) return { ok: false, current, error: "响应缺少版本号" };
    return {
      ok: true,
      current,
      latest,
      newer: isNewer(latest, current),
      url: j.html_url ?? `https://github.com/${REPO}/releases`,
      notes: (j.body ?? "").slice(0, 2000),
    };
  } catch (e) {
    return { ok: false, current, error: e instanceof Error ? e.message : String(e) };
  }
}
