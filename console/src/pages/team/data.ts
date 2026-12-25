// What Team and Access read (E-552). Each part only for who may read it
// (the routes in server.go): one the API forbids is left out, as the
// person's rights hide it; any other failure is named.
import { api, ApiError, must, type Api } from "../../lib/api/client";
import type { components } from "../../lib/api/schema";
// Some of these stand only in the German line at the end, which starts with who did it.
import { Who, who } from "../../lib/audit";
import { deed, deedLine } from "../../lib/deed";
import { ROLES, type Agent, type App, type Group, type User } from "../../lib/team";
import { ago } from "../../lib/time";
import { groupName } from "../../lib/groupname";

type S = components["schemas"];
export type TeamData = {
  users: User[];
  groups: Group[];
  apps: App[];
  security?: S["Security"];
  policy?: S["LoginPolicy"];
  agents?: Agent[];
  requests?: S["Request"][];
  actions?: S["Action"][];
  company?: S["Company"];
  settings?: S["UpdateSettings"];
  /** The people's mailboxes; absent without the cell's own mail server. */
  boxes?: S["Mailboxes"];
  /** Whose mail passwords still wait to be ended (the mail server was away). */
  revoking?: string[];
  sso?: S["SSOClient"][];
  /** Whether everyone can come over from the old provider (E-960). */
  move?: S["Switchover"];
};

type Answer = { data?: unknown; error?: unknown; response: Response };
type Part = [keyof TeamData, boolean, () => Promise<Answer>];

/** Reads what Team and Access show; lost names the parts that failed for another reason than the person's rights. */
export async function readTeam(admin: boolean, also: (keyof TeamData)[], from: Api = api): Promise<{ d: TeamData; lost: string[] }> {
  const all: Part[] = [
    ["security", true, () => from.GET("/v0/security")],
    ["policy", true, () => from.GET("/v0/login-policy")],
    ["agents", admin, () => from.GET("/v0/agents")],
    ["requests", admin, () => from.GET("/v0/requests")],
    ["actions", true, () => from.GET("/v0/actions", { params: { query: { limit: 200 } } })],
    ["company", true, () => from.GET("/v0/company")],
    ["settings", true, () => from.GET("/v0/update-settings")],
    ["boxes", admin, () => from.GET("/v0/mailboxes")],
    ["revoking", admin, () => from.GET("/v0/mail/revoking")],
    ["sso", true, () => from.GET("/v0/sso-clients")],
    ["move", admin, () => from.GET("/v0/switchover")],
  ];
  const parts = all.filter(([k, on]) => on && also.includes(k));
  // A cell without its own mail server has no mailboxes: that is no failure.
  const settled = Promise.allSettled(parts.map(([k, , call]) => call().then((r) => (k === "boxes" && r.response.status === 409 ? undefined : must(r)))));
  // The parts are on their way while the people are read.
  const [users, groups, apps] = await Promise.all([from.GET("/v0/users").then(must), from.GET("/v0/groups").then(must), from.GET("/v0/apps").then(must)]);
  const got = await settled;
  const d: Record<string, unknown> = { users, groups, apps };
  const lost: string[] = [];
  got.forEach((r, i) => {
    const k = parts[i]![0];
    if (r.status === "fulfilled") d[k] = k === "actions" ? (r.value as S["ActionPage"]).actions : k === "revoking" ? (r.value as S["MailRevoking"]).revoking : r.value;
    else if (!(r.reason instanceof ApiError && r.reason.problem.code === "forbidden")) lost.push(k);
  });
  return { d: d as TeamData, lost };
}

const WORDS: Partial<Record<keyof TeamData, string>> = { security: "who lacks a second factor", policy: "the sign-in rules", agents: "the agents", requests: "what colleagues asked for", actions: "the record", company: "the company", settings: "the time zone", boxes: "the mailboxes", revoking: "whose mail is still open", sso: "the other services", move: "where your company is today" };
/** The parts that failed, in words. */
export const lostWords = (lost: string[]) => lost.map((k) => WORDS[k as keyof TeamData] ?? k).join(", ");

/** The record's actions as the page's last line counts them: which were the agents' own. */
export const didOf = (actions: S["Action"][]) => actions.map((a) => ({ createdAt: a.startedAt, requester: { kind: a.actorKind === "person" ? "Human" : "Agent" } }));

/** The latest of them in a line, in names people know: a person's, a role's, an app's. */
export function lastSaid(a: S["Action"] | undefined, d: TeamData): string {
  if (!a) return "";
  const named = (t: string) => {
    const [k, n = ""] = t.split(/\/(.*)/s);
    if (k === "user") return d.users.find((u) => u.username === n)?.name || n;
    if (k === "app") return d.apps.find((x) => x.name === n)?.title || n;
    const role = ROLES.find((r) => r.group === n);
    return role ? `the ${role.all.toLowerCase()}` : k === "group" ? groupName(n) : n;
  };
  return `${deedLine(a, named)}, by ${d.users.find((u) => u.username === a.actor)?.name || who(a)}, ${ago(a.startedAt)}`;
}
