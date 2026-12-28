// The languages the console speaks. Both are in it (vite.config.ts); which one is
// picked before anything is drawn (public/theme.js) and stays till the page loads anew.
import type { components } from "./api/schema";
import { send } from "./api/write";

export type Language = components["schemas"]["Language"];

/** Each by its own name, as somebody looks for it. */
export const LANGUAGES: { value: Language; label: string }[] = [
  { value: "de", label: "Deutsch" },
  { value: "en", label: "English" },
];
/** The one this page speaks. */
export const LANG: Language = document.documentElement.lang === "en" ? "en" : "de";

/** Speaks another one from now on: this page, the other pages of the platform, its mails and the agents. The page loads anew where one is. */
export async function speak(to: Language) {
  if (to === LANG) return;
  const above = location.hostname.split(".").slice(1).join(".");
  document.cookie = `cell_lang=${to}; path=/; max-age=31536000; samesite=lax${above.includes(".") ? `; domain=${above}; secure` : ""}`;
  // The page speaks it even when the account did not take it just now.
  try {
    const { length, words, quietFrom, quietUntil, emergency, morning } = await send("get", "/v0/me/preferences");
    await send("put", "/v0/me/preferences", { body: { length, words, language: to, quietFrom, quietUntil, emergency, morning } });
  } catch (e) {
    console.error("The language was not kept on the account", e);
  }
  location.reload();
}
