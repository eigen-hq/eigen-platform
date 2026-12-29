<script lang="ts">
  // The days something is kept, as a small calendar (E-587): a check
  // for each day that has backups, an empty circle for a day without, today
  // last. A lock is on a day whose backup stays for good.
  import { plural } from "../../lib/text";
  import Icon from "@cell/ui/Icon.svelte";
  import DayMark from "./DayMark.svelte";

  let { days, label }: { days: { n: number; kept: boolean }[]; label: string } = $props();
  const cols = $derived(days.length <= 10 ? days.length : days.length <= 40 ? 10 : 15);
  const back = (i: number) => days.length - 1 - i;
  const when = (i: number) => (back(i) ? `${plural(back(i), "day")} ago` : "Today");
</script>

<div class="mm" role="img" aria-label={label} style:--cols={cols} style:--first={((cols - (days.length % cols)) % cols) + 1}>
  {#each days as d, i (i)}
    <span title="{when(i)}: {plural(d.n, 'copy', 'copies')}{d.kept ? ', kept for good' : ''}"><DayMark state={d.n ? "ok" : "none"} p={i / Math.max(1, days.length - 1)} size={24} />{#if d.kept}<em><Icon name="lock" size={10} /></em>{/if}</span>
  {/each}
</div>

<style>
  .mm {
    display: grid;
    grid-template-columns: repeat(var(--cols), minmax(0, 1fr));
    gap: 18px 4px;
    margin: var(--s5) 0 var(--s4);
  }
  span {
    position: relative;
    display: grid;
    place-items: center;
  }
  span:first-child {
    grid-column-start: var(--first);
  }
  span :global(.none) {
    opacity: 0.45;
  }
  em {
    position: absolute;
    left: calc(50% + 5px);
    top: 14px;
    display: grid;
    place-items: center;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    background: var(--surface);
    color: var(--ink);
  }
  @container sec (max-width: 400px) {
    .mm {
      gap: 12px 2px;
    }
    span :global(i) {
      width: 20px;
    }
  }
</style>
