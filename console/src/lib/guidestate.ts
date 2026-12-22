// The guide from the API, and how a page of it stands in this cell, where the platform can tell
// (E-412, E-427): an assistant signed in, a backup target set, how mail is
// sent, the model providers, the machines, the people, the apps. Read with
// the viewer's rights; what they may not read has no state. The start path
// ticks a step by it.
import { api, must } from "./api/client";
import type { Guide } from "./guide";
import type { IconName } from "./ui/icons";
import { names } from "./clients";
import { plural } from "./text";

let loaded: Promise<Guide> | null = null;
/** The guide, read once per page load; a failed read is tried again next time. */
export function readGuide(): Promise<Guide> {
  loaded ??= api.GET("/v0/guide").then(must).catch((e: unknown) => {
    loaded = null;
    throw e;
  });
  return loaded;
}

export type GuideState = { ok: boolean; icon: IconName; text: string; more?: string };

type Reading = "company" | "assistants" | "backup" | "mail" | "models" | "nodes" | "users" | "apps";
const by: Record<string, Reading> = {
  "company-name": "company",
  assistant: "assistants",
  backups: "backup",
  "backup-health": "backup",
  "backup-now": "backup",
  "how-backups": "backup",
  restore: "backup",
  mail: "mail",
  mailboxes: "mail",
  "mail-domain": "mail",
  models: "models",
  "cell-models": "models",
  "model-keys": "models",
  budget: "models",
  machines: "nodes",
  "remove-machine": "nodes",
  placement: "nodes",
  people: "users",
  groups: "users",
  "account-help": "users",
  "remove-person": "users",
  apps: "apps",
};

async function read(r: Reading): Promise<GuideState> {
  switch (r) {
    case "company": {
      const { name } = must(await api.GET("/v0/company"));
      return name ? { ok: true, icon: "check", text: `Your apps carry the name ${name}` } : { ok: false, icon: "building", text: "Your company has no name here yet" };
    }
    case "assistants": {
      const as = must(await api.GET("/v0/me/assistants"));
      return as.length ? { ok: true, icon: "check", text: `Connected: ${names(as.map((a) => a.name))} with your account` } : { ok: false, icon: "spark", text: "No assistant signed in with your account yet", more: "It shows here as soon as one signs in." };
    }
    case "backup": {
      const t = must(await api.GET("/v0/backup-target"));
      // Where and its host stay on Backups, one click deeper.
      return t.configured ? { ok: true, icon: "check", text: "Backups go to the storage you set up" } : { ok: false, icon: "alert", text: "No backup target yet: no app is backed up", more: "Set one up first." };
    }
    case "mail": {
      const m = must(await api.GET("/v0/mail"));
      if (!m.configured) return { ok: false, icon: "mail", text: "The cell sends no mail yet", more: "Invites come back as links to hand over." };
      return { ok: true, icon: "check", text: m.own ? "The cell sends mail with its own mail server" : "The cell sends mail through your mail server" };
    }
    case "models": {
      const m = must(await api.GET("/v0/models"));
      const n = m.providers?.length ?? 0;
      return n ? { ok: true, icon: "check", text: `${plural(n, "model provider", "model providers")}, the first serves ${m.model ?? "the cell's model"}` } : { ok: false, icon: "alert", text: "No model provider yet: agent tasks wait" };
    }
    case "nodes": {
      const ns = must(await api.GET("/v0/nodes"));
      const ready = ns.filter((n) => n.ready).length;
      return { ok: ready === ns.length, icon: ready === ns.length ? "check" : "alert", text: `${plural(ns.length, "machine", "machines")}, ${ready === ns.length ? "all ready" : `${ready} ready`}` };
    }
    case "users": {
      // The built-in admin is nobody (E-652), a script's account neither.
      const n = must(await api.GET("/v0/users")).filter((u) => u.username !== "admin" && !u.machine).length;
      return n > 1 ? { ok: true, icon: "users", text: `${plural(n, "account", "accounts")} in the cell` } : { ok: false, icon: "users", text: "Only your own account so far" };
    }
    case "apps": {
      const n = must(await api.GET("/v0/apps")).length;
      return n ? { ok: true, icon: "check", text: `${plural(n, "app", "apps")} in the cell` } : { ok: false, icon: "apps", text: "No app installed yet" };
    }
  }
}

// One reading serves every page that asks within a few seconds: the start
// path asks for six at once.
const recent = new Map<Reading, { at: number; p: Promise<GuideState | null> }>();
/** The state of a page, or null when the platform cannot tell or the viewer may not read it. */
export function readState(slug: string, fresh = false): Promise<GuideState | null> {
  const r = by[slug];
  if (!r) return Promise.resolve(null);
  const hit = recent.get(r);
  if (hit && !fresh && Date.now() - hit.at < 5000) return hit.p;
  const p = read(r).catch(() => null); // not theirs to read: nothing to show
  recent.set(r, { at: Date.now(), p });
  return p;
}
