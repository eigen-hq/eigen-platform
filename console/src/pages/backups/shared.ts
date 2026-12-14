// What the area pages of backups and storage share (E-552): reading the
// parts a role may read, and deciding a change the person confirmed.
import { api, ApiError, must } from "../../lib/api/client";
import type { Change } from "../../lib/change";

/** Each part only for who may read it (undefined: not asked for): one the API refuses for the role is absent, any other failure is missed and said. */
// T is a plain object so its promises keep their own types (a narrower bound would make must() answer unknown).
export async function parts<T extends object>(list: T): Promise<{ got: { [K in keyof T]?: Awaited<T[K]> }; missed: string[] }> {
  const keys = Object.keys(list);
  const got = await Promise.allSettled(Object.values(list));
  const out: Record<string, unknown> = {};
  const missed: string[] = [];
  got.forEach((r, i) => {
    if (r.status === "fulfilled") out[keys[i]!] = r.value;
    else if (!(r.reason instanceof ApiError && r.reason.problem.code === "forbidden")) missed.push(keys[i]!);
  });
  return { got: out as { [K in keyof T]?: Awaited<T[K]> }, missed };
}

/** A change the person asked for here and confirmed is theirs to decide: the confirm is the approval, as for the mailboxes' restore. One they may not decide waits under Changes. */
export async function decided(c: Change): Promise<Change> {
  if (c.phase !== "WaitingForApproval" || c.approval.decision || !c.mayDecide) return c;
  return must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
}

/** It still waits for someone's yes. */
export const waits = (c: Change) => c.phase === "WaitingForApproval";
