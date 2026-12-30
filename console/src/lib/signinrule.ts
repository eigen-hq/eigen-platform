// The sign-in rules somebody changed past the platform (E-1783): what an
// agent says of it, and the way back.
import { api, must } from "./api/client";
import type { components } from "./api/schema";
import { whenAt } from "./time";
import { nameOf, type User } from "./team";

export type Rules = components["schemas"]["LoginPolicyNow"];

/** Sets both rules; what the page read may hold more. */
export const setRules = async (r: Pick<Rules, "secondFactorRequired" | "passwordMinLength">): Promise<Rules> =>
  must(await api.PUT("/v0/login-policy", { body: { secondFactorRequired: r.secondFactorRequired, passwordMinLength: r.passwordMinLength } }));

export const readRules = async (): Promise<Rules> => must(await api.GET("/v0/login-policy"));

/** What changed, since when and by whom; undefined while the rules are the ones set last. */
export function changedSaid(r: Rules | undefined, users: User[] | undefined, now = Date.now()) {
  const c = r?.changed;
  if (!r || !c) return;
  const u = users?.find((x) => x.username === c.by);
  const since = `Since ${whenAt(c.at, now)}, by ${u ? nameOf(u) : c.by}.`;
  const on = r.secondFactorRequired, n = r.passwordMinLength, before = c.was.passwordMinLength;
  const key = `rules-${c.at}`;
  // What the platform sets itself; anything else only goes back.
  const settable = n >= 8 && n <= 128;
  const back = { yes: "Change it back", said: "The sign-in rules are back as they were." };
  if (on === c.was.secondFactorRequired) return { key, settable, ...back, say: `New passwords need ${n} characters now, not ${before}.`, why: `${since} Changed outside the platform.` };
  if (n !== before)
    return { key, settable, ...back, say: "The sign-in rules were changed outside the platform.",
      why: on ? `${since} Two-factor sign-in is required, and new passwords need ${n} characters, not ${before}.` : `${since} Two-factor sign-in is off, and new passwords need ${n} characters, not ${before}.` };
  if (on) return { key, settable, ...back, say: "Two-factor sign-in was made required outside the platform.", why: since };
  return { key, settable, say: "Two-factor sign-in was turned off outside the platform.", why: `${since} A stolen password is enough to get in.`, yes: "Turn it back on", said: "Two-factor sign-in is required again." };
}
