<script lang="ts">
  // Backups one click deeper (E-552): the last nights as a calendar, then
  // where the copies are and when a restore was last tried.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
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

  const nights = $derived(nightsOf(d.backups ?? []));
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
    {#each nights as n (n.at)}
      {@const now = new Date(n.at).toDateString() === today}
      <span class="dc {now && n.state === 'miss' ? 'soon' : n.state}" class:today={now && n.state === "ok"} title={now && n.state === "miss" ? "Today: the backup runs tonight" : n.label} aria-hidden="true">{new Date(n.at).getDate()}{#if n.state === "late"}<i></i>{/if}</span>
    {/each}
  </div>
  <div class="calk">
    <span><i></i>backed up</span>
    {#if nights.some((n) => n.state === "late")}<span><i class="k2"></i>caught up</span>{/if}
    {#if nights.some((n) => n.state === "miss" && new Date(n.at).toDateString() !== today)}<span><i class="k3"></i>missed</span>{/if}
  </div>
{/if}
{#if failed}<Failure error={failed} doing="reading where the copies are" onretry={load} />{/if}
<div class="wf">
  {#if target}<div class="st" class:warn={!places}><span>Copies</span><b>{places ? `${places} ${places === 1 ? "place" : "places"}` : "nowhere yet"}</b></div>{/if}
  <div class="st" class:bad={tested && !tested.passed}><span>Restore test</span><b>{tested ? (tested.passed ? ago(tested.at) : `failed ${ago(tested.at)}`) : "not yet"}</b></div>
  <div class="st"><span>Backed up</span><b>{kept.filter((a) => a.lastBackup).length} of {kept.length} apps</b></div>
</div>

<style>
  .cal {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 4px;
  }
  .wd {
    font-size: var(--t-micro);
    color: var(--mute);
    text-align: center;
    font-weight: 600;
  }
  .dc {
    aspect-ratio: 1;
    border-radius: var(--r-sm);
    display: grid;
    place-items: center;
    font-size: var(--t-micro);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    position: relative;
    background: var(--bg-page);
  }
  .dc.today {
    background: var(--ink);
    color: var(--bg-page);
  }
  .dc.late,
  .dc.miss {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .dc.miss {
    color: var(--bad);
  }
  .dc.soon {
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
  .dc i {
    position: absolute;
    right: -3px;
    bottom: -3px;
    width: 9px;
    height: 9px;
    border-radius: 50%;
    background: var(--ink);
    box-shadow: 0 0 0 2px var(--surface);
  }
  .calk {
    display: flex;
    gap: 12px;
    font-size: var(--t-micro);
    color: var(--mute);
    margin-top: -4px;
  }
  .calk span {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .calk i {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--line);
  }
  .calk i.k2,
  .calk i.k3 {
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
</style>
