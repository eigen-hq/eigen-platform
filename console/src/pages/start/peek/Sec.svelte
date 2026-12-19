<script lang="ts">
  // Security one click deeper (E-552): the layers of protection as a ring
  // around a shield, each layer in a line, then the next update.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import type { Layer } from "../../../lib/layers";
  import type { TileModel } from "../../start";

  let { t, layers }: { t: TileModel; layers: Layer[] } = $props();

  let updates = $state<components["schemas"]["PendingUpdate"][] | null>(null);
  let failed = $state<unknown>(null);
  async function load() {
    try {
      updates = must(await api.GET("/v0/updates"));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => void load());

  const R = 42, C = 2 * Math.PI * R;
  const seg = $derived(C / Math.max(1, layers.length));
  const done = $derived(layers.filter((l) => l.done).length);
  const next = $derived(
    (updates ?? []).flatMap((u) => (u.runsAt ? [{ ...u, runsAt: u.runsAt }] : [])).sort((x, y) => x.runsAt.localeCompare(y.runsAt))[0],
  );
  const when = (iso: string) => {
    const at = new Date(iso), now = new Date();
    const days = Math.round((new Date(at.toDateString()).getTime() - new Date(now.toDateString()).getTime()) / 864e5);
    const night = at.getHours() < 6 || at.getHours() >= 20;
    if (days <= 0) return night ? "tonight" : "today";
    if (days === 1) return at.getHours() < 6 ? "tonight" : "tomorrow";
    return at.toLocaleDateString("en", { weekday: "long" });
  };
</script>

<div class="shield">
  <svg viewBox="0 0 100 100" class="sring" role="img" aria-label="{done} of {layers.length} layers complete">
    {#each layers as l, i (l.label)}
      <circle cx="50" cy="50" r={R} class:warn={!l.done} stroke-dasharray="{(seg - 10).toFixed(1)} {C.toFixed(1)}" stroke-dashoffset={(-i * seg).toFixed(1)} transform="rotate(-84 50 50)" />
    {/each}
    <path class="sh" class:warn={done < layers.length} d="M50 27 L67 33 Q68 56 50 74 Q32 56 33 33 Z" />
    {#if done === layers.length}<path class="ck" d="M42.5 50.5 l5.5 5.5 l10 -11" />{:else}<path class="ck warn" d="M50 41 v12 M50 60 v0.5" />{/if}
  </svg>
  <div class="hero"><b>{t.hero}</b><span>{t.caption}</span></div>
</div>
<div class="slist">
  {#each layers as l (l.label)}
    <div class:warn={!l.done} title={l.note}><span class="li"><Icon name={l.icon} size={13} /></span><span>{l.label}</span><b>{l.value}</b></div>
  {/each}
</div>
{#if failed}<Failure error={failed} doing="reading the next updates" onretry={load} />{/if}
<div class="wf">
  {#if next}
    <div class="st"><span>Next update</span><b>{next.title} {next.to}</b></div>
    <div class="st"><span>When</span><b>{when(next.runsAt)}</b></div>
  {:else if updates}
    <div class="st"><span>Updates</span><b>nothing waiting</b></div>
  {/if}
</div>

<style>
  .shield {
    display: flex;
    gap: var(--s3);
    align-items: center;
  }
  .sring {
    width: 72px;
    height: 72px;
    flex: none;
  }
  .sring circle {
    fill: none;
    stroke: var(--ok);
    stroke-width: 8;
    stroke-linecap: round;
  }
  .sring circle.warn {
    stroke: var(--warn);
  }
  .sh {
    fill: color-mix(in oklch, var(--ok) 16%, var(--surface));
    stroke: var(--ok);
    stroke-width: 2.5;
    stroke-linejoin: round;
  }
  .sh.warn {
    fill: color-mix(in oklch, var(--warn) 16%, var(--surface));
    stroke: var(--warn);
  }
  .ck {
    fill: none;
    stroke: var(--ok);
    stroke-width: 3.5;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .ck.warn {
    stroke: var(--warn);
  }
  .shield .hero :global(b) {
    font-size: var(--t-title);
  }
  .slist {
    display: grid;
    gap: 2px;
  }
  .slist > div {
    display: grid;
    grid-template-columns: 22px auto minmax(0, 1fr);
    gap: 8px;
    align-items: center;
    padding: 4px 0;
    font-size: var(--t-cap);
  }
  .li {
    width: 22px;
    height: 22px;
    border-radius: var(--r-sm);
    display: grid;
    place-items: center;
    background: color-mix(in oklch, var(--ok) 12%, var(--surface));
    color: var(--ok);
  }
  .warn .li {
    background: color-mix(in oklch, var(--warn) 14%, var(--surface));
    color: var(--warn);
  }
  .slist b {
    font-weight: 400;
    color: var(--mute);
    text-align: right;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .slist .warn b {
    font-weight: 600;
    color: var(--warn);
  }
</style>
