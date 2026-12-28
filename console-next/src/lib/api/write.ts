// Changes something through the platform's API. What it does to an app is a change
// of its own there (backed up first, checked, taken back when it fails): it is
// followed to its end, so what asked for it stands as busy until it is true.
import type { components, paths } from "./schema";
import { renew, type Failure } from "./read.svelte";
import { tell } from "../../shell/told.svelte";

type Method = "get" | "put" | "post" | "patch" | "delete";
type Of<P extends keyof paths, M extends Method> = NonNullable<paths[P][M]>;
type Json<T> = T extends { content: { "application/json": infer B } } ? B : undefined;
type Body<O> = O extends { requestBody?: infer R } ? Json<NonNullable<R>> : undefined;
type Answer<O> = O extends { responses: infer R } ? { [S in keyof R]: S extends 200 | 201 | 202 ? Json<R[S]> : S extends 204 ? undefined : never }[keyof R] : never;
type Change = components["schemas"]["ChangeRequest"];
type With<O> = {
  /** What stands in the braces of the address. */
  at?: Record<string, string>;
  query?: Record<string, string | boolean>;
  body?: Body<O>;
};

/** The platform said no, or did not answer: in its words, for a person. */
export class Refused extends Error {
  constructor(
    public failure: Failure,
    /** The answer's number; none when there was no answer. */
    public status = 0,
  ) {
    super(failure.error);
  }
}
const silent: Failure = { error: "That did not reach the platform", detail: "Nothing was changed. Try again in a moment." };

export async function send<P extends keyof paths, M extends Method>(method: M, path: P, { at = {}, query, body }: With<Of<P, M>> = {}): Promise<Answer<Of<P, M>>> {
  const to = path.replace(/\{(\w+)\}/g, (_, k: string) => encodeURIComponent(at[k]!)) + (query ? `?${new URLSearchParams(Object.entries(query).map(([k, v]) => [k, String(v)]))}` : "");
  let r: Response, said: unknown;
  try {
    r = await fetch(to, { method: method.toUpperCase(), headers: { Accept: "application/json", ...(body !== undefined && { "Content-Type": "application/json" }) }, body: body === undefined ? undefined : JSON.stringify(body) });
    const text = await r.text();
    said = text ? JSON.parse(text) : undefined;
  } catch (e) {
    console.error(`${method} ${to} got no answer`, e);
    throw new Refused(silent);
  }
  if (!r.ok) throw new Refused({ ...silent, detail: undefined, ...(said as Failure) }, r.status);
  return said as Answer<Of<P, M>>;
}

const isChange = (a: unknown): a is Change => typeof a === "object" && a !== null && "approval" in a && "phase" in a;
const ended = ["Succeeded", "Failed", "RolledBack", "Rejected"];
const pause = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** Until the change is done; after ten minutes it goes on without being watched. */
async function follow(c: Change) {
  for (let i = 0; !ended.includes(c.phase) && i < 300; i++) {
    if (c.phase === "WaitingForApproval") return tell({ title: "Sent on for a yes", text: "It is done once someone who may decide it says yes." });
    await pause(2000);
    try {
      c = await send("get", "/v0/changes/{name}", { at: { name: c.name } });
    } catch (e) {
      // The console may be away for a moment itself; the change goes on.
      if (e instanceof Refused && e.status === 404) return;
    }
  }
  if (c.phase === "RolledBack") throw new Refused({ error: "It did not work, so everything is as it was before", detail: c.message });
  if (c.phase === "Failed") throw new Refused({ error: "That did not work", detail: c.message });
}

/** Follows backups that began until they are done; after half an hour they go on without being watched. */
export async function backedUp(begun: { name: string }[]) {
  await renew();
  for (let i = 0; i < 600; i++) {
    await pause(3000);
    const all = await send("get", "/v0/backups").catch(() => undefined);
    const mine = all?.filter((b) => begun.some((x) => x.name === b.name));
    if (!mine || mine.some((b) => b.phase === "" || b.phase === "Pending" || b.phase === "Running")) continue;
    if (mine.some((b) => b.phase === "Failed")) throw new Refused({ error: "Not every backup worked", detail: "The ones before stay. The platform tries again tonight." });
    return;
  }
}

/** Gives the yes to a change that waits for one: for it as it was seen. */
export const approve = (c: Pick<Change, "name" | "revision">) => send("post", "/v0/changes/{name}/approve", { at: { name: c.name }, body: { revision: c.revision ?? "" } });

/** What somebody was asked about and said yes to right here needs no second yes from them. */
export const said = async (change: Promise<Change>) => {
  const c = await change;
  return c.phase === "WaitingForApproval" && c.mayDecide ? approve(c) : c;
};

/** Does it to its end; what stands on the page is read anew as it starts and once it is done. Throws when it is refused. */
export async function carry(what: () => Promise<unknown>) {
  try {
    const answer = await what();
    await renew();
    if (isChange(answer)) await follow(answer);
  } finally {
    await renew();
  }
}

/** The same, for what has no place of its own to say why it did not work. True when it did. */
export async function make(what: () => Promise<unknown>): Promise<boolean> {
  try {
    await carry(what);
    return true;
  } catch (e) {
    if (!(e instanceof Refused)) throw e;
    tell({ ...e.failure, title: e.failure.error, text: why(e), bad: true });
    return false;
  }
}

/** Why it was refused, and what helps. */
export const why = (e: Refused) => [e.failure.detail, e.failure.next?.[0]?.text].filter(Boolean).join(" ");
