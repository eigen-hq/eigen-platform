/**
 * Where somebody begins who looks after nothing here, as most people who were
 * invited: at their apps, which have an address of their own on a cell (E-981).
 * Nothing for whoever has a role, or asked for more than the front page, such as
 * their profile after a new password.
 */
export const appsOf = (at: Pick<Location, "hostname" | "pathname" | "search">, role?: string) =>
  role === "none" && at.pathname === "/" && !at.search && at.hostname.startsWith("console.") ? `https://start${at.hostname.slice("console".length)}/` : undefined;
