// What waits for the person (E-532), one list for Start, the dots and the
// agent's corner: read from the API, put off there ("Later" holds on every
// device), and answered with the calls each item brings along.
import { api, ApiError, must } from "../lib/api/client";
import type { components } from "../lib/api/schema";

type S = components["schemas"];
export type Item = S["InboxItem"];
export type Answer = S["InboxAction"];

let items = $state<Item[]>([]);
let later = $state<Item[]>([]);
let quiet = $state<string[]>([]);
let read = $state(false);
const take = (v: S["Inbox"]) => ((items = v.items), (later = v.later), (quiet = v.unreached.map((a) => a.title)), (read = true));

/** Tomorrow at eight, the person's clock: when what is put off comes back. */
export function tomorrow(now = new Date()): Date {
  return new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1, 8);
}

export const inbox = {
  get items() {
    return items;
  },
  get later() {
    return later;
  },
  /** The apps that did not say what waits in them just now. */
  get quiet() {
    return quiet;
  },
  get read() {
    return read;
  },
  async load() {
    take(must(await api.GET("/v0/inbox")));
  },
  /** Puts an item off until then; without a time it comes back now. */
  async putOff(id: string, until?: Date) {
    take(must(await api.POST("/v0/inbox/snooze", { body: { item: id, ...(until && { until: until.toISOString() }) } })));
  },
};

/** Whether one tap answers it: the call needs nothing more from the person. */
export const tap = (a: Answer) => !a.input?.length && a.operation in CALLS;

/** What an app says when its own tool did not do it: MCP answers that as a success of the call. */
function done(r: unknown): unknown {
  const said = r as { isError?: boolean; resultType?: string; content?: { text?: string }[] };
  if (!said.isError && said.resultType !== "input_required") return r;
  const text = said.content?.find((c) => c.text)?.text?.trim() ?? "";
  throw new ApiError({ error: "The app did not do this", code: "app-refused", detail: text && !/^[[{]/.test(text) ? text : "It wants to know more first.", next: [{ text: "Open it there: the app shows what is missing." }], ...(/^[[{]/.test(text) && { raw: text }) });
}

// The answers an item may bring, each the one call it names.
const CALLS: Record<string, (p: Record<string, string>, body: Record<string, unknown>) => Promise<unknown>> = {
  approveChange: async (p, b) => must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: p.name! } }, body: { revision: String(b.revision ?? "") } })),
  rejectChange: async (p) => must(await api.POST("/v0/changes/{name}/reject", { params: { path: { name: p.name! } } })),
  decideRequest: async (p, b) => must(await api.POST("/v0/requests/{id}/decision", { params: { path: { id: p.id! } }, body: b as { outcome: "yes" | "no"; revision?: string } })),
  approveProposal: async (p, b) => must(await api.POST("/v0/tasks/{name}/proposal/approve", { params: { path: { name: p.name! } }, body: { step: Number(b.step) } })),
  replyTask: async (p, b) => must(await api.POST("/v0/tasks/{name}/reply", { params: { path: { name: p.name! } }, body: b as { text: string; proposal?: number } })),
  answerRight: async (p, b) => must(await api.POST("/v0/tasks/{name}/rights/{id}", { params: { path: { name: p.name!, id: Number(p.id) } }, body: { answer: b.answer as "task" | "always" | "no" } })),
  answerTodo: async (p, b) => must(await api.POST("/v0/tasks/{name}/todos/{id}/answer", { params: { path: { name: p.name!, id: Number(p.id) } }, body: { outcome: b.outcome as "done" | "declined" } })),
  decideAlert: async (p, b) => must(await api.POST("/v0/alerts/{name}/decide", { params: { path: { name: p.name! } }, body: { verdict: b.verdict as "harmless" | "malicious" } })),
  releaseMailSender: async (p) => must(await api.POST("/v0/mail/senders/{address}/release", { params: { path: { address: p.address! } } })),
  lockMailSender: async (p) => must(await api.POST("/v0/mail/senders/{address}/lock", { params: { path: { address: p.address! } } })),
  takeMailAgain: async () => must(await api.DELETE("/v0/mail/pause")),
  callAppTool: async (p, b) => done(must(await api.POST("/v0/apps/{name}/tools/{tool}", { params: { path: { name: p.name!, tool: p.tool! } }, body: { arguments: b.arguments as Record<string, unknown> } }))),
  answerMyRequest: async (p, b) => must(await api.POST("/v0/me/requests/{id}/messages", { params: { path: { id: p.id! } }, body: { text: String(b.text) } })),
  setModelsBudget: async (_, b) => must(await api.PUT("/v0/models/budget", { body: b as S["ModelsBudget"] })),
  updateBreach: async (p, b) => must(await api.PATCH("/v0/breaches/{id}", { params: { path: { id: p.id! } }, body: b as { state: "notNeeded" } })),
  setUnderAttack: async (p, b) => must(await api.PUT("/v0/apps/{name}/under-attack", { params: { path: { name: p.name! } }, body: b as { on: boolean; minutes?: number } })),
};

/** Gives an item's answer, with what the person still said. */
export const give = (a: Answer, more: Record<string, unknown> = {}) => CALLS[a.operation]!(a.params ?? {}, { ...a.body, ...more });

/** Where the item's whole story is, for a person. */
export function whole(i: Item): string {
  const p = i.open?.params ?? {}, e = encodeURIComponent;
  switch (i.kind) {
    case "change":
      return `/changes/${e(p.name ?? "")}`;
    case "request":
      return `/changes/requests/${e(p.id ?? "")}`;
    case "alert":
      return `/malware/${e(p.name ?? "")}`;
    case "hold":
    case "pause":
      return "/mail";
    case "app":
      return i.url ?? `/apps/${e(i.app ?? "")}`;
    case "attack":
      return i.app ? `/apps/${e(i.app)}` : "/security";
    case "breach":
      return `/privacy/cases/${e(i.id.split(":")[1] ?? "")}`;
    case "budget":
    case "ai":
      return "/ai";
    default:
      return p.name ? `/agents/${e(p.name)}` : "/agents";
  }
}
