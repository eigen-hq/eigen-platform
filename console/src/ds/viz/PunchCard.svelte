<script lang="ts" module>
  import type { IconName } from "../icons";
  /** A row: a person with a face, an agent, or the platform, with how much they did in each column. */
  export type Puncher = { key: string; name: string; kind: "person" | "agent" | "other"; icon?: IconName; n: number[]; bad: boolean[] };
</script>

<script lang="ts">
  // Who did something when (E-577): a row per person or agent, a column per
  // day, a dot as big as what they did. An amber ring: some of it did not go
  // through. A face or a dot narrows the page to it.
  import Icon from "../Icon.svelte";
  import Mascot from "../Mascot.svelte";

  let { rows, cols, who = "", col = -1, label, onpick }: { rows: Puncher[]; cols: { short: string; long: string }[]; who?: string; col?: number; label: string; onpick: (who: string, col: number) => void } = $props();

  const most = $derived(Math.max(1, ...rows.flatMap((r) => r.n)));
  const size = (n: number) => 12 + Math.sqrt(n / most) * 26;
  const initials = (n: string) => n.split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?";
  // Many columns name only every few.
  const every = $derived(cols.length > 14 ? 5 : 1);
</script>

<div class="pc" role="group" aria-label={label} style:--n={cols.length} class:dense={cols.length > 14}>
  {#each rows as r, i (r.key)}
    <button type="button" class="who" class:on={who === r.key} class:dim={!!who && who !== r.key} aria-pressed={who === r.key} onclick={() => onpick(who === r.key ? "" : r.key, col)}>
      {#if r.kind === "agent"}<Mascot mood="neutral" size={28} />{:else if r.icon}<span class="f"><Icon name={r.icon} size={15} /></span>{:else}<span class="f">{initials(r.name)}</span>{/if}
      <span class="nm">{r.name}</span>
    </button>
    {#each r.n as n, c (c)}
      <span class="cell" class:dim={(!!who && who !== r.key) || (col >= 0 && col !== c)}>
        {#if n}<button type="button" class:bad={r.bad[c]} class:on={who === r.key && col === c} style:--s="{size(n)}px" style:--j={i + c} aria-label="{r.name}, {cols[c]!.long}: {n} {n === 1 ? 'action' : 'actions'}{r.bad[c] ? ', some did not go through' : ''}" title="{cols[c]!.long}: {n}" onclick={() => (who === r.key && col === c ? onpick("", -1) : onpick(r.key, c))}></button>{/if}
      </span>
    {/each}
  {/each}
  <span></span>
  {#each cols as c, i (i)}<button type="button" class="d" class:on={col === i} aria-pressed={col === i} aria-label={c.long} onclick={() => onpick(who, col === i ? -1 : i)}>{(cols.length - 1 - i) % every === 0 ? c.short : ""}</button>{/each}
</div>

<style>
  .pc {
    display: grid;
    grid-template-columns: minmax(90px, 170px) repeat(var(--n), minmax(0, 1fr));
    align-items: center;
    gap: 2px;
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
    place-items: center;
    height: 44px;
    border-radius: var(--r-sm);
    background: linear-gradient(var(--hl), var(--hl)) center / 100% 1px no-repeat;
    transition: opacity var(--d2) var(--ease);
  }
  .cell button {
    width: min(var(--s), 94%);
    aspect-ratio: 1;
    padding: 0;
    border-radius: 50%;
    background: var(--viz);
    box-shadow: 0 0 0 3px var(--surface);
    transition: scale var(--d1) var(--ease);
  }
  .cell button:hover,
  .cell button.on {
    scale: 1.14;
  }
  .cell .bad {
    box-shadow:
      0 0 0 3px var(--surface),
      0 0 0 5px var(--warn);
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
      animation: pop 0.4s calc(0.1s + var(--j) * 35ms) var(--ease) both;
    }
  }
  @container sec (max-width: 560px) {
    .pc {
      grid-template-columns: 36px repeat(var(--n), minmax(0, 1fr));
      gap: 1px;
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
