// What a person writes, kept in this tab until it is sent (E-1056): a page
// that loads again, for a new sign-in or a newer console after an update,
// gives it back. Per person, gone with the tab and with their sign-out.
// Never for a password or key.
const PREFIX = "cell.draft.";

/** What was written under key; "" for nothing. */
export const recall = (key: string) => sessionStorage.getItem(PREFIX + key) ?? "";

/** Keeps text under key; an empty one is over. */
export function keep(key: string, text: string) {
  try {
    if (text) sessionStorage.setItem(PREFIX + key, text);
    else sessionStorage.removeItem(PREFIX + key);
  } catch {
    // A full store: it stays in the page as before.
  }
}

/** The box of a conversation: at the dock, a band or a page, about a task or a place. */
export const boxOf = (who: string | undefined, at: string, about: string) => `${who} ${at} ${about}`;

/** Drops all of it: whoever sits here next has their own words. */
export function forgetDrafts() {
  for (const k of Object.keys(sessionStorage)) if (k.startsWith(PREFIX)) sessionStorage.removeItem(k);
}
