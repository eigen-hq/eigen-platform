<script lang="ts">
  // Who may spend how much, one click deeper on the AI page (E-169, E-232,
  // E-283, E-284, E-492): everyone by their face with what they spent this
  // month and the limit right beside it. Nothing changes before Save. What
  // a model costs sits under it.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { obj } from "../../lib/change";
  import { newest, STALE } from "../../lib/newest";
  import type { Who } from "../../lib/spend";
  import Failure from "../../lib/ui/Failure.svelte";
  import { zoneTime } from "../../lib/zone";
  import Sheet from "../../ds/Sheet.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import "../../ds/page/sheet.css";
  import { moment } from "../../shell/moment.svelte";
  import Amount from "./Amount.svelte";
  import { bare } from "./askers";
  import Face from "./Face.svelte";
  import Prices from "./Prices.svelte";
  import { lacking, prefilled, type PriceField } from "./pricing";
  import { cap, keepEscape, pretty } from "./words";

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
  // Each agent's own model, empty for the cell's (E-201): an agent with a
  // budget needs a price for the model it calls, as the API checks it.
  let agentModels = $state<Record<string, string>>({});
  let list = $state<S["ModelPriceList"]["prices"]>();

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
      if (prices.status === "fulfilled") list = prices.value.prices;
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
      filled = prefilled(f.prices, f.currency, list);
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

  const money = (n: number) => n.toLocaleString("en", { style: "currency", currency: budget?.currency || "USD", maximumFractionDigits: n !== 0 && Math.abs(n) < 10 ? 2 : 0 });
  const sign = $derived(/^[A-Za-z]{3}$/.test(form?.currency ?? "") ? (new Intl.NumberFormat("en", { style: "currency", currency: form!.currency }).formatToParts(0).find((p) => p.type === "currency")?.value ?? "") : "");

  // The models someone with a limit calls: each needs a price, or no limit can hold.
  const bound = $derived(form ? new Set([...(form.ownApps ? [...chain(), ...chain(true)] : []), ...Object.keys(form.agents).filter((n) => n in agentModels && (form!.monthly || form!.agents[n])).flatMap((n) => modelsOf(agentModels[n]!)), ...(form.monthly ? (budget?.spent.unpriced ?? []) : [])]) : new Set<string>());
  const missing = $derived(form ? lacking(form.prices, bound) : []);
  // A price the agents wait for and the release's list just filled in waits for Save too.
  const dirty = $derived(!!form && (JSON.stringify(form) !== before || filled.some((m) => !!budget?.spent.unpriced.includes(m))));

  let saving = $state(false);
  let note = $state<{ text: string; bad?: boolean } | null>(null);
  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (!form || saving) return;
    if (missing.length) {
      showPrices = true;
      note = { text: `${missing.map(pretty).join(" and ")} ${missing.length === 1 ? "has" : "have"} no price yet. Without one I cannot tell when a limit is reached.`, bad: true };
      return;
    }
    saving = true;
    note = null;
    try {
      const f = form;
      const set = (c: Caps) => Object.fromEntries(Object.entries(c).filter((x): x is [string, number] => !!x[1]));
      const prices = Object.fromEntries(Object.entries(f.prices).flatMap(([m, p]) => (p.input != null && p.output != null ? [[m, { input: p.input, output: p.output }]] : [])));
      must(await api.PUT("/v0/models/budget", { body: { currency: f.currency.trim().toUpperCase(), monthly: f.monthly || 0, agents: set(f.agents), keys: set(f.keys), apps: set(f.apps), ownApps: f.ownApps || 0, departments: set(f.departments), knowledge: f.knowledge || 0, prices } }));
      await load();
      note = { text: "Saved. The agents keep to it from their next question, apps and keys within a minute." };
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
      { key: "agents", title: "Each agent", note: "At its limit it ends its task, and new ones wait until next month.", lines: Object.keys(form.agents).map(line("agent", (n) => `${cap(n)} agent`, s.agents, s.agentsReached, s.agentsNearly, "waits until next month")) },
      { key: "departments", title: "The agents' work for a department", note: "What agents spend on tasks for these people.", lines: Object.keys(form.departments).map(line("own", cap, s.departments, s.departmentsReached, s.departmentsNearly, "its tasks wait")) },
      { key: "apps", title: "Apps that ask by themselves", note: "At its limit an app gets no answer; the app itself keeps running.", lines: Object.keys(form.apps).map(line("app", (n) => apps.find((a) => a.name === n)?.title || n, s.apps, s.appsReached, s.appsNearly, "stopped until next month")) },
      { key: "keys", title: "Keys from outside", note: "At its limit a key gets no answer.", lines: Object.keys(form.keys).map(line("key", (n) => `${n} key`, s.keys, s.keysReached, s.keysNearly, "stopped until next month")) },
    ];
    return all.filter((g) => g.lines.length);
  });
  const people = $derived(budget ? Object.entries(budget.spent.people).sort((a, b) => b[1] - a[1]) : []);
  const pct = (spent: number, cap: number | null | undefined) => (cap ? Math.min(100, (spent / cap) * 100) : 0);
