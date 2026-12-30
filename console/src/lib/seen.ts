// Where the person was last, in this browser: the search offers it first (E-1824).
const KEY = "cell-seen", MOST = 8;
export function seen(): string[] {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(KEY) ?? "[]");
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === "string") : [];
  } catch {
    return [];
  }
}
export const sees = (path: string) => {
  try {
    localStorage.setItem(KEY, JSON.stringify([path, ...seen().filter((x) => x !== path)].slice(0, MOST)));
  } catch {
    // A browser that keeps nothing: the search offers the rest.
  }
};
