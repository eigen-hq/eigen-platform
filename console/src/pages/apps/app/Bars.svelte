<script lang="ts">
  // Seven days as bars, today in ink on the right, each with its number. A
  // day with an outage says in red how long nobody was answered.
  import { took } from "../../../lib/apps";

  let { days, label, tall = false, numbers = true, down = [] }: { days: number[]; label: string; tall?: boolean; numbers?: boolean; /** Seconds without answers, per day. */ down?: number[] } = $props();
  const top = $derived(Math.max(1, ...days));
  const now = new Date();
  const at = (i: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() - (days.length - 1 - i));
  const name = (i: number) => (i === days.length - 1 ? "Today" : at(i).toLocaleDateString("en", { weekday: "short" }));
  const short = (n: number) => (n >= 10000 ? `${Math.round(n / 1000)}k` : n >= 1000 ? `${(n / 1000).toFixed(1)}k` : n ? String(n) : "");
  const off = (i: number) => (down[i] ? `, ${took(down[i])} without answers` : "");
</script>

<div class="wk" class:tall role="img" aria-label="{label}: {days.map((n, i) => `${name(i)} ${n}${off(i)}`).join(', ')}">
  {#each days as n, i (i)}
    <span class:now={i === days.length - 1} class:we={at(i).getDay() % 6 === 0} class:down={!!down[i]} title="{name(i)}: {n.toLocaleString('en')}{off(i)}">
      <em>{down[i] ? `${took(down[i])} down` : numbers ? short(n) : ""}</em><i style:height="{n ? Math.max(5, (n / top) * 100) : 2}%" style:--j={i}></i><small>{name(i)}</small>
    </span>
  {/each}
</div>

<style>
  .wk {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 6px;
    height: 96px;
  }
  .tall {
    height: 124px;
  }
  span {
    display: grid;
    grid-template: 16px minmax(0, 1fr) 16px / minmax(0, 1fr);
    gap: 4px;
    justify-items: center;
    min-width: 0;
  }
  em,
  small {
    font-style: normal;
    font-size: var(--t-micro);
    line-height: 1.35;
    color: var(--mute);
    white-space: nowrap;
  }
  em {
    font-size: var(--t-cap);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  i {
    position: relative;
    align-self: end;
    width: 100%;
    max-width: 44px;
    border-radius: var(--r-xs);
    background: var(--hl3);
    transform-origin: 50% 100%;
    animation: growy 0.6s calc(0.15s + var(--j) * 45ms) var(--ease) both;
  }
  .we i {
    background: var(--line);
  }
  .now i {
    background: var(--ink);
  }
  .now em,
  .now small {
    color: var(--ink);
    font-weight: 600;
  }
  .down em {
    margin: 0 -60px;
    color: var(--bad);
  }
  .down i::after {
    content: "";
    position: absolute;
    inset: 0 0 auto;
    height: 4px;
    border-radius: var(--r-xs) var(--r-xs) 0 0;
    background: var(--bad);
  }
</style>
