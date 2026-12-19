<script lang="ts">
  // Two weeks of mail as hills (E-566, E-587): every point is a mail. What
  // came in stands above the ground, what went out hangs below it, and what
  // did not get through is hollow on the outside: spam above, mail that came
  // back below. The numbers beside it are today's, or of the day one points at.
  import Num from "../Num.svelte";
  import Piles from "./Piles.svelte";

  type Day = { label: string; received?: number; spam?: number; sent: number; bounced: number };
  let { days }: { days: Day[] } = $props();
  let picked = $state(-1), over = $state(-1);
  const last = $derived(days.length - 1);
  const at = $derived(over >= 0 ? over : picked >= 0 ? picked : last);
  const d = $derived(days[at]);
  const hills = $derived(
    days.map((x) => ({
      when: x.label,
      note: `${x.received === undefined ? "" : `${x.received} in, ${x.spam ?? 0} caught as spam, `}${x.sent} out, ${x.bounced} came back`,
      up: (x.received ?? 0) + (x.spam ?? 0),
      down: x.sent,
      hollow: [x.spam ?? 0, x.bounced] as [number, number],
    })),
  );
</script>

<div class="tide">
  {#if d}
    <div class="nums" aria-live="polite">
      <span class="day">{at === last ? "Today" : d.label}</span>
      <div class="n">
        <b>{#if d.received === undefined}–{:else}<Num text={String(d.received)} />{/if}</b>
        <span>{d.received === undefined ? "not counted that day" : d.received === 1 ? "mail came in" : "mails came in"}{#if d.spam}<small><i></i>{d.spam} more caught as spam</small>{/if}</span>
      </div>
      <div class="n">
        <b><Num text={String(d.sent)} /></b>
        <span>{d.sent === 1 ? "mail went out" : "mails went out"}<small>{#if d.bounced}<i></i>{d.bounced} came back{:else if d.sent}every one was taken{/if}</small></span>
      </div>
    </div>
  {/if}
  <Piles days={hills} label="Mail of the last {days.length} days, in and out" height={264} bind:over {picked} onpick={(i) => (picked = i === last || i === picked ? -1 : i)} />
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
    min-height: 54px;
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
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--ink);
    flex: none;
  }
  @container sec (max-width: 420px) {
    .tide > :global(.w) {
      width: auto;
      margin-inline: -20px;
    }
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
      align-content: start;
      min-height: 92px;
    }
  }
</style>
