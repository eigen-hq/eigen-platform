// Apps that run a company's changed copy of a project (E-497): how the two
// sources stand, in a person's words (api/openapi.yaml, Adaptation).
import type { components } from "./api/schema";
import type { IconName } from "./ui/icons";

export type Adaptation = components["schemas"]["Adaptation"];
export type Adapted = components["schemas"]["AdaptedSummary"];
export type Fit = components["schemas"]["DeployFit"];
export type GitAccess = components["schemas"]["GitAccess"];

/** The changes do not fit: somebody has to solve it in the copy. */
export const misfits = (s: Adapted["state"]) => s === "collides" || s === "build" || s === "copy" || s === "unrelated";

/** How far behind its project it is, or what keeps it busy, in a few words. */
export function standing(a: Adapted): string {
  if (a.behind) return `${a.behind} ${a.behind === 1 ? "version" : "versions"} behind`;
  if (a.state === "current") return "Up to date";
  if (a.state === "pushed") return "New commits";
  return a.state === "checking" || a.state === "waits" || a.state === "back" ? "Under way" : "Needs a look";
}

/** The host and the path of a repository's link, https or ssh. */
export function repo(url = ""): { host: string; path: string } {
  const m = /^(?:https?:\/\/|ssh:\/\/(?:[^@/]+@)?|[\w.-]+@)([^/:]+)(?::\d+)?[/:](.+)$/.exec(url.trim());
  return m ? { host: m[1]!.toLowerCase(), path: m[2]!.replace(/\.git$|\/$/g, "") } : { host: "", path: url };
}

const HOSTS: Record<string, string> = { "github.com": "GitHub", "gitlab.com": "GitLab", "codeberg.org": "Codeberg", "bitbucket.org": "Bitbucket" };
export const hostName = (host: string) => HOSTS[host] ?? host;

/** A repository's page in the browser, when its link leads to one. */
export const page = (url = "") => {
  if (/^https:/i.test(url)) return url.replace(/(\.git)?\/?$/, "");
  const r = repo(url);
  return r.host ? `https://${r.host}/${r.path}` : "";
};

/** Where a person makes a token that only reads one repository. Display only: the cell signs in the same way everywhere. */
export function tokenWay(host: string): string {
  if (host === "github.com") return "On GitHub: Settings, Developer settings, Fine-grained tokens. Pick this repository alone and give it Contents, read-only.";
  if (host.includes("gitlab")) return "On GitLab: the project's Settings, Access tokens, with the role Reporter and the scope read_repository.";
  if (host === "codeberg.org" || host.includes("forgejo") || host.includes("gitea") || host.startsWith("git.")) return "On Forgejo or Gitea: your Settings, Applications, a token that may only read repositories.";
  return "At its host, make an access token that may only read this repository.";
}

export type Step = { key: string; title: string; says: string; state: "done" | "failed" | "todo" | "skipped" };

/** What the last run went through, one after the other, and where it stands or stopped. */
export function steps(fit: Fit | undefined, state: Adapted["state"]): Step[] {
  const ended = !["checking", "asks", "failed", "stopped"].includes(state);
  const bad = fit && fit.result !== "Fits" ? fit.result : "";
  const at = bad === "Collides" || bad === "Unrelated" ? 0 : bad === "BuildFails" ? 1 : bad === "CopyFails" ? 2 : fit?.trial ? (fit.trial.state === "Running" ? 2 : 3) : ended ? 3 : fit ? 1 : 0;
  const is = (i: number): Step["state"] => (i < at ? "done" : i === at && bad ? "failed" : "todo");
  const t = fit?.trial;
  return [
    { key: "merge", title: "Put together", says: is(0) === "failed" ? "Git could not" : fit?.steps ? `by Git, through ${fit.steps} earlier ${fit.steps === 1 ? "version" : "versions"}` : "by Git", state: is(0) },
    { key: "build", title: "Built", says: is(1) === "failed" ? "the build stopped" : "and its packages checked", state: is(1) },
    { key: "try", title: "Tried", says: is(2) === "failed" ? "it did not run" : t?.state === "Skipped" ? `not this time: ${t.message}` : "on a copy with your data", state: t?.state === "Skipped" && is(2) === "done" ? "skipped" : is(2) },
  ];
}

/** What the joint of the two sources shows. */
export function joint(a: Pick<Adaptation, "state" | "fit">): { icon: IconName; tone: "ok" | "warn" | "wait"; says: string } {
  const n = a.fit?.collisionCount ?? 0;
  switch (a.state) {
    case "collides":
      return { icon: "x", tone: "warn", says: n === 1 ? "1 file collides" : `${n} files collide` };
    case "unrelated":
      return { icon: "alert", tone: "warn", says: "no shared history" };
    case "build":
      return { icon: "x", tone: "warn", says: "does not build" };
    case "copy":
      return { icon: "x", tone: "warn", says: "does not run" };
    case "current":
    case "pushed":
      return { icon: "check", tone: "ok", says: "they fit" };
    case "waits":
      return { icon: "check", tone: "ok", says: "they fit" };
    case "checking":
      return { icon: "clock", tone: "wait", says: "looking" };
  }
  return { icon: "clock", tone: "wait", says: "not looked at yet" };
}

/** A collision in a person's words, by Git's kind of it. */
export function collision(kind = ""): string {
  if (kind.includes("modify/delete")) return "One side changed it, the other deleted it";
  if (kind.includes("rename")) return "One side moved it, the other changed it";
  if (kind.includes("add/add")) return "Both added it, with different contents";
  if (kind.includes("binary")) return "Both changed it, and it is no text";
  return "Both changed the same place";
}

export const FOLLOWS = [
  ["hold", "Hold"],
  ["releases", "New versions"],
  ["commits", "Also my commits"],
] as const;
