<script lang="ts">
  // Two weeks of mail as post on two shelves (E-1792): a pile of letters for
  // each day, what came in on the upper one, what went out on the lower one,
  // both in one scale. Gray at the bottom lies what was sorted out: spam, and mail
  // that came back. The numbers beside each shelf are today's, or of the day
  // one points at.
  import Num from "../Num.svelte";
  import { phone } from "../phone.svelte";
  import Letters from "./Letters.svelte";

  type Day = { label: string; received?: number; spam?: number; sent: number; bounced: number };
  let { days }: { days: Day[] } = $props();
  let picked = $state(-1), over = $state(-1), wide = $state(0);
  const last = $derived(days.length - 1);
  const at = $derived(over >= 0 ? over : picked >= 0 ? picked : last);
  const d = $derived(days[at]);
  const inn = (x: Day) => (x.received ?? 0) + (x.spam ?? 0), out = (x: Day) => x.sent + x.bounced;
  // So many mails a letter that the highest pile stays under thirty letters.
  const top = $derived(Math.max(1, ...days.map(inn), ...days.map(out)));
  const per = $derived(Math.max(1, Math.ceil(top / 28)));
  const width = $derived(Math.max(16, Math.min(38, Math.floor(wide / Math.max(1, days.length)) - 10)));
  const tall = (f: (x: Day) => number) => Math.max(64, ...days.map((x) => Math.round(f(x) / per) * (phone.current ? 4 : 6) + 34));
</script>

<div class="tide" style:--in="{tall(inn)}px" style:--out="{tall(out)}px">
  {#if d}
    <div class="nums" aria-live="polite">
      <div class="n">
        <span class="day">{at === last ? "Today" : d.label}</span>
        <b>{#if d.received === undefined}–{:else}<Num text={String(d.received)} />{/if}</b>
        <span>{d.received === undefined ? "not counted that day" : d.received === 1 ? "mail came in" : "mails came in"}</span>
        {#if d.spam}<small><i></i>{d.spam} more caught as spam</small>{/if}
      </div>
      <div class="n">
        <b><Num text={String(d.sent)} /></b>
        <span>{d.sent === 1 ? "mail went out" : "mails went out"}</span>
        {#if d.bounced}<small><i></i>{d.bounced} came back</small>{/if}
      </div>
    </div>
  {/if}
  <div class="shelves" bind:clientWidth={wide} role="group" aria-label="Mail of the last {days.length} days, in and out">
    {#each days as x, i (i)}
      <button
        type="button"
        class:on={i === at}
        aria-pressed={i === at}
        aria-label={`${x.label}: ${x.received === undefined ? "" : `${x.received} in, ${x.spam ?? 0} caught as spam, `}${x.sent} out, ${x.bounced} came back`}
        onclick={() => (picked = i === last || i === picked ? -1 : i)}
        onpointerenter={() => (over = i)}
        onpointerleave={() => (over = -1)}
        onfocus={() => (over = i)}
        onblur={() => (over = -1)}
      >
        <span class="p in"><Letters n={x.received ?? 0} gray={x.spam} {per} {width} thin={phone.current} /></span>
        <span class="p ou"><Letters n={x.sent} gray={x.bounced} {per} {width} thin={phone.current} out /></span>
        <span class="w">{x.label.slice(0, 1)}</span>
      </button>
    {/each}
  </div>
</div>

<style>
  .tide {
    display: grid;
    grid-template-columns: 150px minmax(0, 1fr);
    gap: 0 var(--s5);
    margin-top: var(--s3);
  }
  .nums {
    display: grid;
    grid-template-rows: var(--in) var(--out) 28px;
  }
  .n {
    display: grid;
    align-content: end;
    gap: 2px;
    padding-bottom: 2px;
    font-size: var(--t-sm);
    line-height: 1.3;
  }
  .day {
    margin-bottom: 6px;
    color: var(--mute);
  }
  .n b {
    font-size: var(--t-hero);
    font-weight: 700;
    letter-spacing: var(--tr-d);
    line-height: 1;
    font-variant-numeric: tabular-nums;
  }
  .n small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  /* The gray letters at the bottom of a pile. */
  .n i {
    display: inline-block;
    width: 12px;
    height: 4px;
    margin-right: 6px;
    border-radius: 1.5px;
    vertical-align: 0.2em;
    background: oklch(0.6 0.004 265);
  }
  .shelves {
    position: relative;
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: minmax(0, 1fr);
  }
  /* The two boards the post lies on. */
  .shelves::before,
  .shelves::after {
    content: "";
    position: absolute;
    left: 0;
    right: 0;
    top: var(--in);
    height: 5px;
    border-radius: 2px;
    background: linear-gradient(180deg, color-mix(in oklch, var(--ink) 34%, var(--bg-page)), color-mix(in oklch, var(--ink) 14%, var(--bg-page)));
    box-shadow: 0 8px 14px -6px rgb(0 0 0 / 0.45);
  }
  .shelves::after {
    top: calc(var(--in) + var(--out));
  }
  button {
    display: grid;
    grid-template-rows: var(--in) var(--out) 28px;
    justify-items: center;
    min-width: 0;
    padding: 0;
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    color: var(--mute);
  }
  .p {
    display: grid;
    align-items: end;
    opacity: 0.68;
    transition: opacity var(--d2) var(--ease);
  }
  .on .p {
    opacity: 1;
  }
  .w {
    align-self: end;
    font-size: var(--t-cap);
  }
  .on .w {
    color: var(--ink);
    font-weight: 600;
  }
  @container sec (max-width: 560px) {
    .tide {
      grid-template-columns: minmax(0, 1fr);
      gap: var(--s4);
    }
    .nums {
      grid-template: auto / repeat(2, minmax(0, 1fr));
      align-items: start;
    }
    .n {
      align-content: start;
    }
    /* Fourteen days a finger can hit. */
    .shelves {
      margin-inline: -8px;
    }
    .n:last-child {
      padding-top: calc(var(--t-sm) * 1.3 + 8px);
    }
  }
</style>
