import { key, own, shareAmong } from "./appcolor.ts";

// Two apps that would share a color take the next free one, as long as there
// is one. Kept in the browser, so nothing changes its color while a page loads.
const KEPT = "app-colors";
function kept(): Record<string, number> {
  try {
    return (JSON.parse(localStorage.getItem(KEPT) ?? "{}") as Record<string, number>) ?? {};
  } catch {
    return {};
  }
}
let given = $state.raw<Record<string, number>>(kept());

/** The cell's apps without a logo, as soon as they are known. */
export function settle(apps: { name: string; title?: string }[]) {
  const next = shareAmong(apps), said = JSON.stringify(next);
  if (said === JSON.stringify(given)) return;
  given = next;
  try {
    localStorage.setItem(KEPT, said);
  } catch {
    // Without a store the colors are worked out again on the next page.
  }
}

/** Which of the colors a name has. */
export const hueOf = (title: string): number => given[key(title)] ?? own(title);
