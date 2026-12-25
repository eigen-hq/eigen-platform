// What several situations need. More of it is in ../stories/people.ts: open,
// has, within, ask, api, lever, fill, machine, mailsTo.
import type { Browser } from "@playwright/test";
import { ask, open, type Person } from "../stories/people.ts";

/** A page of this person, whom the platform speaks German to from now on. */
export async function german(browser: Browser, who: Person) {
  const page = await open(browser, who);
  const { length, words, quietFrom, quietUntil, emergency, language } = await ask(page, "GET", "/v0/me/preferences");
  if (language !== "de") await ask(page, "PUT", "/v0/me/preferences", { length, words, quietFrom, quietUntil, emergency, language: "de" });
  return page;
}
