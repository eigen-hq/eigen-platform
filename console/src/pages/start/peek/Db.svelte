<script lang="ts">
  // Databases one click deeper (E-552): how much, the largest ones and how
  // fast each grows, and how far back each comes.
  import type { components } from "../../../lib/api/schema";
  import type { Mark } from "../../../lib/logos";
  import { sizeOf } from "../../../lib/room";
  import { plural } from "../../../lib/text";
  import type { Data } from "../../start";

  type App = components["schemas"]["App"];
  type Db = components["schemas"]["Database"];
  let { d, markOf }: { d: Data; markOf: (a: App) => Mark | undefined } = $props();

  const WEEK = 7 * 864e5;
  const dbs = $derived([...(d.databases ?? [])].sort((x, y) => (y.size ?? 0) - (x.size ?? 0)));
  const total = $derived(dbs.reduce((q, x) => q + (x.size ?? 0), 0));
  const top = $derived(dbs.slice(0, 4));
  const rest = $derived(dbs.slice(4));
  const max = $derived(Math.max(1, top[0]?.size ?? 1));
  // Growth per week, from what the platform measured since growthSince.
  const weekly = (x: Db) => (x.growth !== null && x.growthSince ? (x.growth * WEEK) / Math.max(WEEK, Date.now() - Date.parse(x.growthSince)) : null);
  const grows = $derived(dbs.reduce((q, x) => q + (weekly(x) ?? 0), 0));
  const timed = $derived(dbs.filter((x) => x.restore.length).length);
  const color = (x: Db) => {
    const a = d.apps.find((p) => p.name === x.app);
    const m = a && markOf(a);
    return m && "hex" in m ? `#${m.hex}` : "var(--app-mono)";
  };
  const growth = (x: Db) => {
    const w = weekly(x);
    return w === null ? "" : Math.abs(w) < 1e6 ? "steady" : `${w > 0 ? "+" : "−"}${sizeOf(Math.abs(w))} a week`;
  };
</script>

<div class="dbw">
  <div class="kl">
    <div class="hero"><b>{sizeOf(total)}</b><span>in {plural(dbs.length, "database")}, one per app</span></div>
    <div class="wf col">
      <div class="st"><span>Back to the minute</span><b>{timed === dbs.length ? "every one" : `${timed} of ${dbs.length}`}</b></div>
      <div class="st"><span>Growth</span><b>{Math.abs(grows) < 1e6 ? "steady" : `${grows > 0 ? "+" : "−"}${sizeOf(Math.abs(grows))} a week`}</b></div>
    </div>
  </div>
  <div class="dbl">
    {#each top as x (x.app)}
      <a href="/databases" class="r">
        <span class="cyl" style:--c={color(x)}></span>
        <span class="nm">{x.title || x.app}</span>
        <span class="sz">{x.size === null ? "unknown" : sizeOf(x.size)}<small>{growth(x)}</small></span>
        <span class="bar"><i style:width="{Math.round(((x.size ?? 0) / max) * 100)}%" style:background={color(x)}></i></span>
      </a>
    {/each}
    {#if rest.length}
      <div class="more">
        <span class="cyls">{#each rest.slice(0, 5) as x (x.app)}<span class="cyl" style:--c={color(x)}></span>{/each}</span>
        {plural(rest.length, "more", "more")}, together {sizeOf(rest.reduce((q, x) => q + (x.size ?? 0), 0))}
      </div>
    {/if}
  </div>
</div>

<style>
  .dbw {
    display: grid;
    grid-template-columns: 170px minmax(0, 1fr);
    gap: var(--s4);
    align-items: start;
  }
  .kl {
    display: grid;
    gap: var(--s3);
  }
  .wf.col {
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
  }
  .dbl {
    display: grid;
    gap: 8px;
  }
  .r {
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr) auto;
    gap: 2px 8px;
    align-items: center;
    font-size: var(--t-cap);
    color: inherit;
    text-decoration: none;
  }
  .r:hover .nm {
    color: var(--link);
  }
  .nm {
    font-weight: 500;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sz {
    text-align: right;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .sz small {
    color: var(--mute);
    font-size: var(--t-micro);
    margin-left: 6px;
  }
  .bar {
    grid-column: 2 / -1;
    height: 6px;
    border-radius: var(--r-xs);
    background: var(--bg-page);
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    border-radius: var(--r-xs);
    opacity: 0.85;
  }
  .cyl {
    grid-row: span 2;
    width: 16px;
    height: 20px;
    border-radius: 8px / 4px;
    background: var(--c);
    position: relative;
    opacity: 0.85;
  }
  .cyl::before {
    content: "";
    position: absolute;
    inset: 0 0 auto;
    height: 7px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--c) 70%, #fff);
  }
  .more {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--mute);
    font-size: var(--t-micro);
  }
  .cyls {
    display: flex;
    gap: 2px;
  }
  .more .cyl {
    width: 10px;
    height: 13px;
  }
  .more .cyl::before {
    height: 5px;
  }
  @media (max-width: 720px) {
    .dbw {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
