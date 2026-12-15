// Small words and pictures the deploy pages share: the old icon names of
// lib/deploy and lib/change in the design's set, and a time span.
import type { IconName } from "../../ds/icons";

const ICON: Record<string, IconName> = {
  database: "db",
  disk: "server",
  bolt: "spark",
  box: "cloud",
  users: "team",
  building: "apps",
  cpu: "server",
  file: "files",
  folder: "files",
  folderOpen: "files",
  code: "tools",
  alert: "warn",
  restart: "reset",
  external: "go",
  clock: "log",
  agents: "robot",
};

/** An icon name of lib/ui's set in the design's set. */
export const ic = (name: string): IconName => (ICON[name] ?? name) as IconName;

/** How long from one time to another, as people say it. */
export function span(ms: number): string {
  const s = Math.max(0, Math.round(ms / 1000));
  return s < 60 ? `${s} s` : s < 3600 ? `${Math.round(s / 60)} min` : `${Math.round(s / 360) / 10} h`;
}

/** A link without its scheme, as people read it. */
export const bare = (url = "") => url.replace(/^(https?|ssh):\/\/(git@)?/, "").replace(/\/$/, "");

// An image by its name alone, as people know it: no registry, tag or digest.
export function imageName(ref = ""): string {
  const parts = ref.split("@")[0]!.split("/");
  if (parts.length > 1 && /[.:]|^localhost$/.test(parts[0]!)) parts.shift();
  return parts.join("/").replace(/:[^/]*$/, "") || "an image";
}
