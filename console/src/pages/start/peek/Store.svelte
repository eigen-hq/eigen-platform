<script lang="ts">
  // Machines and storage one click deeper (E-552): how full, what fills it,
  // how long it lasts, and what the checks under the apps found.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { what } from "../../../lib/finding";
  import { lasts, sizeOf } from "../../../lib/room";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Vessel from "../../../ds/viz/Vessel.svelte";
  import { roomOn } from "../../storage/disks";
  import { partsOf } from "../../storage/storage";
  import type { Data } from "../../start";
  import { decimal, machineName } from "../../../lib/text";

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
  const disks = $derived(roomOn(c, [], d.nodes ?? []));
  const fill = $derived(disks?.fill ?? null);
  const parts = $derived(use ? partsOf(use, fill) : []);
  const memory = $derived(Math.round((100 * c.memory.reserved) / (c.memory.size || 1)));
  const problems = $derived(d.findings?.problems ?? []);
  // Only what somebody has to do, or did, stands here (E-1330): what the checks merely keep an eye on is on the machines' page.
  const known = (since: string) => !since.startsWith("0001-");
</script>

{#if fill}
  {@const rest = parts.find((p) => p.rest)}
  <Vessel pct={fill.pct} bad={disks?.short} used={fill.used} height={300} label="{fill.pct} percent used{parts.length ? `: ${parts.map((p) => `${p.name} ${p.text}`).join(', ')}` : ''}" items={parts.filter((p) => !p.rest).map((p) => ({ key: p.key, title: p.key === "left" ? "Removed apps" : p.name, size: p.bytes, text: p.text, spare: p.key === "left" }))} rest={rest && { key: "rest", title: rest.name, text: rest.text }}>
    {#snippet lead(key, size)}<Icon name={key === "rest" ? "server" : key === "db" ? "db" : "files"} size={Math.round(size * 0.7)} />{/snippet}
    <div class="hero"><b>{fill.pct} %</b><span>of {sizeOf(fill.size)} used</span></div>
  </Vessel>
{:else}
  <div class="hero"><b>{memory} %</b><span>of the memory taken</span></div>
{/if}
{#if failed}<Failure error={failed} doing="loading what fills the disks" onretry={load} />{/if}

{#if problems.length || (d.planned ?? []).length}
  <div class="att">
    {#each d.planned ?? [] as p, i (i)}
      <div><span class="ai"><Icon name="wrench" size={14} /></span><span>{p.machine}: planned work<small>{p.line}</small></span></div>
    {/each}
    {#each problems as f (f.id)}
      <div><span class="ai bad"><Icon name="warn" size={14} /></span><span>{what(f, title)}<small>{f.detail ?? ""}{known(f.since) ? ` · found ${ago(f.since)}` : ""}</small></span></div>
    {/each}
  </div>
{/if}

<div class="wf">
  {#if fill}<div class="st" class:bad={disks?.short}><span>{disks?.machine ? machineName(disks.machine.name) : "Lasts"}</span><b>{disks?.short && !Number.isFinite(disks.days) ? `${disks.pct} % used` : Number.isFinite(disks?.days) ? lasts(disks!.days) : Number.isNaN(fill.growth) ? "not measured yet" : "a long time"}</b></div>{/if}
  {#if disks?.shut}<div class="st"><span>New apps</span><b>no room</b></div>{/if}
  <div class="st"><span>Memory</span><b>{memory} % taken</b></div>
  <div class="st"><span>Processors</span><b>{decimal(c.cpu.reserved)} of {decimal(c.cpu.size)} cores</b></div>
</div>
