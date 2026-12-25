// The cases of data that may have got out (E-1263) of the made-up cell, with
// the rules of the API in short.
import type { components } from "../src/lib/api/schema";

type Case = components["schemas"]["Breach"];
const hour = 3_600_000;
const at = (hours: number) => new Date(Date.now() - hours * hour).toISOString();

type Kept = Omit<Case, "dueAt" | "advice" | "open" | "guessed">;
const cases: Kept[] = [
  { id: "3", kind: "told", state: "open", what: "I sent the list with everyone's wages to a customer by mistake.", by: "tom", knownAt: at(21), facts: [] },
  { id: "1", kind: "lost", state: "notNeeded", what: "jonas-laptop of jonas is reported lost", device: "dev-lost", knownAt: at(700), decidedAt: at(700), reason: "The disk is encrypted, so nobody can read what is on it.",
    facts: [{ says: "Its person was signed out everywhere, and the computer locks itself as soon as it is on." }, { says: "Its disk is encrypted, so nobody can read it without the password." }] },
];

function advise(b: Kept): Case["advice"] {
  const left = Date.parse(b.knownAt) + 72 * hour - Date.now();
  if (b.state === "notNeeded") return { do: "nothing", title: "Nothing is left to do", why: "It stays on file with the reason, as the law wants it." };
  if (b.state === "reported" && b.gotOut === "yes" && b.sensitive === "yes" && !b.informedAt) return { do: "inform", title: "Tell the people it is about", why: "With such data they may be harmed, so they have to hear it from you soon and in plain words: what happened, what it can mean for them, and what they can do." };
  if (b.state === "reported") return { do: "nothing", title: "Nothing is left to do", why: "If you learn more, send it to the authority. The report here takes it up." };
  if (b.gotOut === "no") return { do: "close", title: "Nobody has to be told", why: "Nobody got at people's data and none is lost, so there is no risk for them. Note it as closed, and it stays on file with this reason." };
  if (left <= 0) return { do: "report", title: "Report it today", why: "The 72 hours are over. A late report is still far better than none; the report says why it is late." };
  if (left <= 24 * hour) return { do: "report", title: "Report it now with what you know", why: "Less than a day is left. What you do not know yet can follow later, the law allows that." };
  if (b.gotOut === "yes") return b.sensitive === "yes" ? { do: "report", title: "Report it, then tell the people it is about", why: "With such data people may be harmed. The authority hears it within 72 hours, the people as soon as you can." } : { do: "report", title: "Report it to the authority", why: "People's data got out or is lost. The authority has to hear it within 72 hours of when you noticed. What you do not know yet can follow later." };
  return { do: "find", title: "Find out whether somebody got at people's data", why: "That decides whether you have to report it. If it is still not clear on the last day, report it with what you know." };
}

const ASKS: [Case["open"][number]["key"], string][] = [
  ["gotOut", "Did somebody get at people's data, or is some of it gone for good?"], ["sensitive", "Is something in it like health, bank details, passwords or identity papers?"], ["people", "Whose data is it?"],
  ["data", "Which data is it?"], ["count", "About how many people does it concern?"], ["began", "When did it happen?"], ["done", "What did you do about it?"],
];
const view = (b: Kept): Case => ({
  ...b, dueAt: new Date(Date.parse(b.knownAt) + 72 * hour).toISOString(), guessed: false, advice: advise(b),
  open: b.state === "notNeeded" || b.gotOut === "no" ? [] : ASKS.filter(([k]) => b[k] === undefined).map(([key, text]) => ({ key, text })),
});

export const breaches = () => ({
  breaches: cases.map(view).sort((a, b) => Number(a.state !== "open") - Number(b.state !== "open")),
  authorities: [{ title: "Authorities in Europe", url: "https://www.edpb.europa.eu/about-edpb/our-members_en" }, { title: "Authorities in Germany", url: "https://www.datenschutzkonferenz-online.de/datenschutzaufsichtsbehoerden.html" }],
});

export function tellBreach(what: string, by: string) {
  const b: Kept = { id: String(cases.length + 10), kind: "told", state: "open", what, by, knownAt: at(0), facts: [] };
  cases.unshift(b);
  return { id: b.id, knownAt: b.knownAt, dueAt: view(b).dueAt };
}

/** Changes a case; undefined where there is none, "why" where the reason is missing. */
export function changeBreach(id: string, said: Record<string, unknown>, by: string): Case | "why" | undefined {
  const b = cases.find((x) => x.id === id);
  if (!b) return undefined;
  const { state, reason, informed, ...facts } = said;
  if (state === "notNeeded" && !reason && advise(b).do !== "close") return "why";
  for (const [k, v] of Object.entries(facts)) if (v === "") delete (b as Record<string, unknown>)[k]; else (b as Record<string, unknown>)[k] = v;
  if (informed !== undefined) b.informedAt = informed ? at(0) : undefined;
  if (state === "open") Object.assign(b, { state, decidedAt: undefined, decidedBy: undefined, reason: undefined });
  else if (state) Object.assign(b, { state, decidedAt: at(0), decidedBy: by, reason: reason || (state === "notNeeded" ? "Nobody got at people's data, and none is lost." : undefined) });
  return view(b);
}
