<script lang="ts">
  // One agent of the team (E-577): its face, what it does in its own words,
  // what it is at right now (the gradient only while it works), and its
  // week as days. It opens to its room.
  import { plural } from "../../lib/text";
  import { asksAgent, task as line, type Task } from "../../lib/task";
  import { humanize } from "../../lib/thread";
  import { ago } from "../../lib/time";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Num from "../../ds/Num.svelte";
  import type { Mood } from "../../ds/mascot";
  import { badge, job, type Agent, type Day } from "./team";
  import { cap } from "./words";

  let { agent: a, tasks, now, asks, last, week, top, title, onopen }: {
    agent: Agent;
    /** Every task, for one that waits for another agent. */
    tasks: Task[];
    /** What it works on, the newest first. */
    now: Task[];
    /** What waits for the person. */
    asks: Task[];
    last?: Task;
    week: Day[];
    /** The busiest day of the team, so the weeks compare. */
    top: number;
    title: (app: string) => string;
    onopen: () => void;
  } = $props();

  const mood = $derived<Mood>(a.paused ? "neutral" : asks.length ? "ask" : now.length ? "think" : last?.phase === "Failed" && !last.stopped ? "worry" : "neutral");
  const done = $derived(week.reduce((n, d) => n + d.done, 0));
  const bad = $derived(week.reduce((n, d) => n + d.bad, 0));
  const of = (x: Task) => line(x, title(x.app)).replace(/^About [^:]+: /, "");
  // "GET /v0/apps/wiki/logs": the last word that is no name says what it reads.
  const step = $derived.by(() => {
    const c = now[0]?.lastStep?.call;
    const m = c && /^(\w+) \/v0\/([^?]*)/.exec(c);
    if (!m) return "";
    const p = m[2]!.split("/");
    const what = humanize(p.length > 2 ? p[2]! : p[0]!).toLowerCase();
    return m[1] === "GET" ? `reading ${what === "apps" ? "the app" : `the ${what}`}` : `preparing a step in ${what}`;
  });
  const href = (x: Task) => `/agents/${encodeURIComponent(x.name)}`;
</script>

