<script lang="ts">
  // One agent of the team (E-577): its face, its jobs as signs, its week as
  // days, and what it is at right now or did last (the gradient only while
  // it works). It opens to its room.
  import type { Mark } from "../../lib/logos";
  import { sentence } from "../../lib/soul";
  import { plural } from "../../lib/text";
  import { asksAgent, task as line, type Task } from "../../lib/task";
  import { ago } from "../../lib/time";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Num from "../../ds/Num.svelte";
  import type { Mood } from "../../ds/mascot";
  import { failed, job, signOf, signs, type Agent, type Day } from "./team";
  import { cap } from "./words";

  let { agent: a, tasks, now, asks, last, week, top, title, logo, onopen }: {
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
    logo: (app: string) => Mark | undefined;
    onopen: () => void;
  } = $props();

  const mood = $derived<Mood>(a.paused ? "neutral" : asks.length ? "ask" : now.length ? "think" : last && failed(last) ? "worry" : "neutral");
  const done = $derived(week.reduce((n, d) => n + d.done, 0));
  const bad = $derived(week.reduce((n, d) => n + d.bad, 0));
  const of = (x: Task) => sentence(line(x, title(x.app)).replace(/^About [^:]+: /, ""));
  const href = (x: Task) => `/agents/${encodeURIComponent(x.name)}`;
</script>

{#snippet strip(x: Task, kind: "ask" | "live" | "last", more: number)}
  <a class="s {kind}" href={href(x)}>
    {#if x.app}<AppIcon title={title(x.app)} mark={logo(x.app)} size={32} />{:else}<span class="ic"><Icon name={signOf(x.kind)} size={16} /></span>{/if}
    <b class:agentv={kind === "live"}>{of(x)}</b>
    <small>
      {#if kind === "ask"}Asks you{:else if kind === "live"}{asksAgent(x, tasks) ? "Waits for a colleague" : x.phase === "Pending" ? "About to start" : `Step ${x.stepCount}`}{:else if failed(x)}<i class="x">Not finished</i> {ago(x.finishedAt ?? x.createdAt)}{:else}{#if x.phase === "Succeeded"}<Icon name="check" size={12} />{/if}{ago(x.finishedAt ?? x.createdAt)}{/if}{#if more}<em>+{more}</em>{/if}
    </small>
  </a>
{/snippet}

<section class="dsec tc" class:off={a.paused}>
  <div class="hd">
    <button type="button" class="face" onclick={onopen} aria-hidden="true" tabindex="-1"><Mascot {mood} hover="hello" size={72} ring={now.length > 0 && !a.paused} /></button>
    <div>
      <button type="button" class="n" onclick={onopen} aria-label="{cap(a.name)} agent: open. {job(a)}">{cap(a.name)}<Icon name="arrow" size={15} /></button>
      <span class="f"><b><Num text={String(done)} /></b> this week{#if bad}<em title="{bad} not finished">{bad} not finished</em>{/if}</span>
    </div>
  </div>
  <ul>{#each signs(a) as k (k.word)}<li><Icon name={k.icon} size={14} />{k.word}</li>{:else}<li>No new work</li>{/each}</ul>
  <button type="button" class="bars" onclick={onopen} aria-label="{cap(a.name)}'s week: {plural(done, 'task')} done{bad ? `, ${bad} not finished` : ''}">
    {#each week as d, i (d.key)}
      <span class="d" class:now={d.today} style:--i={i} title="{d.title}: {d.done} done{d.bad ? `, ${d.bad} not finished` : ''}">
        <span class="col">{#if d.bad}<i class="b" style:height="{(d.bad / top) * 100}%"></i>{/if}{#if d.done}<i style:height="{(d.done / top) * 100}%"></i>{/if}{#if !d.done && !d.bad}<i class="z"></i>{/if}</span>
        <small>{d.label}</small>
      </span>
    {/each}
  </button>
  <div class="ss">
    {#if a.paused}<span class="s rest"><span class="ic"><Icon name="moon" size={16} /></span><b>Paused</b>{#if now.length}<small>{now.length === 1 ? "One task waits" : `${now.length} tasks wait`}</small>{/if}</span>
    {:else}
      {#if asks[0]}{@render strip(asks[0], "ask", asks.length - 1)}{/if}
      {#if now[0]}{@render strip(now[0], "live", now.length - 1)}{/if}
      {#if !asks.length && !now.length}{#if last}{@render strip(last, "last", 0)}{:else}<span class="s rest"><span class="ic"><Icon name="plus" size={16} /></span><b>Nothing done yet</b></span>{/if}{/if}
    {/if}
  </div>
</section>

<style>
  /* The signs take what is left, so the weeks of the team stand on one line. */
  .tc {
    display: grid;
    grid-template-rows: auto 1fr auto auto;
    gap: var(--s4);
  }
  button {
    background: none;
    text-align: left;
    padding: 0;
  }
  .hd {
    display: flex;
    align-items: center;
    gap: 18px;
  }
  .hd > div {
    display: grid;
    gap: 4px;
    min-width: 0;
  }
  .face {
    flex: none;
    width: 72px;
    height: 72px;
  }
  .off :is(.face, .bars, ul) {
    opacity: 0.45;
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
  .f {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .f b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.1;
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  .f em {
    font-style: normal;
    color: var(--warn);
  }
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    align-content: start;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 11px 0 9px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .bars {
    width: 100%;
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 6px;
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
  /* What it is at, or did last: the app it is for, and what it was. */
  .ss {
    display: grid;
    gap: 8px;
    align-content: end;
  }
  .s {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 2px 12px;
    align-items: center;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  .s > :global(:first-child) {
    grid-row: 1 / 3;
  }
  .ic {
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border-radius: 7px;
    background: var(--surface);
  }
  a.s:is(:hover, :focus-visible) {
    outline: 0;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .s b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .s b:last-child {
    grid-row: 1 / 3;
  }
  .s small {
    display: flex;
    align-items: center;
    gap: 5px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .s em {
    margin-left: auto;
    font-style: normal;
    font-weight: 600;
  }
  .s .x {
    font-style: normal;
    color: var(--warn);
  }
  .s.ask {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .s.ask small {
    color: var(--bad);
    font-weight: 600;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .col i {
      animation: growy 0.6s var(--ease) calc(0.15s + var(--i) * 45ms) backwards;
    }
  }
</style>
