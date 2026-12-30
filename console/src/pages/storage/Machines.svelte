<script lang="ts">
  // Machines (E-552, E-577): the answer to "are the machines all right?",
  // the machines themselves with what runs in them and what becomes of it
  // if one fails, how busy they were, whether more fits, and one more in
  // three steps, with its price where the host names one (E-564), or booked
  // at the host and joining by itself (E-660). Every
  // role reads; planned work, sites, removing and adding are the admins'.
  import { said } from "../../lib/audit";
  import { Whom } from "../../lib/who";
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { money } from "../../lib/deploy";
  import { healthOf, onMachine } from "../../lib/health";
  import { sizeOf as big } from "../../lib/room";
  import { list, decimal, machineName, plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import { upToDate } from "../../lib/visit.svelte";
  import { areas } from "../../lib/weeklog";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import { moment } from "../../shell/moment.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Num from "../../ds/Num.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import { extrasHead } from "../../lib/extras";
  import More from "../../ds/page/More.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tank from "../../ds/viz/Tank.svelte";
  import Trend from "../../ds/viz/Trend.svelte";
  import { itemPath } from "../../lib/route";
  import type { PageProps } from "../page";
  import { parts } from "../../lib/api/parts";
  import AddMachine from "./AddMachine.svelte";
  import BookMachine from "./BookMachine.svelte";
  import BudgetSheet from "./BudgetSheet.svelte";
  import Extras from "./Extras.svelte";
  import MachineRoom from "./MachineRoom.svelte";
  import WhatIf from "./WhatIf.svelte";
  import MachineSheet from "./MachineSheet.svelte";
  import { roomOn } from "./disks";
  import { busy, canDeclare, diskShort, head, load as loadOf, pct } from "./machines";
  import Fence from "../../ds/page/Fence.svelte";
  import { beside, phone } from "../../ds/phone.svelte";

  type S = components["schemas"];
  type Node = S["Node"];
  type Data = { nodes: Node[]; apps: S["App"][]; cap?: S["Capacity"]; health: S["CellHealth"] | null; usage: Map<string, S["Usage"]>; trends?: S["Trends"]; extras: S["Extra"][]; changes: S["ChangeRequest"][] };

  let { admin, plan, open, onnavigate }: PageProps = $props();

  let d = $state<Data | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);

  async function load(from = api) {
    try {
      const asking = from.GET("/v0/nodes").then(must);
      const asked = parts({
        cap: from.GET("/v0/capacity").then(must),
        health: healthOf(),
        usage: asking.then((nodes) => Promise.all(nodes.filter((n) => n.ready).map((n) => from.GET("/v0/nodes/{name}/usage", { params: { path: { name: n.name }, query: { range: "24h" } } }).then(must)))),
        trends: from.GET("/v0/trends", { params: { query: { range: "24h" } } }).then(must),
        extras: from.GET("/v0/extras").then(must),
        changes: from.GET("/v0/changes").then(must),
      });
      const [nodes, apps] = await Promise.all([asking, from.GET("/v0/apps").then(must)]);
      const ready = nodes.filter((n) => n.ready);
      const p = await asked;
      d = { nodes, apps, cap: p.got.cap, health: p.got.health ?? null, usage: new Map((p.got.usage ?? []).map((u, i) => [ready[i]!.name, u])), trends: p.got.trends, extras: p.got.extras ?? [], changes: p.got.changes ?? [] };
      missed = p.missed;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  // Machines are not on the event stream: the poll finds them, quickly while a join key is out or one leaves.
  let join = $state<S["Join"] | null>(null);
  const moving = $derived(!!d?.nodes.some((n) => n.leaving));
  const reload = upToDate(load, { every: () => (join || moving ? 5000 : 30000) });

  // One more machine: the names before the key was made tell which one came in.
  let adding = $state(false);
  let before = $state<string[]>([]);
  let joined = $state<Node>();
  function add() {
    adding = true;
    if (join) return;
    joined = undefined;
    before = (d?.nodes ?? []).map((n) => n.name);
  }
  $effect(() => {
    const n = join && d?.nodes.find((x) => !before.includes(x.name));
    if (!n) return;
    joined = n;
    join = null;
    moment.show("happy", `${machineName(n.name)} joined.`);
  });

  // A machine booked at the host (E-660): who bought it left the console,
  // so the page finds out by itself, quickly while one is on its way.
  let booked = $state<S["Bookings"]>();
  let bookingFailed = $state<unknown>(null);
  let booking = $state(false);
  const coming = $derived((booked?.machines ?? []).filter((x) => !["joined", "leaving", "left"].includes(x.state)));
  const budget = $derived(booked?.budget);
  let budgeting = $state(false);
  const quick = $derived(booking || budgeting || !!booked?.asked || coming.length > 0);
  async function look() {
    try {
      const was = new Set(coming.map((x) => x.id));
      booked = must(await api.GET("/v0/bookings"));
      bookingFailed = null;
      const here = booked.machines.find((x) => was.has(x.id) && x.state === "joined");
      if (here) {
        moment.show("happy", `${machineName(here.name)} joined.`);
        void reload.run();
      }
    } catch (e) {
      bookingFailed = e;
    }
  }
  $effect(() => {
    if (!plan?.books) return;
    const every = quick ? 5000 : 60000;
    void untrack(look);
    const t = setInterval(look, every);
    return () => clearInterval(t);
  });
  const more = $derived(plan?.books ? { open: () => void (booking = true) } : plan ? { href: plan.url } : { open: add });

  const cores = $derived((d?.nodes ?? []).filter((n) => n.ready).reduce((s, n) => s + n.cpu, 0));
  const series = $derived(d ? loadOf([...d.usage.values()], cores) : []);
  const shares = $derived(series.map((p) => p.share));
  const disks = $derived(d ? roomOn(d.cap, [], d.nodes) : null);
  const h = $derived(d ? head(d.nodes, d.cap, (n) => onMachine(d!.health, n.name), shares, disks) : null);
  $effect(() => dots.set("/machines", h?.dot === "bad" || h?.dot === "wait" ? h.dot : h?.dot === "warn" || h?.acting ? "warn" : undefined));
  const step = $derived([...(d?.usage.values() ?? [])][0]?.step ?? 300);
  const marks = $derived([...(d?.usage.values() ?? [])].flatMap((u) => (u.actions ?? []).map((a) => ({ at: Date.parse(a.startedAt), label: a.action === "join" ? `${machineName(a.actor)} joined` : `${Whom(a.actor, a.actorKind)}: ${a.detail || said(a.action)}`, tone: a.actorKind === "person" ? ("plain" as const) : ("agent" as const) }))));
  const shifts = $derived((d?.trends?.shifts ?? []).filter((s) => s.target.startsWith("node/") && (s.figure === "cpu" || s.figure === "memory")));
  const figure = (s: S["Trends"]["shifts"][number]) => (s.figure === "cpu" ? `processor ${decimal(s.before)} → ${decimal(s.now)} cores` : `memory ${big(s.before)} → ${big(s.now)}`);
  const oldest = $derived([...(d?.nodes ?? [])].sort((x, y) => x.joined.localeCompare(y.joined))[0]);
  const newest = $derived([...(d?.nodes ?? [])].sort((x, y) => y.joined.localeCompare(x.joined))[0]);

  // Room for more: what the apps may ask for, against what the machines have.
  const rooms = $derived(
    !d?.cap ? [] : [
      { label: "Memory", r: d.cap.memory, say: big },
      { label: "Processor", r: d.cap.cpu, say: (v: number) => plural(Math.round(v), "core") },
    ].map((x) => ({ ...x, held: pct(x.r.reserved, x.r.size) ?? 0, peak: x.r.peak === undefined ? undefined : (pct(x.r.peak, x.r.size) ?? 0) })),
  );

  const arriving = (x: S["Bookings"]["machines"][number]) => (x.state === "failed" ? "Tap to see what happened" : x.state === "joining" ? "It is joining now" : x.state === "starting" ? "It is being set up" : `${plan?.name ?? "Your host"} has the order`);

  // The machine the address names is open over the page.
  const show = (name = "") => onnavigate(name ? itemPath("/machines", name) : "/machines");
  const m = $derived(d?.nodes.find((n) => n.name === open));

  let failing = $state("");
  // A machine whose memory is nearly full, and who has room for some of it: the way out stands right there.
  const roomy = $derived((d?.nodes ?? []).filter((n) => n.ready && !n.leaving && n.memoryUsed !== undefined && n.memoryUsed / n.memory < 0.75).toSorted((a, b) => b.memory - b.memoryUsed! - (a.memory - a.memoryUsed!))[0]);

  const easing = $derived(admin && ask.can && roomy ? (name: string) => ask.open(`The memory of ${machineName(name)} is nearly full. Move one of its apps to ${machineName(roomy.name)}, the one that helps most and is missed least while it moves.`, "Machines", true) : undefined);

  const offers = $derived.by((): (Offer | null | undefined | false)[] => {
    if (!d || !admin) return [];
    const away = d.nodes.find((n) => canDeclare(n));
    const spare = d.cap?.spare;
    const names = (spare?.apps ?? []).map((a) => d!.apps.find((x) => x.name === a)?.title || a);
    return [
      away && { key: `gone/${away.name}/${away.since}`, say: `${machineName(away.name)} stopped answering ${ago(away.since)}.`, why: "Often it is only turned off or stuck, and a restart restores it. If it is gone for good, I go on without it.", yes: "See what to do", open: () => show(away.name) },
      disks?.short && { key: `full/${disks.machine?.name ?? ""}`, say: disks.machine ? `The disk of ${machineName(disks.machine.name)} is running short.` : "The disks are running short.", why: diskShort(disks), yes: "See what helps", href: "/storage" },
      !d.cap?.enough && spare && { key: `spare/${spare.machine}`, say: `If ${machineName(spare.machine)} failed, ${names.length > 3 ? `${names.length} apps` : list(names)} would stand still.`, why: `The other machines are ${big(spare.short)} of memory short. One more machine${d.cap?.add?.memory ? ` with ${big(d.cap.add.memory)} or more` : ""} closes the gap.`, yes: "Add a machine", ...more },
      // Short with every machine running: within a budget the cell books by itself (E-661).
      plan?.books && booked && !coming.length && d.cap && !d.cap.enough && !spare && (budget?.over
        ? { key: `over/${budget.limit}`, say: "I would book one more machine, and it is beyond the budget.", why: `${d.cap.reasons[0] ?? ""} Up to ${money(budget.limit, budget.currency)} a month I book by myself, and ${money(budget.used, budget.currency)} of it are in use. Until then apps may get slower when all are busy.`, yes: "Raise the budget", open: () => void (budgeting = true) }
        : !budget && { key: "short", say: "One more machine would help.", why: `${d.cap.reasons[0] ?? ""} It is here some 10 minutes after you book it. With a budget I do that by myself next time.`, yes: "Add a machine", open: () => void (booking = true) }),
    ];
  });
</script>

{#snippet one()}
  {#each coming as x (x.id)}
    <button type="button" class="slot" class:wait={x.state !== "failed"} onclick={() => (booking = true)}><span class="mt {x.state === 'failed' ? 'warn' : 'neu'}"><Icon name={x.state === "failed" ? "warn" : "server"} /></span><b>{x.state === "failed" ? "It got stuck" : "One more is on its way"}</b><small>{arriving(x)}</small></button>
  {/each}
  {#if plan?.books}
    {#if !coming.length}<button type="button" class="slot" onclick={() => (booking = true)}><span class="mt neu"><Icon name="plus" /></span><b>Add a machine</b><small>{plan.machine ? `${money(plan.machine.price, plan.machine.currency)} a month, ${big(plan.machine.disk)} of disk` : `from ${plan.name}`}</small></button>{/if}
  {:else if plan}
    <a class="slot" href={plan.url}><span class="mt neu"><Icon name="plus" /></span><b>Add a machine</b><small>{plan.machine ? `${money(plan.machine.price, plan.machine.currency)} a month, ${big(plan.machine.disk)} of disk` : `from ${plan.name}`}</small></a>
  {:else}
    <button type="button" class="slot" class:wait={join} onclick={add}><span class="mt neu"><Icon name={join ? "server" : "plus"} /></span><b>{join ? "Waiting for the new one" : "Add a machine"}</b><small>{join ? "It stands here once it joined" : "any server, in a few minutes"}</small></button>
  {/if}
{/snippet}

{#snippet ways()}{#if d}
  {#if admin}<section class="dsec wide"><Fence><div class="slots">{@render one()}</div></Fence></section>{/if}
  {#if d.nodes.length > 1 && d.nodes.some((n) => n.ready)}<section class="dsec wide"><Fence><WhatIf nodes={d.nodes} apps={d.apps} cap={d.cap} bind:failing /></Fence></section>{/if}
{/if}{/snippet}

{#snippet extras()}{#if d}<Extras all={d.extras} {admin} {more} onload={() => load()} />{/if}{/snippet}

{#if failed && !d}
  <Unread what="your machines" error={failed} onretry={() => load()} />
{:else if !d || !h}
  <Waiting title="Looking at your machines" />
{:else}
  <Head title={h.title} sub={h.sub} dot={h.dot} acting={h.acting} about="Machines">
    {#if missed.length}<p class="missed">I could not read everything just now. <button class="lk" onclick={() => load()}>Try again</button></p>{/if}
  </Head>
  {#if failed}<Unread what="your machines" error={failed} stale onretry={() => load()} />{/if}

  <Front row={560}>
    {#snippet side()}
      <Offers {offers} about="Machines" />
    {/snippet}
    {#snippet asks()}
      <AskBand
        title="Something slow?"
        placeholder="Everything was slow yesterday afternoon"
        about="Machines"
        deeds={admin ? [
          !!plan?.books && !!booked && { icon: "card", label: budget ? "Change the budget" : "Set a budget", go: () => (budgeting = true) },
        ] : []}
        suggest={["Is there room for more apps?", "Which machine can go?"]}
      />
      {#if beside.current}{@render ways()}{/if}
    {/snippet}
    <section class="dsec wide"><Fence>
      <MachineRoom nodes={d.nodes} apps={d.apps} filling={disks?.short ? (disks.machine ? [disks.machine.name] : d.nodes.length === 1 ? [d.nodes[0]!.name] : []) : []} {failing} onopen={show} onease={easing} />
    </Fence></section>
    {#if !beside.current}{@render ways()}{/if}
  </Front>
  <div class="dgrid">

    {#snippet busyPart()}{#if d}
    <Section icon="server" title="How busy" statement={series.length ? `${Math.round(100 * (shares.at(-1) ?? 0))} % now` : "No load measured yet"}>
      {#if series.length}
        <Trend label="The last 24 hours" points={series.map((p) => ({ at: new Date(p.at).toISOString(), v: p.share }))} {step} end={series.at(-1)!.at} span={864e5} max={Math.max(0.5, ...shares)} format={(v) => `${Math.round(v * 100)} %`} {marks} />
      {/if}
      {#each shifts as s}
        <p class="shift" class:worse={s.worse}><Icon name={s.worse ? "up" : "check"} size={13} />{machineName(s.target.slice(5))}: {figure(s)} against the day before</p>
      {/each}
    </Section>{/if}{/snippet}
    {#if !phone.current}{@render busyPart()}{/if}

    {#snippet roomPart()}{#if d}{#if d.cap}
      <Section icon="apps" title="Room for more" statement={d.cap.enough ? "There is room for more" : d.cap.add ? "One more machine would help" : "It gets tight"}>
        <div class="rooms">
          {#each rooms as r}
            <div class="rm">
              <Tank height={132} pct={r.held} mark={r.peak} said={r.peak === undefined ? undefined : `busiest ${r.peak} %`} label="{r.label}: {r.say(r.r.reserved)} of {r.say(r.r.size)} promised{r.peak === undefined ? '' : `, at most ${r.peak} % in use at once`}"><b><Num text="{r.held} %" /></b></Tank>
              <b>{r.label}</b><small>{r.say(r.r.size - r.r.reserved)} free of {r.say(r.r.size)}</small>
            </div>
          {/each}
        </div>
        {#if plan?.books && booked}
          <p class="own"><Icon name={budget ? "check" : "server"} size={14} /><span>{budget ? `When it gets tight, I book a machine by myself, up to ${money(budget.limit, budget.currency)} a month.` : "When it gets tight, I can book a machine by myself, within a budget you set once."}</span>{#if admin}<button type="button" class="lk sm" onclick={() => (budgeting = true)}>{budget ? "Change" : "Set a budget"} ›</button>{/if}</p>
        {/if}
        {#if ask.can}<button type="button" class="lk sm" onclick={() => ask.open("I think about adding an app. Is there room for it?", "Machines")}>Ask whether an app fits ›</button>{/if}
      </Section>
    {/if}{/if}{/snippet}
    {#if !phone.current}{@render roomPart()}{/if}

    <More
      title="More"
      wide
      lines={[
        phone.current && { key: "busy", icon: "server", name: "How busy", is: series.length ? `${Math.round(100 * (shares.at(-1) ?? 0))} % now` : "not measured yet", body: busyPart, wide: true },
        phone.current && !!d.cap && { key: "room", icon: "apps", name: "Room for more", is: d.cap.enough ? "enough" : "it gets tight", tone: d.cap.enough ? undefined : "warn", body: roomPart, wide: true },
        d.extras.length > 0 && { key: "extras", icon: "sliders", name: "Runs while there is room", is: extrasHead(d.extras), body: extras, wide: true },
      ]}
    />

    <Last text={newest && oldest && newest !== oldest ? `The newest, ${machineName(newest.name)}, joined ${ago(newest.joined)}.` : oldest ? `${machineName(oldest.name)} has run since ${ago(oldest.joined)}.` : "No machine yet."} label="machines" did={d.changes.filter((c) => areas(c).includes("store"))} />
  </div>
{/if}

{#if m && d}
  {#key m.name}<MachineSheet {m} nodes={d.nodes} apps={d.apps} cap={d.cap} health={d.health} usage={d.usage.get(m.name)} {admin} onload={() => load()} booked={booked?.machines.find((x) => x.name === m.name && x.state !== "left")} {plan} onease={easing} onclose={() => show()} />{/key}
{/if}
{#if booking && plan}<BookMachine {plan} {booked} failed={bookingFailed} onclose={() => (booking = false)} onshow={(n) => ((booking = false), show(n))} />{/if}
{#if budgeting && plan}<BudgetSheet {plan} {booked} onclose={() => (budgeting = false)} onchange={look} />{/if}
{#if adding}<AddMachine cap={d?.cap} bind:join {joined} onclose={() => (adding = false)} onshow={(n) => ((adding = false), show(n))} />{/if}

<style>
  .own {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 8px;
    margin: var(--s4) 0 var(--s2);
    font-size: var(--t-cap);
    line-height: 1.5;
    color: var(--t2);
  }
  .own span {
    flex: 1 1 220px;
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
  button.lk.sm {
    margin-top: var(--s4);
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--link);
  }
  /* The free place beside the others. */
  .slots {
    display: grid;
    gap: var(--s2);
  }
  .slot {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    align-items: center;
    gap: 0 12px;
    margin: calc(-1 * var(--s2));
    padding: var(--s2);
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    text-decoration: none;
  }
  .slot:hover {
    background: var(--tint-ink);
  }
  .slot .mt {
    grid-row: 1 / 3;
    width: 32px;
    height: 32px;
  }
  .slot b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .slot small {
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
    text-wrap: pretty;
  }
  .shift {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 8px 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .shift.worse {
    color: var(--warn-ink);
  }
  .rooms {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 180px), 1fr));
    gap: var(--s4);
    margin-top: var(--s4);
  }
  .rm {
    display: grid;
    font-size: var(--t-sm);
  }
  .rm > b {
    margin-top: 10px;
    font-weight: 600;
  }
  .rm > small {
    font-size: var(--t-cap);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .rm :global(.tk > span) {
    place-content: end start;
    padding: 0 0 8px 14px;
  }
  .rm :global(.tk b) {
    font-size: var(--t-num);
    font-weight: 600;
    letter-spacing: var(--tr-d);
  }
  @media (prefers-reduced-motion: no-preference) {
    .slot.wait .mt {
      animation: breathe 1.4s ease-in-out infinite alternate;
    }
  }
</style>
