<script lang="ts">
  // How busy each of seven days was, as hills (E-587), today on the right.
  // A day with an outage has a red dot over its hill; one sentence says how
  // long nobody was answered, so it reads the same for one day and for seven.
  import { outageLine, took } from "../../../lib/apps";
  import Piles from "../../../ds/viz/Piles.svelte";

  let { days, label, small = false, down = [] }: { days: number[]; label: string; /** On a card: lower, without the line that says a day's number. */ small?: boolean; /** Seconds without answers, per day. */ down?: number[] } = $props();
  const now = new Date();
  const name = (i: number, weekday: "short" | "long" = "short") => (i === days.length - 1 ? "Today" : new Date(now.getFullYear(), now.getMonth(), now.getDate() - (days.length - 1 - i)).toLocaleDateString("en", { weekday }));
  const off = (i: number) => (down[i] ? `, ${took(down[i])} without answers` : "");
  const hills = $derived(days.map((n, i) => ({ when: name(i), note: `${n.toLocaleString("en")}${off(i)}`, up: n })));
  const said = $derived(outageLine(down, days.map((_, i) => (i === days.length - 1 ? "today" : name(i, "long")))));
</script>

<div class="busy">
  {#if said}
    <p aria-hidden="true">{said}</p>
    <div aria-hidden="true">{#each days as _, i (i)}<span>{#if down[i]}<i title="{name(i)}{off(i)}"></i>{/if}</span>{/each}</div>
  {/if}
  <Piles days={hills} {small} height={96} label="{label}: {hills.map((d) => `${d.when} ${d.note}`).join(', ')}" />
</div>

<style>
  .busy {
    margin-top: 4px;
  }
  p {
    margin: 0 0 6px;
    font-size: var(--t-cap);
    font-weight: 600;
    line-height: 1.35;
    color: var(--bad);
    text-wrap: balance;
  }
  /* Over the hills, each in its own column. */
  div > div {
    display: flex;
    padding: 0 10px;
  }
  span {
    display: flex;
    justify-content: center;
    flex: 1 1 0;
  }
  i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--bad);
  }
</style>
