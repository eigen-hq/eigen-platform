// What Team and Access read (E-552). Each part only for who may read it
// (the routes in internal/api/routes.go): one the API forbids is left out, as the
// person's rights hide it; any other failure is named.
import { api, must, type Api } from "../../lib/api/client";
import { parts } from "../../lib/api/parts";
import type { components } from "../../lib/api/schema";
// Some of these stand only in the German line at the end, which starts with who did it.
import { Who, who } from "../../lib/audit";
import { personName } from "../../lib/who";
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
  policy?: S["LoginPolicyNow"];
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

/** Reads what Team and Access show; lost names the parts that failed for another reason than the person's rights. */
export async function readTeam(admin: boolean, also: (keyof TeamData)[], from: Api = api): Promise<{ d: TeamData; lost: string[] }> {
  const on = (k: keyof TeamData) => also.includes(k);
  const asked = parts({
    security: on("security") ? from.GET("/v0/security").then(must) : undefined,
    policy: on("policy") ? from.GET("/v0/login-policy").then(must) : undefined,
    agents: admin && on("agents") ? from.GET("/v0/agents").then(must) : undefined,
    requests: admin && on("requests") ? from.GET("/v0/requests").then(must) : undefined,
    actions: on("actions") ? from.GET("/v0/actions", { params: { query: { limit: 200 } } }).then((r) => must(r).actions) : undefined,
    company: on("company") ? from.GET("/v0/company").then(must) : undefined,
    settings: on("settings") ? from.GET("/v0/update-settings").then(must) : undefined,
    // A cell without its own mail server has no mailboxes: that is no failure.
    boxes: admin && on("boxes") ? from.GET("/v0/mailboxes").then((r) => (r.response.status === 409 ? undefined : must(r))) : undefined,
    revoking: admin && on("revoking") ? from.GET("/v0/mail/revoking").then((r) => must(r).revoking) : undefined,
    sso: on("sso") ? from.GET("/v0/sso-clients").then(must) : undefined,
    move: admin && on("move") ? from.GET("/v0/switchover").then(must) : undefined,
  });
  // The parts are on their way while the people are read.
  const [users, groups, apps] = await Promise.all([from.GET("/v0/users").then(must), from.GET("/v0/groups").then(must), from.GET("/v0/apps").then(must)]);
  const { got, missed } = await asked;
  return { d: { users, groups, apps, ...got }, lost: missed };
}

const WORDS: Partial<Record<keyof TeamData, string>> = { security: "who signs in with a password alone", policy: "the sign-in rules", agents: "the agents", requests: "what colleagues asked for", actions: "the record", company: "the company", settings: "the time zone", boxes: "the mailboxes", revoking: "whose mail is still open", sso: "the other services", move: "where your company is today" };
/** The parts that failed, in words. */
export const lostWords = (lost: string[]) => lost.map((k) => WORDS[k as keyof TeamData] ?? k).join(", ");

/** The record's actions as the page's last line counts them: which were the agents' own. */
export const didOf = (actions: S["Action"][]) => actions.map((a) => ({ createdAt: a.startedAt, requester: { kind: a.actorKind === "person" ? "Human" : "Agent" } }));

/** The latest of them in a line, in names people know: a person's, a role's, an app's. */
export function lastSaid(a: S["Action"] | undefined, d: TeamData): string {
  if (!a) return "";
  const named = (t: string) => {
    const [k, n = ""] = t.split(/\/(.*)/s);
    if (k === "user") return personName(n);
    if (k === "app") return d.apps.find((x) => x.name === n)?.title || n;
    const role = ROLES.find((r) => r.group === n);
    return role ? `the ${role.all.toLowerCase()}` : k === "group" ? groupName(n) : n;
  };
  return `${deedLine(a, named)}, by ${who(a)}, ${ago(a.startedAt)}`;
}
