<script lang="ts">
  // The audit log (E-552): who did what in the cell, by day, with the
  // actions per day as a picture. Filter by kind, person or app; each entry
  // opens its detail and, for an admin, what it did to the app's charts.
  // Export hands over the period as CSV with the filter that is picked.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { auditCsv, failed as notDone, fits, said, who, type Filter } from "../../lib/audit";
  import { headOf, perDay, targetHref, targetWord, top } from "../../lib/auditview";
  import { download } from "../../lib/csv";
  import { newest, STALE } from "../../lib/newest";
  import { itemPath } from "../../lib/route";
  import { byDay, clock24, localTimes } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import DayBars from "../../ds/viz/DayBars.svelte";
  import { ROLES } from "../../lib/team";
  import Impact from "./Impact.svelte";
  import type { PageProps } from "../page";

  let { admin }: PageProps = $props();

  type Action = components["schemas"]["Action"];
  type Days = "7" | "30" | "90";
  let days = $state<Days>("7");
  let kind = $state<Filter>("all");
  let actor = $state("");
  let target = $state("");
  let rows = $state<Action[] | null>(null);
  let next = $state<string | undefined>();
  let failed = $state<unknown>(null);
  let more = $state(false);
  let exporting = $state(false);
  let exportFailed = $state<unknown>(null);
  // Names and titles only make the rows read better; without them they show usernames and app names.
  let names = $state<Record<string, string>>({});
  let titles = $state<Record<string, string>>({});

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
      if (a.status === "fulfilled") titles = Object.fromEntries(a.value.map((x) => [x.name, x.title || x.name]));
    });
  });

  const keep = (a: Action) => (!actor || a.actor === actor) && (!target || a.targets.includes(target));
  const shown = $derived((rows ?? []).filter((a) => fits(a, kind) && keep(a)));
  const head = $derived(rows ? headOf(rows, Number(days), !!next) : null);
  const bars = $derived(rows ? perDay(rows, Number(days)) : []);
  const actors = $derived(top((rows ?? []).filter((a) => a.actorKind !== "operator").map((a) => a.actor)));
  const targets = $derived(top((rows ?? []).flatMap((a) => a.targets.filter((t) => t.startsWith("app/")))));
  const person = (a: Action) => (a.actorKind === "person" ? (names[a.actor] ?? a.actor) : who(a));
  const word = (t: string) => targetWord(t, (k, n) => (k === "app" ? titles[n] : k === "user" ? names[n] : k === "group" ? ROLES.find((r) => r.group === n)?.label.replace(/$/, "s") : undefined));
  // The first line names what people know; a change's id and the detail are one click deeper.
  const onWhat = (a: Action) => a.targets.filter((t) => !t.startsWith("change/")).map(word).join(", ") || (a.targets.length ? "a change" : "the cell");
  const initials = (n: string) => n.split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?";
  const END = { succeeded: "Done", accepted: "Waits for an approval", failed: "Did not go through", rolledBack: "Rolled back" } as const;
  const full = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "short", day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", second: "2-digit" });
  const KINDS: [Filter, string][] = [
    ["all", "All"],
    ["person", "People"],
    ["agent", "Agents"],
    ["operator", "Operator"],
    ["machine", "Machines"],
    ["failed", "Did not go through"],
    ["security", "Security"],
  ];

  async function exportCsv() {
    exporting = true;
    exportFailed = null;
    try {
      // The person and app filter ride along on every page the export reads.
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

  let open = $state<Action | null>(null);
  let impact = $state<{ id: string; target: string } | null>(null);
  const charted = $derived(open?.targets.find((t) => t.startsWith("app/") || t.startsWith("node/")));
  const pick = (a: Action) => ((open = a), (impact = null));
</script>

{#snippet face(a: Action)}
  {#if a.actorKind === "person"}<span class="fa" aria-hidden="true">{initials(person(a))}</span>
  {:else if a.actorKind === "agent"}<Mascot mood="neutral" size={28} />
  {:else}<span class="mt neu"><Icon name={a.actorKind === "machine" ? "server" : "set"} size={17} /></span>{/if}
{/snippet}

{#if failed && !rows}
  <Head title="Audit log" sub="I could not read the record." dot="bad" />
  <div class="dwrap top"><Failure error={failed} doing="reading the audit log" onretry={load} /></div>
{:else if !head}
  <Head title="Audit log" sub="Reading who did what …" />
{:else}
  <Head title={head.title} sub={head.sub} />
{/if}

<div class="dh">
  <span class="ct"><Icon name="log" /><span>Who did what</span></span>
  <span class="dh-r">
    <Seg label="Period" options={[["7", "7 days"], ["30", "30 days"], ["90", "90 days"]]} bind:value={days} />
    <button class="lk" onclick={exportCsv} disabled={!rows?.length || exporting}>{exporting ? "Exporting …" : "Export as a table"}</button>
  </span>
</div>
{#if exportFailed}<div class="dwrap"><Failure error={exportFailed} doing="exporting the audit log" onretry={exportCsv} /></div>{/if}

{#if rows}
  <div class="dwrap col">
    <section class="dsec">
      <div class="ds-b first"><b>Every change, with who made it</b><span>People, agents, the operator and machines joining or leaving. Refused changes stand here as not gone through; reads do not.</span></div>
      <DayBars days={bars} keys={["People", "Agents", "Operator and machines"]} label="Actions per day over the last {days} days{next ? ', the newest 200 read so far' : ''}" />
      <div class="flt" role="group" aria-label="Which actions">
        {#each KINDS as [k, t] (k)}<button type="button" class:on={kind === k} aria-pressed={kind === k} onclick={() => (kind = k)}>{t}</button>{/each}
      </div>
      {#if actors.length > 1}
        <div class="flt" role="group" aria-label="By whom">
          <span class="cap2">By</span>
          {#each actors as [x, n] (x)}<button type="button" class:on={actor === x} aria-pressed={actor === x} onclick={() => (actor = actor === x ? "" : x)}>{names[x] ?? x}<small>{n}</small></button>{/each}
        </div>
      {/if}
      {#if targets.length > 1}
        <div class="flt" role="group" aria-label="On which app">
          <span class="cap2">On</span>
          {#each targets as [x, n] (x)}<button type="button" class:on={target === x} aria-pressed={target === x} onclick={() => (target = target === x ? "" : x)}>{word(x)}<small>{n}</small></button>{/each}
        </div>
      {/if}
    </section>

    <section class="dsec">
      {#each byDay(shown, (a) => a.startedAt) as d (d.key)}
        <div class="lg-d">{d.day}</div>
        {#each d.items as a (a.id)}
          <button type="button" class="prow sr" onclick={() => pick(a)}>
            {@render face(a)}
            <span class="nm">{said(a.action)}<small>{person(a)} · {onWhat(a)}</small></span>
            <span class="tr">{#if a.security}<span class="sc">Security</span>{/if}{#if notDone(a)}<span class="nw">{END[a.outcome ?? "failed"]}</span>{:else if a.outcome === "accepted"}<span class="qt">Waits</span>{/if}<time datetime={a.startedAt}>{clock24(a.startedAt)}</time></span>
          </button>
        {/each}
      {:else}
        <p class="small">Nothing {kind === "all" && !actor && !target ? "" : "of this kind "}in the last {days} days{next ? " among the newest read so far" : ""}.</p>
      {/each}
      {#if next}<div class="pline0 end"><button class="lk" onclick={loadMore} disabled={more}>{more ? "Reading …" : "Show older"}</button></div>{/if}
      {#if failed}<Failure error={failed} doing="reading older actions" onretry={loadMore} />{/if}
    </section>
  </div>
{/if}

<div class="dgrid">
  <AskBand title="Looking for who did something?" sub="Say what changed or what went missing. I search the record and tell you who, when and why." placeholder="What are you looking for?" about="Audit log" suggest={["Who changed admin rights this month?", "What did the agents do today?", "Why did an action not go through?"]} />
</div>

{#if open}
  {@const a = open}
  <Sheet title={said(a.action)} icon="log" wide onclose={() => (open = null)}>
    {#snippet lead()}{@render face(a)}{/snippet}
    <div class="ap-h">
      <span class="ap-n">{person(a)}, {a.actorKind === "person" ? "a person" : a.actorKind === "agent" ? "an agent" : a.actorKind === "machine" ? "a machine" : "the operator, on its own or after an approval"} · {full(a.startedAt)}</span>
      <span class="ap-z"><span class="zs" class:warn={notDone(a)} class:idle={!a.outcome && !a.endedAt}><i></i>{a.outcome ? END[a.outcome] : a.endedAt ? "Ended without a result" : "Still running"}</span>{#if a.endedAt}<span>ended {full(a.endedAt)}</span>{/if}</span>
    </div>
    {#if a.detail}<p class="says">{localTimes(a.detail)}</p>{/if}
    {#if a.security}<p class="says wn">{a.security}</p>{/if}
    <div class="blk">
      {#each a.targets as t (t)}
        {@const href = targetHref(t)}
        {@const k = t.split("/")[0]}
        <Row icon={k === "app" ? "apps" : k === "user" ? "user" : k === "node" ? "server" : k === "group" ? "team" : "log"} title={word(t)} note={{ app: "the app", user: "the person", node: "the machine", group: "the group", change: "the change" }[k ?? ""] ?? "what it acted on"} {href}>
          {#snippet trail()}{#if href}<Icon name="go" size={14} />{/if}{/snippet}
        </Row>
      {:else}
        <Row icon="home" title="The cell" note="nothing named" />
      {/each}
      {#if a.task}
        <Row title="The task it acted in" note="what the agent understood, checked and did" href={itemPath("/agents", a.task)}>
          {#snippet lead()}<Mascot mood="neutral" size={32} />{/snippet}
          {#snippet trail()}<Icon name="go" size={14} />{/snippet}
        </Row>
      {/if}
    </div>
    {#if admin && charted}
      {#if impact}
        <Impact id={impact.id} target={impact.target} onpick={(id) => (impact = { id, target: impact!.target })} />
      {:else}
        <button class="lk" onclick={() => (impact = { id: a.id, target: charted })}>What it did to {word(charted)} ›</button>
      {/if}
    {/if}
    <Tech cells={[["Record", a.id], ["Operation", a.action], ["Actor", `${a.actorKind}: ${a.actor}`], ["On", a.targets.join(", ") || "cell"], ...(a.task ? [["Task", a.task] as [string, string]] : []), ["Started", a.startedAt]]} />
  </Sheet>
{/if}

<style>
  .top {
    margin-top: var(--s5);
  }
  .dh-r .lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-size: var(--t-sm);
  }
  .dh-r .lk:disabled {
    opacity: 0.5;
    cursor: default;
  }
  button.prow {
    width: 100%;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-cap);
    color: inherit;
    text-align: left;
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
  }
  .mt {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
  }
  .flt {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-top: var(--s3);
  }
  .flt .cap2 {
    margin-right: 4px;
  }
  .flt button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 30px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .flt button small {
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .flt button.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .flt button.on small {
    color: inherit;
    opacity: 0.7;
  }
  .nw {
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--warn);
    white-space: nowrap;
  }
  .sc,
  .qt {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  .ap-h {
    display: grid;
    gap: 6px;
    margin: 0 0 var(--s3);
  }
  .ap-n {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ap-z {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 12px;
    font-size: var(--t-sm);
  }
  .ap-z > span:not(.zs) {
    color: var(--mute);
  }
  .zs {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .zs i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ok);
  }
  .zs.warn i {
    background: var(--warn);
  }
  .zs.idle i {
    background: var(--link);
  }
  .blk {
    margin-top: var(--s3);
    border-radius: var(--r-md);
    background: var(--bg-page);
    padding: 4px 16px;
  }
  .blk :global(.prow .mt.neu) {
    background: var(--surface);
  }
  .says {
    margin: var(--s3) 0;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .says.wn {
    color: var(--ink);
    padding-left: 12px;
    border-left: 2px solid var(--warn);
  }
  .small {
    margin: var(--s3) 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .dgrid {
    margin-top: var(--s3);
  }
</style>
