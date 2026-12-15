<script lang="ts">
  // Machines and storage one click deeper (E-552): how full, what fills it,
  // how long it lasts, and what the checks under the apps found.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { what } from "../../../lib/finding";
  import { lasts, sizeOf } from "../../../lib/room";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import DiskParts from "../../../ds/viz/DiskParts.svelte";
  import { fillOf, partsOf, tight } from "../../storage/storage";
  import type { Data } from "../../start";

  let { d, title }: { d: Data; title: (app: string) => string } = $props();

  let use = $state<components["schemas"]["Storage"] | null>(null);
  let failed = $state<unknown>(null);
  async function load() {
    try {
      use = must(await api.GET("/v0/storage"));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => void load());

  const c = $derived(d.capacity!);
  const fill = $derived(fillOf(c, []));
  const parts = $derived(use ? partsOf(use, fill) : []);
  const memory = $derived(Math.round((100 * c.memory.reserved) / (c.memory.size || 1)));
  const problems = $derived(d.findings?.problems ?? []);
  const warnings = $derived(d.findings?.warnings ?? []);
  const known = (since: string) => !since.startsWith("0001-");
</script>

{#if fill}
  <div class="hero"><b>{fill.pct} %</b><span>of {sizeOf(fill.size)} used</span></div>
  {#if parts.length}
    <DiskParts {parts} size={fill.size} label="{fill.pct} percent used: {parts.map((p) => `${p.name} ${p.text}`).join(', ')}" />
  {:else}
    <div class="bar" class:bad={tight(fill)} role="img" aria-label="{fill.pct} percent used"><i style:width="{fill.pct}%"></i></div>
  {/if}
{:else}
  <div class="hero"><b>{memory} %</b><span>of the memory taken</span></div>
{/if}
{#if failed}<Failure error={failed} doing="reading what fills the disks" onretry={load} />{/if}

{#if problems.length || warnings.length || (d.planned ?? []).length || c.reasons.length}
  <div class="att">
    {#each d.planned ?? [] as p, i (i)}
      <div><span class="ai"><Icon name="wrench" size={14} /></span><span>{p.machine}: planned work<small>{p.line}</small></span></div>
    {/each}
    {#each problems as f (f.id)}
      <div><span class="ai bad"><Icon name="warn" size={14} /></span><span>{what(f, title)}<small>{f.detail ?? ""}{known(f.since) ? ` · found ${ago(f.since)}` : ""}</small></span></div>
    {/each}
    {#each warnings as f (f.id)}
      <div><span class="ai"><Icon name="info" size={14} /></span><span>{what(f, title)}<small>{f.detail ?? ""}{known(f.since) ? ` · found ${ago(f.since)}` : ""}</small></span></div>
    {/each}
    {#each c.reasons as r, i (i)}
      <div><span class="ai bad"><Icon name="warn" size={14} /></span><span>Why it is tight<small>{r}</small></span></div>
    {/each}
  </div>
{/if}

<div class="wf">
  {#if fill}<div class="st" class:bad={tight(fill)}><span>Lasts</span><b>{Number.isFinite(fill.days) ? lasts(fill.days) : "a long time"}</b></div>{/if}
  <div class="st" class:bad={!c.enough}><span>Memory</span><b>{memory} % taken</b></div>
  <div class="st"><span>Processors</span><b>{+c.cpu.reserved.toFixed(1)} of {c.cpu.size} cores</b></div>
</div>

<style>
  .bar {
    height: 14px;
    border-radius: var(--r-xs);
    background: var(--raised);
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    background: var(--ink);
  }
  .bar.bad i {
    background: var(--bad);
  }
</style>
