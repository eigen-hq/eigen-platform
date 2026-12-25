// What has room and what has none, in German (src/lib/fits.ts): a service
// keeps its capital letter in the middle of a line, as in "Dateien und
// Spracheingabe".
import { nowhere, type Fit } from "../../../src/lib/fits.ts";
import { listed } from "../../../src/lib/onboard.ts";
export * from "../../../src/lib/fits.ts";

type Named = Pick<Fit, "name" | "title" | "kind">;
const called = (w: Named, i: number) => (w.kind === "service" && w.name === "mail" ? `${i ? "der" : "Der"} Mailserver` : w.title || w.name);

export const named = (x: Named[]) => listed(x.map(called));

export function roomless(waits: (Named & Pick<Fit, "code">)[]): string {
  if (waits.every((w) => w.kind === "step")) return "Der erste Server ist gerade voll.";
  return `${named(waits)} ${waits.length === 1 ? "hat" : "haben"} noch keinen ${waits.every(nowhere) ? "passenden Server" : "Platz"}.`;
}
