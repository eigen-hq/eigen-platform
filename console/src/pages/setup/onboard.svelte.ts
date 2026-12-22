// What the first setup knows and does (E-680), for all its scenes: what the
// person said, the plan made of it, the apps on their way and the people who
// join. The scenes only show it.
import { SvelteMap, SvelteSet } from "svelte/reactivity";
import { api, must } from "../../lib/api/client";
import type { components, paths } from "../../lib/api/schema";
import { asksFor } from "../../lib/catalog";
import { newest, STALE } from "../../lib/newest";
import { callOf, room, spoken, type Plan, type PlanApp, type PlanService } from "../../lib/onboard";
import type { StepId } from "../../lib/setup";
import { browserZone, isUTC } from "../../lib/zone";
import { setup } from "../../shell/setup.svelte";

type S = components["schemas"];
type Kept = paths["/v0/setup"]["patch"]["requestBody"]["content"]["application/json"];
const SAID = "cell.setup.said"; // a reload loses nothing that was typed

export class Onboard {
  about = $state(sessionStorage.getItem(SAID) ?? "");
  picked = $state<S["Capability"][]>([]);
  plan = $state.raw<Plan>();
  /** The model, or the rule, reads all of it. */
  reading = $state(false);
  /** Left out by the person, and added from the shelf. */
  out = new SvelteSet<string>();
  more = $state.raw<PlanApp[]>([]);
  /** Services of the cell they switched themselves; the others follow the recommendation. */
  flipped = new SvelteMap<PlanService["name"], boolean>();
  catalog = $state.raw<S["CatalogEntry"][]>([]);
  apps = $state.raw<S["App"][]>([]);
  users = $state.raw<S["User"][]>([]);
  groups = $state.raw<S["Group"][]>([]);
  company = $state("");
  /** The name came from the person's mail address, and nobody changed it. */
  guessed = $state(false);
  zone = $state("");
  /** Asked for here, in order, and what was refused. */
  asked = $state<string[]>([]);
  /** Of those, the ones no machine has room for yet: they start by themselves once one has. */
  held = $state<string[]>([]);
  refused = $state<Record<string, unknown>>({});
  loaded = $state(false);

