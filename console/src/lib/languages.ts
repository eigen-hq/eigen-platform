// The languages the platform speaks to people (E-1130), each by its own name
// as somebody looks for it, and as an English sentence says it.
import type { components } from "./api/schema";

export type Language = components["schemas"]["Language"];

export const LANGUAGES: [Language, string][] = [["en", "English"], ["de", "Deutsch"]];
export const LANGUAGE: Record<Language, string> = { en: "English", de: "German" };
