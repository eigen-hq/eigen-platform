<script lang="ts">
  // Who may spend how much, one click deeper on the AI page (E-169, E-232,
  // E-283, E-284, E-492): everyone by their face with what they spent this
  // month and the limit right beside it. Nothing changes before Save. What
  // a model costs sits under it.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { obj } from "../../lib/change";
  import { newest, STALE } from "@cell/ui/newest";
  import { CURRENCY, type Who } from "../../lib/spend";
  import Failure from "../../lib/ui/Failure.svelte";
  import { zoneTime } from "../../lib/zone";
  import { groupName } from "../../lib/groupname";
  import Sheet from "../../ds/Sheet.svelte";
  import Opens from "../../ds/page/Opens.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import Tank from "../../ds/viz/Tank.svelte";
  import { moment } from "../../shell/moment.svelte";
  import Amount from "./Amount.svelte";
  import { bare } from "./askers";
  import Face from "./Face.svelte";
  import Prices from "./Prices.svelte";
  import { prefilled, type PriceField } from "./pricing";
  import { cap, keepEscape } from "./words";

  type S = components["schemas"];
  type Caps = Record<string, number | null>;
  type Form = { currency: string; monthly: number | null; agents: Caps; keys: Caps; apps: Caps; ownApps: number | null; departments: Caps; knowledge: number | null; prices: Record<string, PriceField> };
  let { models, apps, prices: open = false, onclose }: { models: S["Models"]; apps: S["App"][]; /** Opens on what a model costs. */ prices?: boolean; onclose: () => void } = $props();

  let budget = $state<S["ModelsBudgetView"] | null>(null);
  let form = $state<Form | null>(null);
  let before = $state("");
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);
  let filled = $state<string[]>([]);
  // svelte-ignore state_referenced_locally
  let showPrices = $state(open);
  // Each agent's own model, empty for the cell's (E-201).
  let agentModels = $state<Record<string, string>>({});
  let list = $state<S["ModelPriceList"]>();

  // Every provider's model may answer for the cell's (E-280).
  const chain = (fast = false) => models.providers.filter((p) => p.provider !== "cell").map((p) => (fast && p.fast) || p.model);
  const modelsOf = (m: string) => (m === "fast" ? chain(true) : m ? [m] : chain());

  const guard = newest();
  async function load() {
    try {
      const answer = await guard(api.GET("/v0/models/budget"));
      if (answer === STALE) return;
      const b = must(answer);
      const side = await Promise.allSettled([api.GET("/v0/agents").then(must), api.GET("/v0/groups").then(must), api.GET("/v0/models/keys").then(must), api.GET("/v0/models/prices").then(must)]);
      const [agents, groups, keys, prices] = side;
      missed = side.flatMap((r, i) => (r.status === "rejected" ? [["the agents", "the departments", "the keys", "the price list"][i]!] : []));
      if (agents.status === "fulfilled") agentModels = Object.fromEntries(agents.value.map((a) => [a.name, a.model && a.model !== "default" ? bare(a.model) : ""]));
      if (prices.status === "fulfilled") list = prices.value;
      // One entry per one who may have a limit, also those without one.
      const caps = (set: Record<string, number>, also: string[]): Caps => Object.fromEntries([...new Set([...Object.keys(set), ...also])].sort().map((n) => [n, set[n] || null]));
      const names = [...chain(), ...chain(true), bare(models.longContext?.model ?? ""), ...Object.keys(b.prices), ...b.spent.unpriced, ...Object.values(agentModels).flatMap(modelsOf)];
      const f: Form = {
        currency: b.currency,
        monthly: b.monthly || null,
        agents: caps(b.agents, [...Object.keys(b.spent.agents), ...Object.keys(agentModels)]),
        departments: caps(b.departments, [...Object.keys(b.spent.departments), ...(groups.status === "fulfilled" ? groups.value.filter((g) => g.kind === "department").map((g) => g.name) : [])]),
        // Apps that call models with a key of their own (needs.models).
        apps: caps(b.apps, [...Object.keys(b.spent.apps), ...apps.filter((a) => obj(a.spec.needs).models).map((a) => a.name)]),
        ownApps: b.ownApps || null,
        knowledge: b.knowledge || null,
        keys: caps(b.keys, [...Object.keys(b.spent.keys), ...(keys.status === "fulfilled" ? keys.value.map((k) => k.name) : [])]),
        // A model in the cell costs no tokens (E-211).
        prices: Object.fromEntries([...new Set(names)].filter((m) => m && !m.startsWith("cell-")).map((m) => [m, { input: b.prices[m]?.input ?? null, output: b.prices[m]?.output ?? null }])),
      };
      filled = prefilled(f.prices, f.currency, list?.prices, list?.rates);
      before = JSON.stringify(f);
      budget = b;
      form = f;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    load();
  });

  const money = (n: number) => n.toLocaleString("en", { style: "currency", currency: budget?.currency || CURRENCY, maximumFractionDigits: n !== 0 && Math.abs(n) < 10 ? 2 : 0 });
  const sign = $derived(/^[A-Za-z]{3}$/.test(form?.currency ?? "") ? (new Intl.NumberFormat("en", { style: "currency", currency: form!.currency }).formatToParts(0).find((p) => p.type === "currency")?.value ?? "") : "");

  const dirty = $derived(!!form && JSON.stringify(form) !== before);

  let saving = $state(false);
  let note = $state<{ text: string; bad?: boolean } | null>(null);
  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (!form || saving) return;
    saving = true;
    note = null;
    try {
      const f = form;
      const set = (c: Caps) => Object.fromEntries(Object.entries(c).filter((x): x is [string, number] => !!x[1]));
      const prices = Object.fromEntries(Object.entries(f.prices).flatMap(([m, p]) => (p.input != null && p.output != null ? [[m, { input: p.input, output: p.output }]] : [])));
      must(await api.PUT("/v0/models/budget", { body: { currency: f.currency, monthly: f.monthly || 0, agents: set(f.agents), keys: set(f.keys), apps: set(f.apps), ownApps: f.ownApps || 0, departments: set(f.departments), knowledge: f.knowledge || 0, prices } }));
      await load();
      note = { text: "Saved. It holds within a minute." };
      moment.show("happy");
    } catch (err) {
      note = { text: err instanceof Error ? err.message : String(err), bad: true };
    } finally {
      saving = false;
    }
  }

  type Line = { key: string; who: Who; title: string; spent: number; flag?: string; tone?: "bad" | "warn" };
  type Group = { key: "agents" | "departments" | "apps" | "keys"; title: string; note: string; lines: Line[] };
  const line = (kind: Who["kind"], title: (n: string) => string, spent: Record<string, number>, stop: string[], near: string[], said: string) => (n: string): Line => ({
    key: n, who: { kind, name: n }, title: title(n), spent: spent[n] ?? 0, ...(stop.includes(n) ? { flag: said, tone: "bad" as const } : near.includes(n) ? { flag: "nearly used", tone: "warn" as const } : {}),
  });
  const groups = $derived.by((): Group[] => {
    if (!budget || !form) return [];
    const s = budget.spent;
    const all: Group[] = [
      { key: "agents", title: "Agents", note: "Pauses at its limit", lines: Object.keys(form.agents).map(line("agent", (n) => `${cap(n)} agent`, s.agents, s.agentsReached, s.agentsNearly, "waits until next month")) },
      { key: "departments", title: "Departments", note: "Its tasks wait at the limit", lines: Object.keys(form.departments).map(line("own", groupName, s.departments, s.departmentsReached, s.departmentsNearly, "its tasks wait")) },
      { key: "apps", title: "Apps", note: "No answers at the limit; the app keeps running", lines: Object.keys(form.apps).map(line("app", (n) => apps.find((a) => a.name === n)?.title || n, s.apps, s.appsReached, s.appsNearly, "stopped until next month")) },
      { key: "keys", title: "Keys from outside", note: "No answers at the limit", lines: Object.keys(form.keys).map(line("key", (n) => `${n} key`, s.keys, s.keysReached, s.keysNearly, "stopped until next month")) },
    ];
    return all.filter((g) => g.lines.length);
  });
  const ICONS = { agents: "robot", departments: "team", apps: "apps", keys: "key" } as const;
  // A group in one line: what it spent, and who in it is at the limit.
  const stands = (g: Group) => {
    const worst = g.lines.find((l) => l.tone === "bad") ?? g.lines.find((l) => l.tone);
    return { is: worst ? worst.tone === "bad" ? `${g.lines.filter((l) => l.tone === "bad").length} at the limit` : `${g.lines.filter((l) => l.tone).length} nearly at the limit` : `${money(g.lines.reduce((n, l) => n + l.spent, 0))} so far`, tone: worst && ("warn" as const) };
  };
  const people = $derived(budget ? Object.entries(budget.spent.people).sort((a, b) => b[1] - a[1]) : []);
