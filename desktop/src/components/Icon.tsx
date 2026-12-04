import type { CSSProperties } from "react";

// All icons are local SVG files under assets/icons (no network, no icon font).
const modules = import.meta.glob("../../assets/icons/*.svg", {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>;

const ICONS: Record<string, string> = {};
for (const [path, svg] of Object.entries(modules)) {
  const name = path.split("/").pop()!.replace(/\.svg$/, "");
  ICONS[name] = svg;
}

export type IconName =
  | "add" | "bots" | "chat" | "delete" | "description" | "extension" | "folder" | "mail"
  | "menu_book" | "person" | "play_arrow" | "search" | "settings" | "smart_toy" | "stop" | "sync"
  | "dashboard" | "list" | "store" | "edit" | "forum" | "check" | "close" | "copy" | "download"
  | "history" | "sparkle" | "warning" | "info" | "tag" | "database" | "schedule" | "restart"
  | "save" | "send" | "qr" | "external";

type Props = {
  name: IconName;
  size?: number;
  className?: string;
  style?: CSSProperties;
  title?: string;
};

export function Icon({ name, size = 18, className, style, title }: Props) {
  const svg = ICONS[name] ?? "";
  const sized = svg.replace(
    "<svg ",
    `<svg width="${size}" height="${size}" aria-hidden="${title ? "false" : "true"}" `,
  );
  return (
    <span
      className={className}
      style={{ display: "inline-flex", alignItems: "center", lineHeight: 0, ...style }}
      title={title}
      dangerouslySetInnerHTML={{ __html: sized }}
    />
  );
}
