import type { CSSProperties } from "react";

import addSvg from "../../assets/icons/add.svg?raw";
import botsSvg from "../../assets/icons/bots.svg?raw";
import chatSvg from "../../assets/icons/chat.svg?raw";
import deleteSvg from "../../assets/icons/delete.svg?raw";
import descriptionSvg from "../../assets/icons/description.svg?raw";
import extensionSvg from "../../assets/icons/extension.svg?raw";
import folderSvg from "../../assets/icons/folder.svg?raw";
import mailSvg from "../../assets/icons/mail.svg?raw";
import menuBookSvg from "../../assets/icons/menu_book.svg?raw";
import personSvg from "../../assets/icons/person.svg?raw";
import playArrowSvg from "../../assets/icons/play_arrow.svg?raw";
import searchSvg from "../../assets/icons/search.svg?raw";
import settingsSvg from "../../assets/icons/settings.svg?raw";
import smartToySvg from "../../assets/icons/smart_toy.svg?raw";
import stopSvg from "../../assets/icons/stop.svg?raw";
import syncSvg from "../../assets/icons/sync.svg?raw";

const ICONS = {
  mail: mailSvg,
  person: personSvg,
  settings: settingsSvg,
  smart_toy: smartToySvg,
  extension: extensionSvg,
  menu_book: menuBookSvg,
  description: descriptionSvg,
  sync: syncSvg,
  search: searchSvg,
  add: addSvg,
  delete: deleteSvg,
  play_arrow: playArrowSvg,
  stop: stopSvg,
  chat: chatSvg,
  bots: botsSvg,
  folder: folderSvg,
} as const;

export type IconName = keyof typeof ICONS;

type Props = {
  name: IconName;
  size?: number;
  className?: string;
  style?: CSSProperties;
  title?: string;
};

export function Icon({ name, size = 18, className, style, title }: Props) {
  const svg = ICONS[name];
  const sized = svg.replace(
    "<svg ",
    `<svg width="${size}" height="${size}" aria-hidden="${title ? "false" : "true"}" `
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