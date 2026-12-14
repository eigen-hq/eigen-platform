<script lang="ts">
  // Every database and its size (E-560, the design's Datenbanken): the
  // biggest with their growth, the rest together. Each opens on Databases.
  import { api, must } from "../../../lib/api/client";
  import { bytes } from "../../../lib/change";
  import { plural } from "../../../lib/text";
  import Frame from "./Frame.svelte";
  import { Reading, type Props } from "./read.svelte";

  let { onhide }: Props = $props();
  const MOST = 4;

  const r = new Reading(async () => must(await api.GET("/v0/databases")).sort((x, y) => (y.size ?? 0) - (x.size ?? 0)), () => onhide());
</script>

<Frame {r} doing="the databases" gone="The databases are gone.">
  {#snippet children(dbs)}
    {#if !dbs.length}
      <p class="none">No app has a database yet.</p>
    {:else}
      {@const top = Math.max(1, ...dbs.map((x) => x.size ?? 0))}
      {@const rest = dbs.slice(MOST)}
      <div class="dbl">
        {#each dbs.slice(0, MOST) as x, i (i)}
          <a href="/databases" class="dbr">
            <span class="nm">{x.title}<small>{x.engine}</small></span>
            <span class="bar" aria-hidden="true"><i style:width="{Math.round(((x.size ?? 0) / top) * 100)}%"></i></span>
            <span class="sz">{x.size == null ? "not measured" : bytes(x.size)}{#if x.growth}<small>{x.growth > 0 ? "+" : "−"}{bytes(Math.abs(x.growth))} in 30 days</small>{/if}</span>
          </a>
        {/each}
      </div>
      {#if rest.length}<p class="none">{plural(rest.length, "more", "more")}, together {bytes(rest.reduce((s, x) => s + (x.size ?? 0), 0))}</p>{/if}
    {/if}
  {/snippet}
</Frame>

<style>
  .none {
    margin: 0;
    padding: 4px 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .dbl {
    display: grid;
    gap: 2px;
  }
  .dbr {
    display: grid;
    grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr) auto;
    gap: 12px;
    align-items: center;
    padding: 6px 0;
    color: inherit;
    text-decoration: none;
    font-size: var(--t-cap);
  }
  .dbr + .dbr {
    border-top: 1px solid var(--hl);
  }
  .nm {
    font-weight: 600;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  small {
    display: block;
    font-weight: 400;
    color: var(--mute);
  }
  .bar {
    height: 6px;
    border-radius: var(--r-pill);
    background: var(--raised);
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--accent);
  }
  .sz {
    text-align: right;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
</style>