  /** The company as people say it, "" while it has no name. */
  readonly called = $derived(spoken(this.company));
  readonly steps = $derived(setup.view?.steps ?? []);
  readonly list = $derived([...(this.plan?.apps ?? []), ...this.more]);
  readonly services = $derived(this.plan?.services ?? []);
  takes = (s: PlanService) => this.flipped.get(s.name) ?? s.recommended;
  /** What they want: the apps first, then what the cell brings itself. */
  readonly wanted = $derived(this.list.filter((a) => !this.out.has(a.name)));
  readonly #fits = $derived(room([...this.wanted, ...this.services.filter(this.takes).map((s) => ({ name: `cell/${s.name}`, memory: s.memory ?? 0 }))], this.plan?.free ?? 0));
  /** What gets set up right away, and what waits for more room. */
  readonly chosen = $derived(this.wanted.filter((a) => this.#fits.has(a.name)));
  readonly waiting = $derived(this.wanted.filter((a) => !this.#fits.has(a.name)));
  tight = (s: PlanService) => this.takes(s) && !this.#fits.has(`cell/${s.name}`);
  readonly here = $derived(this.apps.filter((a) => !a.owner));
  /** The jobs the shelf can do, the most asked for first: what one may tap instead of typing. */
  readonly jobs = $derived.by(() => {
    const first = ["file-storage", "calendar", "projects", "office-editing", "video-calls", "wiki", "notes", "mail", "contacts", "code"];
    const all = new Map(this.catalog.filter((e) => !e.perPerson).flatMap((e) => e.capabilities.map((j) => [j.capability, j.title] as const)));
    const rank = (id: string) => (first.indexOf(id) + 1 || 99);
    return [...all].map(([id, title]) => ({ id, title })).sort((a, b) => rank(a.id) - rank(b.id) || a.title.localeCompare(b.title));
  });
  readonly coming = $derived(this.asked.filter((n) => !this.refused[n] && !this.held.includes(n)));
  readonly up = $derived(this.coming.filter((n) => this.isUp(n)));
  isUp = (name: string) => this.apps.find((a) => a.name === name)?.phase === "Ready";
  entry = (name: string) => this.catalog.find((e) => e.name === name);
  titleOf = (name: string) => {
    const e = this.entry(name);
    return e ? callOf(e) : (this.apps.find((a) => a.name === name)?.title ?? name);
  };

  async load() {
    const [catalog, apps, users, groups, company, settings] = await Promise.all([
      api.GET("/v0/catalog").then(must), api.GET("/v0/apps").then(must), api.GET("/v0/users").then(must), api.GET("/v0/groups").then(must), api.GET("/v0/company").then(must), api.GET("/v0/update-settings").then(must), setup.load(),
    ]);
    [this.catalog, this.apps, this.users, this.groups, this.zone] = [catalog, apps, users, groups, settings.timeZone || (isUTC(browserZone()) ? "" : browserZone())];
    if (!this.loaded) {
      const guess = this.steps.find((s) => s.id === "company")?.suggestion ?? "";
      this.company = company.name || guess;
      this.guessed = !company.name && !!guess;
    }
    this.loaded = true;
    if (this.about || this.picked.length) void this.look().catch(() => {});
  }
  readApps = async () => void (this.apps = must(await api.GET("/v0/apps")));
  readPeople = async () => void ([this.users, this.groups] = await Promise.all([api.GET("/v0/users").then(must), api.GET("/v0/groups").then(must)]));

  #latest = newest();
  /** Reads what is typed so far, by the rule alone: it answers while one types. */
  async look() {
    sessionStorage.setItem(SAID, this.about);
    if (!this.about.trim() && !this.picked.length) {
      this.#latest(Promise.resolve());
      this.plan = undefined;
      return;
    }
    const p = await this.#latest(api.POST("/v0/setup/plan", { body: { about: this.about, jobs: this.picked, quick: true } }));
    if (p !== STALE) this.#take(must(p));
  }
  /** Reads all of it, with the model where the cell has one. */
  async read() {
    this.reading = true;
    try {
      const p = await this.#latest(api.POST("/v0/setup/plan", { body: { about: this.about, jobs: this.picked } }));
      if (p !== STALE) this.#take(must(p));
    } finally {
      this.reading = false;
    }
  }
  /** One more machine is in the cell: before the yes the plan is weighed again, after it the cell starts what waited. */
  grown = () => (this.asked.length ? this.readApps() : this.plan ? this.read() : Promise.resolve()).catch(() => {});
  #take(p: Plan) {
    this.plan = p;
    this.more = this.more.filter((a) => !p.apps.some((b) => b.name === a.name));
  }

  /** From the shelf into the plan; what it asks for is in its manifest. */
  async add(e: S["CatalogEntry"]) {
    this.out.delete(e.name);
    if (this.list.some((a) => a.name === e.name)) return;
    let memory = 0;
    try {
      memory = asksFor(must(await api.GET("/v0/catalog/{name}", { params: { path: { name: e.name } } })).manifest);
    } catch {
      // The install itself looks at the room again.
    }
    if (!this.list.some((a) => a.name === e.name)) this.more = [...this.more, { name: e.name, title: e.title, usedFor: e.usedFor, memory: memory || 128 * 2 ** 20, fits: true, for: e.capabilities.slice(0, 1).map((j) => ({ ...j, words: [], because: "picked" as const })) }];
  }

  keep = async (body: Kept) => setup.set(must(await api.PATCH("/v0/setup", { body })));
  put = (step: StepId, state: "later" | "skipped") => this.keep({ step, state });

  #noted = "";
  /** The one yes: the name, what they said for every agent to know, and the apps. */
  async begin() {
    const name = this.company.trim();
    if (name) await api.PUT("/v0/company", { body: { name } }).then(must);
    await this.keep({ started: true });
    const about = this.about.trim();
    if (about && about !== this.#noted) {
      this.#noted = about;
      // Without it the setup goes on; the agents then ask when they need to know.
      await api.POST("/v0/context", { body: { title: `What ${name || "the company"} does`, body: about, readers: ["*"] } }).then(must).catch((e: unknown) => console.error("what the company does was not kept", e));
    }
    void this.serve();
    this.held = this.waiting.map((a) => a.name);
    void this.install(this.wanted.map((a) => a.name));
  }
  /** Switches the cell's own services as the page showed them; one that finds no room starts once there is some. */
  async serve() {
    for (const s of this.services) {
      const mode = this.takes(s) ? "auto" : "off";
      const set = s.name === "malware-scan" ? api.PUT("/v0/malware/scanner", { body: { mode } }).then(must) : api.PUT("/v0/extras/{name}", { params: { path: { name: s.name } }, body: { mode } }).then(must);
      await set.catch((e: unknown) => console.error(`${s.name} was not switched`, e)); // Machines shows how it is, and switches it
    }
  }
  async install(names: string[]) {
    this.asked = [...new Set([...this.asked, ...names])];
    for (const name of names) {
      delete this.refused[name];
      try {
        must(await api.POST("/v0/apps", { body: { catalog: name, reason: "picked in the first setup" } }));
      } catch (e) {
        this.refused[name] = e;
      }
    }
    await Promise.all([this.readApps(), setup.load()]).catch(() => {}); // the next look tries again
  }
}