</script>

{#snippet bar(spent: number, cap: number | null | undefined, tone?: string)}
  <span class="bar {tone ?? ''}" class:none={!cap} aria-hidden="true"><i style:width="{pct(spent, cap).toFixed(0)}%"></i></span>
{/snippet}

<Sheet title="Who may spend how much" icon="sliders" wide {onclose}>
  <div {@attach keepEscape}>
    {#if failed}<Failure error={failed} doing="reading the budgets" onretry={load} />{/if}
    {#if !form && !failed}<p class="sh-p">Reading them …</p>{/if}
    {#if form && budget}
      {@const f = form}
      {@const s = budget.spent}
      <form onsubmit={save}>
        {#if missed.length}<p class="sh-said">I could not read {missed.join(", ")} just now, so some may be missing here. <button type="button" class="lk" onclick={load}>Try again</button></p>{/if}
        <section class="top">
          <div><small>All agents together, per month</small><b>{money(s.all)}{f.monthly ? ` of ${money(f.monthly)}` : " so far"}</b><span class:bad={s.reached}>{s.reached ? "Used up: their tasks wait until next month." : s.nearly ? "Nearly used." : f.monthly ? "At this limit they pause until next month. Your apps keep running." : "Without a limit they spend what their work needs."}</span></div>
          <Amount bind:value={f.monthly} label="All agents together" {sign} />
          {@render bar(s.all, f.monthly, s.reached ? "bad" : s.nearly ? "warn" : "")}
        </section>

        {#each groups as g (g.key)}
          <h3>{g.title}<small>{g.note}</small></h3>
          <div class="rows">
            {#each g.lines as l (l.key)}
              <div class="r">
                {#if g.key === "departments"}<span class="dep">{l.title.slice(0, 2).toUpperCase()}</span>{:else}<Face who={l.who} title={l.title} {apps} size={32} />{/if}
                <span class="n"><b>{l.title}</b><small class={l.tone}>{money(l.spent)} so far{l.flag ? `, ${l.flag}` : ""}</small>{@render bar(l.spent, f[g.key][l.key], l.tone)}</span>
                <Amount bind:value={() => f[g.key][l.key] ?? null, (v) => (f[g.key][l.key] = v)} label={l.title} {sign} />
              </div>
            {/each}
          </div>
        {/each}

        <h3>Everyone else</h3>
        <div class="rows">
          <div class="r">
            <Face who={{ kind: "own", name: "" }} title="Own apps" size={32} />
            <span class="n"><b>Each person's own apps</b><small>{people.length ? people.slice(0, 3).map(([n, v]) => `${n} ${money(v)}${s.peopleReached.includes(n) ? ", stopped" : s.peopleNearly.includes(n) ? ", nearly" : ""}`).join(" · ") + (people.length > 3 ? ` · ${people.length - 3} more` : "") : "One limit that holds for each person. Without one, their apps may not ask the models."}</small></span>
            <Amount bind:value={f.ownApps} label="Each person's own apps" {sign} none="Closed" />
          </div>
          <div class="r">
            <Face who={{ kind: "search", name: "" }} title="Knowledge search" size={32} />
            <span class="n"><b>Knowledge search</b><small class:bad={s.knowledgeReached}>{s.knowledge > 0 && s.knowledge < 0.01 ? `under ${money(0.01)}` : money(s.knowledge)} so far. {s.knowledgeReached ? "Used up: it finds by words alone until next month." : "At its limit it finds by words alone."}</small>{@render bar(s.knowledge, f.knowledge, s.knowledgeReached ? "bad" : "")}</span>
            <Amount bind:value={f.knowledge} label="Knowledge search" {sign} />
          </div>
        </div>

        <Prices bind:open={showPrices} bind:currency={f.currency} bind:prices={f.prices} bind:filled first={models.model ? bare(models.model) : ""} {missing} {list} />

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
  }
  .top > div {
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
  .top .bar {
    grid-column: 1 / -1;
    height: 8px;
  }
  h3 {
    margin: var(--s6) 0 var(--s2);
    font-size: var(--t-body);
    font-weight: 600;
  }
  h3 small {
    display: block;
    margin-top: 2px;
    font-weight: 400;
  }
  .rows {
    padding: 4px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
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
  .rows :global(.i),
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
    display: block;
    height: 5px;
    margin-top: 4px;
    border-radius: var(--r-pill);
    background: var(--hl);
    overflow: hidden;
  }
  .bar.none {
    height: 0;
    margin: 2px 0 0;
    border-top: 2px dotted var(--hl3);
    border-radius: 0;
    background: none;
  }
  .bar i {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--viz);
    transition: width var(--d2) var(--ease);
  }
  .bar.warn i {
    background: var(--warn);
  }
  .bar.bad i {
    background: var(--bad);
  }
  .top > div > .bad,
  small.bad {
    color: var(--bad);
  }
  small.warn {
    color: var(--warn-ink, var(--warn));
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
    .top .bar {
      width: 100%;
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
