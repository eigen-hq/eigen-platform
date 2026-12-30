<script lang="ts">
  // The apps on their way to a new version, along a thread of time (E-587):
  // light runs through what is updated already up to now; ahead it is still:
  // what comes in the next windows, and at the end what stands and waits for
  // a person. Each app picks the detail the page shows under the thread.
  import type { Mark } from "../../lib/logos";
  import { neverRan, type Item } from "../../lib/updates";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Strands from "./Strands.svelte";
  import { hue } from "./Wires.svelte";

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
  // Where the thread runs: along the apps, or down the side where it is narrow.
  let w = $state(0), h = $state(0), host = $state<HTMLElement>(), today = $state<HTMLElement>(), last = $state<HTMLElement>();
  const strands = $derived.by(() => {
    if (!w || !h || !today) return [];
    void [past, running, nights, waits, held];
    // The middle of the apps, under the zones' titles, which grow with the reader's letters.
    const down = w < 660, Y = (today.firstElementChild as HTMLElement).offsetHeight + 47, at = (a: number, b: number) => (down ? `M7 ${a}L7 ${b}` : `M${a} ${Y}L${b} ${Y}`);
    const now = down ? today.offsetTop + 17 : today.offsetLeft + today.offsetWidth / 2, end = down ? h - 4 : last ? last.offsetLeft + 12 : w;
    // It begins at the first app, not before it.
    const one = host?.querySelector<HTMLElement>(".past .s"), start = one && !down ? one.getBoundingClientRect().left - host!.getBoundingClientRect().left + one.offsetWidth / 2 : 2;
    return [
      { id: "past", d: at(start, now), flow: 0.55, look: "lit" as const, color: hue(down ? 1 : 0) },
      { id: "next", d: at(now, end), flow: 0, dashed: true },
    ];
  });
  const WORD = { done: "updated", failed: "did not work, back as it was", run: "running now", plan: "planned", wait: "waits for you" } as const;
</script>

{#snippet stop(it: Item, note: string, j: number)}
  {@const a = app(it.app)}
  <button type="button" class="s {it.kind}" class:on={selected === it.id} aria-pressed={selected === it.id} aria-label="{a.title} {note}{note.includes(it.version) ? '' : `, ${it.version}`}: {WORD[it.kind]}" style:--j={j} onclick={() => (selected = it.id)}>
    <AppIcon title={a.title} mark={a.mark} state={it.kind === "run" ? "upd" : it.change && it.kind === "wait" ? "ask" : ""} size={44} />
    <b>{a.title}</b>{" "}<small>{note}</small>
  </button>
{/snippet}

<div class="road" role="group" aria-label="Updates along the line of time" bind:this={host} bind:clientWidth={w} bind:clientHeight={h}>
  <div class="z past" style:--n={Math.max(1, past.length)}>
    <span class="l"><b>{past.some((i) => i.kind === "failed") ? "So far" : "Up to date"}</b></span>
    <div class="r">{#each past as it, j (it.id)}{@render stop(it, it.kind === "failed" ? (it.change && neverRan(it.change) ? "did not start" : "went back") : when(it), j)}{:else}<span class="none">none</span>{/each}</div>
  </div>
  <div class="z now" bind:this={today} style:--n={Math.max(0.6, running.length)}>
    <span class="l"><b>Now</b><small>{clock}</small></span>
    <div class="r">{#each running as it, j (it.id)}{@render stop(it, "updating", j)}{:else}<i class="dot" aria-hidden="true"></i>{/each}</div>
  </div>
  {#each nights as n, k (n.key)}
    <div class="z night" class:dark={n.dark} style:--n={Math.max(1, n.items.length)}>
      {#if n.dark}<span class="sky" aria-hidden="true"><i></i><i></i><i></i><i></i><i></i></span>{/if}
      <span class="l"><b><Icon name={n.dark ? "moon" : "log"} size={14} />{n.label}</b><small>{n.note}</small></span>
      <div class="r">{#each n.items as it, j (it.id)}{@render stop(it, `to ${it.version}`, j + k)}{:else}<span class="none">nothing planned</span>{/each}</div>
    </div>
  {/each}
  {#if waits.length || held.length}
    <div class="z end" bind:this={last} style:--n={Math.max(1, waits.length + held.length)}>
      <span class="l"><b>Waits for {mine ? "you" : "an admin"}</b></span>
      <div class="r">{#each [...waits, ...held] as it, j (it.id)}{@render stop(it, it.change ? "Yes or no?" : `to ${it.version}`, j)}{/each}</div>
    </div>
  {/if}
  {#if w}<span class="th"><Strands {strands} width={w} area={host} /></span>{/if}
</div>

<style>
  .road {
    position: relative;
    display: flex;
    align-items: stretch;
    gap: 4px;
    margin: var(--s5) 0 var(--s3);
  }
  .z {
    position: relative;
    flex: var(--n, 1) 1 0;
    min-width: 7.25rem;
    padding: 12px 8px;
    border-radius: var(--r-lg);
  }
  /* Over the zones' ground, under the apps. */
  .th {
    position: absolute;
    inset: 0;
    z-index: 0;
    pointer-events: none;
  }
  .end {
    background: var(--tint-ink);
  }
  .night {
    background: var(--bg-page);
  }
  .l {
    display: grid;
    justify-items: center;
    gap: 1px;
    height: 2.375rem;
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
    width: 5.25rem;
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
    line-height: 1.25;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
    font-size: var(--t-cap);
  }
  .s small {
    max-width: 100%;
    overflow-wrap: anywhere;
    line-height: 1.3;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .s :global(.tile) {
    box-shadow: 0 0 0 5px var(--under, var(--surface));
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
    width: 12px;
    height: 12px;
    margin-top: 22px;
    border-radius: 50%;
    background: var(--ink);
    box-shadow: 0 0 0 4px color-mix(in oklch, var(--ink) 18%, transparent), 0 0 22px 5px color-mix(in oklch, var(--ink) 40%, transparent);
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
  @container sec (max-width: 600px) {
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
      left: -20px;
      top: -14px;
      margin: 0;
      width: 10px;
      height: 10px;
    }
    .none {
      margin: 4px 0 0 10px;
      padding: 0;
    }
  }
</style>
