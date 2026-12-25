// The languages the platform speaks to people (E-1130), each by its own name
// as somebody looks for it, and as an English sentence says it. The console
// is built once in each (i18n/plugin.ts); the API serves the page of the
// person's language by a cookie the platform's pages share, and before there
// is one by what the browser asks for.
import type { components } from "./api/schema";

export type Language = components["schemas"]["Language"];

export const LANGUAGES: [Language, string][] = [["en", "English"], ["de", "Deutsch"]];
export const LANGUAGE: Record<Language, string> = { en: "English", de: "German" };

/** The language this page was built in. */
export const LANG = (globalThis.document?.documentElement.lang ?? "en") as Language;

const kept = () => /(?:^|; )cell_lang=(\w+)/.exec(document.cookie)?.[1];

/** Keeps the person's language for every page of the platform. This page loads again to speak it; then the promise never ends. */
export function speak(l: Language): Promise<void> {
  if (kept() === l || (l === LANG && !kept())) return Promise.resolve();
  const above = location.hostname.split(".").slice(1).join(".");
  document.cookie = `cell_lang=${l}; path=/; max-age=31536000; samesite=lax${above.includes(".") ? `; domain=${above}; secure` : ""}`;
  // A browser that keeps no cookies would load for ever.
  if (l === LANG || kept() !== l) return Promise.resolve();
  location.reload();
  return new Promise(() => {});
}
