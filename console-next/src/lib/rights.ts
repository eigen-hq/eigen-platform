import type { components } from "./api/schema";
import type { App } from "./say";

type Me = components["schemas"]["Caller"] | undefined;
/** Runs the cell: may change everything here. */
export const admin = (me: Me) => me?.role === "admin";
/** What one's own app is, one changes oneself. */
export const mayChange = (me: Me, a: App) => admin(me) || (!!a.owner && a.owner === me?.username);
