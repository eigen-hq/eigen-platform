// What the platform noticed about an app and leaves to a person: it runs, and yet
// something is not as it should be.
import type { components } from "$lib/api/schema";
import { appStands, type App } from "$lib/say";
import type { Standing } from "../../parts/Stand.svelte";

type S = components["schemas"];
export const warned = (inbox: S["Inbox"] | undefined, a: App) => (inbox?.items ?? []).filter((i) => i.app === a.name && (i.kind === "alert" || i.kind === "attack"));

/** How an app stands in the list: what is wrong with it, then what waits for a person, then whether it runs. */
export function standing(inbox: S["Inbox"] | undefined, a: App): Standing {
  const is = appStands(a);
  if (is.tone) return is;
  if (warned(inbox, a).length) return { say: "Needs a look", tone: "look" };
  if (inbox?.items.some((i) => i.app === a.name && i.kind === "change")) return { say: "Waits for your yes", tone: "look" };
  return is;
}
