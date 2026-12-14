<script lang="ts">
  // AI (E-552): what AI costs this month against the budget, which models
  // answer and from where, what uses them, and what leaves the cell. The
  // settings the design has no screen for (keys from outside, prices, each
  // agent's budget, models in the cell) sit one click deeper.
  import { api, ApiError, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { modelLogo } from "../../lib/aimodels";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { cover, month, step, who, whoKey, type Who } from "../../lib/spend";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Stepper from "../../ds/page/Stepper.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Flow, { type FlowBand, type FlowNode } from "../../ds/viz/Flow.svelte";
  import House from "../../ds/viz/House.svelte";
  import MonthChart from "../../ds/viz/Month.svelte";
  import Use from "../../ds/viz/Use.svelte";
  import OrgModels from "../../views/OrgModels.svelte";
  import MCPServers from "../../views/MCPServers.svelte";
  import ProviderDrawer from "../../views/ProviderDrawer.svelte";
  import RemoteAgents from "../../views/RemoteAgents.svelte";
  import type { PageProps } from "../page";
  import { cap, keepEscape, lastLine, Word } from "./words";

  type S = components["schemas"];
  type Provider = S["ModelProviderView"];
  type Data = {
    models: S["Models"];
    spend: S["ModelsSpend"];
    budget: S["ModelsBudgetView"];
    usage?: S["ModelsUsage"];
    tokens?: S["ModelsTokens"];
    cell?: S["CellModel"][];
    people?: S["AssistantsOverview"];
    remote?: S["RemoteAgent"][];
    mcp?: S["MCPServer"][];
    apps?: S["App"][];
    actions?: S["ActionPage"];
  };

  let { admin, onnavigate }: PageProps = $props();

  let d = $state<Data | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);

  // What each part is, for the line that says what could not be read.
  type Part = [keyof Data, string, () => Promise<{ data?: unknown; error?: unknown; response: Response }>];
  const parts: Part[] = [
    ["usage", "which model answered whom", () => api.GET("/v0/models/usage")],
    ["tokens", "the use per day", () => api.GET("/v0/models/tokens")],
    ["cell", "the models in your cell", () => api.GET("/v0/models/cell")],
    ["people", "everyone's assistants", () => api.GET("/v0/assistants")],
    ["remote", "the outside agents", () => api.GET("/v0/remote-agents")],
    ["mcp", "the outside tools", () => api.GET("/v0/mcp-servers")],
    ["apps", "the apps", () => api.GET("/v0/apps")],
    ["actions", "the latest change", () => api.GET("/v0/actions", { params: { query: { limit: 200 } } })],
  ];
  async function load() {
    try {
      const [models, spend, budget] = await Promise.all([api.GET("/v0/models").then(must), api.GET("/v0/models/spend").then(must), api.GET("/v0/models/budget").then(must)]);
      const got = await Promise.allSettled(parts.map(([, , p]) => p().then(must)));
      const next: Record<string, unknown> = { models, spend, budget };
      const lost: string[] = [];
      got.forEach((r, i) => {
        if (r.status === "fulfilled") next[parts[i]![0]] = r.value;
        // A part the person may not read is left out; any other failure is said.
        else if (!(r.reason instanceof ApiError && r.reason.problem.code === "forbidden")) lost.push(parts[i]![1]);
      });
      d = next as Data;
      missed = lost;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  const reload = coalesce(load);
  $effect(() => {
    reload.run();
    const t = setInterval(reload.run, 60000);
    return () => (clearInterval(t), reload.stop());
  });

  // Amounts in the budget's currency, cents only where they matter.
  const cur = $derived(d?.budget.currency || d?.spend.currency || "USD");
  const money = (v: number) => new Intl.NumberFormat("en", { style: "currency", currency: cur, maximumFractionDigits: v !== 0 && Math.abs(v) < 10 ? 2 : 0 }).format(v);

  // The month: the budget bounds the agents' part, so with a budget the
  // picture is theirs; without one it is everything.
  const monthly = $derived(d?.budget.monthly ?? 0);
  const bounded = $derived(monthly > 0);
  const m = $derived(d ? month(d.spend, bounded ? "agents" : "all") : null);
  const total = $derived(d ? month(d.spend, "all") : null);
  const zone = $derived(d?.spend.timeZone || "UTC");
  const dayOf = (iso: string | undefined, o: Intl.DateTimeFormatOptions) => (iso ? new Date(iso).toLocaleDateString("en", { ...o, timeZone: zone }) : "");
  const first = $derived(d?.spend.thisMonth[0]?.day);
  const name = $derived(dayOf(first, { month: "long" }));
  const lastName = $derived(dayOf(d?.spend.lastMonth[0]?.day, { month: "long" }));
  // The month after: the length of this one past its first day.
  const nextName = $derived(first && m ? dayOf(new Date(Date.parse(first) + (m.length + 0.5) * 864e5).toISOString(), { month: "long" }) : "next month");
  const others = $derived(bounded && m && total ? total.now - m.now : 0);

  const reached = $derived(!!d?.budget.spent.reached);
  // Agents with a budget wait while a model they use has no price.
  const stuck = $derived(bounded && !!d?.budget.spent.unpriced.length);
  const over = $derived(bounded && !!m && m.end !== undefined && m.end > monthly);
  const nearly = $derived(!!d?.budget.spent.nearly && !reached);
  const none = $derived(!!d && !d.models.configured && !d.models.pending);
  const dot = $derived<"" | "warn" | "bad">(none || reached || stuck ? "bad" : over || nearly ? "warn" : "");
  $effect(() => dots.set("/ai", dot || undefined));

  const head = $derived.by(() => {
    if (!d || !m) return null;
    const unpriced = d.budget.spent.unpriced;
    if (none) return { title: "No AI model is set up yet.", sub: "The agents wait until one is. Add a provider under Which models answer; it takes a minute." };
    if (d.models.pending) return { title: "A new model is starting.", sub: `I am switching to ${d.models.model}. The agents wait until it runs, about a minute.`, acting: true };
    if (reached) return { title: "The agents' budget is used up.", sub: `They spent ${money(m.now)} of ${money(monthly)} and pause until ${nextName}. Your apps keep running.` };
    if (stuck) return { title: "The agents wait for a price.", sub: `${unpriced.join(", ")} ${unpriced.length === 1 ? "has" : "have"} no price, so I cannot count what ${unpriced.length === 1 ? "it costs" : "they cost"}. Agents with a budget wait until then.` };
    const besides = others >= 0.01 ? ` Apps and assistants spent ${money(others)} on top.` : "";
    if (bounded) {
      const pace = m.end !== undefined ? `At this pace they end ${name} near ${money(m.end)}, ${over ? "over it" : "within it"}.` : `Too early in ${name} to say where it ends.`;
      return { title: `${money(m.now)} of ${money(monthly)} used.`, sub: `The agents' budget for ${name}. ${pace}${besides}` };
    }
    return { title: `${money(m.now)} spent on AI in ${name}.`, sub: `${m.end !== undefined ? `At this pace about ${money(m.end)} by the end of the month. ` : ""}No budget bounds the agents yet.` };
  });

  // The budget, a step at a time; nothing changes before Apply.
  let draft = $state<number | null>(null);
  let saving = $state(false);
  let saveFailed = $state<unknown>(null);
  let saved = $state(false);
  const shown = $derived(draft ?? monthly);
  // From none, the first step holds what this month heads for.
  const up = () => (draft = shown ? step(shown, true) : cover(Math.max(m?.end ?? 0, m?.now ?? 0, (d?.spend.lastMonth ?? []).reduce((s, x) => s + x.agents, 0))));
  async function apply() {
    if (!d || draft === null || saving) return;
    const b = d.budget;
    saving = true;
    saveFailed = null;
    try {
      // The API replaces the budget: everything else goes back as it was.
      must(await api.PUT("/v0/models/budget", { body: { currency: b.currency, monthly: draft, agents: b.agents, keys: b.keys, apps: b.apps, ownApps: b.ownApps, departments: b.departments, knowledge: b.knowledge, prices: b.prices } }));
      draft = null;
      saved = true;
      setTimeout(() => (saved = false), 4000);
      await reload.run();
    } catch (e) {
      saveFailed = e;
    } finally {
      saving = false;
    }
  }
  const statement = $derived(
    reached ? "The budget is used up" : !bounded ? "No budget yet" : over ? "The budget will not quite last" : nearly ? "The budget is nearly used" : m?.end !== undefined ? "The budget is enough" : "Within the budget so far",
  );
  const caption = $derived(
    reached
      ? `The agents pause until ${nextName}, or until you raise it. Your apps keep running.`
      : bounded
        ? `When it is reached, the agents pause until ${nextName}; your apps keep running. At 80 percent the admins get a mail.`
        : "Without one, the agents spend what their work needs. With one, they pause when it is reached.",
  );
  const foot = $derived.by(() => {
    if (!d || !m) return [];
    const lastTotal = d.spend.lastMonth.reduce((s, x) => s + (bounded ? x.agents : x.all), 0);
    return [
      ["So far", money(m.now)],
      ["At the end", m.end !== undefined ? `≈ ${money(m.end)}` : "too early"],
      ...(d.spend.lastMonth.length ? [[lastName, money(lastTotal)]] : []),
      ...(bounded && m.end !== undefined ? [[over ? "Short" : "Room left", money(Math.abs(monthly - m.end))]] : []),
    ] as [string, string][];
  });

  // Where a provider's models run, as people name it.
  const host = (p: Provider) => (p.provider === "anthropic" ? "Anthropic" : p.provider === "cell" ? "your cell" : p.baseUrl && URL.canParse(p.baseUrl) ? new URL(p.baseUrl).hostname.replace(/^api\./, "") : p.name);
  const providerMark = (p: Provider) => mark([p.name, ...(p.baseUrl && URL.canParse(p.baseUrl) ? [new URL(p.baseUrl).hostname.split(".").at(-2) ?? ""] : []), ...(p.provider === "anthropic" ? ["anthropic"] : [])]);
  const outside = $derived((d?.models.providers ?? []).filter((p) => p.provider !== "cell"));
  // Anthropic's default address is https; another provider's says itself.
  const sealed = $derived(outside.every((p) => (p.baseUrl || "https://").startsWith("https://")));
  // Where a model answers: in the cell, or at the provider that has it.
  function place(model: string): string {
    if (model.startsWith("cell-")) return "in your cell";
    const p = outside.find((x) => [x.model, x.fast].some((n) => n && (n === model || model.startsWith(`${n}-`) || n.endsWith(`/${model}`)))) ?? (outside.length === 1 ? outside[0] : undefined);
    return p ? `at ${host(p)}` : "at a provider";
  }

  // Everyone who spends or asks, across the API's lists.
  type User = { key: string; who: Who; title: string; note: string; spent: number; cap: number; tokens: number; week: number[]; href?: string; flag?: string };
  const appOf = (n: string) => d?.apps?.find((a) => a.name === n);
  const person = (u: string) => d?.people?.people.find((p) => p.person === u)?.name ?? u;
  const everyone = $derived.by(() => {
    if (!d) return [];
    const b = d.budget, sp = b.spent;
    const all = new Map<string, User>();
    const at = (w: Who) => {
      const k = whoKey(w);
      let u = all.get(k);
      if (!u) {
        const words: Record<Who["kind"], [string, string, string?]> = {
          agent: [`${cap(w.name)} agent`, "Runs the cell", "/agents"],
          app: [appOf(w.name)?.title || w.name, "App", `/apps/${encodeURIComponent(w.name)}`],
          key: [`${w.name} key`, "Key from outside"],
          assistant: [`${person(w.name)}'s assistant`, "Personal assistant", "/assistant"],
          own: [`${person(w.name)}'s own apps`, "Own apps"],
          search: ["Knowledge search", "Finds things in your documents", "/knowledge"],
          other: [w.name, "Account at the model gateway"],
        };
        const [title, note, href] = words[w.kind];
        all.set(k, (u = { key: k, who: w, title, note, spent: 0, cap: 0, tokens: 0, week: [], href }));
      }
      return u;
    };
    const add = (kind: Who["kind"], spent: Record<string, number>, caps: Record<string, number>, stop: string[], near: string[]) => {
      for (const [n, v] of Object.entries(spent)) at({ kind, name: n }).spent = v;
      for (const [n, v] of Object.entries(caps)) at({ kind, name: n }).cap = v;
      for (const n of new Set([...stop, ...near])) at({ kind, name: n }).flag = stop.includes(n) ? "stopped at its budget" : "nearly at its budget";
    };
    add("agent", sp.agents, b.agents, sp.agentsReached, sp.agentsNearly);
    add("app", sp.apps, b.apps, sp.appsReached, sp.appsNearly);
    add("key", sp.keys, b.keys, sp.keysReached, sp.keysNearly);
    add("own", sp.people, b.ownApps ? Object.fromEntries(Object.keys(sp.people).map((p) => [p, b.ownApps])) : {}, sp.peopleReached, sp.peopleNearly);
    if (sp.knowledge > 0) at({ kind: "search", name: "" }).spent = sp.knowledge;
    for (const p of d.people?.people ?? []) if (p.spent > 0) Object.assign(at({ kind: "assistant", name: p.person }), { spent: p.spent, cap: p.limit, flag: p.reached ? "stopped at its limit" : undefined });
    for (const a of d.usage?.accounts ?? []) at(who(a.account)).tokens += a.inputTokens + a.outputTokens;
    for (const a of d.tokens?.accounts ?? []) {
      const u = at(who(a.account));
      const week = a.days.slice(-7).map((x) => x.tokens);
      u.week = u.week.length ? u.week.map((v, i) => v + (week[i] ?? 0)) : week;
    }
    for (const m of d.spend.models) at(who(m.account));
    return [...all.values()];
  });
  const users = $derived(everyone.filter((u) => u.spent > 0 || u.tokens > 0 || u.week.some(Boolean)).sort((x, y) => y.spent - x.spent || y.tokens - x.tokens));
  const top = $derived(users.find((u) => u.spent > 0));

  // The flow (E-566): this month's money from who asked to the model that
  // answered, the four of each that cost most and the rest together. A
  // model in the cell or without a price stays as a node with nothing on
  // it; while nothing cost money the bands are the tokens.
  const COLORS = ["var(--accent)", "var(--accent-hi)", "var(--accent-lo)", "var(--ink)", "var(--mute)"];
  const byMoney = $derived((d?.spend.models ?? []).some((x) => x.spent > 0));
  const flow = $derived.by(() => {
    const lines = (d?.spend.models ?? []).filter((x) => x.tokens > 0 || x.spent > 0).map((x) => ({ from: whoKey(who(x.account)), model: x.model, w: byMoney ? x.spent : x.tokens, spent: x.spent }));
    if (!lines.length) return null;
    const spentBy = (key: (l: (typeof lines)[number]) => string, id: string) => lines.filter((l) => key(l) === id).reduce((t, l) => t + l.spent, 0);
    const rank = (key: (l: (typeof lines)[number]) => string) => {
      const sums = new Map<string, number>();
      for (const l of lines) sums.set(key(l), (sums.get(key(l)) ?? 0) + l.w);
      const order = [...sums.entries()].sort((x, y) => y[1] - x[1]).map(([k]) => k);
      return order.length > 5 ? [...order.slice(0, 4), "rest"] : order;
    };
    const askers = rank((l) => l.from), models = rank((l) => l.model);
    const fold = (ids: string[], id: string) => (ids.includes(id) ? id : "rest");
    const bands = new Map<string, FlowBand>();
    for (const l of lines) {
      const from = fold(askers, l.from), to = fold(models, l.model), k = `${from}>${to}`;
      const b = bands.get(k) ?? { from, to, w: 0 };
      b.w += l.w;
      bands.set(k, b);
    }
    const num = (v: number) => (byMoney ? money(v) : undefined);
    const left: FlowNode[] = askers.map((id, i) => {
      const u = everyone.find((x) => x.key === id);
      const v = id === "rest" ? lines.filter((l) => !askers.includes(l.from)).reduce((t, l) => t + l.spent, 0) : spentBy((l) => l.from, id);
      return id === "rest" ? { id, title: "Others", num: num(v), color: COLORS[4]! } : { id, title: u?.title ?? id, note: u?.note, num: num(v), color: COLORS[i % 4]! };
    });
    const right: FlowNode[] = models.map((id) => {
      if (id === "rest") return { id, title: "Other models", num: num(lines.filter((l) => !models.includes(l.model)).reduce((t, l) => t + l.spent, 0)), color: "" };
      const unpriced = d?.spend.unpriced.includes(id);
      return { id, title: id, note: unpriced ? `${place(id)}, no price yet` : place(id), num: unpriced ? undefined : num(spentBy((l) => l.model, id)), color: "" };
    });
    return { left, right, bands: [...bands.values()] };
  });
  const places = $derived([...new Set([...(flow?.right ?? []).filter((n) => n.id !== "rest").map((n) => place(n.id)), ...(flow ? [] : (d?.models.providers ?? []).map((p) => (p.provider === "cell" ? "in your cell" : `at ${host(p)}`)))])]);
  const answering = $derived(flow ? flow.right.filter((n) => n.id !== "rest").length : (d?.models.providers.length ?? 0));
  const modelsStatement = $derived(none ? "No model answers yet" : `${Word(answering)} ${answering === 1 ? "model" : "models"}${!places.length ? "" : `, ${places.length === 1 ? places[0]!.replace(/^(at|in) /, "all $1 ") : places.join(" and ")}`}`);

  // One click deeper: a provider, every model setting, the outside agents and tools.
  let providerForm = $state<{ provider?: Provider } | null>(null);
  async function saveProvider(body: S["ModelsRequest"]) {
    applied(await api.PUT("/v0/models", { body }));
    providerForm = null;
    await reload.run();
  }
  let settings = $state(false);
  let groups = $state<S["Group"][] | null>(null);
  let groupsFailed = $state<unknown>(null);
  async function openSettings() {
    settings = true;
    groupsFailed = null;
    try {
      groups = must(await api.GET("/v0/groups"));
    } catch (e) {
      groupsFailed = e;
    }
  }
  function closeSettings() {
    settings = false;
    reload.run();
  }
  let remoteOpen = $state(false);
  let mcpOpen = $state(false);

  const cellModels = $derived((d?.cell ?? []).filter((x) => !x.embeddings));
  const failing = $derived((d?.mcp ?? []).filter((s) => s.lastCall && !s.lastCall.ok));
  const last = $derived(
    lastLine(d?.actions?.actions, {
      setModelsBudget: "changed the budget",
      setModels: "set a model provider",
      setModelRouting: "changed the order of the models",
      removeModelProvider: "took out a model provider",
      setCellModel: "set a model in the cell",
      removeCellModel: "removed a model from the cell",
      addModelKey: "made a key from outside",
      removeModelKey: "removed a key from outside",
      setAssistantSettings: "changed everyone's assistants",
      setRemoteAgent: "set an outside agent",
      removeRemoteAgent: "removed an outside agent",
      setMCPServer: "set outside tools",
      removeMCPServer: "removed outside tools",
    }),
  );
  const initials = (n: string) => n.split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?";
</script>

{#snippet face(u: User)}
  {#if u.who.kind === "agent"}<Mascot mood="neutral" size={28} />
  {:else if u.who.kind === "app"}<AppIcon title={u.title} mark={appOf(u.who.name) ? mark(logoKeys(appOf(u.who.name)!)) : undefined} size={32} />
  {:else if u.who.kind === "assistant" || u.who.kind === "own"}<span class="fa">{initials(person(u.who.name))}</span>
  {:else}<span class="mt neu"><Icon name={u.who.kind === "key" ? "key" : u.who.kind === "search" ? "know" : "ai"} /></span>{/if}
{/snippet}

{#snippet flowLead(n: FlowNode)}
  {@const u = everyone.find((x) => x.key === n.id)}
  {#if u}{@render face(u)}
  {:else if n.id.startsWith("cell-")}<span class="mt neu"><Icon name="server" /></span>
  {:else if n.id !== "rest"}<AppIcon title={n.title} mark={mark(modelLogo(n.id))} size={28} />{/if}
{/snippet}

{#if failed}
  <div class="pad"><Failure error={failed} doing="reading what AI costs" onretry={reload.run} /></div>
{:else if !d || !head || !m}
  <Head title="Reading what AI costs …" />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} dot={dot} about="AI">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={reload.run}>Try again</button></p>{/if}
  </Head>

  <div class="dh"><span class="ct"><Icon name="ai" /><span>{name}</span></span></div>
  <div class="dwrap">
    <section class="dsec st-top ai-top">
      <div>
        <div class="ds-b first"><b>{statement}</b><span>{caption}</span></div>
        <div class="pline0 bud">
          <span class="cap2">Budget per month</span>
          <Stepper value={shown ? money(shown) : "No limit"} label="Budget per month" down={() => (draft = step(shown, false))} {up} min={shown <= 0} />
          {#if saved}<Ok text="Saved" />{/if}
        </div>
        {#if draft !== null && draft !== monthly}
          <div class="pact">
            <button class="b p" disabled={saving} onclick={apply}>{saving ? "Saving …" : "Apply"}</button>
            <button class="b" disabled={saving} onclick={() => ((draft = null), (saveFailed = null))}>Discard</button>
          </div>
        {/if}
        {#if saveFailed}<div class="fl"><Failure error={saveFailed} doing="saving the budget" onretry={apply} /></div>{/if}
        {#if d.spend.unpriced.length && !stuck}<p class="small up">{d.spend.unpriced.join(", ")} {d.spend.unpriced.length === 1 ? "has" : "have"} no price, so {d.spend.unpriced.length === 1 ? "its" : "their"} use is not in these sums. <button class="lk" onclick={openSettings}>Set a price</button></p>{/if}
        {#if stuck}<p class="small up bad">Give {d.budget.spent.unpriced.join(", ")} a price and the agents go on. <button class="lk" onclick={openSettings}>Set a price</button></p>{/if}
        <div class="wf">{#each foot as [l, v] (l)}<div><span>{l}</span><b>{v}</b></div>{/each}</div>
      </div>
      <div class="st-ch">
        <MonthChart
          sofar={m.sofar}
          last={m.last}
          length={m.length}
          end={m.end}
          budget={shown || undefined}
          first={dayOf(first, { day: "numeric", month: "short" })}
          final={`${m.length} ${dayOf(first, { month: "short" })}`}
          {money}
          label={`${bounded ? "The agents' spend" : "Spend"} in ${name}: ${money(m.now)} so far${m.end !== undefined ? `, about ${money(m.end)} at this pace` : ""}${shown ? `, budget ${money(shown)}` : ""}.`}
        />
      </div>
    </section>
  </div>

  <div class="dh"><span class="ct"><Icon name="apps" /><span>Where it goes</span></span></div>
  <div class="dwrap">
    <section class="dsec">
      <div class="ch"><span class="ct"><Icon name="ai" /><span>Which models answer</span></span></div>
      <div class="ds-b"><b>{modelsStatement}</b><span>{!flow ? `Nobody has asked a model in ${name} yet.` : byMoney ? `Left, who asks; right, which model answers and where; each with what it cost in ${name}. A band's width is the money.` : `Left, who asks; right, which model answers and where. Nothing cost money in ${name} yet, so a band's width is how much was asked.`}</span></div>
      {#if flow}<Flow left={flow.left} right={flow.right} bands={flow.bands} lead={flowLead} label="Who asks which model" onopen={(id) => { const u = everyone.find((x) => x.key === id); if (u?.href) onnavigate(u.href); else if (u?.who.kind === "key") openSettings(); }} />{/if}
      <div class="lg-d">Providers, tried in this order</div>
      {#each d.models.providers as p, i (p.name)}
        <Row title={p.provider === "cell" ? "Open model in your cell" : host(p)} note={`${p.model}${p.fast ? `, fast: ${p.fast}` : ""} · ${i === 0 ? "answers first" : `takes over when ${host(d.models.providers[i - 1]!)} fails`}`}>
          {#snippet lead()}{#if p.provider === "cell"}<span class="mt neu"><Icon name="server" /></span>{:else}<AppIcon title={host(p)} mark={providerMark(p)} size={32} />{/if}{/snippet}
          {#snippet trail()}<button class="b" onclick={() => (providerForm = { provider: p })}>Change</button>{/snippet}
        </Row>
      {/each}
      {#each cellModels as c (c.name)}
        <Row icon="server" title={c.model} note={c.waiting ? `Waits: ${c.room ?? c.waiting}` : c.replicas === 0 ? "Stopped" : `Runs in your cell${[...c.apps, ...c.agents.map((a) => `${cap(a)} agent`)].length ? `, for ${[...c.apps.map((a) => appOf(a)?.title || a), ...c.agents.map((a) => `${cap(a)} agent`)].join(", ")}` : ""}`}>
          {#snippet trail()}<button class="b" onclick={openSettings}>Change</button>{/snippet}
        </Row>
      {/each}
      <div class="gh"><Ghost title="Add a provider" sub="A provider's key, or an open model that runs in your cell" onclick={() => (providerForm = {})} /></div>
      <Tech
        cells={[
          ["Usual model", d.models.model || "none"],
          ["Tokens per hour, each", d.models.tokensPerHour ? d.models.tokensPerHour.toLocaleString("en") : "no limit"],
          ["Long conversations", d.models.longContext?.model ?? "same model, oldest tool output dropped"],
          ["Price list", d.budget.prices && Object.keys(d.budget.prices).length ? plural(Object.keys(d.budget.prices).length, "model priced", "models priced") : "list prices"],
        ]}
      />
      <p class="small up"><button class="lk" onclick={openSettings}>Every model setting ›</button> Keys from outside, prices, each agent's and app's budget, and models in your cell.</p>
    </section>
  </div>

  <div class="dgrid">
    <AskBand title="Questions about AI?" sub="Ask what the money goes to or what happens with your data." placeholder="What would you like to know?" about="AI" suggest={["What does most of the money go to?", "Can I change the budget?", "What leaves the cell with AI?"]} />

    <Section icon="spark" title="What uses AI" wide statement={top ? `${top.title} costs the most` : "Nothing used AI this month"} caption={top && total ? `${money(top.spent)} of the ${money(total.now)} in ${name}. The bars show the last seven days.` : "As soon as an agent, an app or an assistant asks a model, it shows here."}>
      {#each users as u (u.key)}
        <Row title={u.title} note={`${u.note}${u.flag ? `, ${u.flag}` : u.cap ? `, budget ${money(u.cap)}` : ""}`} href={u.href}>
          {#snippet lead()}{@render face(u)}{/snippet}
          {#snippet trail()}
            {#if u.week.length}<Use days={u.week} label={`${u.title}: use on each of the last seven days`} />{/if}
            <b class="num">{money(u.spent)}</b>
            {#if !u.href && ask.can}<button class="b q" onclick={() => ask.open(`About ${u.title} and its AI use: `, "AI")} aria-label="Ask about {u.title}"><Icon name="chat" size={14} /></button>{/if}
          {/snippet}
        </Row>
      {/each}
    </Section>

    <Section
      icon="sec"
      title="What leaves the cell"
      wide
      statement={outside.length ? "Only what a question needs" : "Nothing leaves your cell"}
      caption={outside.length
        ? `When ${outside.map(host).join(" or ")} answers, the question and what was read to answer it go there${sealed ? ", encrypted" : ""}. Passwords and keys never do: agents cannot read them.${cellModels.length ? " The models in your cell answer without anything leaving." : ""}`
        : "Every model that answers runs on your own machines."}
    >
      <House
        stays={[{ icon: "lock", title: "Passwords and keys" }, { icon: "mic", title: "Speech input and reading aloud" }, ...cellModels.map((c) => ({ icon: "server" as const, title: c.name }))]}
        note={cellModels.length ? "What the models in your cell read stays here." : ""}
        arrow={{ title: "The question", note: `and what was read to answer it${sealed ? ", encrypted" : ""}` }}
        out={outside.map((p) => ({ title: host(p), note: [p.model, p.fast].filter(Boolean).join(", ") }))}
      />
    </Section>

    {#if d.remote}
      {@const r = d.remote}
      <Section icon="robot" title="Outside agents" statement={r.length ? `${Word(r.length)} outside ${r.length === 1 ? "agent works" : "agents work"} with yours` : "Your agents work alone"} caption={r.length ? `${r.map((x) => x.name).join(", ")}. Your agents ask ${r.length === 1 ? "it" : "them"} when a task needs what ${r.length === 1 ? "it knows" : "they know"}.` : "Agents of other systems, such as a supplier's order desk, can work with yours. Add one when you need it."}>
        {#snippet link()}<button class="lk" onclick={() => (remoteOpen = true)}>{r.length ? "Open ›" : "Add ›"}</button>{/snippet}
      </Section>
    {/if}
    {#if d.mcp}
      {@const t = d.mcp}
      <Section icon="tools" title="Outside tools" need={failing.length > 0} statement={failing.length ? `${failing[0]!.name} did not answer` : t.length ? `${Word(t.length)} ${t.length === 1 ? "system lends its" : "systems lend their"} tools` : "Your agents use the cell's own tools"} caption={failing.length ? `${failing[0]!.lastCall?.error ?? "Its last call failed"}. Open it to check its address and token.` : t.length ? `${t.map((x) => x.name).join(", ")}. Your agents call only the tools you marked as reading.` : "Tools of other systems, such as a wiki or a ticket desk, can be lent to your agents. Add one when you need it."}>
        {#snippet link()}<button class="lk" onclick={() => (mcpOpen = true)}>{t.length ? "Open ›" : "Add ›"}</button>{/snippet}
      </Section>
    {/if}

    {#if last}<Last text={last} label="AI" />{/if}
  </div>
{/if}

{#if providerForm}
  <ProviderDrawer provider={providerForm.provider} first={!d?.models.providers.length} onclose={() => (providerForm = null)} save={saveProvider} />
{/if}
{#if settings}
  <Sheet title="Every model setting" icon="sliders" wide onclose={closeSettings}>
    <div {@attach keepEscape}>
      {#if groupsFailed}<Failure error={groupsFailed} doing="reading the departments for their budgets" onretry={openSettings} />{/if}
      {#if groups}<OrgModels {admin} apps={d?.apps ?? []} {groups} />{/if}
    </div>
  </Sheet>
{/if}
{#if remoteOpen}<RemoteAgents onclose={() => ((remoteOpen = false), reload.run())} />{/if}
{#if mcpOpen}<MCPServers onclose={() => ((mcpOpen = false), reload.run())} />{/if}

<style>
  .pad {
    padding: var(--s8) var(--pad) 0;
  }
  .missed {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  .ai-top {
    grid-template-columns: minmax(0, 0.8fr) minmax(0, 1.2fr);
    align-items: center;
  }
  .bud {
    margin-top: var(--s4);
  }
  .fl {
    margin-top: var(--s3);
  }
  .small.up {
    margin-top: var(--s3);
  }
  .small.bad {
    color: var(--bad);
  }
  .wf {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 16px;
    margin-top: var(--s5);
    padding-top: var(--s3);
    border-top: 1px solid var(--hl);
  }
  .wf div {
    display: grid;
    gap: 2px;
  }
  .wf span {
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .wf b {
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .gh {
    margin-top: var(--s3);
  }
  .num {
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    min-width: 4.5em;
    text-align: right;
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--ink);
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 600;
    flex: none;
  }
  @container sheet (max-width: 999px) {
    .ai-top {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
