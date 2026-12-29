<script lang="ts">
  // The last week of backups, a mark under each weekday, today on the right.
  import type { NightState } from "../../lib/nights";
  import DayMark from "./DayMark.svelte";
  let { nights }: { nights: { state: NightState; label: string; day: string }[] } = $props();
  const week = $derived(nights.slice(-7));
  const count = (s: NightState) => week.filter((n) => n.state === s).length;
  const said = $derived(`The last ${week.length} nights: ${count("ok") + count("late")} backed up${count("part") ? `, ${count("part")} without an app` : ""}${count("miss") ? `, ${count("miss")} without a backup` : ""}`);
  const wd = (day: string) => new Date(day).toLocaleDateString("en", { weekday: "short" }).slice(0, 2);
</script>

<div class="vn" role="img" aria-label={said}>
  {#each week as n, i (n.day)}<span class:now={i === week.length - 1}><DayMark state={n.state} p={i / Math.max(1, week.length - 1)} title={n.label} />{wd(n.day)}</span>{/each}
</div>

<style>
  .vn {
    display: flex;
    justify-content: space-between;
    width: 100%;
    max-width: 320px;
  }
  span {
    display: grid;
    justify-items: center;
    gap: 5px;
    font-size: var(--t-micro);
    line-height: 1;
    color: var(--mute);
  }
  .now {
    color: var(--ink);
    font-weight: 600;
  }
  @container sheet (max-width: 611px) {
    .vn {
      width: 124px;
    }
    span {
      font-size: 0;
      gap: 0;
    }
    span :global(i) {
      width: 14px;
    }
  }
</style>
