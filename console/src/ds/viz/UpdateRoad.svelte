<script lang="ts">
  // The apps on their way to a new version, along a line of time: what is
  // updated already, what runs now, what comes in the next windows, and at
  // the end what stands and waits for a person. Each app picks the detail
  // the page shows under the line.
  import type { Mark } from "../../lib/logos";
  import type { Item } from "../../lib/updates";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "../Icon.svelte";

  let {
    past,
    running,
    nights,
    waits,
    held,
    selected = $bindable(),
    app,
    when,
    clock,
    mine = true,
  }: {
    past: Item[];
    running: Item[];
    nights: { key: string; label: string; note: string; dark: boolean; items: Item[] }[];
    waits: Item[];
    held: Item[];
    selected?: string;
    app: (name: string) => { title: string; mark?: Mark };
    /** The day of an update that is done, in a word or two. */
    when: (i: Item) => string;
    /** The time now where the company is. */
    clock: string;
    /** The reader decides; else an admin does. */
    mine?: boolean;
  } = $props();
  const WORD = { done: "updated", failed: "did not work, back as it was", run: "running now", plan: "planned", wait: "waits for you" } as const;
</script>

{#snippet stop(it: Item, note: string, j: number)}
  {@const a = app(it.app)}
  <button type="button" class="s {it.kind}" class:on={selected === it.id} aria-pressed={selected === it.id} aria-label="{a.title} {it.version}: {WORD[it.kind]}" style:--j={j} onclick={() => (selected = it.id)}>
    <AppIcon title={a.title} mark={a.mark} state={it.kind === "run" ? "upd" : it.change && it.kind === "wait" ? "need" : ""} size={44} />
    <b>{a.title}</b><small>{note}</small>
  </button>
{/snippet}

<div class="road" class:busy={running.length > 0} role="group" aria-label="Updates along the line of time">
  <div class="z past" style:--n={Math.max(1, past.length)}>
    <span class="l"><b>Up to date</b><small>the last days</small></span>
    <div class="r">{#each past as it, j (it.id)}{@render stop(it, it.kind === "failed" ? "went back" : when(it), j)}{:else}<span class="none">no update lately</span>{/each}</div>
  </div>
  <div class="z now" style:--n={Math.max(0.6, running.length)}>
    <span class="l"><b>Now</b><small>{clock}</small></span>
    <div class="r">{#each running as it, j (it.id)}{@render stop(it, "updating", j)}{:else}<i class="dot" aria-hidden="true"></i>{/each}</div>
  </div>
  {#each nights as n, k (n.key)}
    <div class="z night" class:dark={n.dark} style:--n={Math.max(1, n.items.length)}>
      {#if n.dark}<span class="sky" aria-hidden="true"><i></i><i></i><i></i><i></i><i></i></span>{/if}
      <span class="l"><b><Icon name={n.dark ? "moon" : "log"} size={14} />{n.label}</b><small>{n.note}</small></span>
      <div class="r">{#each n.items as it, j (it.id)}{@render stop(it, `to ${it.version}`, j + k)}{:else}<span class="none">nothing to do</span>{/each}</div>
    </div>
  {/each}
  {#if waits.length || held.length}
    <div class="z end" style:--n={Math.max(1, waits.length + held.length)}>
      <span class="l"><b>Waits for {mine ? "you" : "an admin"}</b><small>until {mine ? "you say" : "they say"} so</small></span>
      <div class="r">{#each [...waits, ...held] as it, j (it.id)}{@render stop(it, it.change ? (mine ? "needs your OK" : "needs an OK") : `${it.version} is out`, j)}{/each}</div>
    </div>
  {/if}
</div>

<style>
  .road {
    --y: 72px;
    position: relative;
    display: flex;
    align-items: stretch;
    gap: 4px;
    margin: var(--s5) 0 var(--s3);
  }
  .z {
    position: relative;
    flex: var(--n, 1) 1 0;
    min-width: 104px;
    padding: 12px 8px;
    border-radius: var(--r-lg);
  }
  /* The line itself: solid where it was walked, dashed ahead. */
  .z::before {
    content: "";
    position: absolute;
    z-index: 0;
    left: -2px;
    right: -2px;
    top: calc(var(--y) + 12px);
    height: 2px;
    background: repeating-linear-gradient(90deg, var(--hl3) 0 6px, transparent 6px 12px);
  }
  .past::before,
  .now::before {
    background: var(--ink);
    transform-origin: left;
    animation: growx 0.9s 0.1s var(--ease) both;
  }
  .now::before {
    right: 50%;
  }
  .now::after {
    content: "";
    position: absolute;
    left: 50%;
    right: -2px;
    top: calc(var(--y) + 12px);
    height: 2px;
    background: repeating-linear-gradient(90deg, var(--hl3) 0 6px, transparent 6px 12px);
  }
  .end {
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .end::before {
    right: auto;
    width: 10px;
  }
  .night {
    background: var(--bg-page);
  }
  .l {
    display: grid;
    justify-items: center;
    gap: 1px;
    height: 38px;
    text-align: center;
  }
  .l b {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    white-space: nowrap;
  }
  .l small {
    font-size: var(--t-micro);
    color: var(--mute);
    white-space: nowrap;
  }
  .past .l b,
  .past .s b {
    color: var(--t2);
  }
  .r {
    position: relative;
    z-index: 1;
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px 2px;
    padding-top: 6px;
    min-height: 92px;
  }
  .s {
    width: 84px;
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 1px;
    padding: 6px 2px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    animation: arrive 0.6s calc(0.35s + min(var(--j), 8) * 70ms) var(--ease) both;
  }
  .s b {
    max-width: 100%;
    margin-top: 7px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-cap);
  }
  .s small {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .s :global(.tile) {
    box-shadow: 0 0 0 4px var(--under, var(--surface));
    transition: transform var(--d2) var(--ease);
  }
  .night .s {
    --under: var(--bg-page);
  }
  .s:hover :global(.tile) {
    transform: translateY(-3px);
  }
  .s.on {
    background: var(--tint2);
  }
  .s.on :global(.tile) {
    box-shadow: 0 0 0 2px var(--ink);
  }
  .s.failed :global(.tile) {
    box-shadow: 0 0 0 2px var(--under, var(--surface)), 0 0 0 4px var(--warn);
  }
  .none {
    align-self: start;
    margin-top: 18px;
    padding: 0 8px;
    background: var(--surface);
    font-size: var(--t-micro);
    color: var(--mute);
    white-space: nowrap;
  }
  .night .none {
    background: var(--bg-page);
  }
  .dot {
    width: 14px;
    height: 14px;
    margin-top: 21px;
    border-radius: 50%;
    background: var(--ink);
    box-shadow: 0 0 0 5px var(--surface), 0 0 0 6.5px var(--ink);
  }
  .sky i {
    position: absolute;
    width: 2px;
    height: 2px;
    border-radius: 50%;
    background: var(--ink);
    opacity: 0.5;
  }
  .sky i:nth-child(1) {
    left: 9%;
    top: 16px;
  }
  .sky i:nth-child(2) {
    left: 22%;
    top: 34px;
    opacity: 0.3;
  }
  .sky i:nth-child(3) {
    right: 12%;
    top: 22px;
  }
  .sky i:nth-child(4) {
    right: 24%;
    top: 42px;
    opacity: 0.3;
  }
  .sky i:nth-child(5) {
    right: 6%;
    top: 50px;
    opacity: 0.4;
  }
  @keyframes arrive {
    from {
      opacity: 0;
      transform: translateX(-26px);
    }
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .sky i:nth-child(odd) {
      animation: twinkle 3.6s ease-in-out infinite alternate;
    }
    :global(:root[data-lv]) .sky i:nth-child(3) {
      animation-delay: 1.4s;
    }
  }
  @keyframes twinkle {
    to {
      opacity: 0.1;
    }
  }
  /* Narrow: the line runs down, one part under the other. */
  @container sec (max-width: 700px) {
    .road {
      flex-direction: column;
      gap: 0;
      padding-left: 6px;
    }
    .z {
      flex: none;
      padding: 10px 0 10px 22px;
      border-radius: 0 var(--r-lg) var(--r-lg) 0;
    }
    .z::before,
    .now::before {
      left: 0;
      right: auto;
      top: 0;
      bottom: 0;
      width: 2px;
      height: auto;
      transform-origin: top;
      animation-name: growy;
      background: repeating-linear-gradient(180deg, var(--hl3) 0 6px, transparent 6px 12px);
    }
    .past::before {
      background: var(--ink);
    }
    .now::before {
      bottom: 50%;
      background: var(--ink);
    }
    .now::after {
      left: 0;
      right: auto;
      top: 50%;
      bottom: 0;
      width: 2px;
      height: auto;
      background: repeating-linear-gradient(180deg, var(--hl3) 0 6px, transparent 6px 12px);
    }
    .end {
      box-shadow: none;
    }
    .end::before {
      width: 2px;
      bottom: 50%;
    }
    .l {
      display: flex;
      align-items: baseline;
      gap: 8px;
      height: auto;
    }
    .r {
      justify-content: flex-start;
      min-height: 0;
      margin-left: -10px;
    }
    .now .r {
      min-height: 0;
      padding: 0;
    }
    .now .dot {
      position: absolute;
      left: -18px;
      top: -14px;
      margin: 0;
      width: 10px;
      height: 10px;
      box-shadow: 0 0 0 4px var(--surface), 0 0 0 5.5px var(--ink);
    }
    .none {
      margin: 4px 0 0 10px;
      padding: 0;
    }
  }
</style>
