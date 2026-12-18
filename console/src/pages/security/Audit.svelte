<script lang="ts">
  // The audit log (E-552, E-577): who did what in the cell. The picture is
  // who was busy on which day; a question, a face, a dot, an app or a kind
  // narrows it, and below stands what each one did, day by day. Each action
  // opens its detail; the raw record and the export are one click deeper.
  import { tick } from "svelte";
  import { api, must, signedIn } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { needs, readAsk, type Span } from "../../lib/auditask";
  import { auditCsv, failed as notDone, fits, said, who, type Filter } from "../../lib/audit";
  import { grouped, headOf, targetWord, top } from "../../lib/auditview";
  import { download } from "../../lib/csv";
  import { logoKeys, mark } from "../../lib/logos";
  import { newest, STALE } from "../../lib/newest";
  import { ROLES } from "../../lib/team";
  import { plural } from "../../lib/text";
  import { byDay, clock24 } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import PunchCard, { type Puncher } from "../../ds/viz/PunchCard.svelte";
  import ActionSheet from "./ActionSheet.svelte";
  import type { PageProps } from "../page";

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
  // Names and titles only make the rows read better; without them they show usernames and app names.
  let names = $state<Record<string, string>>({});
  let apps = $state<components["schemas"]["App"][]>([]);
  const titles = $derived(Object.fromEntries(apps.map((x) => [x.name, x.title || x.name])));

  const since = (d: Days) => new Date(Date.now() - Number(d) * 86400_000).toISOString();
  const page = (from: string, limit: number, before?: string) => api.GET("/v0/actions", { params: { query: { since: from, limit, before } } });
  const guard = newest();
  let from = "";
  async function load() {
    from = since(days);
    rows = null;
    next = undefined;
    failed = null;
    try {
      const answer = await guard(page(from, 200));
      if (answer === STALE) return;
      const p = must(answer);
      rows = p.actions;
      next = p.next;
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
  $effect(() => {
    void days;
    load();
  });
  $effect(() => {
    Promise.allSettled([api.GET("/v0/users").then(must), api.GET("/v0/apps").then(must)]).then(([u, a]) => {
      if (u.status === "fulfilled") names = Object.fromEntries(u.value.map((x) => [x.username, x.name || x.username]));
      if (a.status === "fulfilled") apps = a.value;
    });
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
  const row = (a: Action) => (a.actorKind === "operator" ? "#operator" : a.actorKind === "machine" ? "#machine" : a.actor);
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

  const head = $derived(rows ? headOf(rows, Number(days), !!next) : null);
  const nameOf = (key: string) => (key === "#operator" ? "Operator" : key === "#machine" ? "Machines" : (names[key] ?? key.replace(/^ops$/, "Ops")));
  const person = (a: Action) => (a.actorKind === "person" ? (names[a.actor] ?? a.actor) : who(a));
  const inWords = (t: string) => targetWord(t, (k, n) => (k === "app" ? titles[n] : k === "user" ? names[n] : k === "group" ? ROLES.find((r) => r.group === n)?.label.replace(/$/, "s") : undefined));
  const things = (a: Action) => a.targets.filter((t) => !t.startsWith("change/"));
  // The first line names what people know; a change's id and the detail are one click deeper.
  const onWhat = (a: Action) => things(a).map(inWords).join(", ") || (a.targets.length ? "a change" : "the cell");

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
  const ROWS = 7;
  let everyone = $state(false);
  const all = $derived(top((rows ?? []).map(row), 99));
  const card = $derived<Puncher[]>(
    (everyone ? all : all.slice(0, ROWS)).map(([key]) => {
      const mine = (rows ?? []).filter((a) => row(a) === key);
      const per = cols.map((c) => mine.filter((a) => Date.parse(a.startedAt) >= c.from && Date.parse(a.startedAt) < c.to));
      const k = mine[0]!.actorKind;
      return { key, name: nameOf(key), kind: k === "person" ? "person" : k === "agent" ? "agent" : "other", icon: k === "operator" ? "set" : k === "machine" ? "server" : undefined, n: per.map((x) => x.length), bad: per.map((x) => x.some(notDone)) };
    }),
  );
  const pickDot = (w: string, c: number) => ((actor = w), (span = c >= 0 ? { from: cols[c]!.from, to: cols[c]!.to, label: cols[c]!.long } : null));

  const onApps = $derived(top((rows ?? []).flatMap((a) => a.targets.filter((t) => t.startsWith("app/"))), 12));
  const KINDS: [Filter, string][] = [
    ["all", "All"],
    ["person", "People"],
    ["agent", "Agents"],
    ["operator", "Operator"],
    ["machine", "Machines"],
    ["failed", "Did not go through"],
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

  // What each one did on a day: the same thing on several counts as one, with how many.
  type Deed = { key: string; first: Action; list: Action[]; on: string };
  const story = $derived(
    byDay(shown, (a) => a.startedAt).map((d) => ({
      ...d,
      by: grouped(d.items, row).map(([key, list]) => ({
        key,
        list,
        deeds: grouped(list, (a) => `${a.action}|${notDone(a)}|${a.outcome === "accepted"}`).map(([k, l]): Deed => ({ key: k, first: l[0]!, list: l, on: [...new Set(l.map(onWhat))].slice(0, 2).join(", ") + (new Set(l.map(onWhat)).size > 2 ? ` and ${new Set(l.map(onWhat)).size - 2} more` : "") })),
      })),
    })),
  );
  // A deed done several times opens its single actions in place.
  let spread = $state("");
  let open = $state<Action | null>(null);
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
    const sec = list.filter((a) => a.security);
    // One operation that failed again and again on one app.
    const stuck = grouped(list.filter((a) => notDone(a) && a.targets.some((t) => t.startsWith("app/"))), (a) => `${a.action}|${a.targets.find((t) => t.startsWith("app/"))}`).find(([, l]) => l.length >= 3);
    return [
      sec.length > 0 && kind !== "security" && {
        key: `sec:${sec[0]!.id}`,
        say: `${sec.length === 1 ? "One action" : `${sec.length} actions`} in this time touched who has power here.`,
        why: "Rights were given or taken, or a second factor was reset. It is worth a look whether you know about each one.",
        yes: "Show me",
        open: () => (clear(), (kind = "security")),
      },
      !!stuck && ask.can && {
        key: `stuck:${stuck[0]}`,
        say: `"${said(stuck[1][0]!.action)}" on ${inWords(stuck[0].split("|")[1]!)} did not go through ${stuck[1].length} times.`,
        why: "The same thing fails again and again, so trying once more will not help. I can find out what stands in its way.",
        yes: "Find out why",
        open: () => ask.open(`"${said(stuck[1][0]!.action)}" on ${inWords(stuck[0].split("|")[1]!)} did not go through ${stuck[1].length} times. What stands in its way?`, "Audit log", true),
      },
    ];
  });
</script>

{#snippet face(key: string, a: Action, size = 36)}
  {#if a.actorKind === "person"}<span class="fa" style:--z="{size}px" aria-hidden="true">{nameOf(key).split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2)}</span>
  {:else if a.actorKind === "agent"}<Mascot mood="neutral" {size} />
  {:else}<span class="fa" style:--z="{size}px"><Icon name={a.actorKind === "machine" ? "server" : "set"} size={16} /></span>{/if}
{/snippet}

{#snippet one(a: Action)}
  {@const app = appOf(a)}
  <button type="button" class="deed" class:bad={notDone(a)} onclick={() => (open = a)}>
    {#if app}<AppIcon title={titles[app.name] ?? app.name} mark={mark(logoKeys(app))} size={22} />{/if}
    <b>{said(a.action)}</b><small>{onWhat(a)}, {clock24(a.startedAt)}</small>
    {#if a.security}<em>Security</em>{/if}{#if notDone(a)}<em>{a.outcome === "rolledBack" ? "Rolled back" : "Did not go through"}</em>{:else if a.outcome === "accepted"}<em class="q">Waits</em>{/if}
  </button>
{/snippet}

{#if failed && !rows}
  <Head title="Audit log" sub="I could not read the record." dot="bad" />
  <div class="dwrap top"><Failure error={failed} doing="reading the audit log" onretry={load} /></div>
{:else if !head}
  <Head title="Audit log" sub="Reading who did what …" />
{:else}
  <Head title={head.title} sub={head.sub} />
{/if}

<div class="dwrap top col">
  <form class="dsec find" onsubmit={asked}>
    <Icon name="search" size={20} />
    <input bind:value={q} type="text" autocomplete="off" enterkeyhint="search" placeholder="What did Jonas change last week?" aria-label="Ask the log who did what" />
    <button class="b p" disabled={!q.trim()}>Find it</button>
    {#if missed}<p role="status">I found no name, app, time or kind in that. Try "Who restarted an app yesterday?"</p>
    {:else if !narrowed}<p>{#each ["What did the agents do today?", "What did not go through this week?", "Who changed admin rights this month?"] as t (t)}<button type="button" onclick={() => tryThis(t)}>{t}</button>{/each}</p>{/if}
  </form>

  {#if rows}
    <section class="dsec">
      <div class="ch">
        <span class="ct"><Icon name="log" /><span>Who did what</span></span>
        <Seg label="Period" options={[["7", "7 days"], ["30", "30 days"], ["90", "90 days"]]} bind:value={() => days, (v) => ((days = v), (span = null))} />
      </div>
      {#if card.length}
        <PunchCard rows={card} {cols} who={actor} {col} label="Who did something when, over the last {days} days{next ? ', the newest read so far' : ''}" onpick={pickDot} />
        {#if all.length > ROWS}<div class="pline0"><button class="lk" onclick={() => (everyone = !everyone)}>{everyone ? "Only the busiest" : `All ${all.length} ›`}</button></div>{/if}
      {:else}<p class="small">Nothing happened in the last {days} days.</p>{/if}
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
    </section>
  {/if}
</div>

{#if !narrowed}<div class="dgrid mid"><Offers {offers} about="Audit log" /></div>{/if}

{#if rows}
  <div class="dh at" bind:this={answer}>
    <span class="ct"><Icon name="log" /><span>{narrowed ? plural(shown.length, "action") : "Day by day"}</span>{#each chips as c (c.text)}<button type="button" class="chip" aria-label="Show without {c.text}" onclick={c.off}>{c.text}<Icon name="x" size={11} /></button>{/each}</span>
    <span class="dh-r">{#if chips.length > 1}<button class="lk" onclick={clear}>Show everything</button>{/if}<button class="lk" onclick={exportCsv} disabled={!rows.length || exporting}>{exporting ? "Exporting …" : "Export as a table"}</button></span>
  </div>
  {#if exportFailed}<div class="dwrap"><Failure error={exportFailed} doing="exporting the audit log" onretry={exportCsv} /></div>{/if}
  <div class="dwrap col">
    {#each story as d (d.key)}
      <section class="dsec day">
        <h2>{d.day}</h2>
        <div class="by">
          {#each d.by as p (p.key)}
            <div class="p">
              {@render face(p.key, p.list[0]!)}
              <div>
                <b class="w">{nameOf(p.key)}</b>
                <div class="deeds">
                  {#each p.deeds as x (x.key)}
                    {@const id = `${d.key}/${p.key}/${x.key}`}
                    {#if x.list.length === 1}{@render one(x.first)}
                    {:else}
                      <button type="button" class="deed" class:bad={notDone(x.first)} aria-expanded={spread === id} onclick={() => (spread = spread === id ? "" : id)}><i>{x.list.length}</i><b>{said(x.first.action)}</b><small>{x.on}</small>{#if notDone(x.first)}<em>{x.first.outcome === "rolledBack" ? "Rolled back" : "Did not go through"}</em>{:else if x.first.outcome === "accepted"}<em class="q">Waits</em>{/if}<Icon name={spread === id ? "x" : "go"} size={12} /></button>
                      {#if spread === id}<div class="more">{#each x.list as a (a.id)}{@render one(a)}{/each}</div>{/if}
                    {/if}
                  {/each}
                </div>
              </div>
            </div>
          {/each}
        </div>
      </section>
    {:else}
      <section class="dsec"><p class="small">Nothing {narrowed ? "that fits " : ""}in the last {days} days{next ? " among the newest read so far" : ""}. {#if narrowed}<button class="lk" onclick={clear}>Show everything</button>{/if}</p></section>
    {/each}
    {#if next}<div class="pline0 end"><button class="b" onclick={loadMore} disabled={more}>{more ? "Reading …" : "Show older"}</button></div>{/if}
    {#if failed}<Failure error={failed} doing="reading older actions" onretry={loadMore} />{/if}
  </div>
{/if}

<div class="dgrid">
  <AskBand title="Something looks wrong?" sub="Say what it is. I look at the app or the account and put it right. The log itself only you and the auditors read." placeholder="What looks wrong?" about="Audit log" suggest={["An app changed and I do not know why", "Someone has rights they should not have", "Take back the last change of an app"]} />
</div>

{#if open}
  {#key open.id}<ActionSheet a={open} {admin} person={person(open)} word={inWords} onclose={() => (open = null)} />{/key}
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
  }
  .find > .b {
    display: inline-flex;
    justify-content: center;
    padding: 0 16px;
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
  .day {
    display: grid;
    grid-template-columns: 110px minmax(0, 1fr);
    gap: var(--s4);
  }
  h2 {
    margin: 6px 0 0;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .by {
    display: grid;
    gap: var(--s5);
  }
  .p {
    display: grid;
    grid-template-columns: 36px minmax(0, 1fr);
    gap: 12px;
  }
  .fa {
    width: var(--z);
    height: var(--z);
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .w {
    display: block;
    margin: 8px 0;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .deeds,
  .more {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .more {
    flex-basis: 100%;
    padding: 8px;
    border-radius: var(--r-md);
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  .deed {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    max-width: 100%;
    min-height: 34px;
    padding: 6px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  .deed:hover {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .deed b {
    font-weight: 600;
  }
  .deed small {
    min-width: 0;
    overflow-wrap: anywhere;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .deed i {
    flex: none;
    min-width: 20px;
    height: 20px;
    padding: 0 5px;
    border-radius: 10px;
    display: grid;
    place-items: center;
    background: var(--viz);
    color: var(--surface);
    font-size: var(--t-micro);
    font-style: normal;
    font-weight: 700;
  }
  .deed em {
    font-size: var(--t-cap);
    font-style: normal;
    font-weight: 600;
    color: var(--warn);
    white-space: nowrap;
  }
  .deed em.q {
    color: var(--mute);
  }
  .small {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .dgrid {
    margin-top: var(--s3);
  }
  .mid {
    padding-bottom: 0;
    margin-bottom: 0;
  }
  .at {
    scroll-margin-top: 76px;
  }
  @media (max-width: 720px) {
    .day {
      grid-template-columns: minmax(0, 1fr);
    }
    .find {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .find input {
      font-size: var(--t-lead);
    }
    .find > .b {
      grid-column: 1 / -1;
      justify-self: start;
    }
    .ch {
      flex-wrap: wrap;
      height: auto;
    }
    .deed {
      flex-wrap: wrap;
      gap: 2px 8px;
    }
  }
</style>
