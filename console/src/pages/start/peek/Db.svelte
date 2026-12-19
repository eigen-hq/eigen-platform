<script lang="ts">
  // Databases one click deeper (E-552): how much, the largest ones and how
  // fast each grows, and how far back each comes.
  import type { components } from "../../../lib/api/schema";
  import type { Mark } from "../../../lib/logos";
  import { sizeOf } from "../../../lib/room";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Discs from "../../../ds/viz/Discs.svelte";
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
  const logo = (x: Db) => {
    const a = d.apps.find((p) => p.name === x.app);
    return a && markOf(a);
  };
  const stack = (size: number) => Math.max(1, Math.round((size / max) * 6));
  const together = $derived(rest.reduce((q, x) => q + (x.size ?? 0), 0));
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
    {#each top as x, i (x.app)}
      <a href="/databases" class="r">
        <span class="ds"><Discs n={stack(x.size ?? 0)} hollow={x.size === null} p={i / 4} /></span>
        <AppIcon title={x.title || x.app} mark={logo(x)} size={20} />
        <span class="nm">{x.title || x.app}</span>
        <span class="sz">{x.size === null ? "unknown" : sizeOf(x.size)}{#if growth(x)}<small>{growth(x)}</small>{/if}</span>
      </a>
    {/each}
    {#if rest.length}
      <div class="r more">
        <span class="ds"><Discs n={stack(together)} p={1} /></span>
        <span class="nm">{plural(rest.length, "more", "more")}, together {sizeOf(together)}</span>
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
    grid-template-columns: 24px 20px minmax(0, 1fr) auto;
    gap: 10px;
    align-items: end;
    line-height: 20px;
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
  .more {
    color: var(--mute);
  }
  .more .nm {
    grid-column: 2 / -1;
    font-weight: 400;
  }
  @media (max-width: 720px) {
    .dbw {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
