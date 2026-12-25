<script lang="ts">
  // The last seven days as one trail of light (E-552, E-587): it runs on
  // while every app answered and breaks where one did not, and that app
  // sits in the gap with how long it was away.
  import type { Mark } from "../../../lib/logos";
  import { took } from "../../../lib/apps";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Wires, { hue, type Wire } from "../../../ds/viz/Wires.svelte";

  let { days }: { days: { label: string; out: { title: string; mark?: Mark; href: string; s: number }[] }[] } = $props();
  // A day is as wide as a seventh of it: so many signs stand side by side, in three rows, and the rest is a number.
  let w = $state(0);
  const cols = $derived(Math.max(1, Math.min(3, Math.floor(w / 7 / 24))));
  const room = $derived(3 * cols - (cols > 1 ? 1 : 0));
  // From one end of the week, or of a gap, to the next.
  const trail = $derived.by((): Wire[] => {
    const ends = days.flatMap((d, i) => (d.out.length ? [`a${i}`, `b${i}`] : []));
    const all = ["from", ...ends, "to"];
    return Array.from({ length: all.length / 2 }, (_, k) => ({ from: all[2 * k]!, to: all[2 * k + 1]!, color: hue(all.length > 2 ? (2 * k) / (all.length - 2) : 0.5) }));
  });
</script>

<div class="we" bind:clientWidth={w}><Wires wires={trail} /><ol class="ow" aria-label="Outages on each of the last seven days">
  {#each days as d, i (i)}
    <li class:bad={d.out.length} style:--j={i}>
      <span class="at">
        {#if d.out.length > 2}
          <span class="many" style:--n={cols}>{#each d.out.slice(0, room) as o}<a href={o.href} aria-label="{d.label}: {o.title} could not be opened for {took(o.s)}" title="{o.title}, {took(o.s)}"><AppIcon title={o.title} mark={o.mark} size={18} /></a>{/each}{#if d.out.length > room}<small>+{d.out.length - room}</small>{/if}</span>
          <small>{took(d.out[0]!.s)}</small>
        {:else}{#each d.out as o}<a href={o.href} aria-label="{d.label}: {o.title} could not be opened for {took(o.s)}" title="{o.title}, {took(o.s)}"><AppIcon title={o.title} mark={o.mark} size={30} /><small>{took(o.s)}</small></a>{/each}{/if}
      </span>
      <i>{#if i === 0}<u data-at="from"></u>{/if}{#if d.out.length}<u class="stop" data-at="a{i}"></u><u class="go" data-at="b{i}"></u>{/if}{#if i === days.length - 1}<u class="end" data-at="to"></u>{/if}</i>
      <em>{d.label}{#if !d.out.length}<span class="vh">: every app answered</span>{/if}</em>
    </li>
  {/each}
</ol></div>

<style>
  .we {
    position: relative;
  }
  .ow {
    list-style: none;
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    margin: var(--s5) 0 0;
    padding: 0;
  }
  li {
    display: grid;
    grid-template: 1fr auto auto / minmax(0, 1fr);
    gap: 10px;
    min-height: 168px;
    text-align: center;
  }
  .at {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    justify-items: center;
    align-content: end;
    gap: 6px;
  }
  a {
    display: grid;
    justify-items: center;
    gap: 4px;
    color: inherit;
    text-decoration: none;
    transition: transform var(--d2) var(--ease);
  }
  a:hover {
    transform: translateY(-3px);
  }
  .many {
    display: grid;
    grid-template-columns: repeat(var(--n), 24px);
    justify-content: center;
    align-items: center;
  }
  .many a {
    padding: 3px;
  }
  small {
    font-size: var(--t-micro);
    line-height: 1.2;
    color: var(--mute);
    hyphens: auto;
  }
  /* Where the trail starts, breaks, goes on and ends. */
  i {
    position: relative;
    display: block;
    height: 20px;
  }
  u {
    position: absolute;
    left: 0;
    top: 0;
    width: 0;
    height: 20px;
  }
  .stop {
    left: 18%;
  }
  .go {
    left: 82%;
  }
  .end {
    left: 100%;
  }
  :is(.stop, .go)::before {
    content: "";
    position: absolute;
    left: -3px;
    top: 7px;
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--ink);
  }
  em {
    font-style: normal;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  @media (prefers-reduced-motion: no-preference) {
    a {
      animation: pop 0.4s calc(0.3s + var(--j) * 70ms) var(--ease) backwards;
    }
  }
</style>
