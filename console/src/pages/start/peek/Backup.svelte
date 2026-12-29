<script lang="ts">
  // Backups one click deeper (E-552, E-587): the last nights as a small
  // lunar calendar, then where the copies are and when a restore was last
  // tried.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import DayMark from "../../../ds/viz/DayMark.svelte";
  import { backedUp, nightsOf } from "../../backups/backups";
  import type { Data, TileModel } from "../../start";

  let { d, t }: { d: Data; t: TileModel } = $props();

  let target = $state<components["schemas"]["BackupTarget"] | null>(null);
  let failed = $state<unknown>(null);
  async function load() {
    try {
      target = must(await api.GET("/v0/backup-target"));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => void load());

  const nights = $derived(nightsOf(d.backups ?? [], undefined, undefined, d.apps));
  const week = $derived(nights.slice(0, 7).map((n) => new Date(n.at).toLocaleDateString("en", { weekday: "narrow" })));
  const today = new Date().toDateString();
  const tested = $derived(
    d.apps
      .flatMap((a) => (a.restoreTest ? [a.restoreTest] : []))
      .sort((x, y) => y.at.localeCompare(x.at))[0],
  );
  const kept = $derived(d.apps.filter(backedUp));
  const places = $derived(target ? (target.configured ? 1 : 0) + (target.places?.length ?? 0) : 0);
</script>

<div class="hero"><b>{t.hero}{t.unit ? ` ${t.unit}` : ""}</b><span>{t.caption}</span></div>
{#if nights.length}
  <div class="cal" role="img" aria-label="The last {nights.length} nights: {nights.map((n) => n.label).join('; ')}">
    {#each week as w, i (i)}<span class="wd" aria-hidden="true">{w}</span>{/each}
    {#each nights as n, i (n.at)}
      {@const now = new Date(n.at).toDateString() === today}
      {@const soon = now && n.state === "miss"}
      <span class="dc" class:now aria-hidden="true"><DayMark state={soon ? "none" : n.state} p={i / Math.max(1, nights.length - 1)} size={26} title={soon ? "Today: the backup runs tonight" : n.label} />{new Date(n.at).getDate()}</span>
    {/each}
  </div>
{/if}
{#if failed}<Failure error={failed} doing="loading where the copies are" onretry={load} />{/if}
<div class="wf">
  {#if target}<div class="st" class:warn={!places}><span>Copies</span><b>{places ? `${places} ${places === 1 ? "place" : "places"}` : "nowhere yet"}</b></div>{/if}
  <div class="st" class:bad={tested && !tested.passed}><span>Restore test</span><b>{tested ? (tested.passed ? ago(tested.at) : `failed ${ago(tested.at)}`) : "not yet"}</b></div>
  <div class="st"><span>Backed up</span><b>{kept.filter((a) => a.lastBackup).length} of {kept.length} apps</b></div>
</div>

<style>
  .cal {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 12px 4px;
  }
  .wd,
  .dc {
    display: grid;
    justify-items: center;
    gap: 6px;
    font-size: var(--t-micro);
    font-variant-numeric: tabular-nums;
    color: var(--mute);
  }
  .now {
    color: var(--ink);
    font-weight: 600;
  }
</style>
