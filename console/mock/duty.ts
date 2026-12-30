// A cell without a model of its own (E-893), by MOCK_DUTY: with none nobody's
// assistant comes by, and a minute later one did; with on one comes every
// three hours; with late it stays away; with never none ever came.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data";

type S = components["schemas"];
const MIN = 60_000, DAY = 86_400_000;
const mode = process.env.MOCK_DUTY ?? "";
const started = Date.now();
let ended = false;

/** Takes the cell's models away, so its agents cannot think. */
export function withoutModel(c: Cell): void {
  if (mode) Object.assign(c.models, { configured: false, providers: [], model: undefined });
}

const on = () => !ended && (mode === "on" || mode === "late" || (mode === "none" && Date.now() - started > MIN));

/** What whoami says of it. */
export const onDuty = (admin: string) => (on() && mode !== "late" ? { onDuty: admin } : {});

/** Whether the cell has an AI, or one that starts. */
export const ready = (c: Cell) => c.models.configured || !!c.models.pending;

export function dutyView(c: Cell, admin: string, yours: boolean): S["Duty"] {
  const ago = (ms: number) => new Date(Date.now() - ms).toISOString();
  return {
    ...(on() && { by: admin, yours, since: ago(mode === "none" ? 0 : 19 * DAY), last: ago(mode === "late" ? 4.2 * DAY : mode === "on" ? 40 * MIN : 0), hours: mode === "none" ? 24 : 3, ...(mode === "late" && { late: true }) }),
    done: !on() ? 0 : mode === "none" ? 1 : 23,
    waits: mode === "late" ? 4 : mode === "none" ? 2 : 0,
    ask: "Look after our company's IT. Use the connector of our own platform: call takeWork, do what it gives you with doWork until it is over, and take the next until nothing waits. Do not ask me in between. At the end tell me in two or three sentences what you did, and first of all what needs me. If nothing waited, say only that.",
    needed: !c.models.providers.length,
  };
}

export const endDuty = () => void (ended = true);
