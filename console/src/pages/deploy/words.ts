// Small words and pictures the deploy pages share: the old icon names of
// lib/deploy and lib/change in the design's set, and a time span.
import type { IconName } from "@cell/ui/icons";
import type { Deploy } from "../../lib/deploy";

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
  return s < 60 ? `${s} s` : s < 3600 ? `${Math.round(s / 60)} min` : `${(Math.round(s / 360) / 10).toLocaleString("en", { useGrouping: false })} h`;
}

/** A link without its scheme, as people read it. */
export const bare = (url = "") => url.replace(/^(https?|ssh):\/\/(git@)?/, "").replace(/\/$/, "");

// An image by its name alone, as people know it: no registry, tag or digest.
export function imageName(ref = ""): string {
  const parts = ref.split("@")[0]!.split("/");
  if (parts.length > 1 && /[.:]|^localhost$/.test(parts[0]!)) parts.shift();
  return parts.join("/").replace(/:[^/]*$/, "") || "an image";
}

/** Where an install stands, in a word. */
export const WORDS: Record<string, string> = { Queued: "Queued", Reading: "Fetching", Understood: "Understood", Build: "Preparing", WaitingForYou: "Waits for you", WaitingForApproval: "Ready to install", Start: "Installing", Try: "Trying it on a copy", Check: "Checking", Ready: "Running", Failed: "Failed", Cancelled: "Cancelled" };

/** An app's short name as people read it: campaign-board is Campaign board. */
export const titled = (name: string) => name.replaceAll("-", " ").replace(/^./, (c) => c.toUpperCase());

/** What an install's app is called: as everywhere else once it is there, before that the title its manifest gives it, and until there is one its short name. */
export const called = (d: Pick<Deploy, "title" | "manifest" | "name" | "start" | "proposedName">) => d.title || (typeof d.manifest?.title === "string" && d.manifest.title) || titled(d.start?.name ?? d.proposedName ?? d.name);
