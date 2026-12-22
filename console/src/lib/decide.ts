// Whether a change the person asked for runs: the API decides it with the
// request when they may (E-692), the same on every page and in every
// agent's answer.
import type { Change } from "./change.ts";

/** It still waits for someone's yes. */
export const waits = (c: Change) => !c.approval.decision && c.approval.required && (!c.phase || c.phase === "WaitingForApproval");
