<script lang="ts">
  // AI (E-552, E-577): what AI costs this month against the budget, where
  // the money goes, which brain works for what, who uses it, and what never
  // leaves the cell. Each question has its settings one click deeper.
  import { api, ApiError, applied, must, type Api } from "../../lib/api/client";
  import { mark } from "../../lib/logos";
  import { visit } from "../../lib/visit";
  import { cheaper } from "../../lib/prices";
  import { dutySays, type Duty as OnDuty } from "../../lib/duty";
  import { cover, month, step } from "../../lib/spend";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import { say } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import First from "../../ds/page/First.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Stepper from "../../ds/page/Stepper.svelte";
  import House from "../../ds/viz/House.svelte";
  import Spark from "../../ds/viz/Spark.svelte";
  import type { PageProps } from "../page";
  import { serviceOf } from "../../lib/keyhelp";
  import { askers, growth, host, hostLogo, UNUSUAL, type AIData, type Asker } from "./askers";
  import Brains from "./Brains.svelte";
  import Budgets from "./Budgets.svelte";
  import CellBrains from "./CellBrains.svelte";
  import Duty from "./Duty.svelte";
  import DutySteps from "./DutySteps.svelte";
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
  // Whose own assistant does the agents' work (E-893), for admins.
  let duty = $state<OnDuty | undefined>();
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);

  // What each part is, for the line that says what could not be read.
  type Part = [keyof AIData, string, () => Promise<{ data?: unknown; error?: unknown; response: Response }>];
  const parts = (from: Api): Part[] => [
    ["usage", "which model answered whom", () => from.GET("/v0/models/usage")],
    ["tokens", "how busy everyone is", () => from.GET("/v0/models/tokens")],
    ["offered", "what your providers have", () => from.GET("/v0/models/offered")],
    ["cell", "the models in your cell", () => from.GET("/v0/models/cell")],
    ["people", "everyone's assistants", () => from.GET("/v0/assistants")],
    ["remote", "the outside agents", () => from.GET("/v0/remote-agents")],
    ["mcp", "the outside tools", () => from.GET("/v0/mcp-servers")],
    ["apps", "the apps", () => from.GET("/v0/apps")],
    ["actions", "the latest change", () => from.GET("/v0/actions", { params: { query: { limit: 200 } } })],
  ];
  async function load(from = api) {
    try {
      const list = parts(from);
      const asked = Promise.allSettled(list.map(([, , p]) => p().then(must)));
      const [models, spend, budget, onduty] = await Promise.all([from.GET("/v0/models").then(must), from.GET("/v0/models/spend").then(must), from.GET("/v0/models/budget").then(must), from.GET("/v0/duty")]);
      duty = onduty.data;
      const got = await asked;
      const next: Record<string, unknown> = { models, spend, budget };
      const lost: string[] = [];
      got.forEach((r, i) => {
        if (r.status === "fulfilled") next[list[i]![0]] = r.value;
        // A part the person may not read is left out; any other failure is said.
        else if (!(r.reason instanceof ApiError && r.reason.problem.code === "forbidden")) lost.push(list[i]![1]);
      });
      d = next as AIData;
      ask.brain = models.configured || !!models.pending;
      missed = lost;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  const reload = visit(load);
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
  // A day of the month, counted from 0: "1 Dec". September stays as short as the others.
  const dateOf = (i: number) => (first ? new Date(Date.parse(first) + (i + 0.5) * 864e5).toLocaleDateString("en-GB", { day: "numeric", month: "short", timeZone: zone }).replace(/(?<=Sep)t$/, "") : "");
  // The month after: the length of this one past its first day.
  const nextName = $derived(first && m ? dayOf(new Date(Date.parse(first) + (m.length + 0.5) * 864e5).toISOString(), { month: "long" }) : "next month");

  const reached = $derived(!!d?.budget.spent.reached);
  const over = $derived(bounded && !!m && m.end !== undefined && m.end > monthly);
  const nearly = $derived(!!d?.budget.spent.nearly && !reached);
  const none = $derived(!!d && !d.models.configured && !d.models.pending);
  const served = $derived(!!duty?.by);
  const dot = $derived<"" | "warn" | "bad">(reached ? "bad" : none && duty?.late ? "bad" : (none && !served) || over || nearly ? "warn" : "");
  $effect(() => dots.set("/ai", dot || undefined));

  const head = $derived.by(() => {
    if (!d || !m) return null;
    if (none && duty?.by) return { title: `${dutySays(duty).statement}.`, sub: duty.late ? "Until it is back, nobody looks into what goes wrong." : "It looks after your cell, on a subscription you already have." };
    if (none) return { title: "Nobody thinks for you yet.", sub: "Your agents start as soon as they have an AI model." };
    if (d.models.pending) return { title: "A new model is starting.", sub: `${pretty(d.models.model ?? "It")} is ready in about a minute.`, acting: true };
    if (reached) return { title: "The agents' budget is used up.", sub: `They pause until ${nextName}. Your apps keep running.` };
    const pace = m.end !== undefined ? `About ${money(m.end)} by the end of ${name}.` : `Too early in ${name} to say where it ends.`;
    return bounded ? { title: `The agents used ${money(m.now)} of ${money(monthly)}.`, sub: pace } : { title: `${money(m.now)} for AI in ${name}.`, sub: pace };
  });

  // The budget, a step at a time; nothing changes before Apply.
  let draft = $state<number | null>(null);
  let saving = $state(false);
  let saveFailed = $state<unknown>(null);
  let saved = $state(false);
  const shown = $derived(draft ?? monthly);
  // From none, the first step holds what this month heads for.
  const up = () => (draft = shown ? step(shown, true) : cover(Math.max(m?.end ?? 0, m?.now ?? 0, (d?.spend.lastMonth ?? []).reduce((s, x) => s + x.agents, 0))));
  async function setBudget(set: number | { keys: Record<string, number> }) {
    // The API replaces the budget: everything else goes back as it is now.
    const b = must(await api.GET("/v0/models/budget"));
    must(await api.PUT("/v0/models/budget", { body: { currency: b.currency, monthly: typeof set === "number" ? set : b.monthly, agents: b.agents, keys: typeof set === "number" ? b.keys : set.keys, apps: b.apps, ownApps: b.ownApps, departments: b.departments, knowledge: b.knowledge, prices: b.prices } }));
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
      say("Saved");
      setTimeout(() => (saved = false), 4000);
    } catch (e) {
      saveFailed = e;
    } finally {
      saving = false;
    }
  }
  const statement = $derived(
    reached ? "The budget is used up" : !bounded ? "Nothing holds the agents" : over ? "The budget will not quite last" : nearly ? "The budget is nearly used" : m?.end !== undefined ? "The budget is enough" : "Within the budget so far",
  );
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
  type Deeper = "duty" | "brains" | "add" | "cell" | "budgets" | "prices" | "uses" | "keys" | "agents" | "tools";
  let deeper = $state<Deeper | null>(null);
  let fix = $state(""); // the provider whose form the brains open on
  let whose = $state("");
  const close = () => ((deeper = null), (fix = ""), reload.run());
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
    const u = unusual.find((x) => x.who.kind === "key" && !x.cap);
    const limit = cover((u?.spent ?? 0) * 1.5);
    return [
      // It refuses the key, the account or the model: only a person ends that (E-1055).
      ...d.models.providers.flatMap((x): Offer[] => {
        if (!x.refused) return [];
        const credit = x.refused.reason === "credit" ? serviceOf(x)?.credit : undefined;
        return [{ key: `refused/${x.name}/${x.refused.since}`, say: `${host(x)} refuses us.`, why: x.refused.detail, ...(credit ? { yes: "Add credit there", href: credit } : { yes: x.refused.reason === "refused" ? "Enter a new key" : x.refused.reason === "unknown" ? "Choose another model" : "Look at it", open: () => ((fix = x.name), (deeper = "brains")) }) }];
      }),
      (over || reached) && { key: `raise/${enough}`, say: reached ? "Shall we go on working?" : `The budget ends around ${until || "the last days"}.`, why: `${name} needs about ${money(m.end ?? m.now)}.`, yes: `Raise it to ${money(enough)}`, run: toBudget(enough, `Done. We may spend up to ${money(enough)} a month.`) },
// An app's unusual use opens an agent's task by itself (E-589); into a key from outside the cell cannot see, so a limit holds it.
      !!u && {
        key: `unusual/${u.key}/${new Date().toISOString().slice(0, 10)}`,
        say: `${u.title} is ${Math.round(growth(u))} times busier than usual.`,
        ask: `the unusual use of models by the ${u.who.kind} ${u.who.name}`,
        why: `It has no limit of its own. I would stop it at ${money(limit)} a month, so a lost key costs no more.`,
        yes: `Stop it at ${money(limit)}`,
        run: async () => {
          await setBudget({ keys: { ...d!.budget.keys, [u.who.name]: limit } });
          return { said: `Done. It stops at ${money(limit)} a month.`, undo: () => setBudget({ keys: d!.budget.keys && Object.fromEntries(Object.entries(d!.budget.keys).filter(([k]) => k !== u.who.name)) }) };
        },
      },
      !none && !bounded && m.end !== undefined && m.now > 0 && { key: "budget", say: "Nothing holds us when we spend.", why: `With a budget we pause at ${money(enough)}. Your apps keep running.`, yes: `Set ${money(enough)} a month`, run: toBudget(enough, `Done. We pause at ${money(enough)} a month.`) },
      !!fast && !!less && !!p && {
        key: `fast/${p.name}/${fast.name}`,
        say: `Quick work could be ${less}.`,
        why: `${pretty(p.model)} keeps the hard things.`,
        yes: `Use ${pretty(fast.name)}`,
        run: async () => {
          const set = async (f?: string) => {
            applied(await api.PUT("/v0/models", { body: { name: p.name, provider: p.provider, baseUrl: p.baseUrl, model: p.model, fast: f } }));
            await reload.run();
          };
          await set(fast.name);
          return { said: `Done. ${pretty(fast.name)} takes over in a minute.`, undo: () => set(undefined) };
        },
      },
      d.models.providers.length === 1 && d.models.configured && { key: "second", say: `If ${d.models.providers[0]!.provider === "cell" ? "your cell's own model" : host(d.models.providers[0]!)} fails, nobody steps in.`, why: "A second one keeps us working.", yes: "Add a second one", open: () => (deeper = "add") },
    ];
  });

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
  <Unread what="what AI costs" error={failed} onretry={reload.run} />
{:else if !d || !head || !m || !total}
  <Waiting title="Looking at your AI" />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} dot={dot} about="AI">
    {#if missed.length}<p class="missed">I could not read everything just now. <button class="lk" onclick={reload.run}>Try again</button></p>{/if}
  </Head>
  <div class="dwrap of"><Offers {offers} about="AI" /></div>

  {#if none}
  <div class="dgrid none">
    {#if duty?.by}<Duty {duty} onsteps={() => (deeper = "duty")} onadd={() => (deeper = "add")} onended={reload.run} />{:else}
    <First
      stops={[
        { key: "ask", title: "You say what you need", note: "in your own words", icon: "chat" },
        { key: "model", title: "A model thinks", note: "from a provider, or in your cell", marks: [{ title: "Mistral", mark: mark(["mistral"]) }, { title: "OpenAI", mark: mark(["openai"]) }, { title: "Claude", mark: mark(["claude", "anthropic"]) }], empty: true },
        { key: "done", title: "The agents do it", note: "set up, look into, repair", agent: true },
      ]}
      label="You say what you need, a model thinks about it, and the agents do it."
      title="I need a brain to work with"
      why="With a provider's key I answer everyone at once, and you set what it may cost a month. A model in your own cell does that too, and no question leaves it. Or the assistant you already pay for comes by and does the work."
    ><div class="start"><button type="button" class="b p" onclick={() => (deeper = "add")}>Connect a provider</button><button type="button" class="b" onclick={() => (deeper = "cell")}>Run one at home</button>{#if duty}<button type="button" class="b" onclick={() => (deeper = "duty")}>Use my own assistant</button>{/if}</div></First>
    {/if}
  </div>
  {:else}
  <div class="dh"><span class="ct"><Icon name="ai" /><h2>Where {name}'s money goes</h2></span></div>
  <div class="dwrap">
    <section class="dsec">
      <Money {d} all={everyone} {total} month={name} {money} onasker={openUse} onmodel={() => (deeper = "brains")} />
    </section>
  </div>

  <div class="dgrid">
    <section class="dsec wide" class:need={reached}>
      <div class="ch"><span class="ct"><Icon name="sliders" /><h2>How much may it cost</h2></span><button class="lk" onclick={() => (deeper = "budgets")}>Each one's limit ›</button></div>
      <div class="cost">
        <div>
          <div class="ds-b"><b>{statement}</b></div>
          <div class="bud">
            <span class="bst">
              <Stepper value={shown ? money(shown) : "No limit"} label="Budget of all agents per month" down={() => (draft = step(shown, false))} {up} min={shown <= 0} />
              {#if shown}<span class="small">a month</span>{/if}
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
          {#if d.spend.unpriced.length}
            <p class="small up">I do not know what {d.spend.unpriced.map(pretty).join(", ")} {d.spend.unpriced.length === 1 ? "costs" : "cost"}, so I count {d.spend.unpriced.length === 1 ? "it" : "them"} as expensive. <button class="lk" onclick={() => (deeper = "prices")}>Set a price ›</button></p>
          {/if}
          {#if stopped.length}<p class="small up bad">{stopped.slice(0, 2).map((u) => u.title).join(" and ")}{stopped.length > 2 ? ` and ${stopped.length - 2} more` : ""} stopped at {stopped.length === 1 ? "its" : "their"} limit. <button class="lk" onclick={() => (deeper = "budgets")}>Raise it ›</button></p>{/if}
        </div>
        <div>
          <Spark
            sofar={m.sofar}
            last={m.last}
            days={m.length}
            end={m.end ?? null}
            budget={shown || undefined}
            height={190}
            says={{
              budget: `The agents pause at ${money(shown)}`,
              end: m.end !== undefined ? `≈ ${money(m.end)}` : "",
              last: `${lastName} ${money(m.last.at(-1) ?? 0)}`,
              first: dateOf(0),
              final: dateOf(m.length - 1),
            }}
            label={`${bounded ? "The agents' spend" : "Spend"} in ${name}: ${money(m.now)} so far${m.end !== undefined ? `, about ${money(m.end)} at this pace` : ""}${shown ? `, budget ${money(shown)}` : ""}${m.last.length ? `, ${lastName} ${money(m.last.at(-1) ?? 0)}` : ""}.`}
          />
        </div>
      </div>
    </section>

    <Section icon="spark" title="Which brain works for what" statement={d.models.providers[0] ? `${pretty(d.models.providers[0].model)} does the thinking` : "No brain yet"}>
      {#snippet link()}<button class="lk" onclick={() => (deeper = "brains")}>Change ›</button>{/snippet}
      <Jobs models={d.models} cell={cellModels} onbrains={() => (deeper = "brains")} oncell={() => (deeper = "cell")} />
      {#if !cellModels.length}<button class="more" onclick={() => (deeper = "cell")}><Icon name="home" size={16} />Run one at home ›</button>{/if}
    </Section>

    <Section icon="team" title="Who uses it" statement={unusual.length ? `${unusual[0]!.title} is busier than usual` : asking.length ? `${Word(asking.length)} ${asking.length === 1 ? "asks" : "ask"} the models` : "Nobody asks yet"}>
      {#snippet link()}{#if asking.length}<button class="lk" onclick={() => openUse()}>All of them ›</button>{/if}{/snippet}
      <Use all={[...unusual, ...asking.filter((u) => !unusual.includes(u))].slice(0, 5)} apps={d.apps ?? []} {money} onopen={openUse} />
      <button class="more" onclick={() => (deeper = "keys")}><Icon name="key" size={16} />Give a program a key ›</button>
    </Section>

    <AskBand title="Questions about AI?" sub="" placeholder="Ask about AI" about="AI" suggest={["What does most of the money go to?", "Can I change the budget?", "What leaves the cell with AI?"]} />

    <Section
      icon="sec"
      title="What never leaves the house"
      wide
      statement={outside.length ? "Only what a question needs goes out" : "Nothing leaves your cell"}
    >
      {#snippet link()}<button class="lk" onclick={() => (deeper = "cell")}>{cellModels.length ? "Your models ›" : "Run one at home ›"}</button>{/snippet}
      <House
        stays={[{ icon: "lock", title: "Passwords and keys" }, { icon: "mic", title: "Speech" }, ...cellModels.filter((c) => c.ready > 0).map((c) => ({ icon: "server" as const, title: pretty(c.name) }))]}
        arrow={{ title: "The question", note: "and what was read for it", sealed }}
        out={outside.map((p) => ({ title: host(p), mark: mark(hostLogo(p)) }))}
      />
    </Section>

    {#if duty?.by}<Duty {duty} onsteps={() => (deeper = "duty")} onended={reload.run} />{/if}

    {#if d.remote}
      {@const r = d.remote}
      <Section icon="robot" title="Outside agents" statement={r.length ? `${Word(r.length)} outside ${r.length === 1 ? "agent works" : "agents work"} with yours` : "Your agents work alone"}>
        {#snippet link()}<button class="lk" aria-label="{r.length ? "Open" : "Add"} outside agents" onclick={() => (deeper = "agents")}>{r.length ? "Open ›" : "Add ›"}</button>{/snippet}
        <Lend icon="robot" eg="say, a supplier's order desk" label="The outside agents yours may ask" items={r.map((x) => ({ title: x.name }))} />
      </Section>
    {/if}
    {#if d.mcp}
      {@const t = d.mcp}
      <Section icon="tools" title="Outside tools" need={failing.length > 0} statement={failing.length ? `${failing[0]!.name} did not answer` : t.length ? `${Word(t.length)} ${t.length === 1 ? "system lends its" : "systems lend their"} tools` : "Only the cell's own tools"}>
        {#snippet link()}<button class="lk" aria-label="{t.length ? "Open" : "Add"} outside tools" onclick={() => (deeper = "tools")}>{t.length ? "Open ›" : "Add ›"}</button>{/snippet}
        <Lend icon="tools" eg="say, your ticket desk" label="The systems that lend their tools" items={t.map((x) => ({ title: x.name, note: x.lastCall && !x.lastCall.ok ? "did not answer" : x.readOnly.length ? plural(x.readOnly.length, "tool") : "no tool yet", bad: !!x.lastCall && !x.lastCall.ok }))} />
      </Section>
    {/if}

    <Last text={last ? `Latest here: ${last}` : "Nothing changed here lately."} label="the AI" />
  </div>
  {/if}
{/if}

{#if d && deeper}
  {#if deeper === "duty"}<Sheet title="Your own assistant does the work" icon="clock" about="letting my own AI assistant do the agents' work" onclose={close}><DutySteps /></Sheet>
  {:else if deeper === "brains" || deeper === "add"}<Brains add={deeper === "add"} {fix} currency={cur} onclose={close} />
  {:else if deeper === "cell"}<CellBrains apps={d.apps ?? []} onclose={close} />
  {:else if deeper === "budgets" || deeper === "prices"}<Budgets models={d.models} apps={d.apps ?? []} prices={deeper === "prices"} onclose={close} />
  {:else if deeper === "uses"}<Uses all={everyone} usage={d.usage} apps={d.apps ?? []} {money} start={whose} onclose={close} />
  {:else if deeper === "keys"}<Keys tokensPerHour={d.models.tokensPerHour} onclose={close} />
  {:else if deeper === "agents"}<OutsideAgents onclose={close} />
  {:else}<OutsideTools onclose={close} />{/if}
{/if}

<style>
  .none {
    margin-top: var(--s8);
  }
  .start {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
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
