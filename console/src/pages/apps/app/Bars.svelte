<script lang="ts">
  // How busy each of seven days was, as hills (E-587), today on the right.
  // A day with an outage says in red how long nobody was answered.
  import { took } from "../../../lib/apps";
  import Piles from "../../../ds/viz/Piles.svelte";

  let { days, label, small = false, down = [] }: { days: number[]; label: string; /** On a card: lower, without the line that says a day's number. */ small?: boolean; /** Seconds without answers, per day. */ down?: number[] } = $props();
  const now = new Date();
  const name = (i: number) => (i === days.length - 1 ? "Today" : new Date(now.getFullYear(), now.getMonth(), now.getDate() - (days.length - 1 - i)).toLocaleDateString("en", { weekday: "short" }));
  const off = (i: number) => (down[i] ? `, ${took(down[i])} without answers` : "");
  const hills = $derived(days.map((n, i) => ({ when: name(i), note: `${n.toLocaleString("en")}${off(i)}`, up: n })));
</script>

<div class="busy">
  {#if down.some(Boolean)}<p aria-hidden="true">{#each days as _, i (i)}<span>{#if down[i]}<em>{took(down[i])} down</em>{/if}</span>{/each}</p>{/if}
  <Piles days={hills} {small} height={96} label="{label}: {hills.map((d) => `${d.when} ${d.note}`).join(', ')}" />
</div>

<style>
  .busy {
    margin-top: 4px;
  }
  /* Over the hills, each in its own column. */
  p {
    display: flex;
    height: 18px;
    margin: 0;
    padding: 0 10px;
  }
  span {
    display: flex;
    justify-content: center;
    flex: 1 1 0;
    min-width: 0;
  }
  span:first-child {
    justify-content: flex-start;
  }
  span:last-child {
    justify-content: flex-end;
  }
  em {
    flex: none;
    font-style: normal;
    font-size: var(--t-cap);
    font-weight: 600;
    line-height: 1.35;
    color: var(--bad);
    white-space: nowrap;
  }
</style>
