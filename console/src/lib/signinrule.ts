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

/** What changed, since when and by whom; undefined while the rules are the ones set last. */
export function changedSaid(r: Rules | undefined, users: User[] | undefined, now = Date.now()) {
  const c = r?.changed;
  if (!r || !c) return;
  const u = users?.find((x) => x.username === c.by);
  const factor = r.secondFactorRequired !== c.was.secondFactorRequired;
  const since = `Since ${whenAt(c.at, now)}, by ${u ? nameOf(u) : c.by}.`;
  return {
    key: `rules-${c.at}`,
    say: !factor ? `New passwords need ${r.passwordMinLength} characters now, not ${c.was.passwordMinLength}.` : r.secondFactorRequired ? "Two-factor sign-in was made required outside the platform." : "Two-factor sign-in was turned off outside the platform.",
    why: !factor ? `${since} Changed outside the platform.` : r.secondFactorRequired ? since : `${since} A stolen password is enough to get in.`,
    yes: factor && !r.secondFactorRequired ? "Turn it back on" : "Change it back",
    said: factor && !r.secondFactorRequired ? "Two-factor sign-in is required again." : "The sign-in rules are back as they were.",
  };
}
