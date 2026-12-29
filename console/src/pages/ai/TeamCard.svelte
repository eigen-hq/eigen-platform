<script lang="ts">
  // One agent of the team (E-577): its face, its jobs as signs, its week as
  // a bar a day (E-1690), and what it is at right now or did last (the gradient only while
  // it works). It opens to its room.
  import type { Mark } from "../../lib/logos";
  import { sentence } from "../../lib/soul";
  import { plural } from "../../lib/text";
  import { asksAgent, task as line, waitsFor, type Task } from "../../lib/task";
  import { ago } from "../../lib/time";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Num from "../../ds/Num.svelte";
  import DayBars from "../../ds/viz/DayBars.svelte";
  import type { Mood } from "@cell/ui/mascot";
  import { failed, job, signOf, signs, type Agent, type Day } from "./team";
  import { cap } from "./words";
  import { phone } from "../../ds/phone.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  let { agent: a, tasks, now, asks, last, week, top = 0, pair = false, title, logo, onopen }: {
    agent: Agent;
    /** Every task, for one that waits for another agent. */
    tasks: Task[];
    /** What it works on, the newest first. */
    now: Task[];
    /** What waits for the person. */
    asks: Task[];
    last?: Task;
    week: Day[];
    /** The most any of the team did on one day. */
    top?: number;
    /** One of the team shows two things: all keep room for two, so their weeks stand on one line. */
    pair?: boolean;
    title: (app: string) => string;
    logo: (app: string) => Mark | undefined;
    onopen: () => void;
  } = $props();

  // One that waits for the AI provider rests until then (E-1055).
  const on = $derived(now.some((x) => !x.waits));
  const mood = $derived<Mood>(a.paused ? "neutral" : asks.length ? "ask" : on ? "think" : last && failed(last) ? "worry" : "neutral");
  const done = $derived(week.reduce((n, d) => n + d.done, 0));
  const bad = $derived(week.reduce((n, d) => n + d.bad, 0));
  const of = (x: Task) => sentence(line(x, title(x.app), false));
  const href = (x: Task) => `/agents/${encodeURIComponent(x.name)}`;
</script>

{#snippet strip(x: Task, kind: "ask" | "live" | "last", more: number)}
  <a class="s {kind}" href={href(x)}>
    {#if x.app}<AppIcon title={title(x.app)} mark={logo(x.app)} size={32} />{:else}<span class="ic"><Icon name={signOf(x.kind)} size={16} /></span>{/if}
    <b class:agentv={kind === "live" && !x.waits}>{of(x)}</b>
    <small>
      {#if kind === "ask"}Asks you{:else if kind === "live"}{asksAgent(x, tasks) ? "Waits for a colleague" : x.waits ? waitsFor(x).split(", ")[0] : x.phase === "Pending" ? "About to start" : `Step ${x.stepCount}`}{:else if failed(x)}<i class="x">Not finished</i> {ago(x.finishedAt ?? x.createdAt)}{:else}{#if x.phase === "Succeeded"}<Icon name="check" size={12} />{/if}{ago(x.finishedAt ?? x.createdAt)}{/if}{#if more}<em>+{more}</em>{/if}
    </small>
  </a>
{/snippet}

<section class="dsec tc" class:off={a.paused}><Fence>
  <div class="hd">
    <button type="button" class="face" onclick={onopen} aria-hidden="true" tabindex="-1"><Mascot {mood} hover="hello" size={phone.current ? 48 : 72} ring={on && !a.paused} /></button>
    <div>
      <button type="button" class="n" onclick={onopen} aria-label="{cap(a.name)} agent: open. {job(a)}">{cap(a.name)}<Icon name="arrow" size={15} /></button>
      <span class="f"><b><Num text={String(done)} /></b> this week{#if bad}<em title="{bad} not finished">{bad} not finished</em>{/if}</span>
    </div>
  </div>
  <ul>{#each signs(a) as k}<li><Icon name={k.icon} size={14} />{k.word}</li>{:else}<li>No new work</li>{/each}</ul>
  <button type="button" class="bars" onclick={onopen} aria-label="{cap(a.name)}'s week: {plural(done, 'task')} done{bad ? `, ${bad} not finished` : ''}">
    <DayBars days={week} {top} />
  </button>
  <div class="ss" style:--two={pair ? 1 : 0}>
    {#if a.paused}<span class="s rest"><span class="ic"><Icon name="moon" size={16} /></span><b>Paused</b>{#if now.length}<small>{now.length === 1 ? "One task waits" : `${now.length} tasks wait`}</small>{/if}</span>
    {:else}
      {#if asks[0]}{@render strip(asks[0], "ask", asks.length - 1)}{/if}
      {#if now[0]}{@render strip(now[0], "live", now.length - 1)}{/if}
      {#if !asks.length && !now.length}{#if last}{@render strip(last, "last", 0)}{:else}<span class="s rest"><span class="ic"><Icon name="plus" size={16} /></span><b>Nothing done yet</b></span>{/if}{/if}
    {/if}
  </div>
</Fence></section>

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
    min-height: 84px;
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
    color: var(--warn-ink);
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
  }
  /* What it is at, or did last: the app it is for, and what it was. */
  .ss {
    display: grid;
    align-content: start;
    gap: 8px;
    min-height: calc(76px + var(--two) * 84px);
  }
  .s {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 2px 12px;
    align-items: center;
    min-height: 76px;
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
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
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
    color: var(--warn-ink);
  }
  .s.ask {
    background: var(--tint2);
  }
  .s.ask small {
    color: var(--ink);
    font-weight: 600;
  }
  /* On a phone who it is and what it is at; its jobs and its week are in its room (E-1613). */
  @media (max-width: 720px) {
    .tc {
      grid-template-rows: auto auto;
      gap: var(--s3);
    }
    .tc ul,
    .tc .bars {
      display: none;
    }
    .face {
      width: 48px;
      height: 48px;
    }
    .ss,
    .hd,
    .s {
      min-height: 0;
    }
    .hd {
      gap: 12px;
    }
  }
</style>
