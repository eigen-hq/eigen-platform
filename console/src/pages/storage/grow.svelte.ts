// The way to more room (E-660), for every page where something does not fit:
// one more machine, booked at the cell's host where it sells them, else any
// server that joins with a key. Whoever asked for it stays where they are;
// the machine is found here once it is in the cell.
import { untrack } from "svelte";
import { api, must } from "../../lib/api/client";
import type { components } from "../../lib/api/schema";
import { money } from "../../lib/deploy";

type S = components["schemas"];

export class Grow {
  plan = $state.raw<S["Hosting"]["plan"]>();
  cap = $state.raw<S["Capacity"]>();
  booked = $state.raw<S["Bookings"]>();
  failed = $state.raw<unknown>(null);
  join = $state.raw<S["Join"] | null>(null);
  joined = $state.raw<S["Node"]>();
  /** What it has to have at least, in bytes, where somebody knows. */
  need = $state.raw<{ memory?: number; disk?: number }>({});
  /** Its sheet stands open. */
  open = $state(false);
  loaded = $state(false);
  #before: string[] = [];
  #here: (name: string) => void;

  /** One that was bought and is not in the cell yet. */
  readonly coming = $derived((this.booked?.machines ?? []).find((x) => !["joined", "leaving", "left", "failed"].includes(x.state)));
  /** A machine is on its way: nobody has to ask for one. */
  readonly arriving = $derived(!!this.coming || !!this.join);
  /** What one costs, as the host says it; "" where nobody sells one. */
  readonly price = $derived(this.plan?.machine ? `${money(this.plan.machine.price, this.plan.machine.currency)} a month` : "");
  /** A host that sells no machines from here has a page for it. */
  readonly href = $derived(this.plan && !this.plan.books ? this.plan.url : undefined);

  constructor(here: (name: string) => void) {
    this.#here = here;
    $effect(() => {
      void untrack(() => this.look());
      // Quickly while one is on its way or may be bought this minute.
      const t = setInterval(() => document.hidden || void this.look(), this.open || this.arriving || this.booked?.asked ? 5000 : 60_000);
      return () => clearInterval(t);
    });
  }

  async start(need: { memory?: number; disk?: number } = {}) {
    this.need = { memory: need.memory, disk: need.disk };
    this.open = true;
    if (this.plan?.books || this.join) return;
    this.joined = undefined;
    try {
      [this.#before, this.cap] = await Promise.all([api.GET("/v0/nodes").then(must).then((n) => n.map((x) => x.name)), api.GET("/v0/capacity").then(must)]);
    } catch (e) {
      this.failed = e;
    }
  }

  async look() {
    try {
      this.plan ??= must(await api.GET("/v0/hosting")).plan;
      this.loaded = true;
      if (this.plan?.books) {
        const was = this.coming?.id;
        this.booked = must(await api.GET("/v0/bookings"));
        const m = was && this.booked.machines.find((x) => x.id === was && x.state === "joined");
        if (m) this.#here(m.name);
      } else if (this.join) {
        const m = must(await api.GET("/v0/nodes")).find((x) => !this.#before.includes(x.name));
        if (m) {
          [this.joined, this.join] = [m, null];
          this.#here(m.name);
        }
      }
      this.failed = null;
    } catch (e) {
      this.failed = e;
    }
  }
}
