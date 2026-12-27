// Changes one part of what AI may cost. The API replaces the budget: every
// other part goes back as it is now, not as the page read it.
import { api, must } from "./api/client";
import { changed } from "./api/memory";

export async function setBudget(set: { monthly: number } | { keys: Record<string, number> }): Promise<void> {
  changed(); // nothing kept from a moment ago
  const { currency, monthly, agents, keys, apps, ownApps, departments, knowledge, prices } = must(await api.GET("/v0/models/budget"));
  must(await api.PUT("/v0/models/budget", { body: { currency, monthly, agents, keys, apps, ownApps, departments, knowledge, prices, ...set } }));
}
