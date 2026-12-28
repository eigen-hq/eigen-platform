// What the first setup knows and does (E-680), for all its scenes: what the
// person said, the plan made of it, the apps on their way and the people who
// join. The scenes only show it.
import { SvelteMap, SvelteSet } from "svelte/reactivity";
import { api, applied, must } from "../../lib/api/client";
import type { components, paths } from "../../lib/api/schema";
import { newest, STALE } from "@cell/ui/newest";
import { nowhere, waiting, waitsForRoom, type RoomCheck } from "../../lib/fits";
import { callOf, guests, spoken, type Guest, type Plan, type PlanApp, type PlanService } from "../../lib/onboard";
import type { StepId } from "../../lib/setup";
import { browserZone, isUTC } from "../../lib/zone";
import { setup } from "../../shell/setup.svelte";

type S = components["schemas"];
type Kept = paths["/v0/setup"]["patch"]["requestBody"]["content"]["application/json"];
const SAID = "cell.setup.said"; // a reload loses nothing that was typed
const NAMED = "cell.setup.people"; // whom they named, until each has their invite: also when the page was closed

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
  names = $state(localStorage.getItem(NAMED) ?? "");
  groups = $state.raw<S["Group"][]>([]);
  company = $state("");
  /** The name came from the person's mail address, and nobody changed it. */
  guessed = $state(false);
  zone = $state("");
  /** Asked for here, in order, and what was refused. */
  asked = $state<string[]>([]);
  /** Installs that are noted until a machine has room for them, by app: they start by themselves then. */
  held = $state.raw<Record<string, string>>({});
  /** The one rule on all they want, or on what waits: whether each has room, and what helps. */
  weighed = $state.raw<RoomCheck>();
  refused = $state<Record<string, unknown>>({});
  /** The cell's own mail server starts, to send from then on; what came of it if it did not. */
  mailStarts = $state(false);
  mailRefused = $state.raw<unknown>(null);
  loaded = $state(false);

  /** The company as people say it, "" while it has no name. */
  readonly called = $derived(spoken(this.company));
  readonly steps = $derived(setup.view?.steps ?? []);
  readonly list = $derived([...(this.plan?.apps ?? []), ...this.more]);
  readonly services = $derived(this.plan?.services ?? []);
  /** Knowledge reads the apps that can be read, unless they switch it off (E-1672). */
  reads = $state(true);
  takes = (s: PlanService) => this.flipped.get(s.name) ?? s.recommended;
  /** What they want: the apps first, then what the cell brings itself. */
  readonly wanted = $derived(this.list.filter((a) => !this.out.has(a.name)));
  /** Those it asks for: an app that says what is private in it goes in without a question, and one with pay or passwords in it is not named. */
  readonly readable = $derived(this.wanted.filter((a) => this.entry(a.name)?.readable));
  /** No room for it, by the last answer; until there is one, as the plan says. */
  readonly #tight = $derived(new Set(this.weighed ? waiting(this.weighed).map((w) => `${w.kind}/${w.name}`) : [...this.list.filter((a) => !a.fits).map((a) => `app/${a.name}`), ...this.services.filter((x) => !x.fits).map((x) => `service/${x.name}`)]));
  /** What gets set up right away, and what waits for more room. */
  readonly chosen = $derived(this.wanted.filter((a) => !this.#tight.has(`app/${a.name}`)));
  readonly waiting = $derived(this.wanted.filter((a) => this.#tight.has(`app/${a.name}`)));
  tight = (s: PlanService) => this.takes(s) && this.#tight.has(`service/${s.name}`);
  readonly here = $derived(this.apps.filter((a) => !a.owner));
  /** The jobs the shelf can do, the most asked for first: what one may tap instead of typing. */
  readonly jobs = $derived.by(() => {
    const first = ["file-storage", "calendar", "projects", "office-editing", "video-calls", "wiki", "notes", "mail", "contacts", "code"];
    const all = new Map(this.catalog.filter((e) => !e.perPerson).flatMap((e) => e.capabilities.map((j) => [j.capability, j.title] as const)));
    const rank = (id: string) => (first.indexOf(id) + 1 || 99);
    return [...all].map(([id, title]) => ({ id, title })).sort((a, b) => rank(a.id) - rank(b.id) || a.title.localeCompare(b.title));
  });
  readonly coming = $derived(this.asked.filter((n) => !this.refused[n] && !this.held[n]));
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
  readApps = async () => {
    const [apps, changes] = await Promise.all([api.GET("/v0/apps").then(must), api.GET("/v0/changes").then(must)]);
    [this.apps, this.held] = [apps, Object.fromEntries(changes.filter(waitsForRoom).map((c) => [c.app, c.name]))];
  };
  /** Keeps whom they typed; "" once all are in. */
  name(text: string) {
    this.names = text;
    if (text.trim()) localStorage.setItem(NAMED, text);
    else localStorage.removeItem(NAMED);
  }
  /** Named, and without an account yet. */
  readonly named = $derived(guests(this.names, this.users).filter((g) => !g.here));
  /**
   * An account and its invite are one step of the cell (E-1136), which ends
   * also when the page is closed. Whom no mail reaches gets a one-time
   * password, made now that somebody reads it.
   */
  async letIn(g: Guest, groups: string[]): Promise<S["Invite"]> {
    // One whose account is there already only lacks the invite.
    if (!this.users.some((u) => u.username === g.username)) {
      const u = must(await api.POST("/v0/users", { body: { username: g.username, name: g.name, email: g.email || undefined, groups, invite: true }, keepalive: true }));
      await this.readPeople();
      if (u.invite) return { mailed: true, expires: u.invite.expires };
    }
    const inv = must(await api.POST("/v0/users/{name}/invite", { params: { path: { name: g.username } } }));
    await this.readPeople();
    return inv;
  }
  readPeople = async () => void ([this.users, this.groups] = await Promise.all([api.GET("/v0/users").then(must), api.GET("/v0/groups").then(must)]));

  #room = newest();
  #last: [string[], PlanService["name"][]] = [[], []];
  /** Asks the one rule whether these have room, in their order. */
  async weigh(apps: string[], services: PlanService["name"][]) {
    this.#last = [apps, services];
    if (!apps.length && !services.length) {
      void this.#room(Promise.resolve());
      this.weighed = undefined;
      return;
    }
    try {
      const r = await this.#room(api.POST("/v0/room", { body: { apps: apps.map((catalog) => ({ catalog })), services } }));
      if (r === STALE) return;
      const x = must(r);
      // Said as the setup calls them, what an app is for; and nobody is told to stop what they just asked for.
      this.weighed = { ...x, wishes: x.wishes.map((w) => (w.kind === "app" ? { ...w, title: this.titleOf(w.name) } : w)), ways: x.ways.filter((w) => w.kind !== "pause" || !this.asked.includes(w.target ?? "")) };
    } catch (e) {
      console.error("the room was not weighed", e); // the plan's own word stands, and the install looks again
    }
  }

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
  /** One more machine is in the cell, or something made room. */
  grown = () => Promise.all([this.readApps().catch(() => {}), this.weigh(...this.#last)]);
  #take(p: Plan) {
    this.plan = p;
    this.more = this.more.filter((a) => !p.apps.some((b) => b.name === a.name));
  }

  /** From the shelf into the plan. */
  add(e: S["CatalogEntry"]) {
    this.out.delete(e.name);
    if (this.list.some((a) => a.name === e.name)) return;
    this.more = [...this.more, { name: e.name, title: e.title, usedFor: e.usedFor, memory: 0, fits: true, for: e.capabilities.slice(0, 1).map((j) => ({ ...j, words: [], because: "picked" as const })) }];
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
    // Asked for before and left out now.
    await this.drop(Object.keys(this.held).filter((n) => this.out.has(n)));
    // What no machine here can run stays out: the page said so.
    const none = new Set(waiting(this.weighed).filter(nowhere).map((w) => w.name));
    const open = ({ name: n }: { name: string }) => !this.held[n] && !none.has(n) && !this.here.some((a) => a.name === n);
    void this.install(this.chosen.filter(open).map((a) => a.name), this.waiting.filter(open).map((a) => a.name));
  }
  /**
   * Switches the cell's own services as the page showed them; one that finds
   * no room starts once there is some. Off is a no that nobody recommends
   * against again (E-797): only for what was recommended and not wanted.
   */
  async serve() {
    for (const s of this.services) {
      const mode = this.takes(s) ? "auto" : s.recommended ? "off" : undefined;
      if (!mode) continue;
      const set = s.name === "malware-scan" ? api.PUT("/v0/malware/scanner", { body: { mode } }).then(must) : api.PUT("/v0/extras/{name}", { params: { path: { name: s.name } }, body: { mode } }).then(must);
      await set.catch((e: unknown) => console.error(`${s.name} was not switched`, e)); // Machines shows how it is, and switches it
    }
  }
  /** Sends through the cell's own mail server. Its first start takes minutes (E-797), so the setup goes on meanwhile. */
  async ownMail(): Promise<boolean> {
    if (this.mailStarts) return false;
    this.mailStarts = true;
    this.mailRefused = null;
    try {
      applied(await api.PUT("/v0/mail", { body: { own: true } }));
      await setup.load();
      return true;
    } catch (e) {
      this.mailRefused = e;
      return false;
    } finally {
      this.mailStarts = false;
    }
  }
  /**
   * All at once, and also when the person closes the page right after their
   * yes. What was said to wait comes after the others: it must not take the
   * room of one that was said to fit.
   */
  async install(names: string[], after: string[] = []) {
    this.asked = [...new Set([...this.asked, ...names, ...after])];
    const one = async (name: string) => {
      delete this.refused[name];
      try {
        must(await api.POST("/v0/apps", { body: { catalog: name, reason: "picked in the first setup", whenRoom: true, knowledge: (this.reads && this.entry(name)?.readable) || undefined }, keepalive: true }));
      } catch (e) {
        this.refused[name] = e;
      }
    };
    await Promise.all(names.map(one));
    await Promise.all(after.map(one));
    await Promise.all([this.readApps(), setup.load()]).catch(() => {}); // the next look tries again
  }
  /** Takes back what waits for room. */
  async drop(names: string[]) {
    if (!names.length) return;
    for (const n of names) {
      must(await api.POST("/v0/changes/{name}/reject", { params: { path: { name: this.held[n]! } }, body: {} }));
      this.asked = this.asked.filter((x) => x !== n);
    }
    await this.readApps();
  }
}
