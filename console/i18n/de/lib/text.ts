// Counting in German: the plural of a noun is no "s", so its words hold both
// forms where the code names only one: plural(n, "Agent|Agenten").
import { sentenceEnd as end } from "../../../src/lib/text.ts";
export * from "../../../src/lib/text.ts";

/** A label in the middle of a line keeps its capital, as every noun does. */
export const inside = (label: string) => label;

// The dot in "12. November" and "27. Nov. 14:02" belongs to the day and ends no sentence.
const goesOn = (t: string, at: number) =>
  (/\b\d{1,2}\.$/.test(t.slice(0, at)) && /^\s+(Jan|Feb|März|Apr|Mai|Jun|Jul|Aug|Sep|Okt|Nov|Dez)/.test(t.slice(at))) || (/\b\d{1,2}\. \p{L}+\.$/u.test(t.slice(0, at)) && /^\s+\d/.test(t.slice(at)));
export function sentenceEnd(t: string, ends = ".!?", from = 1): number {
  let at = end(t, ends, from);
  while (goesOn(t, at)) at = end(t, ends, at + 1);
  return at;
}

export const plural = (n: number, one: string, many?: string) => {
  const [a = "", b = a] = one.split("|");
  return `${n} ${n === 1 ? a : (many ?? b)}`;
};
