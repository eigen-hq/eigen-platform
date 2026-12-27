<script lang="ts">
  // What happened since the person was last here (E-1321): one picture of it,
  // then the few things worth knowing, what broke first. It says so too when
  // nothing did, for that is why most people look.
  import AppIcon from "../../ds/AppIcon.svelte";
  import Lately from "../../ds/viz/Lately.svelte";
  import type { components } from "../../lib/api/schema";
  import type { Mark } from "../../lib/logos";
  import { task, type Task } from "../../lib/task";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { named } from "../../lib/change";
  import { nights } from "../../lib/nights";
  import { downs, lasted, since, sinceWhen, spanned, type Data } from "../start";

  let {
    d,
    me,
    last,
    letter,
    working,
    title,
    markOf,
    onall,
  }: {
    d: Data;
    /** The account of who looks. */
    me: string;
    /** The visit before this one. */
    last: string;
    /** The agent's letter that was not read yet. */
    letter: { line: string; task: string } | null;
    working: Task[];
    title: (app: string) => string;
    markOf: (a: components["schemas"]["App"]) => Mark | undefined;
    /** Opens all that was changed. */
    onall: (h: NonNullable<ReturnType<typeof since>>) => void;
  } = $props();

  const now = $derived.by(() => (void d, Date.now()));
  const when = $derived(sinceWhen(last, now));
  const broke = $derived(downs(d).filter((x) => (x.to ?? now) > when.from));
  const did = $derived(since(d.changes, new Date(when.from).toISOString(), title, now, me));
  const big = (s: string) => s.slice(0, 1).toUpperCase() + s.slice(1);

  // Each night's backup once, at the hour the last of it was done.
  const moons = $derived.by(() => {
    const how = nights(d.backups ?? [], now, 9, d.apps), by = new Map<string, number>();
    for (const b of d.backups ?? []) {
      const t = Date.parse(b.completedAt ?? b.createdAt), key = new Date(t).toDateString();
      if (b.phase === "Completed" && t > when.from) by.set(key, Math.max(by.get(key) ?? 0, t));
    }
    return [...by.values()].map((at) => {
      const n = how.find((x) => x.day === new Date(at).toDateString());
      return { at, state: !n || n.state === "miss" ? ("ok" as const) : n.state, label: n?.label ?? "" };
    });
  });
  const marks = $derived(d.changes.filter((c) => c.finishedAt && Date.parse(c.finishedAt) > when.from).map((c) => ({ at: Date.parse(c.finishedAt!), label: `${named(c, title(c.app))}, ${ago(c.finishedAt, now)}` })));
  const holes = $derived(broke.map((x) => ({ from: x.from, to: x.to, name: big(x.name), says: x.to ? `down for ${lasted(x.to - x.from)}` : "is down" })));
  const said = $derived(
    [when.visit ? "Since you were last here" : "The last 24 hours", holes.length ? holes.map((h) => `${h.name} ${h.says}`).join(", ") : "nothing was down", plural(moons.length, "backup"), plural(marks.length, "change")].join(": ").replace(/: (?=[^:]*$)/, ", "),
  );
  const LINES = 2;
  // The company's move while it goes on by itself (E-1330); where it needs the person it is a card further up.
  const move = $derived(d.switchover?.move && !d.switchover.move.next && d.switchover.move.stage !== "done" ? d.switchover.move : null);
  const calm = $derived(!move && !broke.length && !did && !letter && !working.length);
</script>

<section class="news" aria-label="What happened">
  <h2>{when.visit ? "Since you were last here" : "The last 24 hours"}</h2>
  <Lately from={when.from} {now} {holes} {moons} {marks} label={said} />
  <div class="rows">
    {#if move}
      <a href="/move">
        <Mascot mood="think" size={28} ring />
        <span><b>Your move from {move.title} is under way</b><small>{move.says}</small></span>
      </a>
    {/if}
    {#each broke.slice(0, LINES) as x (x.key)}
      {@const app = d.apps.find((a) => a.name === x.app)}
      <a href={x.task ? `/agents/${encodeURIComponent(x.task)}` : app ? `/apps/${encodeURIComponent(app.name)}` : "/storage"}>
        {#if app}<AppIcon title={app.title || app.name} mark={markOf(app)} size={28} />{:else}<i class="sign"><Icon name="server" size={15} /></i>{/if}
        <span><b>{x.to ? `${big(x.name)} was down for ${lasted(x.to - x.from)}` : `${big(x.name)} is down`}</b><small>{x.to ? `${big(spanned(x, now))}. It runs again.` : `For ${lasted(now - x.from)} so far.`}</small></span>
      </a>
    {/each}
    {#if broke.length > LINES}<a href="/changes"><i class="sign"><Icon name="log" size={15} /></i><span><b>{plural(broke.length - LINES, "more outage")}</b><small>All of them are in the list of what happened.</small></span></a>{/if}
    {#if working.length}
      <a href="/agents/{encodeURIComponent(working[0]!.name)}">
        <Mascot mood="think" size={28} ring />
        <span><b>{task(working[0]!, title(working[0]!.app))}</b><small>{working.length > 1 ? `I am at it right now, and at ${plural(working.length - 1, "more thing", "more things")}.` : "I am at it right now."}</small></span>
      </a>
    {/if}
    {#if letter}
      <a href="/agents/{encodeURIComponent(letter.task)}">
        <Mascot mood="happy" size={28} />
        <span><b>{letter.line}</b><small>Read my letter</small></span>
      </a>
    {/if}
    {#if did}
      <button type="button" onclick={() => onall(did)}>
        <Mascot mood={did.wrong ? "sorry" : "neutral"} size={28} />
        <span><b>{did.did}</b><small>{did.note}</small></span>
      </button>
    {/if}
    {#if calm}<p>Nothing broke, and nothing was changed. It just ran.</p>{/if}
  </div>
</section>

<style>
  .news {
    margin: var(--s3) var(--pad) 0;
    padding: var(--s5);
    border-radius: var(--r-lg);
    background: var(--surface);
    display: grid;
    gap: var(--s3);
    animation: rise 0.4s var(--ease) both;
  }
  :global(:root[data-lv]) .news {
    background: var(--shade);
  }
  h2 {
    margin: 0;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--t2);
  }
  .rows {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 280px), 1fr));
    gap: var(--s2) var(--s4);
  }
  .rows > :is(a, button) {
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr);
    gap: var(--s3);
    align-items: center;
    min-height: 44px;
    padding: 4px;
    margin: 0 -4px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    font: inherit;
    color: inherit;
    text-align: left;
    text-decoration: none;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .rows > :is(a, button):hover {
    background: color-mix(in oklch, var(--ink) 5%, transparent);
  }
  .sign {
    width: 28px;
    height: 28px;
    border-radius: var(--r-sm);
    display: grid;
    place-items: center;
    background: var(--bg-page);
  }
  b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.35;
    text-wrap: pretty;
  }
  small {
    display: block;
    margin-top: 1px;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  p {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  @media (max-width: 720px) {
    .news {
      margin-left: var(--s4);
      margin-right: var(--s4);
    }
  }
</style>
