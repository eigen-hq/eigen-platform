// How the person wants the console and the agents to talk to them (E-554):
// length, plain or technical words, and quiet hours, kept on their account
// through the API. The first read of tech loads them once per session; a
// failure leaves the plain default and logs. Settings (/me) reads and
// saves them and shows its own failures.
import { api, must } from "./api/client";
import type { components } from "./api/schema";
import { newest, STALE } from "@cell/ui/newest";

export type Mine = components["schemas"]["MyPreferences"];
export type Preferences = components["schemas"]["Preferences"];

let tech = $state(false);
let mine = $state<Mine>();
let asked = false;
// Steppers save on every click: only the newest answer counts.
const guard = newest();

function take(p: Mine) {
  mine = p;
  tech = p.words === "technical";
  return p;
}

export const prefs = {
  /** The person chose technical words: versions open, no glossary. */
  get tech() {
    if (!asked) {
      asked = true;
      prefs.load().catch((e: unknown) => console.error("the preferences did not load; plain words stay", e));
    }
    return tech;
  },
  set tech(v: boolean) {
    tech = v;
  },
  /** What the API answered last; undefined until it did. */
  get mine() {
    return mine;
  },
  /** Reads them again; throws what failed. */
  async load(): Promise<Mine> {
    asked = true;
    return take(must(await api.GET("/v0/me/preferences")));
  },
  /** Saves them; throws what failed. An older answer that comes late changes nothing. */
  async save(p: Preferences): Promise<void> {
    const out = await guard(api.PUT("/v0/me/preferences", { body: p }).then(must));
    if (out !== STALE) take(out);
  },
};
