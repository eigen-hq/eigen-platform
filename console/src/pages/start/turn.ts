// One change as before and after (E-577): what the app is before it and
// what it is with it, from what the change carries. Where the platform
// does not keep how it was, it says so in words instead of guessing.
import type { components } from "../../lib/api/schema";
import { grants, groupsOf, obj, open, type Change } from "../../lib/change.ts";
import { groupNames } from "../../lib/groupname.ts";

type App = components["schemas"]["App"];
type Side = { big: string; /** Nothing is there. */ none?: boolean };
export type Turn = { before: Side; after: Side; /** What else comes with it, in plain words. */ gets: string[] };

const REACH: Record<string, string> = { anyone: "Open to anyone", signedIn: "For people signed in", network: "Only in the company's network", "": "As before" };
const KEYS: Record<string, string> = { access: "who reaches it", needs: "what it needs", env: "its settings", spec: "its settings", source: "where it comes from", autoUpdate: "how it updates", health: "its health check", mcp: "the tools it offers", title: "its name", assistant: "the assistant" };
const list = (xs: string[]) => new Intl.ListFormat("en", { type: "conjunction" }).format(xs);

/** The version the app had before this change, when the log still says. */
function versionBefore(c: Change, changes: Change[], app?: App): string {
  const to = obj(c.patch).version;
  // Under way the app already names the new version; what runs is still the old one.
  const now = open(c) ? [app?.runningVersion, app?.version].find((v) => v && v !== to) : undefined;
  if (now) return now;
  const prior = changes
    .filter((x) => x.app === c.app && x.phase === "Succeeded" && typeof obj(x.patch).version === "string" && x.createdAt < c.createdAt)
    .sort((a, b) => b.createdAt.localeCompare(a.createdAt))[0];
  if (prior) return String(obj(prior.patch).version);
  return c.phase !== "Succeeded" && app && app.version !== to ? app.version : "";
}

export function turn(c: Change, changes: Change[], app: App | undefined, when: (iso: string) => string): Turn {
  const p = obj(c.patch);
  const done = !open(c);
  const gets = grants(c).map((g) => g.text);
  const to = (before: string, after: string, rest: string[] = []): Turn => ({ before: { big: before }, after: { big: after }, gets: rest });
  switch (c.action) {
    case "install":
      return { before: { big: "Not here yet", none: true }, after: { big: typeof p.version === "string" ? p.version : "Runs" }, gets };
    case "remove":
      return { before: { big: "Runs" }, after: { big: c.deleteData ? "Gone, with its data" : "Gone, its data stays", none: true }, gets: [] };
    case "restore":
      if (c.path) return to("The file is missing", "Back beside the original");
      return to(done ? "What it held then" : "What it holds now", c.at ? `As on ${when(c.at)}` : "As in the backup", [done ? "What it held then is in a safety backup" : "What it holds now stays in a safety backup", ...(c.at ? ["The app's files stay as they are"] : [])]);
    case "restart":
      return to("Runs", "Starts afresh", ["Settings and data stay as they are"]);
    case "password":
      return to("The old password", "A new one", ["It shows on the app's page, under Sign-in"]);
    case "isolate":
      return to("On the network", "Disconnected", ["Its data stays as it is"]);
    case "reconnect":
      return to("Disconnected", "On the network");
    case "command":
    case "direct":
      return to("As it is now", c.action === "command" ? "After the command" : "After the reach into its data");
    case "call":
      return to("As it was", "After the call");
    case "update": {
      const keys = Object.keys(p).filter((k) => k !== "digests" && k !== "architectures");
      const only = keys.length === 1 ? keys[0] : "";
      const access = obj(p.access), needs = obj(p.needs);
      if (typeof p.version === "string") return to(versionBefore(c, changes, app) || "An earlier version", p.version, [...gets, ...(keys.length > 1 ? [`Changes ${list(keys.filter((k) => k !== "version").map((k) => KEYS[k] ?? "its settings").filter((x, i, a) => a.indexOf(x) === i))} too`] : [])]);
      if (c.memory) return to(c.memory.before ? `${c.memory.before} of memory` : "As it was set", `${c.memory.after} of memory`);
      if (only === "paused") return p.paused ? to("Runs", "Paused") : to("Paused", "Runs");
      if (only === "assistant" && typeof obj(p.assistant).paused === "boolean") return obj(p.assistant).paused ? to("Runs", "Paused") : to("Paused", "Runs");
      if (only === "secondCopy") return p.secondCopy ? to("On one machine", "On two machines") : to("On two machines", "On one machine");
      if (only === "traceModels") return p.traceModels ? to("Nobody reads along", "What it asks its AI is shown") : to("What it asks its AI is shown", "Nobody reads along");
      if (only === "knowledge" && typeof obj(p.knowledge).read === "boolean") return obj(p.knowledge).read ? to("Only in the app", "Found by whoever may open it") : to("Found by whoever may open it", "Only in the app");
      if (only === "access" && typeof access.reach === "string") return to(open(c) && app ? REACH[app.reach]! : "As before", REACH[access.reach] ?? access.reach);
      if (only === "access" && "groups" in access) {
        const now = groupsOf(c);
        return to(open(c) && app ? (app.groups.length ? `For ${list(groupNames(app.groups))}` : "For everyone") : "As before", now?.length ? `For ${list(groupNames(now))}` : "For everyone");
      }
      if (only === "needs" && Object.keys(needs).every((k) => k === "volumes" || k === "database")) {
        const size = [...(Array.isArray(needs.volumes) ? needs.volumes.map(obj) : []), obj(needs.database)].map((v) => v.size).find((x): x is string => typeof x === "string");
        return to(open(c) && app?.data?.size ? room(app.data.size) : "Less room", size ? room(size) : "More room");
      }
      return to("As it was set", `${done ? "Changed" : "Changes"} ${list([...new Set(keys.map((k) => KEYS[k] ?? "its settings"))]) || "its settings"}`, gets);
    }
  }
}
const room = (q: string) => q.replace(/Gi$/, " GB").replace(/Mi$/, " MB").replace(/Ti$/, " TB");
