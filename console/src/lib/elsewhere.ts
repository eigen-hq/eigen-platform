// What a person does at another company's site (E-1870): the API says it, with
// the platform's own values; here it becomes something to send on. No company
// is named and nothing links to one: their pages change.
import type { components, operations } from "./api/schema";

export type Step = components["schemas"]["StepElsewhere"];
export type StepName = operations["getStepElsewhere"]["parameters"]["path"]["step"];
export type Entry = NonNullable<Step["entries"]>[number];

/** Entries that still have to be made. */
export const open = (s: Step): Entry[] => (s.entries ?? []).filter((e) => e.state !== "done");

const lines = (e: Entry) => [...(e.for ? [e.for] : []), ...e.fields.map((f) => `${f.label}: ${f.whole ?? f.value}`), ...(e.note ? [e.note] : [])].join("\n");
const list = (s: Step) => open(s).map(lines).join("\n\n");

/** The step as a message to whoever looks after it. */
export function forOther(s: Step): string {
  return [`Can you do this for us? ${s.title}`, s.why, list(s) || (s.bring ? ["Please send me:", ...s.bring.filter((b) => !secret(b)).map((b) => `${b.label} (${b.like})`)].join("\n") : ""), s.bring?.some(secret) ? "Please give me passwords and keys in person or through a password manager, not by mail." : ""].filter(Boolean).join("\n\n");
}
const secret = (b: { label: string }) => /password|passwort|secret|^key$|^schlüssel$/i.test(b.label);

/** The step as a question to any AI, for whoever has none here yet. It holds nothing secret. */
export function forAI(s: Step): string {
  return [
    `I run my company's software on a server of my own and have never done this: ${s.title}`,
    `What it is for: ${s.why}`,
    `Where it is done: ${s.where}`,
    s.keeper ? `The name servers there belong to ${s.keeper}.` : "",
    `What it is called there: ${s.called.join(", ")}`,
    list(s) ? `What I have to enter:\n${list(s)}` : "",
    s.bring ? `What I need from there: ${s.bring.map((b) => b.label).join(", ")}` : "",
    "First ask me which company it is. Then lead me there one click at a time and wait for my answer each time. If something looks different, ask me what I see. Never ask me for a password or a key.",
  ]
    .filter(Boolean)
    .join("\n\n");
}
