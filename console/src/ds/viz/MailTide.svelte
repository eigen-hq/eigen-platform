<script lang="ts">
  // Two weeks of mail (E-566): what came in stands above the line, with the
  // part that was caught as spam hollow on top; what went out hangs below,
  // with what came back at its end. A day picks itself and shows its numbers.
  import Num from "../Num.svelte";

  type Day = { label: string; received?: number; spam?: number; sent: number; bounced: number };
  let { days }: { days: Day[] } = $props();
  let picked = $state<number>();
  const at = $derived(picked ?? days.length - 1);
  const d = $derived(days[at]);
  const top = $derived(Math.max(1, ...days.map((x) => (x.received ?? 0) + (x.spam ?? 0))));
  const low = $derived(Math.max(1, ...days.map((x) => x.sent)));
  const pct = (v: number, of: number) => `${v ? Math.max(3, (v / of) * 100) : 0}%`;
  // In and out share the height as their busiest days do, within reason.
  const share = $derived(Math.min(0.72, Math.max(0.5, top / (top + low))));
</script>

<div class="tide">
  {#if d}
    <div class="nums" aria-live="polite">
      <span class="day">{at === days.length - 1 ? "Today" : d.label}</span>
      <div class="n">
        <b>{#if d.received === undefined}–{:else}{#key at}<Num text={String(d.received)} />{/key}{/if}</b>
        <span>{d.received === undefined ? "not counted that day" : d.received === 1 ? "mail came in" : "mails came in"}{#if d.spam}<small><i class="sp"></i>{d.spam} more caught as spam</small>{/if}</span>
      </div>
      <div class="n">
        <b>{#key at}<Num text={String(d.sent)} />{/key}</b>
        <span>{d.sent === 1 ? "mail went out" : "mails went out"}<small>{#if d.bounced}<i class="bk"></i>{d.bounced} came back{:else if d.sent}every one was taken{/if}</small></span>
      </div>
    </div>
  {/if}
  <div class="days" role="group" aria-label="Mail of the last {days.length} days, in and out" style:--share={share}>
    {#each days as x, i (i)}
      <button type="button" class:on={i === at} aria-pressed={i === at} style:--j={i} aria-label="{x.label}: {x.received === undefined ? '' : `${x.received} in, ${x.spam ?? 0} caught as spam, `}{x.sent} out, {x.bounced} came back" onclick={() => (picked = i === days.length - 1 ? undefined : i)}>
        <span class="in">{#if x.received !== undefined}<i class="sp" style:height={pct(x.spam ?? 0, top)}></i><i style:height={pct(x.received, top)}></i>{/if}</span>
        <span class="out"><i style:height={pct(x.sent - x.bounced, low)}></i>{#if x.bounced}<i class="bk" style:height={pct(x.bounced, low)}></i>{/if}</span>
      </button>
    {/each}
    <span class="k up">in</span><span class="k dn">out</span>
  </div>
</div>

<style>
  .tide {
    display: grid;
    grid-template-columns: 230px minmax(0, 1fr);
    gap: var(--s5) var(--s8);
    align-items: center;
    margin-top: var(--s4);
  }
  .nums {
    display: grid;
    gap: 14px;
  }
  .day {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .n {
    display: grid;
    grid-template-columns: minmax(64px, auto) minmax(0, 1fr);
    gap: 14px;
    align-items: center;
  }
  .n b {
    font-size: var(--t-hero);
    font-weight: 700;
    letter-spacing: var(--tr-d);
    line-height: 1;
    font-variant-numeric: tabular-nums;
  }
  .n span {
    display: grid;
    gap: 2px;
    font-size: var(--t-sm);
    line-height: 1.3;
  }
  .n small {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .n small i {
    width: 8px;
    height: 8px;
    border-radius: 2px;
    flex: none;
  }
  .days {
    position: relative;
    display: flex;
    gap: clamp(2px, 0.6cqi, 8px);
    height: 248px;
    padding-right: 30px;
  }
  .days button {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
    height: 100%;
    padding: 0 clamp(1px, 0.5cqi, 6px);
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    transition: background var(--d1) var(--ease);
  }
  .days button:hover {
    background: var(--tint-ink);
  }
  .days button.on {
    background: var(--tint2);
  }
  .in,
  .out {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-height: 0;
  }
  .in {
    flex: var(--share) 1 0;
    justify-content: flex-end;
    transform-origin: bottom;
    animation: growy 0.7s calc(0.1s + var(--j) * 35ms) var(--ease) both;
  }
  .out {
    flex: calc(1 - var(--share)) 1 0;
    transform-origin: top;
    animation: growy 0.7s calc(0.3s + var(--j) * 35ms) var(--ease) both;
  }
  .days i {
    display: block;
    flex: none;
    border-radius: 3px;
    background: color-mix(in oklch, var(--viz) 34%, transparent);
    transition: background var(--d2) var(--ease);
  }
  .days .on i {
    background: var(--viz);
  }
  i.sp,
  .days .on i.sp {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--mute);
  }
  .days .out i {
    opacity: 0.75;
  }
  i.bk,
  .days .on i.bk,
  .days i.bk {
    background: var(--warn);
    opacity: 1;
  }
  .k {
    position: absolute;
    right: 0;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .k.up {
    top: calc(var(--share) * 100% - 20px);
  }
  .k.dn {
    top: calc(var(--share) * 100% + 6px);
  }
  @container sec (max-width: 700px) {
    .tide {
      grid-template-columns: minmax(0, 1fr);
    }
    .nums {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .day {
      grid-column: 1 / -1;
    }
    .n {
      grid-template-columns: minmax(0, 1fr);
      gap: 4px;
    }
    .days {
      height: 190px;
      padding-right: 24px;
    }
  }
</style>
