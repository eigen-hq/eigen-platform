// Someone on their way to another company's page for a login (E-1520): that
// takes longer than one look at ours. Who comes back, in whichever tab, finds
// the fields open and not the way there again.
const KEY = "cell.fetching.";
const LASTS = 24 * 3600_000;

/** They went there within the last day, or said that they have it already. */
export const fetching = (id: string, now = Date.now()): boolean => now - Number(localStorage.getItem(KEY + id) ?? 0) < LASTS;
export const fetches = (id: string, now = Date.now()) => localStorage.setItem(KEY + id, String(now));
/** It is here, or put off. */
export const fetched = (...ids: string[]) => ids.forEach((id) => localStorage.removeItem(KEY + id));

/** The field got its value in one go, from the clipboard or a password manager, and not letter by letter. */
export const pasted = (before: string, now: string) => now.trim().length - before.trim().length >= 8;
