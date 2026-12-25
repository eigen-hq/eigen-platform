<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  /** A row: a person with a face, an agent, or the platform, with how much they did in each column. */
  export type Puncher = { key: string; name: string; kind: "person" | "agent" | "other"; icon?: IconName; n: number[]; /** How many of them did not go through. */ bad: number[] };
</script>

<script lang="ts">
  import { initials } from "../../lib/team";
  // Who did something when (E-577, E-587): a row per person or agent, a
  // column per day, a light for each thing they did, close together. An
  // orange one did not go through, so the days stay green to purple. A face or a day narrows the page to it.
  import { theme } from "@cell/ui/theme";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";

  let { rows, cols, who = "", col = -1, label, onpick }: { rows: Puncher[]; cols: { short: string; long: string }[]; who?: string; col?: number; label: string; onpick: (who: string, col: number) => void } = $props();

  // The lights lie like the seeds of a sunflower; more than 60 look the same, their number is at the pointer.
  function seeds(n: number) {
    const at = Array.from({ length: Math.min(n, 60) }, (_, i) => ({ x: 5.6 * Math.sqrt(i + 0.5) * Math.cos(i * 2.39996), y: 5.6 * Math.sqrt(i + 0.5) * Math.sin(i * 2.39996) }));
    const mx = at.reduce((s, p) => s + p.x, 0) / at.length, my = at.reduce((s, p) => s + p.y, 0) / at.length;
    const lie = at.map((p) => ({ x: p.x - mx, y: p.y - my }));
    return { lie, r: Math.max(...lie.map((p) => Math.hypot(p.x, p.y))) + 4 };
  }
  // Many columns name only every few.
  const every = $derived(cols.length > 14 ? 5 : 1);
</script>

<div class="pc" role="group" aria-label={label} style:--n={cols.length} class:dense={cols.length > 14}>
  {#each rows as r, i (r.key)}
    <button type="button" class="who" class:on={who === r.key} class:dim={!!who && who !== r.key} aria-pressed={who === r.key} onclick={() => onpick(who === r.key ? "" : r.key, col)}>
      {#if r.kind === "agent"}<Mascot mood="neutral" size={28} />{:else if r.icon}<span class="f"><Icon name={r.icon} size={15} /></span>{:else}<span class="f" data-i={initials(r.name)}></span>{/if}
      <span class="nm">{r.name}</span>
    </button>
    {#each r.n as n, c (c)}
      <span class="cell" class:dim={(!!who && who !== r.key) || (col >= 0 && col !== c)}>
        {#if n}
          {@const s = seeds(n)}
          {@const bad = r.bad[c] ? Math.max(1, Math.round((r.bad[c] / n) * s.lie.length)) : 0}
          <button type="button" class:on={who === r.key && col === c} style:--j={i + c} style:--c={theme.level ? theme.ramp((0.45 * c) / (cols.length - 1)) : undefined} aria-label="{r.name}, {cols[c]!.long}: {n} {n === 1 ? 'action' : 'actions'}{r.bad[c] ? `, ${r.bad[c]} did not go through` : ''}" title="{cols[c]!.long}: {n}{r.bad[c] ? `, ${r.bad[c]} did not go through` : ''}" onclick={() => (who === r.key && col === c ? onpick("", -1) : onpick(r.key, c))}>
            <svg viewBox="{-s.r} {-s.r} {2 * s.r} {2 * s.r}" style:width="{Math.min(40, 2.5 * s.r)}px" aria-hidden="true">{#each s.lie as p, k (k)}<circle class:bad={k >= s.lie.length - bad} cx={p.x.toFixed(1)} cy={p.y.toFixed(1)} r="4" />{/each}</svg>
          </button>
        {/if}
      </span>
    {/each}
  {/each}
  <span></span>
  {#each cols as c, i (i)}<button type="button" class="d" class:on={col === i} aria-pressed={col === i} aria-label={c.long.startsWith(c.short) ? c.short + c.long.replace(/^\S+/, "") : c.long} onclick={() => onpick(who, col === i ? -1 : i)}>{(cols.length - 1 - i) % every === 0 ? c.short : ""}</button>{/each}
</div>

<style>
  .pc {
    display: grid;
    grid-template-columns: minmax(90px, 170px) repeat(var(--n), minmax(0, 1fr));
    align-items: center;
    margin-top: var(--s5);
  }
  button {
    border: 0;
    background: none;
    color: var(--ink);
    font: inherit;
  }
  .who {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
    height: 44px;
    padding: 0 10px 0 6px;
    border-radius: var(--r-pill);
    text-align: left;
    transition: opacity var(--d2) var(--ease);
  }
  .who:hover,
  .who.on {
    background: var(--bg-page);
  }
  .f {
    flex: none;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .on .f {
    background: var(--surface);
  }
  .nm {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .cell {
    display: grid;
    height: 44px;
    transition: opacity var(--d2) var(--ease);
  }
  /* A day without anything is a light that is out. */
  .cell:empty {
    background: radial-gradient(circle, color-mix(in oklch, var(--ink) 15%, transparent) 1.8px, transparent 2.4px);
  }
  .cell button {
    display: grid;
    place-items: center;
    min-width: 0;
    padding: 0;
    border-radius: var(--r-md);
    transition: background var(--d1) var(--ease);
  }
  .cell button:hover,
  .cell button.on {
    background: var(--bg-page);
  }
  svg {
    max-width: 100%;
    overflow: visible;
  }
  circle {
    fill: var(--c, var(--ink));
    filter: drop-shadow(0 0 3px color-mix(in oklch, var(--c, transparent) 70%, transparent));
  }
  .bad {
    fill: var(--warn);
    filter: drop-shadow(0 0 3px color-mix(in oklch, var(--warn) 70%, transparent));
  }
  .dim {
    opacity: 0.22;
  }
  .d {
    min-height: 28px;
    padding: 0;
    border-radius: var(--r-pill);
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
    overflow: visible;
  }
  .d:hover {
    color: var(--ink);
  }
  .d.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .dense .d {
    font-size: var(--t-micro);
  }
  .dense .d.on {
    background: none;
    color: var(--ink);
    font-weight: 700;
  }
  @media (prefers-reduced-motion: no-preference) {
    svg {
      animation: pop 0.4s calc(0.1s + var(--j) * 35ms) var(--ease) both;
    }
  }
  @container sec (max-width: 560px) {
    .pc {
      grid-template-columns: 36px repeat(var(--n), minmax(0, 1fr));
    }
    .who {
      padding: 0 4px;
    }
    .nm {
      position: absolute;
      width: 1px;
      height: 1px;
      clip-path: inset(50%);
    }
  }
</style>
