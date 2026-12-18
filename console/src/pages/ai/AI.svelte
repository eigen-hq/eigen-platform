<script lang="ts">
  // AI (E-552, E-577): what AI costs this month against the budget, where
  // the money goes, which brain works for what, who uses it, and what never
  // leaves the cell. Each question has its settings one click deeper.
  import { api, ApiError, applied, must } from "../../lib/api/client";
  import { mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { cheaper } from "../../lib/prices";
  import { cover, month, step } from "../../lib/spend";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import Icon from "../../ds/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Stepper from "../../ds/page/Stepper.svelte";
  import House from "../../ds/viz/House.svelte";
  import MonthChart from "../../ds/viz/Month.svelte";
  import type { PageProps } from "../page";
  import { askers, growth, host, hostLogo, UNUSUAL, type AIData, type Asker } from "./askers";
  import Brains from "./Brains.svelte";
  import Budgets from "./Budgets.svelte";
  import CellBrains from "./CellBrains.svelte";
  import Jobs from "./Jobs.svelte";
  import Keys from "./Keys.svelte";
  import Lend from "./Lend.svelte";
  import Money from "./Money.svelte";
  import OutsideAgents from "./OutsideAgents.svelte";
  import OutsideTools from "./OutsideTools.svelte";
  import Use from "./Use.svelte";
  import Uses from "./Uses.svelte";
  import { lastLine, pretty, Word } from "./words";

  let {}: PageProps = $props();

  let d = $state<AIData | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);

  // What each part is, for the line that says what could not be read.
  type Part = [keyof AIData, string, () => Promise<{ data?: unknown; error?: unknown; response: Response }>];
  const parts: Part[] = [
    ["usage", "which model answered whom", () => api.GET("/v0/models/usage")],
    ["tokens", "how busy everyone is", () => api.GET("/v0/models/tokens")],
    ["offered", "what your providers have", () => api.GET("/v0/models/offered")],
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
      d = next as AIData;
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
    if (none) return { title: "No AI model is set up yet.", sub: "The agents wait until one is. Add a provider below; it takes a minute." };
    if (d.models.pending) return { title: "A new model is starting.", sub: `I am switching to ${d.models.model}. The agents wait until it runs, about a minute.`, acting: true };
    if (reached) return { title: "The agents' budget is used up.", sub: `They spent ${money(m.now)} of ${money(monthly)} and pause until ${nextName}. Your apps keep running.` };
    if (stuck) return { title: "The agents wait for a price.", sub: `${unpriced.join(", ")} ${unpriced.length === 1 ? "has" : "have"} no price, so I cannot count what ${unpriced.length === 1 ? "it costs" : "they cost"}. Agents with a budget wait until then.` };
    const besides = others >= 0.01 ? ` Apps and assistants spent ${money(others)} besides.` : "";
    if (bounded) {
      const pace = m.end !== undefined ? `At this pace it is about ${money(m.end)} at the end of ${name}. ${over ? "That is over the budget." : "That stays within the budget."}` : `Too early in ${name} to say where it ends.`;
      return { title: `${money(m.now)} of ${money(monthly)} used.`, sub: `${pace}${besides}` };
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
  async function setBudget(v: number) {
    // The API replaces the budget: everything else goes back as it is now.
    const b = must(await api.GET("/v0/models/budget"));
    must(await api.PUT("/v0/models/budget", { body: { currency: b.currency, monthly: v, agents: b.agents, keys: b.keys, apps: b.apps, ownApps: b.ownApps, departments: b.departments, knowledge: b.knowledge, prices: b.prices } }));
    await reload.run();
  }
  async function apply() {
    if (!d || draft === null || saving) return;
    saving = true;
    saveFailed = null;
    try {
      await setBudget(draft);
      draft = null;
      saved = true;
      setTimeout(() => (saved = false), 4000);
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
        ? `When it is reached, the agents pause until ${nextName}. Your apps keep running.`
        : "Without one, the agents spend what their work needs. With one, they pause when it is reached.",
  );
  const foot = $derived.by(() => {
    if (!d || !m) return [];
    const lastTotal = d.spend.lastMonth.reduce((s, x) => s + (bounded ? x.agents : x.all), 0);
    return [
      ["So far", money(m.now)],
      ["At this pace", m.end !== undefined ? `≈ ${money(m.end)}` : "too early"],
      ...(d.spend.lastMonth.length ? [[lastName, money(lastTotal)]] : []),
      ...(bounded && m.end !== undefined ? [[over ? "Short" : "Room left", money(Math.abs(monthly - m.end))]] : []),
    ] as [string, string][];
  });

  const outside = $derived((d?.models.providers ?? []).filter((p) => p.provider !== "cell"));
  // Anthropic's default address is https; another provider's says itself.
  const sealed = $derived(outside.every((p) => (p.baseUrl || "https://").startsWith("https://")));
  const everyone = $derived(d ? askers(d) : []);
  const asking = $derived(everyone.filter((u) => u.spent > 0 || u.last24h > 0 || u.flag));
  const unusual = $derived(everyone.filter((u) => growth(u) >= UNUSUAL).sort((x, y) => growth(y) - growth(x)));
  // Who stopped at a budget of their own, for the line under the budget.
  const stopped = $derived(everyone.filter((u) => u.flag === "stopped"));
  const cellModels = $derived((d?.cell ?? []).filter((x) => !x.search));

  // One click deeper: which brain, the models in the cell, the budgets with
  // the prices, everyone who asks, the keys, the outside agents and tools.
  type Deeper = "brains" | "add" | "cell" | "budgets" | "prices" | "uses" | "keys" | "agents" | "tools";
  let deeper = $state<Deeper | null>(null);
  let whose = $state("");
  const close = () => ((deeper = null), reload.run());
  const openUse = (u?: Asker) => ((whose = u?.key ?? ""), (deeper = "uses"));

  // What the agent proposes (E-577), each by a rule from the API's figures.
  const offers = $derived.by((): (Offer | false)[] => {
    if (!d || !m) return [];
    const b = d.budget;
    const toBudget = (v: number, said: string) => async () => {
      await setBudget(v);
      return { said, undo: () => setBudget(b.monthly) };
    };
    const lastMonth = d.spend.lastMonth.reduce((s, x) => s + x.agents, 0);
    // With some air over where the month ends, so it does not stop on its last day.
    const enough = cover(Math.max(m.end ?? 0, bounded ? 0 : lastMonth, m.now) * 1.1);
    const pace = m.end !== undefined ? (m.end - m.now) / Math.max(1, m.length - m.sofar.length) : 0;
    const until = pace > 0 && first ? dayOf(new Date(Date.parse(first) + (m.sofar.length - 1 + (monthly - m.now) / pace + 0.5) * 864e5).toISOString(), { day: "numeric", month: "long" }) : "";
    const [p] = d.models.providers;
    const o = p && d.offered?.find((x) => x.name === p.name);
    const fast = p && !p.fast && o?.usual === p.model ? o.models.find((x) => x.name === o.fast) : undefined;
    const less = fast && cheaper(fast, o?.models.find((x) => x.name === p?.model));
    const u = unusual[0];
    return [
      none && { key: "provider", say: "I need a brain to work.", why: "Give me a provider's key, or let an open model run in your cell, where nothing leaves it.", yes: "Choose one", open: () => (deeper = "add") },
      (over || reached) && { key: `raise/${enough}`, say: reached ? "Shall we go on working?" : `The budget ends around ${until || "the last days"}.`, why: `At this pace we need about ${money(m.end ?? m.now)} in ${name}. With ${money(enough)} we keep working to the end of it.`, yes: `Raise it to ${money(enough)}`, run: toBudget(enough, `Done. We may spend up to ${money(enough)} a month.`) },
      !!u && { key: `unusual/${u.key}/${new Date().toISOString().slice(0, 10)}`, say: `${u.title} asks ${Math.round(growth(u))} times as much as on a usual day.`, ask: `the unusual use of models by the ${u.who.kind} ${u.who.name}`, why: u.cap ? `Its own limit of ${money(u.cap)} a month still holds. I can look at what it is doing.` : "It has no limit of its own. I can look at what it is doing.", yes: "Find out why", open: () => ask.open(`Why does ${u.who.kind === "search" ? "the knowledge search" : `the ${WHAT[u.who.kind]} ${u.who.name}`} use the AI models so much more than on a usual day?`, "AI", true) },
      !none && !bounded && m.end !== undefined && m.now > 0 && { key: "budget", say: "Nothing holds us when we spend.", why: `At this pace ${name} ends near ${money(m.end)}. With a budget of ${money(enough)} we pause before it gets more. Your apps keep running.`, yes: `Set ${money(enough)} a month`, run: toBudget(enough, `Done. We pause at ${money(enough)} a month.`) },
      !!fast && !!less && !!p && {
        key: `fast/${p.name}/${fast.name}`,
        say: `Short, simple work could be ${less}.`,
        why: `By its price list, ${pretty(fast.name)} costs that much less. ${pretty(p.model)} keeps thinking the hard things through.`,
        yes: `Use ${pretty(fast.name)} for it`,
        run: async () => {
          const set = async (f?: string) => {
            applied(await api.PUT("/v0/models", { body: { name: p.name, provider: p.provider, baseUrl: p.baseUrl, model: p.model, fast: f } }));
            await reload.run();
          };
          await set(fast.name);
          return { said: `Done. ${pretty(fast.name)} takes over the simple work in about a minute.`, undo: () => set(undefined) };
        },
      },
      d.models.providers.length === 1 && d.models.configured && { key: "second", say: `If ${host(d.models.providers[0]!)} fails, nobody steps in.`, why: "With a second provider, or a model in your own cell, we go on working while the first one has a bad day.", yes: "Add a second one", open: () => (deeper = "add") },
    ];
  });
  const WHAT: Record<Asker["who"]["kind"], string> = { agent: "agent", app: "app", key: "outside key", assistant: "assistant of", own: "own apps of", search: "search", other: "account" };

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
</script>

{#if failed && !d}
  <div class="pad"><Failure error={failed} doing="reading what AI costs" onretry={reload.run} /></div>
{:else if !d || !head || !m || !total}
  <Head title="Reading what AI costs …" />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} dot={dot} about="AI">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={reload.run}>Try again</button></p>{/if}
  </Head>
  <div class="dwrap of"><Offers {offers} about="AI" /></div>

  <div class="dh"><span class="ct"><Icon name="ai" /><span>Where {name}'s money goes</span></span></div>
  <div class="dwrap">
    <section class="dsec">
      <Money {d} all={everyone} {total} month={name} {money} onasker={openUse} onmodel={() => (deeper = "brains")} />
      {#if none}<Ghost title="Add a provider" sub="A provider's key, or an open model that runs in your cell" onclick={() => (deeper = "add")} />{/if}
    </section>
  </div>

  <div class="dgrid">
    <section class="dsec wide" class:need={reached || stuck}>
      <div class="ch"><span class="ct"><Icon name="sliders" /><span>How much may it cost</span></span><button class="lk" onclick={() => (deeper = "budgets")}>Each one's limit ›</button></div>
      <div class="cost">
        <div>
          <div class="ds-b"><b>{statement}</b><span>{caption}</span></div>
          <div class="bud">
            <span class="cap2">All agents together, per month</span>
            <span class="bst">
              <Stepper value={shown ? money(shown) : "No limit"} label="Budget per month" down={() => (draft = step(shown, false))} {up} min={shown <= 0} />
              {#if saved}<Ok text="Saved" />{/if}
            </span>
          </div>
          {#if draft !== null && draft !== monthly}
            <div class="pact">
              <button class="b p" disabled={saving} onclick={apply}>{saving ? "Saving …" : "Apply"}</button>
              <button class="b" disabled={saving} onclick={() => ((draft = null), (saveFailed = null))}>Discard</button>
            </div>
          {/if}
          {#if saveFailed}<div class="fl"><Failure error={saveFailed} doing="saving the budget" onretry={apply} /></div>{/if}
          {#if d.spend.unpriced.length && !stuck}<p class="small up">{d.spend.unpriced.map(pretty).join(", ")} {d.spend.unpriced.length === 1 ? "has" : "have"} no price, so {d.spend.unpriced.length === 1 ? "its" : "their"} use is not counted. <button class="lk" onclick={() => (deeper = "prices")}>Set a price</button></p>{/if}
          {#if stuck}<p class="small up bad">Give {d.budget.spent.unpriced.map(pretty).join(", ")} a price and the agents go on. <button class="lk" onclick={() => (deeper = "prices")}>Set a price</button></p>{/if}
          {#if stopped.length}<p class="small up bad">{stopped.slice(0, 2).map((u) => u.title).join(" and ")}{stopped.length > 2 ? ` and ${stopped.length - 2} more` : ""} stopped at {stopped.length === 1 ? "its" : "their"} own limit. <button class="lk" onclick={() => (deeper = "budgets")}>Change it ›</button></p>{/if}
        </div>
        <div>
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
      </div>
      <div class="wf">{#each foot as [l, v] (l)}<div><span>{l}</span><b>{v}</b></div>{/each}</div>
    </section>

    <Section icon="spark" title="Which brain works for what" statement={d.models.providers[0] ? `${pretty(d.models.providers[0].model)} does the thinking` : "No brain yet"} caption={outside.length > 1 || d.models.providers.length > 1 ? "When one fails, the next steps in by itself." : "One model answers everything. A second could step in when it fails."}>
      {#snippet link()}<button class="lk" onclick={() => (deeper = "brains")}>Change ›</button>{/snippet}
      <Jobs models={d.models} cell={cellModels} onbrains={() => (deeper = "brains")} oncell={() => (deeper = "cell")} />
      {#if !cellModels.length}<button class="more" onclick={() => (deeper = "cell")}><Icon name="home" size={16} />Run one in your own cell ›</button>{/if}
    </Section>

    <Section icon="team" title="Who uses it" statement={unusual.length ? `${unusual[0]!.title} is busier than usual` : asking.length ? `${Word(asking.length)} ${asking.length === 1 ? "asks" : "ask"} the models` : "Nobody asks yet"} caption="The last two weeks, and what each cost this month.">
      {#snippet link()}{#if asking.length}<button class="lk" onclick={() => openUse()}>All of them ›</button>{/if}{/snippet}
      <Use all={[...unusual, ...asking.filter((u) => !unusual.includes(u))].slice(0, 5)} apps={d.apps ?? []} {money} onopen={openUse} />
      <button class="more" onclick={() => (deeper = "keys")}><Icon name="key" size={16} />A key for a program outside ›</button>
    </Section>

    <AskBand title="Questions about AI?" sub="Ask what the money goes to or what happens with your data." placeholder="What would you like to know?" about="AI" suggest={["What does most of the money go to?", "Can I change the budget?", "What leaves the cell with AI?"]} />

    <Section
      icon="sec"
      title="What never leaves the house"
      wide
      statement={outside.length ? "Only what a question needs goes out" : "Nothing leaves your cell"}
      caption={outside.length ? `Everything else stays with you.${cellModels.length ? " The models in your cell answer without anything leaving." : ""}` : "Every model that answers runs on your own machines."}
    >
      {#snippet link()}<button class="lk" onclick={() => (deeper = "cell")}>{cellModels.length ? "Models in your cell ›" : "Run one at home ›"}</button>{/snippet}
      <House
        stays={[{ icon: "lock", title: "Passwords and keys" }, { icon: "mic", title: "Speech" }, ...cellModels.map((c) => ({ icon: "server" as const, title: pretty(c.name) }))]}
        note={cellModels.length ? "What the models in your cell read stays here." : "Agents never read passwords or keys."}
        arrow={{ title: "The question", note: `and what was read to answer it${sealed ? ", encrypted" : ""}` }}
        out={outside.map((p) => ({ title: host(p), note: [p.model, p.fast ?? ""].filter(Boolean).map(pretty).join(", "), mark: mark(hostLogo(p)) }))}
      />
    </Section>

    {#if d.remote}
      {@const r = d.remote}
      <Section icon="robot" title="Outside agents" statement={r.length ? `${Word(r.length)} outside ${r.length === 1 ? "agent works" : "agents work"} with yours` : "Your agents work alone"} caption={r.length ? `Your agents ask ${r.length === 1 ? "it" : "them"} when a task needs what ${r.length === 1 ? "it knows" : "they know"}.` : "Agents of other systems, such as a supplier's order desk, can work with yours."}>
        {#snippet link()}<button class="lk" onclick={() => (deeper = "agents")}>{r.length ? "Open ›" : "Add ›"}</button>{/snippet}
        <Lend icon="robot" label="The outside agents yours may ask" items={r.map((x) => ({ title: x.name, note: x.description }))} />
      </Section>
    {/if}
    {#if d.mcp}
      {@const t = d.mcp}
      <Section icon="tools" title="Outside tools" need={failing.length > 0} statement={failing.length ? `${failing[0]!.name} did not answer` : t.length ? `${Word(t.length)} ${t.length === 1 ? "system lends its" : "systems lend their"} tools` : "Your agents use the cell's own tools"} caption={failing.length ? "Its last call failed. Open it to check its address and token." : t.length ? "Your agents call only the tools you marked as reading." : "Tools of other systems, such as a wiki or a ticket desk, can be lent to your agents."}>
        {#snippet link()}<button class="lk" onclick={() => (deeper = "tools")}>{t.length ? "Open ›" : "Add ›"}</button>{/snippet}
        <Lend icon="tools" label="The systems that lend their tools" items={t.map((x) => ({ title: x.name, note: x.lastCall && !x.lastCall.ok ? "did not answer" : x.readOnly.length ? plural(x.readOnly.length, "tool") : "no tool marked yet", bad: !!x.lastCall && !x.lastCall.ok }))} />
      </Section>
    {/if}

    <Last text={last ? `Latest here: ${last}` : "Nothing changed here lately."} label="AI" />
  </div>
{/if}

{#if d && deeper}
  {#if deeper === "brains" || deeper === "add"}<Brains add={deeper === "add"} onclose={close} />
  {:else if deeper === "cell"}<CellBrains apps={d.apps ?? []} onclose={close} />
  {:else if deeper === "budgets" || deeper === "prices"}<Budgets models={d.models} apps={d.apps ?? []} prices={deeper === "prices"} onclose={close} />
  {:else if deeper === "uses"}<Uses all={everyone} usage={d.usage} apps={d.apps ?? []} {money} start={whose} onclose={close} />
  {:else if deeper === "keys"}<Keys tokensPerHour={d.models.tokensPerHour} onclose={close} />
  {:else if deeper === "agents"}<OutsideAgents onclose={close} />
  {:else}<OutsideTools onclose={close} />{/if}
{/if}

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
  .of {
    margin-top: var(--s5);
  }
  .of:not(:has(*)) {
    display: none;
  }
  .cost {
    display: grid;
    grid-template-columns: minmax(0, 0.8fr) minmax(0, 1.2fr);
    gap: var(--s5) var(--s8);
    align-items: center;
  }
  .bud {
    display: grid;
    justify-items: start;
    gap: 8px;
    margin-top: var(--s4);
  }
  .bst {
    display: flex;
    align-items: center;
    gap: 8px;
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
    gap: 8px var(--s8);
    margin-top: var(--s4);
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
  .more {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: var(--s3);
    padding: 0;
    background: none;
    font-size: var(--t-sm) !important;
    color: var(--link) !important;
  }
  @container sheet (max-width: 899px) {
    .cost {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
