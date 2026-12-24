<script lang="ts">
  // Security one click deeper (E-552): the shells of light of the tile, each
  // layer in a line, then the next update.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Arcs from "../../../ds/viz/Arcs.svelte";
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
  <Arcs {layers} />
  <div class="hero"><b>{t.hero}</b><span>{t.caption}</span></div>
</div>
<div class="slist">
  {#each layers as l (l.label)}
    <div class:warn={!l.done && !l.coming} title={l.note}><span class="li"><Icon name={l.icon} size={13} /></span><span>{l.label}</span><b>{l.value}</b></div>
  {/each}
</div>
{#if failed}<Failure error={failed} doing="reading the next updates" onretry={load} />{/if}
<div class="wf">
  {#if next}
    <div class="st"><span>Next update</span><b>{next.title} {next.to}</b></div>
    <div class="st"><span>When</span><b>{when(next.runsAt)}</b></div>
  {:else if updates}
    <div class="st"><span>Updates</span><b>{updates.some((u) => u.state === "noBackup") ? "wait for a place for copies" : "nothing waiting"}</b></div>
  {/if}
</div>

<style>
  .shield {
    display: flex;
    gap: var(--s4);
    align-items: center;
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
    background: color-mix(in oklab, var(--ok) 12%, var(--surface));
    color: var(--ok);
  }
  .warn .li {
    background: color-mix(in oklab, var(--warn) 14%, var(--surface));
    color: var(--warn-ink);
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
    color: var(--warn-ink);
  }
</style>