</script>

{#snippet bar(spent: number, cap: number | null | undefined, tone?: string)}
  {#if cap}<span class="bar"><Bar pct={(spent / cap) * 100} bad={tone === "bad"} warn={tone === "warn"} label="{money(spent)} of {money(cap)}" /></span>{/if}
{/snippet}

{#snippet rows(key: Group["key"])}
  {@const g = groups.find((x) => x.key === key)}
  {#if g && form}
    {@const f = form}
    <small>{g.note}.</small>
    {#each g.lines as l (l.key)}
      <div class="r">
        {#if g.key === "departments"}<span class="dep">{l.title.slice(0, 2).toUpperCase()}</span>{:else}<Face who={l.who} title={l.title} {apps} size={32} />{/if}
        <span class="n"><b>{l.title}</b><small class={l.tone}>{money(l.spent)} so far{l.flag ? `, ${l.flag}` : ""}</small>{@render bar(l.spent, f[g.key][l.key], l.tone)}</span>
        <Amount bind:value={() => f[g.key][l.key] ?? null, (v) => (f[g.key][l.key] = v)} label={l.title} {sign} />
      </div>
    {/each}
  {/if}
{/snippet}
{#snippet agents()}{@render rows("agents")}{/snippet}
{#snippet departments()}{@render rows("departments")}{/snippet}
{#snippet callers()}{@render rows("apps")}{/snippet}
{#snippet keys()}{@render rows("keys")}{/snippet}
{#snippet others()}
  {#if form && budget}
    {@const f = form}
    {@const s = budget.spent}
  <div class="r">
    <Face who={{ kind: "own", name: "" }} title="Own apps" size={32} />
    <span class="n"><b>Each person's own apps</b><small>{people.length ? people.slice(0, 3).map(([n, v]) => `${n} ${money(v)}${s.peopleReached.includes(n) ? ", stopped" : s.peopleNearly.includes(n) ? ", nearly" : ""}`).join(" · ") + (people.length > 3 ? ` · ${people.length - 3} more` : "") : "Closed until you set a limit"}</small></span>
    <Amount bind:value={f.ownApps} label="Each person's own apps" {sign} none="Closed" />
  </div>
  <div class="r">
    <Face who={{ kind: "search", name: "" }} title="Knowledge search" size={32} />
    <span class="n"><b>Knowledge search</b><small class:bad={s.knowledgeReached}>{s.knowledge > 0 && s.knowledge < 0.01 ? `under ${money(0.01)}` : money(s.knowledge)} so far. {s.knowledgeReached ? "Used up: it finds by words alone." : "Then it finds by words alone."}</small>{@render bar(s.knowledge, f.knowledge, s.knowledgeReached ? "bad" : "")}</span>
    <Amount bind:value={f.knowledge} label="Knowledge search" {sign} />
  </div>
  {/if}
{/snippet}

<Sheet title="Who may spend how much" icon="sliders" wide {onclose}>
  <div {@attach keepEscape}>
    {#if failed}<Failure error={failed} doing="loading the budgets" onretry={load} />{/if}
    {#if !form && !failed}<p class="sh-p">Loading them …</p>{/if}
    {#if form && budget}
      {@const f = form}
      {@const s = budget.spent}
      <form onsubmit={save}>
        {#if missed.length}<p class="sh-said">I could not read {missed.join(", ")} just now, so some may be missing. <button type="button" class="lk" onclick={load}>Try again</button></p>{/if}
        <section class="top">
          <div><small>All AI together, per month</small><b>{money(s.all)}{f.monthly ? ` of ${money(f.monthly)}` : " so far"}</b><span class:bad={s.reached}>{s.reached ? "Used up. Everything that uses AI pauses until next month." : s.nearly ? "Nearly used." : f.monthly ? "Then all AI pauses; your apps keep running." : "No limit yet."}</span></div>
          <Amount bind:value={f.monthly} label="All AI together" {sign} />
          {#if f.monthly}<div class="tank"><Tank pct={(s.all / f.monthly) * 100} bad={s.reached} height={72} label="{money(s.all)} of {money(f.monthly)}" /></div>{/if}
        </section>

        <Opens
          lines={[
            ...groups.map((g) => ({ key: g.key, icon: ICONS[g.key], name: g.title, ...stands(g), body: { agents, departments, apps: callers, keys }[g.key] })),
            { key: "else", icon: "user", name: "Everyone else", is: "own apps, search", body: others },
          ]}
        />

        <Prices bind:open={showPrices} bind:currency={f.currency} bind:prices={f.prices} bind:filled first={models.model ? bare(models.model) : ""} {list} guess={s.guess} at={budget.currency} />

        {#if dirty || note}
          <div class="go" class:bad={note?.bad} role={note?.bad ? "alert" : "status"}>
            <span>{note && (note.bad || !dirty) ? note.text : "Not saved yet"}</span>
            {#if dirty}<button type="button" class="b" disabled={saving} onclick={() => ((note = null), load())}>Discard</button><button class="b p" disabled={saving}>{saving ? "Saving …" : "Save"}</button>
            {:else}<button type="button" class="b" onclick={() => (note = null)}>Close</button>{/if}
          </div>
        {/if}
        <Tech cells={[["Counted since", `${new Date(s.since).toLocaleDateString("en", { month: "long", day: "numeric", timeZone: s.timeZone })}, ${zoneTime(s.timeZone)}`], ["Currency", budget.currency], ...Object.entries(budget.prices).map(([m, p]): [string, string] => [`${m}, per million tokens`, `${money(p.input)} in, ${money(p.output)} out`])]} />
      </form>
    {/if}
  </div>
</Sheet>

<style>
  .lk {
    border: 0;
    padding: 0;
    background: none;
    font: inherit;
    cursor: pointer;
  }
  .top {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: var(--s4);
    align-items: center;
    padding: var(--s5);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    overflow: hidden;
  }
  .top {
    margin-bottom: var(--s4);
  }
  .top > div:first-child {
    display: grid;
    gap: 4px;
  }
  .top b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  .top > div > span,
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .tank {
    grid-column: 1 / -1;
    margin: 0 calc(-1 * var(--s5)) calc(-1 * var(--s5));
  }
  .r {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) auto;
    gap: 14px;
    align-items: center;
    padding: 12px 0;
  }
  .r + .r {
    border-top: 1px solid var(--hl);
  }
  .r :global(.i),
  .dep {
    background: var(--surface);
  }
  .dep {
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border-radius: var(--r-sm);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .n {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .n b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .bar {
    max-width: 280px;
    margin-top: 2px;
  }
  .top > div > .bad,
  small.bad {
    color: var(--bad);
  }
  small.warn {
    color: var(--warn-ink);
  }
  .sh-said {
    margin-top: var(--s4);
  }
  .go {
    position: sticky;
    bottom: 8px;
    z-index: 2;
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: var(--s4);
    padding: 8px 8px 8px 20px;
    border-radius: 24px;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 500;
    line-height: 1.35;
  }
  .go.bad {
    background: var(--bad);
    color: #fff;
  }
  .go span {
    margin-right: auto;
  }
  .go .b {
    height: 32px;
    padding: 0 16px;
    border: 0;
    border-radius: var(--r-pill);
    background: transparent;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  .go .b.p {
    background: var(--bg-page);
    color: var(--ink);
  }
  @media (max-width: 720px) {
    .top {
      grid-template-columns: minmax(0, 1fr);
      justify-items: start;
    }
    .tank {
      justify-self: stretch;
    }
    .r {
      grid-template-columns: 32px minmax(0, 1fr);
    }
    .r > :global(.am) {
      grid-column: 2;
      justify-self: start;
    }
  }
</style>
