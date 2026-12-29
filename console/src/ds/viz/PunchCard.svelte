<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  /** A row: a person with a face, an agent, or the platform, with how much they did in each column. */
  export type Puncher = { key: string; name: string; kind: "person" | "agent" | "other"; icon?: IconName; n: number[]; /** How many of them did not go through. */ bad: number[] };
</script>

<script lang="ts">
  import { initials } from "../../lib/team";
  // Who did something when (E-577, E-1690): a row per person or agent, a
  // column per day, and in it how many things they did, the fuller the more.
  // What did not go through has an orange point. A face or a day narrows the page to it.
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";

  let { rows, cols, who = "", col = -1, label, onpick }: { rows: Puncher[]; cols: { short: string; long: string }[]; who?: string; col?: number; label: string; onpick: (who: string, col: number) => void } = $props();

  const most = $derived(Math.max(1, ...rows.flatMap((r) => r.n)));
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
          <button type="button" class:on={who === r.key && col === c} style:--j={i + c} style:--k={Math.sqrt(n / most)} style:--x={c / Math.max(1, cols.length - 1)} aria-label="{r.name}, {cols[c]!.long}: {n}{r.bad[c] ? `, ${r.bad[c]} failed` : ''}" title="{cols[c]!.long}: {n}{r.bad[c] ? `, ${r.bad[c]} did not go through` : ''}" onclick={() => (who === r.key && col === c ? onpick("", -1) : onpick(r.key, c))}>
            {#if cols.length <= 14}<b>{n}</b>{/if}{#if r.bad[c]}{" "}<em><i></i>{#if cols.length <= 14}<small>{r.bad[c]} failed</small>{/if}</em>{/if}
          </button>
        {/if}
      </span>
    {/each}
  {/each}
  <span></span>
  {#each cols as c, i (i)}<button type="button" class="d" class:on={col === i} aria-pressed={col === i} aria-label={c.long.startsWith(c.short) ? c.short + c.long.replace(/^\S+/, "") : c.long} onclick={() => onpick(who, col === i ? -1 : i)}>{(cols.length - 1 - i) % every === 0 ? c.short : ""}</button>{/each}
</div>

<style>
  /* The number stays readable in its cell, however full it is; a dark page fills less. */
  .pc {
    --full: 78%;
  }
  :global(:root:not([data-tone="paper"])) .pc {
    --full: 50%;
  }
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
  .cell:empty {
    height: 40px;
    margin: 2px;
    border-radius: var(--r-sm);
    background: color-mix(in oklch, var(--ink) 4%, transparent);
  }
  .dense .cell:empty {
    margin: 2px 1px;
    border-radius: 3px;
  }
  .cell button {
    --own: var(--ink);
    position: relative;
    display: grid;
    place-items: center;
    min-width: 0;
    margin: 2px;
    padding: 0;
    border-radius: var(--r-sm);
    background: color-mix(in oklab, var(--own) calc(var(--k) * var(--full) + 14%), var(--bg-page));
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
    transition: scale var(--d1) var(--ease);
  }
  :global(:root[data-lv]) .cell button {
    --own: color-mix(in oklch, var(--g2) calc(var(--x) * 100%), var(--g1));
  }
  .cell b {
    font-weight: 600;
  }
  .cell button:hover {
    scale: 1.04;
  }
  .cell button.on {
    box-shadow: inset 0 0 0 2px var(--ink);
  }
  .dense .cell button {
    margin: 2px 1px;
    border-radius: 3px;
  }
  .cell button {
    grid-auto-flow: column;
    justify-content: center;
    gap: 8px;
  }
  em {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-style: normal;
    white-space: nowrap;
  }
  em i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--warn);
    box-shadow: 0 0 0 2px var(--bg-page);
  }
  em small {
    font-size: var(--t-micro);
  }
  .dense em i {
    width: 5px;
    height: 5px;
    box-shadow: 0 0 0 1px var(--bg-page);
  }
  @container sec (max-width: 760px) {
    em small {
      display: none;
    }
    .cell button {
      gap: 4px;
    }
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
    .cell button {
      animation: popin 0.4s calc(0.1s + var(--j) * 35ms) var(--ease) both;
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
