// How a machine stands, the sides one looks at it from, and what one does with it as a whole.
import AppsIcon from "phosphor-svelte/lib/SquaresFourIcon";
import AboutIcon from "phosphor-svelte/lib/InfoIcon";
import LoadIcon from "phosphor-svelte/lib/ChartBarIcon";
import PlaceIcon from "phosphor-svelte/lib/MapPinIcon";
import OutIcon from "phosphor-svelte/lib/SignOutIcon";
import type { components } from "$lib/api/schema";
import { carry, make, Refused, send } from "$lib/api/write";
import { lasts, many, size } from "$lib/words";
import type { Deed } from "../../parts/More.svelte";
import type { Standing } from "../../parts/Stand.svelte";
import { ask } from "../../shell/asked.svelte";

export type Machine = components["schemas"]["Node"];

export const stands = (n: Machine): Standing => (n.gone ? { say: "Gone" } : !n.ready ? { say: "Not reachable", tone: "bad" } : n.leaving ? { say: "Being emptied" } : { say: "Runs", well: true });

/** The apps that run on them. */
export const running = (of: Machine[]) => [...new Set(of.flatMap((n) => n.apps))];

/** One machine and all of them together are looked at from the same sides. */
export const views = (of: Machine[]) => [
  { id: "about", label: "Overview", icon: AboutIcon },
  { id: "apps", label: "Apps", icon: AppsIcon, count: running(of).length },
  { id: "load", label: "Load", icon: LoadIcon },
  { id: "place", label: "Location", icon: PlaceIcon },
];

/** What becomes of its apps and data is worked out first, and stands in the question. */
const letGo = (n: Machine, at: HTMLElement) =>
  make(async () => {
    const plan = await send("get", "/v0/nodes/{name}/removal", { at: { name: n.name } });
    if (plan.refusal) throw new Refused({ error: `${n.name} cannot go`, detail: `${plan.refusal}.` });
    const moves = plan.apps.length ? `${many(plan.apps.length, "app")} ${plan.apps.length === 1 ? "moves" : "move"} to the other machines` : "No app runs on it";
    ask(at, {
      title: `Empty ${n.name} and let it go?`,
      text: [`${moves}${plan.data ? `, with ${size(plan.data)} of data` : ""}. It takes about ${lasts(plan.minutes)}.`, ...plan.risks].join(" "),
      yes: "Let it go",
      bad: true,
      does: () => carry(() => send("post", "/v0/nodes/{name}/removal", { at: { name: n.name } })),
    });
  });

/** The platform's own machine stays, and one that is away cannot be emptied. */
export const deeds = (n: Machine): Deed[] => (n.role === "server" || !n.ready || n.gone || n.leaving ? [] : [{ label: "Take it out", icon: OutIcon, bad: true, does: (at) => letGo(n, at) }]);
