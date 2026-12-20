// Deciding a change the person asked for and confirmed, the same on every
// page and in every agent's answer (E-559).
import { api, ApiError, must } from "./api/client.ts";
import type { Change } from "./change.ts";

/** A change the person asked for here and confirmed is theirs to decide: the confirm is the approval, as for the mailboxes' restore. The API answers a change before the operator marks it waiting (phase empty), so that one is approved too. One they may not decide waits under Changes. */
export async function decided(c: Change): Promise<Change> {
  const open = !c.approval.decision && c.approval.required && (!c.phase || (c.phase === "WaitingForApproval" && c.mayDecide));
  if (!open) return c;
  try {
    return must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
  } catch (e) {
    if (e instanceof ApiError && e.problem.code === "decision-not-yours") return c;
    throw e;
  }
}

/** It still waits for someone's yes. */
export const waits = (c: Change) => !c.approval.decision && c.approval.required && (!c.phase || c.phase === "WaitingForApproval");
