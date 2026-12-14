<script lang="ts">
  // The restore tests on a line of the last two weeks (E-275): a mark on
  // each day a test ran, filled when every copy came up, red when one did
  // not; today at the right end.
  import Icon from "../Icon.svelte";

  let { tests, days = 14, now = Date.now() }: { tests: { title: string; at: string; passed: boolean }[]; days?: number; now?: number } = $props();
  const DAY = 864e5;
  const marks = $derived.by(() => {
    const by = new Map<number, { title: string; passed: boolean }[]>();
    for (const t of tests) {
      const back = Math.floor((now - Date.parse(t.at)) / DAY);
      if (back < 0 || back >= days) continue;
      by.set(back, [...(by.get(back) ?? []), t]);
    }
    return [...by].map(([back, ts]) => ({ x: (1 - (back + 0.5) / days) * 100, ts, ok: ts.every((t) => t.passed) }));
  });
  const said = $derived(`Restore tests over the last ${days} days: ${tests.filter((t) => t.passed).length} came up, ${tests.filter((t) => !t.passed).length} did not`);
</script>

<div class="pl" role="img" aria-label={said}>
  <i class="ax"></i>
  {#each marks as m (m.x)}
    <span class="p" class:bad={!m.ok} style:left="{m.x}%" title={m.ts.map((t) => `${t.title}: ${t.passed ? "came up" : "did not come up"}`).join("\n")}>
      <Icon name={m.ok ? "check" : "x"} size={12} />{#if m.ts.length > 1}<em>×{m.ts.length}</em>{/if}
    </span>
  {/each}
  <span class="t"><small>today</small></span>
  <small class="l">{days} days ago</small>
</div>

<style>
  .pl {
    position: relative;
    height: 66px;
    margin: var(--s4) 12px 6px;
  }
  .ax {
    position: absolute;
    left: 0;
    right: 0;
    top: 30px;
    border-top: 1.5px solid var(--hl3);
  }
  .p {
    position: absolute;
    top: 19px;
    width: 22px;
    height: 22px;
    margin-left: -11px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
    animation: rise 0.4s var(--ease) both;
  }
  .p.bad {
    background: var(--bad);
    color: var(--white);
  }
  .p em {
    position: absolute;
    top: 26px;
    font-style: normal;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .t {
    position: absolute;
    right: 0;
    top: 22px;
    width: 1.5px;
    height: 17px;
    background: var(--ink);
  }
  .t small {
    position: absolute;
    top: -20px;
    right: 0;
    white-space: nowrap;
    font-size: var(--t-cap);
    color: var(--ink);
    font-weight: 600;
  }
  .l {
    position: absolute;
    left: 0;
    top: 44px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
