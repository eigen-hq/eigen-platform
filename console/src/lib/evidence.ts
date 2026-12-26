// Audit evidence (E-607): the period a person picks, the answer at the top,
// and the package's download, shared by the page and the agent's block.
import type { IconName } from "@cell/ui/icons";
import { api, must } from "./api/client";
import { saveAnswer } from "./save";
import type { components } from "./api/schema";
import { Word } from "./layers";
import { day, dayIn } from "./time";

export type Summary = components["schemas"]["EvidenceSummary"];
export type Section = components["schemas"]["EvidenceSection"];

export type Span = "7" | "30" | "90" | "365" | "own";
export const SPANS: [Span, string][] = [
  ["7", "7 days"],
  ["30", "30 days"],
  ["90", "Quarter"],
  ["365", "Year"],
  ["own", "Other"],
];

/** The first moment of the last days. */
export const sinceDays = (days: number, now = Date.now()) => new Date(now - days * 86_400_000).toISOString();

/** A period of two days the person picked (yyyy-mm-dd, their days): the first day's first moment to the last day's end. Null when it is no period. */
export function ownPeriod(from: string, to: string): { since: string; until: string } | null {
  const a = new Date(`${from}T00:00:00`), b = new Date(`${to}T00:00:00`);
  if (Number.isNaN(+a) || Number.isNaN(+b) || b < a) return null;
  b.setDate(b.getDate() + 1);
  return { since: a.toISOString(), until: b.toISOString() };
}

export const ICONS: Record<Section["key"], IconName> = { changes: "log", audit: "eye", backups: "backup", incidents: "bell", access: "key", patches: "up", vulnerabilities: "shield" };

/** The answer at the top: the proof is ready, what is not covered, and how much to fix. */
export function headOf(s: Summary) {
  const gaps = s.sections.reduce((n, x) => n + x.gaps.length, 0);
  const done = s.sections.filter((x) => x.state === "covered").length;
  const missing = s.sections.filter((x) => x.state === "missing").map((x) => x.title.toLowerCase());
  return {
    title: "Your proof is ready.",
    // Ready is ready: what is open is what they will be asked about, no reason to wait (E-1331).
    sub: gaps ? `You can hand it over now. ${gaps === 1 ? "One thing in it is" : `${Word(gaps)} things in it are`} still open, and the auditor may ask about ${gaps === 1 ? "it" : "them"}. Below you see how to close ${gaps === 1 ? "it" : "them"}.${missing.length ? ` Not recorded yet: ${missing.join(", ")}.` : ""}` : `${Word(done)} of ${Word(s.sections.length).toLowerCase()} parts ${done === 1 ? "is" : "are"} complete${missing.length ? `. Not recorded yet: ${missing.join(", ")}` : ""}.`,
    gaps,
  };
}

/** A period in words, such as "Tue 22 Sept to today". */
export const periodWords = (s: Summary) => `${day(s.since)} to ${dayIn(s.until)}`;

/** The pill of a part: complete, how many to fix, or not yet. */
export const stateWord = (x: Section) => (x.state === "covered" ? "Complete" : x.state === "gaps" ? `${x.gaps.length} open` : "Not yet");

/** The fact a part is known by, its first number. */
export function lead(x: Section): string {
  const f = x.facts[0];
  if (f?.count) return `${f.count} ${labelFor(f)}`;
  if (x.key === "incidents") return "nothing broke";
  // Nobody can tell from an empty count whether that is good: it is said. The third number of the updates is what waits now (evidence.go).
  if (x.key === "patches" && x.state === "covered") return x.facts[2]?.count ? "none was due, the next ones come by themselves" : "all is up to date, none was needed";
  return x.key === "vulnerabilities" ? "the first check comes tonight" : "nothing to show for this time yet";
}

/** A fact's label for its number: "backups failed" of one is "backup failed". Only English has all of it in small letters. */
export const labelFor = (f: { count: number; label: string }) => (f.count !== 1 || /\p{Lu}/u.test(f.label) || /^(unused|without|waiting|rolled)/.test(f.label) ? f.label : f.label.replace(/^people\b/, "person").replace(/\b([a-z]{2,})s\b/, "$1"));

/** Makes the package and hands it to the browser to save; answers its file name and fingerprint. */
export async function downloadEvidence(since: string, until?: string): Promise<{ file: string; fingerprint: string }> {
  const r = await api.POST("/v0/evidence", { body: { since, until }, parseAs: "blob" });
  const file = saveAnswer(r.response, must(r) as unknown as Blob, "evidence.zip");
  return { file, fingerprint: r.response.headers.get("X-Evidence-Fingerprint") ?? "" };
}

/** A fingerprint short enough to read aloud: its start and its end. */
export const shortPrint = (f: string) => {
  const h = f.replace(/^sha256:/, "");
  return h.length > 16 ? `${h.slice(0, 8)} ... ${h.slice(-8)}` : h;
};
