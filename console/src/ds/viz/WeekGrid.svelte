<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  export type Cell = { n: number; /** So many of them did not work. */ bad: number };
  export type GridRow = { key: string; icon: IconName; name: string; cells: Cell[] };
  export type GridCol = { key: string; label: string; title: string; today?: boolean; /** Not yet: what is planned. */ plan?: boolean };
</script>

<script lang="ts">
  // A week as a table one can press (E-1690): a row for each area, a column
  // for each day, and in the cell how many it were, the fuller the more. What
  // did not work stands beside the number. A cell, a day or an area narrows
  // the list under it, so the picture is the filter too.
  import Icon from "@cell/ui/Icon.svelte";
  import { plural } from "../../lib/text";

  let {
    rows,
    cols,
    row = "",
    col = "",
    onpick,
    label,
    unit = "change",
  }: { rows: GridRow[]; cols: GridCol[]; /** The picked area. */ row?: string; /** The picked day. */ col?: string; onpick: (row: string, col: string) => void; label: string; unit?: "change" | "task" } = $props();

  const most = $derived(Math.max(1, ...rows.flatMap((r) => r.cells.map((c) => c.n))));
  const said = (n: number) => (unit === "task" ? plural(n, "task") : plural(n, "change"));
  const what = (r: GridRow, c: GridCol, x: Cell) => `${r.name}, ${c.title}: ${c.plan ? `${x.n} planned` : said(x.n)}${x.bad ? `, ${x.bad} did not work` : ""}`;
  const sum = (r: GridRow) => r.cells.reduce((n, c, i) => n + (cols[i]!.plan ? 0 : c.n), 0);
  const lone = $derived(rows.length === 1);
</script>

<div class="g" class:lone role="group" aria-label={label} style:--n={cols.length}>
  {#if !lone}<span></span>{/if}
  {#each cols as c, i (c.key)}
    <button type="button" class="d" class:on={col === c.key} class:now={c.today} class:plan={c.plan} aria-pressed={col === c.key} aria-label="Only {c.title}" style:grid-column={i + (lone ? 1 : 2)} onclick={() => onpick(row, col === c.key ? "" : c.key)}>{c.label}</button>
  {/each}
  {#each rows as r (r.key)}
    {#if !lone}<button type="button" class="a" class:on={row === r.key} aria-pressed={row === r.key} onclick={() => onpick(row === r.key ? "" : r.key, col)}><Icon name={r.icon} size={16} /><b>{r.name}</b><small>{sum(r)}</small></button>{/if}
    {#each r.cells as x, i (i)}
      {@const c = cols[i]!}
      {@const off = (row && row !== r.key) || (col && col !== c.key)}
      {#if x.n}
        <button type="button" class="c" class:off class:plan={c.plan} class:dark={!c.plan && x.n / most > 0.5} style:--k={Math.sqrt(x.n / most)} style:--x={i / Math.max(1, cols.length - 1)} title={what(r, c, x)} aria-label={what(r, c, x)} aria-pressed={col === c.key && (lone || row === r.key)} onclick={() => (col === c.key && (lone || row === r.key) ? onpick("", "") : onpick(lone ? "" : r.key, c.key))}><b>{x.n}</b>{#if x.bad}<em><i aria-hidden="true"></i>{x.bad} failed</em>{/if}</button>
      {:else}<span class="c no" class:off></span>{/if}
    {/each}
  {/each}
</div>

<style>
  .g {
    display: grid;
    grid-template-columns: max-content repeat(var(--n), minmax(0, 1fr));
    gap: 4px;
    margin-top: var(--s4);
    font-variant-numeric: tabular-nums;
  }
  .lone {
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
  }
  button {
    border: 0;
    cursor: pointer;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease), opacity var(--d2) var(--ease), scale var(--d2) var(--ease);
  }
  .d {
    min-height: 28px;
    padding: 0 4px;
    border-radius: var(--r-pill);
    background: none;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .now {
    color: var(--ink);
    font-weight: 600;
  }
  .a {
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr) auto;
    align-items: center;
    gap: 10px;
    min-width: 132px;
    padding: 0 12px;
    margin-right: var(--s2);
    border-radius: var(--r-md);
    background: none;
    text-align: left;
  }
  .a > :global(svg) {
    color: var(--mute);
  }
  .a b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .a small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  :is(.a, .d):hover {
    background: var(--tint-ink);
  }
  :is(.a, .d).on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .a.on :is(small, :global(svg)) {
    color: inherit;
  }
  .c {
    --own: var(--ink);
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 0 8px;
    min-height: 40px;
    padding: 4px;
    border-radius: var(--r-sm);
    background: color-mix(in oklab, var(--own) calc(var(--k) * 78% + 14%), var(--bg-page));
    color: var(--ink);
    animation: popin 0.35s calc(var(--x) * 0.3s) var(--ease) both;
  }
  :global(:root[data-lv]) .c {
    --own: color-mix(in oklch, var(--g2) calc(var(--x) * 100%), var(--g1));
  }
  .c b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .c.dark {
    color: var(--bg-page);
  }
  button.c:hover {
    scale: 1.03;
  }
  .no {
    background: color-mix(in oklch, var(--ink) 4%, transparent);
  }
  .c.plan {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
    color: var(--t2);
  }
  .off {
    opacity: 0.3;
  }
  em {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-style: normal;
    font-size: var(--t-micro);
    white-space: nowrap;
  }
  em i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--warn);
    box-shadow: 0 0 0 2px var(--bg-page);
  }
  @container sec (max-width: 760px) {
    em {
      font-size: 0;
      gap: 0;
    }
  }
  @container sec (max-width: 520px) {
    .a {
      min-width: 0;
      padding: 0 6px;
      grid-template-columns: 16px;
    }
    .a :is(b, small) {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }
  }
</style>
