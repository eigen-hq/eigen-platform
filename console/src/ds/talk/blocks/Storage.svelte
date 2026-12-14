<script lang="ts">
  // How full the cell's disks are (E-560, the design's Speicher): the share
  // used and how long the rest lasts at the growth of the last days. What
  // takes the room by kind follows once the API tells it.
  import { api, must } from "../../../lib/api/client";
  import Frame from "./Frame.svelte";
  import { Reading, type Props } from "./read.svelte";

  let { onhide }: Props = $props();

  const r = new Reading(async () => {
    const c = must(await api.GET("/v0/capacity"));
    if (c.disk) return c.disk;
    // Without Longhorn: the machines' own disks together.
    const nodes = must(await api.GET("/v0/nodes"));
    return { size: nodes.reduce((s, n) => s + n.disk, 0), used: nodes.reduce((s, n) => s + (n.diskUsed ?? 0), 0), growth: nodes.reduce((s, n) => s + (n.diskGrowth ?? 0), 0) };
  }, () => onhide());

  const size = (b: number) => (b >= 1e12 ? `${+(b / 1e12).toFixed(1)} TB` : `${Math.round(b / 1e9)} GB`);
  function lasts(free: number, growth: number): string {
    if (growth <= 0) return "not growing";
    const days = free / growth;
    if (days < 14) return `full in about ${Math.max(1, Math.round(days))} days`;
    if (days < 60) return `lasts about ${Math.round(days / 7)} weeks`;
    if (days < 730) return `lasts about ${Math.round(days / 30)} months`;
    return "lasts for years";
  }
</script>

<Frame {r} doing="how full the disks are" gone="The cell has no disks to measure.">
  {#snippet children(d)}
    {@const pct = d.size ? Math.round((d.used / d.size) * 100) : 0}
    {@const free = Math.max(0, d.size - d.used)}
    {@const soon = d.growth > 0 && free / d.growth < 14}
    <div class="pline0">
      <span class="cap2">{pct} % of {size(d.size)} used</span>
      <span class="cap2" class:badc={soon}>{lasts(free, d.growth)}</span>
    </div>
    <div class="sbar" role="img" aria-label="{pct} percent used"><i class:bad={soon} style:width="{pct}%"></i></div>
  {/snippet}
</Frame>

<style>
  .sbar {
    height: 8px;
    margin: 0 0 4px;
    border-radius: var(--r-pill);
    background: var(--raised);
    overflow: hidden;
  }
  .sbar i {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--accent);
  }
  .sbar i.bad {
    background: var(--bad);
  }
</style>
