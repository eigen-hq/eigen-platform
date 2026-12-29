<script lang="ts">
  // The audit log (E-552, E-577): who did what in the cell. The picture is
  // who was busy on which day; a question, a face, a light, an app or a kind
  // narrows it, and below stands what each one did, day by day. Each action
  // opens its detail; the raw record and the export are one click deeper.
  import { agentLabel, agentOf } from "../../lib/who";
  import { tick } from "svelte";
  import { api, must, signedIn, type Api } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { needs, readAsk, type Span } from "../../lib/auditask";
  import { auditCsv, failed as notDone, fits, said, Who, type Filter } from "../../lib/audit";
  import { deed } from "../../lib/deed";
  import { counted, grouped, headOf, targetWord, top } from "../../lib/auditview";
  import { download } from "../../lib/csv";
  import { logoKeys, mark } from "../../lib/logos";
  import { newest, STALE } from "@cell/ui/newest";
  import { ROLES } from "../../lib/team";
  import { plural } from "../../lib/text";
  import { visit } from "../../lib/visit";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import First from "../../ds/page/First.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import PunchCard, { type Puncher } from "../../ds/viz/PunchCard.svelte";
  import ActionSheet from "./ActionSheet.svelte";
  import { phone } from "../../ds/phone.svelte";
  import DayStory from "./DayStory.svelte";
  import type { PageProps } from "../page";
  import Fence from "../../ds/page/Fence.svelte";

  let { admin }: PageProps = $props();

  type Action = components["schemas"]["Action"];
  type Days = "7" | "30" | "90";
  let days = $state<Days>("7");
  let rows = $state<Action[] | null>(null);
  let next = $state<string | undefined>();
  let failed = $state<unknown>(null);
  let more = $state(false);
  let exporting = $state(false);
  let exportFailed = $state<unknown>(null);

  const since = (d: Days) => new Date(Date.now() - Number(d) * 86400_000).toISOString();
  const page = (from: string, limit: number, before?: string, via: Api = api) => via.GET("/v0/actions", { params: { query: { since: from, limit, before } } });
  const guard = newest();
  let from = "";
  /** The period the rows are of: they stay until those of another one are read. */
  let told = $state<Days>("7");
  let names = $state<Record<string, string>>({});
  let apps = $state<components["schemas"]["App"][]>([]);
  const named = Promise.allSettled([api.GET("/v0/users").then(must), api.GET("/v0/apps").then(must)]).then(([u, a]) => {
    if (u.status === "fulfilled") names = Object.fromEntries(u.value.map((x) => [x.username, x.name || x.username]));
    if (a.status === "fulfilled") apps = a.value;
  });
  // Names and titles only make the rows read better; without them they show usernames and app names.
  const titles = $derived(Object.fromEntries(apps.map((x) => [x.name, x.title || x.name])));
  // Only the first read, unfiltered, goes through visit; a changed period asks anew.
  async function load(via = api) {
    from = since(days);
    failed = null;
    try {
      const answer = await guard(page(from, 200, undefined, via));
      if (answer === STALE) return;
      const p = must(answer);
      await named; // else every sentence breaks anew once the names are there
      rows = p.actions;
      next = p.next;
      told = days;
    } catch (e) {
      failed = e;
    }
  }
  async function loadMore() {
    if (!rows || !next) return;
    more = true;
    try {
      const answer = await guard(page(from, 200, next));
      if (answer === STALE) return;
      const p = must(answer);
      rows = [...rows, ...p.actions];
      next = p.next;
      failed = null;
    } catch (e) {
      failed = e;
    } finally {
      more = false;
    }
  }
  const reload = visit(load);
  let opened = false;
  $effect(() => () => reload.stop());
  $effect(() => {
    void days;
    if (opened) {
      load();
    } else {
      opened = true;
      reload.run();
    }
  });
  // What narrows the log, each on its own: kind, who, which app, when, a word.
  let kind = $state<Filter>("all");
  let actor = $state("");
  let target = $state("");
  let span = $state<Span | null>(null);
  let word = $state("");
  let q = $state("");
  let missed = $state(false);
  let answer = $state<HTMLElement>();
  // The operator and the machines stand in the picture as one each.
  const row = (a: Action) => (a.actorKind === "operator" ? "#operator" : a.actorKind === "machine" ? "#machine" : a.actorKind === "agent" ? `#agent/${agentOf(a.actor) ?? a.actor}` : a.actor);
  const keep = (a: Action) => {
    const t = Date.parse(a.startedAt);
    return (!actor || row(a) === actor) && (!target || a.targets.includes(target)) && (!span || (t >= span.from && t < span.to)) && (!word || `${a.action} ${said(a.action)}`.toLowerCase().includes(word));
  };
  const shown = $derived((rows ?? []).filter((a) => fits(a, kind) && keep(a)));
  const narrowed = $derived(kind !== "all" || !!actor || !!target || !!span || !!word);
  const clear = () => ((kind = "all"), (actor = target = word = q = ""), (span = null), (missed = false));

  function asked(e?: SubmitEvent) {
    e?.preventDefault();
    if (!q.trim()) return;
    const r = readAsk(q, { people: names, apps: titles, me: signedIn()?.username });
    missed = !Object.keys(r).length;
    if (missed) return;
    [kind, actor, target, word, span] = [r.kind ?? "all", r.actor ?? "", r.target ?? "", r.word ?? "", r.span ?? null];
    if (r.span && Number(needs(r.span)) > Number(days)) days = needs(r.span);
    // The answer stands below the picture: go there.
    void tick().then(() => answer?.scrollIntoView({ block: "start", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" }));
  }
  const tryThis = (text: string) => ((q = text), asked());

  const head = $derived(rows ? headOf(rows, Number(told), !!next) : null);
  /** Nothing in the period at all: what this page will do stands here instead of empty cards. */
  const none = $derived(!!rows && !rows.length && !next);
  const nameOf = (key: string) => (key === "#operator" ? "The platform" : key === "#machine" ? "Machines" : key.startsWith("#agent/") ? agentLabel(key.slice(7)) : (names[key] ?? key.replace(/^admin$/, "Admin account")));
  const person = (a: Action) => (a.actorKind === "person" ? (names[a.actor] ?? a.actor) : Who(a));
  const inWords = (t: string) => targetWord(t, (k, n) => (k === "app" ? titles[n] : k === "user" ? names[n] : k === "group" ? ROLES.find((r) => r.group === n)?.all : undefined));

  // The picture's columns: a day each, or a week each for 90 days. The last one ends now.
  const cols = $derived.by(() => {
    const step = days === "90" ? 7 : 1, n = days === "90" ? 13 : Number(days);
    return Array.from({ length: n }, (_, i) => {
      const a = new Date();
      a.setHours(0, 0, 0, 0);
      a.setDate(a.getDate() - (n - 1 - i) * step - (step - 1));
      const b = new Date(a);
      b.setDate(b.getDate() + step);
      const at = (d: Date) => d.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
      const today = step === 1 && i === n - 1;
      return { from: a.getTime(), to: b.getTime(), short: today ? "Today" : n === 7 ? a.toLocaleDateString("en-GB", { weekday: "short" }) : n === 30 ? String(a.getDate()) : at(a), long: today ? "today" : step === 1 ? a.toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" }) : `the week from ${at(a)}` };
    });
  });
  const col = $derived(span ? cols.findIndex((c) => c.from === span!.from && c.to === span!.to) : -1);
  const ROWS = $derived(phone.current ? 4 : 7);
  let everyone = $state(false);
  const all = $derived(top((rows ?? []).map(row), 99));
  const card = $derived<Puncher[]>(
    (everyone ? all : all.slice(0, ROWS)).map(([key]) => {
      const mine = (rows ?? []).filter((a) => row(a) === key);
      const per = cols.map((c) => mine.filter((a) => Date.parse(a.startedAt) >= c.from && Date.parse(a.startedAt) < c.to));
      const k = mine[0]!.actorKind;
      return { key, name: nameOf(key), kind: k === "person" ? "person" : k === "agent" ? "agent" : "other", icon: k === "operator" ? "set" : k === "machine" ? "server" : undefined, n: per.map((x) => x.length), bad: per.map((x) => x.filter(notDone).length) };
    }),
  );
  const pickDot = (w: string, c: number) => ((actor = w), (span = c >= 0 ? { from: cols[c]!.from, to: cols[c]!.to, label: cols[c]!.long } : null));

  const onApps = $derived(top((rows ?? []).flatMap((a) => a.targets.filter((t) => t.startsWith("app/"))), 12));
  const KINDS: [Filter, string][] = [
    ["all", "All"],
    ["person", "People"],
    ["agent", "Agents"],
    ["operator", "The platform"],
    ["machine", "Machines"],
    ["failed", "Did not go through"],
    ["incident", "Incidents"],
    ["security", "Security"],
  ];
  const chips = $derived(
    [
      kind !== "all" && { text: KINDS.find(([k]) => k === kind)![1], off: () => (kind = "all") },
      actor && { text: nameOf(actor), off: () => (actor = "") },
      target && { text: inWords(target), off: () => (target = "") },
      word && { text: `"${word}"`, off: () => (word = "") },
      span && { text: span.label, off: () => (span = null) },
    ].filter((x) => !!x),
  );

  let open = $state<Action | null>(null);
  // Older than what is read anew, it stays as it was but for its undo.
  async function tookBack(a: Action) {
    await load();
    if (open?.id === a.id) open = rows?.find((x) => x.id === a.id) ?? { ...a, undo: "done" };
  }
  const appOf = (a: Action) => apps.find((x) => a.targets.includes(`app/${x.name}`));

  async function exportCsv() {
    exporting = true;
    exportFailed = null;
    try {
      // Every filter rides along on every page the export reads.
      const { name, body } = await auditCsv(async (s, before) => {
        const p = must(await page(s, 1000, before));
        return { ...p, actions: p.actions.filter(keep) };
      }, from, kind);
      download(name, body);
    } catch (e) {
      exportFailed = e;
    } finally {
      exporting = false;
    }
  }

  const offers = $derived.by((): (Offer | false)[] => {
    const list = rows ?? [];
    // One operation that failed again and again on one app that exists: any
    // other name in a target is what somebody typed, and no text for the agent.
    const stuck = grouped(list.filter((a) => notDone(a) && appOf(a)), (a) => `${a.action}|${appOf(a)!.name}`).find(([, l]) => l.length >= 3);
    const stuckSays = stuck && `${person(stuck[1][0]!)} ${deed(stuck[1], inWords)}, and it did not go through.`;
    return [
      !!stuck && !!stuckSays && ask.can && {
        key: `stuck:${stuck[0]}`,
        say: stuckSays,
        why: "Trying once more will not help.",
        yes: "Fix with agent",
        open: () => ask.open(`${stuckSays} What stands in its way?`, "Audit log", true),
      },
    ];
  });
</script>

{#snippet older()}{#if next}<div class="pline0 end"><button class="b" onclick={loadMore} disabled={more}>{more ? "Loading …" : "Show older"}</button></div>{/if}{/snippet}
{#if failed && !rows}
  <Unread what="the audit log" error={failed} onretry={() => load()} />
{:else if !head}
  <Waiting title="Reading the record" />
{:else}
  <Head title={head.title} sub={head.sub} dot={rows?.some((a) => notDone(a)) ? "warn" : ""} />
{/if}

<!-- Nothing stands under the wait: it would move once the page is there. -->
{#if head || rows || failed}
{#if none}
  <div class="dgrid top">
    <First
      stops={[
        { key: "do", title: "Someone changes something", note: "a person, an agent or the platform", icon: "team" },
        { key: "log", title: "I write it down", note: "who, what and when", icon: "log", empty: true },
        { key: "ask", title: "You ask", note: "\"Who opened this app to everyone?\"", icon: "chat", empty: true },
      ]}
      label="Someone changes something, I write down who, what and when, and you ask about it later."
      title="Nothing gets lost here"
      why="Every change in your cell is kept, and nobody can alter the record."
    >{#if days !== "90"}<button class="b" onclick={() => (days = "90")}>Look at the last 90 days</button>{/if}</First>
  </div>
{:else}
<div class="dwrap top col">
  <form class="dsec find" onsubmit={asked}>
    <Icon name="search" size={20} />
    <input bind:value={q} type="text" autocomplete="off" enterkeyhint="search" placeholder="What did Jonas change last week?" aria-label="Ask the log who did what" />
    <button class="b p" disabled={!q.trim()} aria-label="Find it"><span>Find it</span><i><Icon name="arrow" size={16} /></i></button>
    {#if missed}<p role="status">Name a person, an app or a day.</p>
    {:else if !narrowed}<p>{#each ["What did the agents do today?", "What broke this month?", "Who changed admin rights this month?"] as t (t)}<button type="button" onclick={() => tryThis(t)}>{t}</button>{/each}</p>{/if}
  </form>

  {#if rows}
    <section class="dsec"><Fence>
      <div class="ch">
        <span class="ct"><Icon name="log" /><h2>Who did what</h2></span>
        <Seg label="Period" options={[["7", "7 days"], ["30", "30 days"], ["90", "90 days"]]} bind:value={() => days, (v) => ((days = v), (span = null))} />
      </div>
      {#if card.length}
        <PunchCard rows={card} {cols} failed={(rows ?? []).filter(notDone).length} who={actor} {col} label="Who did something when, over the last {days} days{next ? ', the newest read so far' : ''}" onpick={pickDot} />
        {#if all.length > ROWS}<div class="pline0"><button class="lk" onclick={() => (everyone = !everyone)}>{everyone ? "Only the busiest" : `All ${all.length} ›`}</button></div>{/if}
      {/if}
      <div class="flt" role="group" aria-label="Which actions">
        {#each KINDS as [k, t] (k)}{#if k === "all" || rows.some((a) => fits(a, k))}<button type="button" class:on={kind === k} aria-pressed={kind === k} onclick={() => (kind = k)}>{t}</button>{/if}{/each}
      </div>
      {#if onApps.length > 1}
        <div class="flt apps" role="group" aria-label="On which app">
          <span class="cap2">On</span>
          {#each onApps as [x, n] (x)}
            {@const app = apps.find((y) => `app/${y.name}` === x)}
            <button type="button" class:on={target === x} aria-pressed={target === x} title="{inWords(x)}, {plural(n, 'action')}" aria-label="{inWords(x)}, {plural(n, 'action')}" onclick={() => (target = target === x ? "" : x)}><AppIcon title={inWords(x)} mark={app ? mark(logoKeys(app)) : undefined} size={30} /></button>
          {/each}
        </div>
      {/if}
    </Fence></section>
  {/if}
</div>

{#if !narrowed}<div class="dgrid mid"><Offers {offers} about="Audit log" /></div>{/if}

{#if rows}
  <div class="dh at" bind:this={answer}>
    <span class="ct"><Icon name="log" /><h2>{!narrowed ? "Day by day" : counted(shown.length, kind === "incident")}</h2>{#each chips as c}<button type="button" class="chip" aria-label="Show without {c.text}" onclick={c.off}>{c.text}<Icon name="x" size={11} /></button>{/each}</span>
    <span class="dh-r">{#if chips.length > 1}<button class="lk" onclick={clear}>Show everything</button>{/if}<button class="lk" onclick={exportCsv} disabled={!rows.length || exporting}>{exporting ? "Exporting …" : "Export as a table"}</button></span>
  </div>
  {#if exportFailed}<div class="dwrap"><Failure error={exportFailed} doing="exporting the audit log" onretry={exportCsv} /></div>{/if}
  <div class="dwrap col">
    {#if shown.length}<DayStory actions={shown} {row} {nameOf} word={inWords} {appOf} {titles} onopen={(a) => (open = a)} full={narrowed} {older} />
    {:else}
      <section class="dsec"><Fence><p class="small">Nothing {narrowed ? "that fits " : ""}in the last {told} days{next ? " among the newest read so far" : ""}. {#if narrowed}<button class="lk" onclick={clear}>Show everything</button>{/if}</p></Fence></section>
      {@render older()}
    {/if}
    {#if failed}<Failure error={failed} doing="loading older actions" onretry={loadMore} />{/if}
  </div>
{/if}


{/if}

{/if}

{#if open}
  {#key open.id}<ActionSheet a={open} near={rows ?? []} {admin} person={person(open)} word={inWords} onback={() => tookBack(open!)} onclose={() => (open = null)} />{/key}
{/if}

<style>
  .top {
    margin-top: var(--s8);
  }
  .find {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 4px 12px;
    box-shadow: inset 0 0 0 1px var(--edge);
  }
  .find > .b {
    display: inline-flex;
    justify-content: center;
    padding: 0 16px;
  }
  .find > .b i {
    display: none;
  }
  .find input {
    min-width: 0;
    height: 40px;
    border: 0;
    outline: 0;
    background: none;
    color: var(--ink);
    font: inherit;
    font-size: var(--t-title);
    letter-spacing: -0.01em;
  }
  .find input::placeholder {
    color: var(--mute);
  }
  .find:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .find p {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 8px 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .find p button,
  .flt button {
    min-height: 30px;
    padding: 4px 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .flt {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-top: var(--s4);
  }
  .flt button.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .apps {
    gap: 2px;
  }
  .apps .cap2 {
    margin-right: 6px;
  }
  .flt.apps button {
    padding: 5px;
    border-radius: var(--r-md);
    background: none;
  }
  .flt.apps button:hover {
    background: var(--bg-page);
  }
  .flt.apps button.on {
    box-shadow: inset 0 0 0 2px var(--viz);
  }
  .dh .ct {
    flex-wrap: wrap;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 26px;
    padding: 0 10px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--ink);
    color: var(--bg-page);
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .dh-r {
    gap: 4px 16px;
  }
  .dh-r .lk:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .small {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .dgrid {
    margin-top: var(--s3);
  }
  .dgrid.top {
    margin-top: var(--s8);
    padding-bottom: 0;
  }
  .mid {
    padding-bottom: 0;
    margin-bottom: 0;
  }
  .at {
    scroll-margin-top: 76px;
  }
  @media (max-width: 720px) {
    .find input {
      font-size: var(--t-lead);
    }
    .find > .b {
      width: 36px;
      padding: 0;
    }
    .find > .b span {
      display: none;
    }
    .find > .b i {
      display: grid;
    }
    .ch {
      flex-wrap: wrap;
      height: auto;
    }
  }
  @media (max-width: 720px) {
    .top {
      margin-top: var(--s4);
    }
    .flt {
      flex-wrap: nowrap;
      margin-inline: calc(-1 * var(--s4));
      padding-inline: var(--s4);
      overflow-x: auto;
      scrollbar-width: none;
    }
    .flt > * {
      flex: none;
    }
    .flt.apps {
      display: none;
    }
    .find p:has(button) {
      flex-wrap: nowrap;
      margin-inline: calc(-1 * var(--s4));
      padding-inline: var(--s4);
      overflow-x: auto;
      scrollbar-width: none;
    }
    .find p button {
      flex: none;
    }
  }
</style>
