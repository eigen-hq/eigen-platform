<script lang="ts">
  // The restore tests as proof (E-275, E-587): a quiet trail of light up to
  // today, each app's logo on the day its copy came up, red where it did
  // not; then the next test as a faint ring.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";

  type Test = { title: string; at: string; passed: boolean; mark?: Mark };
  let { tests, next, days = 14, now = Date.now() }: { tests: Test[]; /** When the next one is due. */ next?: string; days?: number; now?: number } = $props();
  const DAY = 864e5;
  const AHEAD = $derived(next ? 2 : 0);
  const X = (back: number) => ((days - back - 0.5) / (days + AHEAD)) * 100;
  const cols = $derived.by(() => {
    const today = new Date(now).setHours(0, 0, 0, 0);
    const by = new Map<number, Test[]>();
    for (const t of tests) {
      const back = Math.round((today - new Date(t.at).setHours(0, 0, 0, 0)) / DAY);
      if (back >= 0 && back < days) by.set(back, [...(by.get(back) ?? []), t]);
    }
    // What did not come up stands lowest, where one sees it.
    return [...by].map(([back, ts]) => ({ back, ts: ts.sort((a, b) => Number(a.passed) - Number(b.passed)) }));
  });
  // Two days side by side share the room of one stack on a narrow card.
  let w = $state(0);
  const near = $derived(w > 0 && (w / (days + AHEAD)) < 26);
  const top = (back: number) => (near && cols.some((x) => x.back === back + 1 || x.back === back - 1) ? 2 : 4);
  const size = (back: number) => (near && cols.some((x) => x.back === back + 1 || x.back === back - 1) ? 16 : 24);
  const ahead = $derived(next ? Math.min(AHEAD, Math.max(1, Math.round((new Date(next).setHours(0, 0, 0, 0) - new Date(now).setHours(0, 0, 0, 0)) / DAY))) : 0);
  const name = (back: number) => new Date(now - back * DAY).toLocaleDateString("en-GB", { weekday: "short", day: "numeric" });
  const said = $derived(`Restore tests over the last ${days} days: ${tests.filter((t) => t.passed).length} came up, ${tests.filter((t) => !t.passed).length} did not`);
</script>

<div class="rt" bind:clientWidth={w} role="img" aria-label={said}>
  {#each cols as c (c.back)}
    <div class="col" style:left="{X(c.back)}%" title={c.ts.map((t) => `${t.title}: ${t.passed ? "came up" : "did not come up"}`).join("\n")}>
      {#if c.ts.length > top(c.back)}<em>+{c.ts.length - top(c.back)}</em>{/if}
      {#each c.ts.slice(0, top(c.back)).reverse() as t, i (t.title)}<span class:bad={!t.passed} style:--k={Math.min(c.ts.length, top(c.back)) - i}><AppIcon title={t.title} mark={t.mark} size={size(c.back)} /></span>{/each}
    </div>
    {#if c.back > 1 && !cols.some((x) => x.back > c.back && x.back - c.back < 3)}<small style:left="{X(c.back)}%">{name(c.back)}</small>{/if}
  {/each}
  <i class="ax" style:width="{X(0)}%"></i>
  <i class="today" style:left="{X(0)}%"></i><small class="t" style:left="{X(0)}%">today</small>
  {#if next}<i class="ax nx" style:left="{X(0)}%"></i><span class="nxt" style:left="{X(-ahead)}%" title="The next test"></span><small class="n" style:left="{X(-ahead)}%">next</small>{/if}
</div>

<style>
  .rt {
    position: relative;
    height: 160px;
    margin: var(--s4) 0 0;
  }
  .ax {
    position: absolute;
    left: 0;
    bottom: 26px;
    height: 2px;
    border-radius: 2px;
    --c1: var(--ink);
    --c2: var(--ink);
    background: linear-gradient(90deg, transparent, color-mix(in oklch, var(--c1) 60%, transparent) 40%, var(--c2));
    filter: drop-shadow(0 0 5px color-mix(in oklch, var(--c2) 70%, transparent));
    transform-origin: 0 50%;
  }
  :global(:root[data-lv]) .ax {
    --c1: var(--g1);
    --c2: var(--g2);
  }
  .ax.nx {
    right: 0;
    filter: none;
    background: linear-gradient(90deg, var(--hl3), transparent);
  }
  .col {
    position: absolute;
    bottom: 33px;
    display: grid;
    justify-items: center;
    gap: 4px;
    transform: translateX(-50%);
  }
  .col span {
    display: inline-flex;
    border-radius: 6px;
  }
  .col .bad {
    box-shadow: 0 0 0 2px var(--surface), 0 0 0 4px var(--bad);
    margin: 3px 0;
  }
  .col em {
    font: 600 var(--t-micro) var(--font);
    color: var(--mute);
  }
  small {
    position: absolute;
    bottom: 2px;
    transform: translateX(-50%);
    font-size: var(--t-micro);
    color: var(--mute);
    white-space: nowrap;
  }
  small.n {
    bottom: 38px;
  }
  small.t {
    color: var(--ink);
    font-weight: 600;
  }
  .today {
    position: absolute;
    bottom: 22px;
    width: 10px;
    height: 10px;
    margin-left: -5px;
    border-radius: 50%;
    background: var(--ink);
    box-shadow: 0 0 12px 1px color-mix(in oklch, var(--g2) 80%, transparent);
  }
  :global(:root:not([data-lv])) .today {
    box-shadow: none;
  }
  .nxt {
    position: absolute;
    bottom: 21px;
    width: 12px;
    height: 12px;
    margin-left: -6px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
    background: var(--surface);
  }
  @media (prefers-reduced-motion: no-preference) {
    .ax:not(.nx) {
      animation: growx 0.7s 0.1s var(--ease) both;
    }
    .col span {
      animation: pop 0.4s calc(0.4s + var(--k) * 70ms) var(--ease) backwards;
    }
  }
</style>
