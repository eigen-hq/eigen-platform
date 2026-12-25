// The languages in German (src/lib/languages.ts). In the list each keeps its
// own name, "English" as well; in a sentence it is "auf Englisch". The same
// word in English, so words alone cannot tell the two apart.
import type { Language } from "../../../src/lib/languages.ts";
export * from "../../../src/lib/languages.ts";

export const LANGUAGE: Record<Language, string> = { en: "Englisch", de: "Deutsch" };
