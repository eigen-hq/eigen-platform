<script lang="ts">
  // The nights one can go back to, as a stack of copies (E-1690): the picked
  // night lies in front with every app that is in it, the ones before it
  // stand behind, each with its day on its edge. An app that is not in a copy
  // leaves a hole with its name. One step back brings the night before to the
  // front, the way people know it from going back in time on their computer.
  import type { Snippet } from "svelte";
  import type { Mark } from "../../lib/logos";
  import type { NightState } from "../../lib/nights";
  import Icon from "@cell/ui/Icon.svelte";
  import AppIcon from "../AppIcon.svelte";
  import DayMark from "./DayMark.svelte";

  type Kept = { name: string; title: string; mark?: Mark };
  let {
    nights,
    pick = $bindable(),
    kept,
    out,
    title,
    said,
    trail,
  }: { nights: { at: number; state: NightState }[]; pick: number; /** The apps in the picked night's copy, and those that are not. */ kept: Kept[]; out: Kept[]; title: string; said: string; trail?: Snippet } = $props();

  const BACK = 4;
  const day = (t: number) => new Date(t).toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short" });
  const behind = $derived(Math.min(BACK, Math.max(0, nights.length - 1)));
  // Each further back a bit smaller and a bit less far up, as things are that stand in a row.
  const up = (k: number) => (1 - 0.9 ** k) * 330;
</script>

<div class="st" style:--top="{up(behind)}px">
  {#each nights as n, i (n.at)}
    {@const k = pick - i}
    {#if k > 0}
      <button type="button" class="s" class:gone={k > BACK} tabindex="-1" aria-hidden="true" style:z-index={50 - k} style:--y="{-up(Math.min(k, BACK + 1))}px" style:--sc={0.955 ** k} style:--k={k} onclick={() => (pick = i)}>
        <DayMark state={n.state} p={i / Math.max(1, nights.length - 1)} size={16} /><span>{day(n.at)}</span>
      </button>
    {/if}
  {/each}
  {#key pick}
    <div class="s f">
      <div class="h"><DayMark state={nights[pick]?.state ?? "none"} p={pick / Math.max(1, nights.length - 1)} size={26} /><p><b>{title}</b><span>{said}</span></p>{@render trail?.()}<span class="step"><button type="button" class="b" aria-label="The night before" title="The night before" disabled={pick <= 0} onclick={() => pick--}><Icon name="back" size={14} /></button><button type="button" class="b on" aria-label="The next night" title="The next night" disabled={pick >= nights.length - 1} onclick={() => pick++}><Icon name="back" size={14} /></button></span></div>
      <div class="apps">
        {#each out as a (a.name)}<span class="hole" role="img" aria-label="{a.title} is not in this copy" title="{a.title} is not in this copy"><AppIcon title={a.title} mark={a.mark} size={40} /></span>{/each}
        {#each kept as a (a.name)}<AppIcon title={a.title} mark={a.mark} size={40} />{/each}
      </div>
    </div>
  {/key}
</div>

<style>
  .st {
    position: relative;
    display: grid;
    padding-top: var(--top);
    margin-top: var(--s4);
    isolation: isolate;
  }
  .s {
    border: 0;
    border-radius: var(--r-lg);
    background: var(--bg-page);
    color: var(--ink);
    box-shadow: 0 -1px 0 0 var(--hl), 0 -10px 26px -14px rgb(0 0 0 / 0.22);
  }
  button.s {
    position: absolute;
    inset: var(--top) 0 0;
    display: flex;
    align-items: center;
    gap: 8px;
    height: 60px;
    padding: 0 20px 28px;
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 600;
    cursor: pointer;
    transform-origin: 50% 0;
    transform: translateY(var(--y)) scale(var(--sc));
    background: color-mix(in oklch, var(--bg-page) calc(100% - var(--k) * 9%), var(--surface));
    transition: transform var(--d3, 0.45s) var(--ease), opacity var(--d2) var(--ease);
  }
  button.s:hover {
    color: var(--link);
  }
  .gone {
    opacity: 0;
    pointer-events: none;
  }
  .f {
    position: relative;
    z-index: 60;
    display: grid;
    gap: var(--s5);
    padding: var(--s5);
    animation: come 0.4s var(--ease) both;
  }
  .h {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 14px;
  }
  .h p {
    flex: 1 1 200px;
    display: grid;
    gap: 2px;
    margin: 0;
  }
  .step {
    display: flex;
    gap: 4px;
  }
  .step button {
    width: 32px;
    padding: 0;
    justify-content: center;
    background: var(--surface);
  }
  .step button:disabled {
    opacity: 0.35;
  }
  .step .on {
    rotate: 180deg;
  }
  .h > :global(.b) {
    background: var(--surface);
  }
  .h b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .h span {
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .apps {
    display: flex;
    flex-wrap: wrap;
    gap: 12px;
  }
  .hole {
    position: relative;
    display: grid;
    border-radius: 11px;
    outline: 1.5px dashed var(--warn);
    outline-offset: 3px;
    margin-right: 6px;
  }
  .hole > :global(*) {
    opacity: 0.28;
    filter: grayscale(1);
  }
  @keyframes come {
    from {
      opacity: 0;
      transform: translateY(-14px) scale(0.975);
    }
  }
</style>
