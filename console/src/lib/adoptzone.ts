import { api, must } from "./api/client";
import { browserZone, isUTC } from "./zone";

let adopted: Promise<void> | undefined;
/**
 * The cell takes the time zone of the first admin's browser, without
 * asking them (E-416): once a page load, on whichever page they open,
 * while none is set. A browser that says UTC (servers, privacy browsers)
 * says nothing about where the company is; the next admin's sets it.
 */
export function adoptZone(): Promise<void> {
  return (adopted ??= (async () => {
    const zone = browserZone();
    if (isUTC(zone)) return;
    try {
      const win = must(await api.GET("/v0/update-settings"));
      if (!win.timeZone) must(await api.PUT("/v0/update-settings", { body: { timeZone: zone } }));
    } catch (e) {
      // Nobody asked for it: the window stays in UTC, and Updates under
      // Security shows it and lets an admin pick the zone.
      console.warn("could not set the cell's time zone to the browser's", e);
    }
  })());
}
