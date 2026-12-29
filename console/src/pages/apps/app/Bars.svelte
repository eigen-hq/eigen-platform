<script lang="ts">
  // How busy each of seven days was, as hills (E-587), today on the right.
  // A day on which nobody was answered for a while says under its name how
  // long: it is over, so it stands there quietly and not as an alarm.
  import { took } from "../../../lib/apps";
  import Piles from "../../../ds/viz/Piles.svelte";

  let { days, label, small = false, down = [] }: { days: number[]; label: string; /** On a card: lower, without the line that says a day's number. */ small?: boolean; /** Seconds without answers, per day. */ down?: number[] } = $props();
  const now = new Date();
  const name = (i: number, weekday: "short" | "long" = "short") => (i === days.length - 1 ? "Today" : new Date(now.getFullYear(), now.getMonth(), now.getDate() - (days.length - 1 - i)).toLocaleDateString("en", { weekday }));
  const off = (i: number) => (down[i] ? `, ${took(down[i])} without answers` : "");
  const hills = $derived(days.map((n, i) => ({ when: name(i), note: `${n.toLocaleString("en")}${off(i)}`, up: n })));
  const brief = (s: number) => (s < 5400 ? `${Math.max(1, Math.round(s / 60))} min` : `${Math.round(s / 3600)} h`);
</script>

<div class="busy">
  <Piles days={hills} {small} height={96} label="{label}: {hills.map((d) => `${d.when} ${d.note}`).join(', ')}" />
  {#if down.some(Boolean)}<div class="off" aria-hidden="true">{#each days as _, i (i)}<span>{#if down[i]}<b>{brief(down[i])}</b> down{/if}</span>{/each}</div>{/if}
</div>

<style>
  .busy {
    margin-top: 4px;
  }
  /* Under each day that had one. */
  .off {
    display: flex;
    padding: 0 10px;
    margin-top: 6px;
    font-size: var(--t-micro);
    line-height: 1.3;
    color: var(--mute);
  }
  span {
    flex: 1 1 0;
    text-align: center;
  }
  b {
    font-weight: 600;
    color: var(--t2);
  }
</style>
