// What an assistant or an agent left for the person to finish (E-710):
// /finish/channel, mail and proposal take something only they enter,
// invite, token, evidence and address show or give something only they read; any
// other link ended.
import { Refused } from "./server.ts";
import type { components } from "../src/lib/api/schema";

type Handoff = components["schemas"]["Handoff"];
const ago = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
const left = (h: Pick<Handoff, "id" | "operation" | "says"> & Partial<Handoff>): Handoff => ({ link: `/finish/${h.id}`, enter: [], by: "assistant", at: ago(3), until: ago(3 - 24 * 60), ...h });

const all: Handoff[] = [
  left({ id: "channel", operation: "setChannel", says: "Adds a channel or replaces its URL", about: { name: "it-warnings" }, enter: ["url"], by: "ops", task: "ask-backup" }),
  left({ id: "mail", operation: "setMail", says: "Sets the SMTP server", about: { host: "smtp.fastmail.com", port: 465, username: "office@acme.example", from: "cell@acme.example", tls: "implicit" }, enter: ["password"] }),
  left({ id: "target", operation: "setBackupTarget", says: "Sets the backup target", about: { kind: "sftp", host: "u482.storage.example", port: 23, user: "u482" }, enter: ["password", "privateKey"] }),
  left({ id: "invite", operation: "inviteUser", says: "Invites a person", about: { username: "mira" }, reads: true }),
  left({ id: "token", operation: "createUserToken", says: "Creates a new app password", about: { username: "ci-bot" }, reads: true, needsYes: "the password before stops working at once" }),
  left({ id: "evidence", operation: "createEvidence", says: "The audit evidence of a period as one zip", about: { from: "2026-07-01", until: "2026-09-30" }, reads: true }),
  left({ id: "sheet", operation: "createEmergencySheet", says: "The emergency sheet", reads: true }),
  left({ id: "address", operation: "moveOutName", says: "The cell's name as a file", reads: true }),
];
const answers: Record<string, unknown> = {
  invite: { mailed: false, link: "https://auth.acme.example/ui/login/user/invite?code=K7Q2M9", expires: ago(-72 * 60) },
  address: { file: "CELL_NAMES_URL=https://names.example\nCELL_NAMES_LABEL=acme\nCELL_NAMES_DOMAIN=acme.cells.example\nCELL_NAMES_TOKEN=mock\n" },
  token: { token: "mock-0Jm2v8Qx41nTz7Kc5Wd9" },
};

/** Answers /v0/me/handoffs/<id>; the evidence as bytes. */
export function handoff(method: string, id: string, body: Record<string, unknown>): unknown {
  const h = all.find((x) => x.id === id);
  if (!h) throw new Refused(404, "This link does not work for you", { code: "link-ended", detail: "It ended, it was made for someone else, or it is not complete. A link works for one day and only for the person it was made for.", next: [{ text: "Ask your assistant or the agent for a new one." }] });
  if (method === "GET") return h;
  if (h.done) throw new Refused(409, "This is done already | Someone was faster. | Nothing to do here.");
  const given = Object.values((body.enter ?? {}) as Record<string, string>).filter(Boolean);
  if (h.enter.length && !given.length) throw new Refused(400, `One thing is missing | ${h.enter.join(", ")} is still empty. | Enter it first.`);
  if (given.includes("wrong")) throw new Refused(422, "The server did not take the password", { code: "refused", detail: "smtp.fastmail.com answered that the login or the password is wrong.", next: [{ text: "Check the password and enter it again." }] });
  h.done = new Date().toISOString();
  return answers[id] ?? {};
}
