// Whether the console opens with the first setup (E-652): a new cell does,
// until an admin is through or wants to look around first.
import { api, must } from "../lib/api/client";
import type { Setup } from "../lib/setup";

// A cell in use answers "not new" on every visit: the console then opens
// without waiting for it. A cell set up again on the same address is found
// a moment later.
const USED = "cell.setup.used";
const ASIDE = "cell.setup.aside";
let view = $state<Setup | null>(null);
let aside = $state(sessionStorage.getItem(ASIDE) === "yes");

export const setup = {
  get view() {
    return view;
  },
  /** What Start's place shows: the setup, while the cell is new. */
  get opens() {
    return !!view?.fresh && !aside;
  },
  get used() {
    return localStorage.getItem(USED) === "yes";
  },
  set(v: Setup) {
    view = v;
    if (v.fresh) localStorage.removeItem(USED);
    else localStorage.setItem(USED, "yes");
  },
  async load() {
    this.set(must(await api.GET("/v0/setup")));
  },
  /** Looks around first, for this visit; the setup itself brings it back. */
  putAside(yes: boolean) {
    aside = yes;
    if (yes) sessionStorage.setItem(ASIDE, "yes");
    else sessionStorage.removeItem(ASIDE);
  },
};
