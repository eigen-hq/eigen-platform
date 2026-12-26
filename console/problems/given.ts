// What several situations need. More of it is in ../stories/people.ts: open,
// has, within, ask, api, lever, fill, machine, mailsTo.
import type { Browser } from "@playwright/test";
import { anna, api, ask, has, open, phaseOf, removeApp, type Person } from "../stories/people.ts";

/** A page of this person, whom the platform speaks German to from now on. */
export const german = (browser: Browser, who: Person) => speaks(browser, who, "de");
export async function speaks(browser: Browser, who: Person, tongue: "de" | "en") {
  const page = await open(browser, who);
  const { length, words, quietFrom, quietUntil, emergency, language } = await ask(page, "GET", "/v0/me/preferences");
  if (language !== tongue) await ask(page, "PUT", "/v0/me/preferences", { length, words, quietFrom, quietUntil, emergency, language: tongue });
  return page;
}

/** They have not asked the agents anything yet: what an earlier run said stands in nobody's way, and helps nobody. What somebody else is asking right now stays. */
export async function silent(browser: Browser, who: Person) {
  const page = await open(browser, who);
  for (const { name, requester } of await ask<{ name: string; requester: { kind: string; name: string } }[]>(page, "GET", "/v0/tasks"))
    if (requester.kind !== "Human" || requester.name === who.id) await api(page, "DELETE", `/v0/tasks/${name}`);
}

/** The company has just got this app, with nothing in it: for a situation an earlier run would give away. Problems of one app run one after the other. */
export async function anew(browser: Browser, name: string) {
  const page = await open(browser, anna);
  if (await phaseOf(page, name)) await removeApp(page, name);
  await has(browser, name);
}