<section class="dsec tc" class:off={a.paused}>
  <button type="button" class="face" onclick={onopen} aria-label="{cap(a.name)} agent: open" tabindex="-1">
    <Mascot {mood} hover="hello" size={76} ring={now.length > 0 && !a.paused} />
    <i><Icon name={badge(a)} size={13} /></i>
  </button>
  <div class="t">
    <button type="button" class="n" onclick={onopen}>{cap(a.name)}<Icon name="arrow" size={15} /></button>
    <p>{job(a)}</p>
    {#if a.paused}
      <span class="s">You paused me. {now.length ? `${plural(now.length, "task")} ${now.length === 1 ? "waits" : "wait"}.` : "My tasks wait or go to another agent."}</span>
    {:else if asks.length || now.length}
      {#if asks[0]}<a class="s need" href={href(asks[0])}><i class="dot bad"></i><span>I need you: {of(asks[0])}{#if asks.length > 1}<small>and {plural(asks.length - 1, "more thing")}</small>{/if}</span></a>{/if}
      {#if now[0]}<a class="s" href={href(now[0])}><span class="agentv">{of(now[0])}</span><small>{now.length > 1 ? `and ${plural(now.length - 1, "more task")} at once` : asksAgent(now[0], tasks) ? "waiting for a colleague's answer" : now[0].phase === "Pending" ? "about to start" : `step ${now[0].stepCount}${step ? `, ${step}` : ""}`}</small></a>{/if}
    {:else if last}
      <a class="s free" href={href(last)}><span>Free. {last.phase === "Failed" && !last.stopped ? "Could not finish" : "Last"}: {of(last)}</span><small>{ago(last.finishedAt ?? last.createdAt)}</small></a>
    {:else}<span class="s">Free, and nothing done yet. Give me something.</span>{/if}
  </div>
  <button type="button" class="w" onclick={onopen} aria-label="{cap(a.name)}'s week: {plural(done, 'task')} done{bad ? `, ${bad} not finished` : ''}">
    <span class="f"><b><Num text={String(done)} /></b><small>done this week{#if bad}<em>{bad} not finished</em>{/if}</small></span>
    <span class="bars" aria-hidden="true">
      {#each week as d, i (d.key)}
        <span class="d" class:now={d.today} style:--i={i} title="{d.title}: {d.done} done{d.bad ? `, ${d.bad} not finished` : ''}">
          <span class="col">{#if d.bad}<i class="b" style:height="{(d.bad / top) * 100}%"></i>{/if}{#if d.done}<i style:height="{(d.done / top) * 100}%"></i>{/if}{#if !d.done && !d.bad}<i class="z"></i>{/if}</span>
          <small>{d.label}</small>
        </span>
      {/each}
    </span>
  </button>
</section>

<style>
  .tc {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) minmax(250px, 320px);
    align-items: center;
    gap: var(--s5) var(--s6, 24px);
  }
  button {
    background: none;
    text-align: left;
    padding: 0;
  }
  .face {
    position: relative;
    width: 76px;
    height: 76px;
  }
  .face i {
    position: absolute;
    right: -4px;
    bottom: -4px;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 3px var(--surface);
  }
  .off .face,
  .off .w {
    opacity: 0.45;
  }
  .t {
    min-width: 0;
  }
  .n {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-title) !important;
    font-weight: 600 !important;
    letter-spacing: var(--tr-t);
    line-height: 1.2;
  }
  .n :global(svg) {
    opacity: 0;
    transform: translateX(-4px);
    transition: opacity var(--d1) var(--ease), transform var(--d1) var(--ease);
  }
  .tc:hover .n :global(svg),
  .n:focus-visible :global(svg) {
    opacity: 1;
    transform: none;
  }
  p {
    margin: 4px 0 0;
    max-width: 56ch;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--mute);
    text-wrap: pretty;
  }
  .s {
    display: grid;
    margin-top: 12px;
    font-size: var(--t-body);
    font-weight: 500;
    line-height: 1.4;
    overflow-wrap: anywhere;
  }
  .s.free span,
  span.s {
    font-weight: 400;
    color: var(--t2);
  }
  a.s:hover span {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .s small {
    font-size: var(--t-cap);
    font-weight: 400;
    color: var(--mute);
  }
  .s.need small {
    display: block;
  }
  .s.need {
    grid-template-columns: 8px minmax(0, 1fr);
    gap: 10px;
    align-items: baseline;
  }
  .w {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: end;
    gap: 20px;
    padding: 14px 16px 12px;
    border-radius: var(--r-md);
    transition: background var(--d1) var(--ease);
  }
  .w:hover {
    background: var(--bg-page);
  }
  .f b {
    display: block;
    font-size: var(--t-num);
    font-weight: 600;
    letter-spacing: var(--tr-d);
    line-height: 1;
    font-variant-numeric: tabular-nums;
  }
  .f small {
    display: block;
    margin-top: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .f em {
    display: block;
    font-style: normal;
    color: var(--warn);
  }
  .bars {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 5px;
  }
  .d {
    display: grid;
    gap: 5px;
    justify-items: stretch;
  }
  .col {
    height: 60px;
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
    gap: 2px;
  }
  .col i {
    display: block;
    min-height: 5px;
    border-radius: 3px;
    background: var(--hl3);
    transform-origin: bottom;
  }
  .now .col i {
    background: var(--ink);
  }
  .col i.z {
    min-height: 2px;
    height: 2px;
    background: var(--hl);
  }
  .col i.b {
    background: var(--warn);
  }
  .d small {
    font-size: var(--t-micro);
    color: var(--mute);
    text-align: center;
  }
  .now small {
    color: var(--ink);
    font-weight: 600;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .col i {
      animation: growy 0.6s var(--ease) calc(0.15s + var(--i) * 45ms) backwards;
    }
  }
  @container sheet (max-width: 820px) {
    .tc {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .w {
      grid-column: 1 / -1;
      padding: 12px 0 0;
    }
    .w:hover {
      background: none;
    }
  }
  @container sheet (max-width: 480px) {
    .tc {
      align-items: start;
      gap: var(--s4);
    }
    .face {
      width: 56px;
      height: 56px;
    }
    .face :global(.m) {
      --ms: 56px !important;
    }
  }
</style>
