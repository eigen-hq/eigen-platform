// The agents' manner in German (src/lib/soul.ts): numbers as people say
// them, and what an agent offers after it learned something.
import type { components } from "../../../src/lib/api/schema";
import { sentence } from "../../../src/lib/soul.ts";
export * from "../../../src/lib/soul.ts";

type Offer = components["schemas"]["LearningOffer"];

// As they stand before "Dinge" and "Apps". For one, a sentence says "ein" or "eine" itself.
const WORDS = ["keine", "eine", "zwei", "drei", "vier", "fünf", "sechs", "sieben", "acht", "neun", "zehn", "elf", "zwölf"];
export const word = (n: number) => WORDS[n] ?? String(n);
export const Word = (n: number) => sentence(word(n));

const times = (n: number) => (n === 1 ? "einmal" : n === 2 ? "zweimal" : `${n}-mal`);
export function offerWords(o: Offer): { title: string; question: string; why: string; yes: string; no: string; take: boolean; keep: boolean; taken: string } {
  const A = sentence(o.agent), update = o.kind === "update";
  const title = `${update ? "Updates" : "Neustarts"} durch Agent ${A}`;
  if (o.offer === "alone")
    return {
      title,
      question: `Ich würde den Agenten „${A}“ Apps allein ${update ? "aktualisieren" : "neu starten"} lassen.`,
      why: `Ein Admin hat ${times(o.count)} genehmigt. Es geht nur um das, was sich rückgängig machen lässt.`,
      yes: "Allein machen lassen",
      no: "Weiter fragen",
      take: false,
      keep: true,
      taken: `Agent ${A} ${update ? "aktualisiert Apps jetzt allein" : "startet Apps jetzt allein neu"}, wo es sich rückgängig machen lässt.`,
    };
  return {
    title,
    question: `Agent ${A} sollte vor jedem ${update ? "Update" : "Neustart"} einer App fragen.`,
    why: `Ein Admin hat es ${times(o.count)} rückgängig gemacht.`,
    yes: "Erst mich fragen",
    no: "So lassen",
    take: true,
    keep: false,
    taken: `Agent ${A} fragt dich ab jetzt zuerst.`,
  };
}
