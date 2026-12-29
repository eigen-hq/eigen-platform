<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  import type { Mark } from "../../lib/logos";
  /** What was changed on a day: an app by its logo, or a sign for what is none. */
  export type Piece = { key: string; title: string; mark?: Mark; icon?: IconName; /** Someone's own assistant. */ face?: boolean; n: number; bad: number };
  export type PileDay = { key: string; label: string; title: string; today?: boolean; plan?: boolean; agents: Piece[]; people: Piece[] };
</script>

<script lang="ts">
  // The week as what was touched in it (E-1690): each app's own logo stands
  // on the day it was changed, with how often. What the agents did piles up
  // above the line, what people did hangs below it, so one sees who does the
  // work. A logo or a day narrows the list under it.
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { plural } from "../../lib/text";
  import AppIcon from "../AppIcon.svelte";

  let { days, day = "", piece = "", who = "all", onpick, label, sums }: { days: PileDay[]; /** The picked day and app. */ day?: string; piece?: string; /** Whose changes the list shows. */ who?: "all" | "ag" | "pp"; onpick: (day: string, piece: string) => void; label: string; sums: { agents: number; people: number } } = $props();

  let wide = $state(0);
  const across = $derived(Math.max(1, Math.floor((wide / Math.max(1, days.length) + 6) / 38)));
  const MOST = $derived(across * 4);
  const what = (d: PileDay, p: Piece) => `${p.title}, ${d.title}: ${d.plan ? `${p.n} planned` : plural(p.n, "change")}${p.bad ? `, ${p.bad} did not work` : ""}`;
</script>

{#snippet pile(d: PileDay, list: Piece[], people: boolean, i: number)}
  {@const cut = list.length > MOST ? MOST - 1 : list.length}
  <div class="p" class:down={people} class:off={(!!day && day !== d.key) || who === (people ? "ag" : "pp")}>
    {#each list.slice(0, cut) as p, k (p.key)}
      <button type="button" class:plan={d.plan} class:off={!!piece && piece !== p.key} aria-pressed={day === d.key && piece === p.key} aria-label={what(d, p)} title={what(d, p)} style:--j={i * 2 + k} onclick={() => (day === d.key && piece === p.key ? onpick("", "") : onpick(d.key, p.key))}>
        {#if p.icon}<span class="sg"><Icon name={p.icon} size={17} /></span>{:else}<AppIcon title={p.title} mark={p.mark} face={p.face} size={32} />{/if}
        {#if p.bad}<i class="bad" aria-hidden="true" data-i="!"></i>{/if}{#if p.n > 1}<b class:hot={p.bad}>{p.n}</b>{/if}
      </button>
    {/each}
    {#if cut < list.length}<button type="button" class="more" aria-label="{list.length - cut} more on {d.title}" onclick={() => onpick(d.key, "")}>+{list.length - cut}</button>{/if}
  </div>
{/snippet}

<div class="wp" role="group" aria-label={label} style:--n={days.length}>
  <span class="who up"><Mascot mood="happy" size={30} /><span><b>Agents</b><small>{plural(sums.agents, "change")}</small></span></span>
  {#each days as d, i (d.key)}{@render pile(d, d.agents, false, i)}{/each}
  <span class="w0"></span>
  {#each days as d (d.key)}<button type="button" class="d" class:on={day === d.key} class:now={d.today} class:plan={d.plan} aria-pressed={day === d.key} title={d.title} onclick={() => onpick(day === d.key && !piece ? "" : d.key, "")}>{d.label}</button>{/each}
  <span class="who"><Icon name="team" size={22} /><span><b>People</b><small>{plural(sums.people, "change")}</small></span></span>
  {#each days as d, i (d.key)}{@render pile(d, d.people, true, i)}{/each}
  <span class="ruler" bind:clientWidth={wide}></span>
</div>

<style>
  .wp {
    position: relative;
    display: grid;
    grid-template-columns: 136px repeat(var(--n), minmax(0, 1fr));
    margin: var(--s4) 0 var(--s5);
  }
  .ruler {
    position: absolute;
    left: 136px;
    right: 0;
    height: 0;
  }
  .who {
    display: flex;
    align-items: center;
    align-self: start;
    gap: 10px;
    padding: 12px 0;
  }
  .who.up {
    align-self: end;
  }
  .who > :global(svg) {
    width: 30px;
  }
  .who span {
    display: grid;
  }
  .who b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .who small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .p {
    display: flex;
    flex-wrap: wrap-reverse;
    align-content: flex-start;
    justify-content: center;
    gap: 9px 6px;
    min-height: 58px;
    padding: 13px 0;
    transition: opacity var(--d1) var(--ease);
  }
  .down {
    flex-wrap: wrap;
  }
  .off {
    opacity: 0.22;
  }
  .p button {
    position: relative;
    display: grid;
    padding: 0;
    border: 0;
    border-radius: 10px;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
    transition: opacity var(--d1) var(--ease), translate var(--d1) var(--ease);
    animation: drop 0.45s calc(var(--j, 0) * 22ms) var(--ease) backwards;
  }
  .p button:hover {
    translate: 0 -2px;
  }
  .plan > :global(:first-child) {
    opacity: 0.55;
  }
  .p .plan::after {
    content: "";
    position: absolute;
    inset: -3px;
    border: 1.5px dashed var(--hl3);
    border-radius: 12px;
  }
  .sg,
  .p .more {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 10px;
    background: var(--bg-page);
    color: var(--t2);
  }
  .p .more {
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .p b,
  .bad {
    position: absolute;
    z-index: 1;
    display: grid;
    place-items: center;
    min-width: 17px;
    height: 17px;
    padding: 0 4px;
    border-radius: 9px;
    font-size: var(--t-micro);
    font-style: normal;
    font-weight: 700;
    line-height: 1;
    font-variant-numeric: tabular-nums;
    box-shadow: 0 0 0 2px var(--surface);
  }
  .p b {
    right: -6px;
    bottom: -5px;
    background: var(--ink);
    color: var(--bg-page);
  }
  .bad {
    right: -6px;
    top: -6px;
    background: var(--warn);
    color: #000;
  }
  .bad::before {
    content: attr(data-i);
  }
  .w0,
  .d {
    border: 0;
    border-block: 1px solid var(--hl);
    background: none;
  }
  .w0 {
    border-color: transparent;
  }
  .d {
    height: 34px;
    padding: 0;
    color: var(--mute);
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 500;
    cursor: pointer;
  }
  .d:hover,
  .now {
    color: var(--ink);
    font-weight: 700;
  }
  .d.on {
    background: var(--ink);
    color: var(--bg-page);
    border-radius: var(--r-pill);
  }
  @keyframes drop {
    from {
      opacity: 0;
      transform: translateY(-12px);
    }
  }
</style>
