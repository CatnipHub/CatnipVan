import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const srcDir = path.join(root, "node_modules/@fontsource/ibm-plex-sans/files");
const destDir = path.join(root, "assets/fonts");

const map = [
  ["ibm-plex-sans-latin-400-normal.woff2", "IBMPlexSans-Regular.woff2"],
  ["ibm-plex-sans-latin-500-normal.woff2", "IBMPlexSans-Medium.woff2"],
  ["ibm-plex-sans-latin-600-normal.woff2", "IBMPlexSans-SemiBold.woff2"],
];

if (!fs.existsSync(srcDir)) {
  process.exit(0);
}

fs.mkdirSync(destDir, { recursive: true });
for (const [from, to] of map) {
  const s = path.join(srcDir, from);
  if (fs.existsSync(s)) {
    fs.copyFileSync(s, path.join(destDir, to));
  }
}