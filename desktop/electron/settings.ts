import { app } from "electron";
import fs from "node:fs";
import path from "node:path";

export type DesktopSettings = {
  theme: "dark" | "light";
  autoStartDaemon: boolean;
  openAtLogin: boolean;
  closeToTray: boolean;
  checkUpdates: boolean;
  daemonPath: string;
  configPath: string;
  agreementVersion: string;
  requiredAgreement: string;
};

// Bump when the license / usage notice changes so users must accept it again.
export const REQUIRED_AGREEMENT = "1";

const DEFAULTS: DesktopSettings = {
  theme: "dark",
  autoStartDaemon: true,
  openAtLogin: false,
  closeToTray: true,
  checkUpdates: true,
  daemonPath: "",
  configPath: "",
  agreementVersion: "",
  requiredAgreement: REQUIRED_AGREEMENT,
};

const file = () => path.join(app.getPath("userData"), "desktop-settings.json");

let cache: DesktopSettings | null = null;

export function getSettings(): DesktopSettings {
  if (cache) return cache;
  let stored: Partial<DesktopSettings> = {};
  try {
    stored = JSON.parse(fs.readFileSync(file(), "utf8")) as Partial<DesktopSettings>;
  } catch {
    /* first run */
  }
  cache = { ...DEFAULTS, ...stored, requiredAgreement: REQUIRED_AGREEMENT };
  return cache;
}

const EDITABLE: (keyof DesktopSettings)[] = [
  "theme",
  "autoStartDaemon",
  "openAtLogin",
  "closeToTray",
  "checkUpdates",
  "daemonPath",
  "configPath",
  "agreementVersion",
];

export function patchSettings(patch: Partial<DesktopSettings>): DesktopSettings {
  const next = { ...getSettings() };
  for (const k of EDITABLE) {
    const v = patch[k];
    if (v === undefined) continue;
    if (typeof v !== typeof next[k]) continue;
    if (k === "theme" && v !== "dark" && v !== "light") continue;
    (next as Record<string, unknown>)[k] = v;
  }
  cache = next;
  fs.mkdirSync(path.dirname(file()), { recursive: true });
  fs.writeFileSync(file(), JSON.stringify(next, null, 2));
  return next;
}
