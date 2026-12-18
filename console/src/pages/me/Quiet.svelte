<script lang="ts">
  // When the agents leave the person alone (E-555): a day with the sun and
  // the moon over it, and two handles to pull the quiet hours by. Kept in
  // the cell's time zone; letting go of a handle saves.
  import type { Mine, Preferences } from "../../lib/prefs.svelte";
  import { hh, hourIn, quiet } from "../../lib/soul";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Result from "./Result.svelte";

  let { draft, mine, lost, result, save, onretry }: { draft: Preferences | null; mine?: Mine; lost: unknown; result: { saved?: boolean; failed?: unknown; again: () => void } | null; save: (change: Partial<Preferences>) => void; onretry: () => void } = $props();

  // Where the handles are while they move; let go, they are what is saved.
  let moving = $state<{ from: number; until: number } | null>(null);
  const from = $derived(moving?.from ?? draft?.quietFrom ?? 0);
  const until = $derived(moving?.until ?? draft?.quietUntil ?? 0);
  const calm = $derived(quiet(from, until));
  const now = $derived(mine ? hourIn(mine.timeZone) : 12);
  const pc = (h: number) => `${((h / 24) * 100).toFixed(2)}%`;
  const move = (change: Partial<{ from: number; until: number }>) => (moving = { from, until, ...change });
  function let_go() {
    if (moving) save({ quietFrom: moving.from, quietUntil: moving.until });
    moving = null;
  }
  const HANDLES = [["from", "Quiet from"], ["until", "Until"]] as const;
</script>

{#if !mine || !draft}
  <Section icon="moon" title="When I get in touch" statement="Your quiet hours did not load"><Failure error={lost} doing="reading your quiet hours" {onretry} /></Section>
{:else}
  <Section
    icon="moon"
    title="When I get in touch"
    statement={calm.length ? `Quiet from ${hh(from)} until ${hh(until)}` : "No quiet hours"}
    caption={!calm.length ? "I may write you at any hour. With quiet hours, what can wait is ready for you in the morning." : mine.warned ? "What comes up then waits for the morning. Only an emergency comes through: data at risk, or nobody can work." : "Today only admins get warnings by mail, so your quiet hours change nothing yet."}
  >
    <div class="day">
      <div class="sky">
        {#each calm as [a, b] (a)}<i class="q" style:left={pc(a)} style:width={pc(b - a)}></i>{/each}
        <span class="s sun" class:dim={calm.some(([a, b]) => a <= 12 && b > 12)}><Icon name="sun" size={18} /></span>
        <span class="s m1"><Icon name="moon" size={15} /></span>
        <i class="n" style:left={pc(now)} title="Now, {hh(Math.floor(now))}"></i>
        {#if calm.length}
          {#each HANDLES as [k, label] (k)}
            {@const h = k === "from" ? from : until}
            <input type="range" min="0" max="23" step="1" aria-label={label} aria-valuetext={hh(h)} value={h} oninput={(e) => move({ [k]: +e.currentTarget.value })} onchange={let_go} />
            <span class="h" style:left={pc(h)} aria-hidden="true"><b>{hh(h)}</b></span>
          {/each}
        {/if}
      </div>
      <div class="x" aria-hidden="true">{#each [0, 6, 12, 18, 24] as h (h)}<span style:left={pc(h)}>{h}</span>{/each}</div>
    </div>
    <p class="say">
      {#if calm.length}Pull the handles to change it, or <button class="lk" onclick={() => save({ quietFrom: 0, quietUntil: 0 })}>always reach me ›</button>
      {:else}<button class="lk" onclick={() => save({ quietFrom: 18, quietUntil: 8 })}>Quiet evenings, 18:00 until 08:00 ›</button>{/if}
    </p>
    <Result {result} doing="saving your quiet hours" />
    <Tech cells={[["Time zone", `${mine.timeZone}, the cell's`], ["A call or text", "an incident service as a channel"]]} />
  </Section>
{/if}

<style>
  .day {
    padding-top: 34px;
  }
  .sky {
    position: relative;
    height: 72px;
    border-radius: var(--r-md);
    background: var(--ink);
    color: var(--bg-page);
  }
  .sky > i {
    position: absolute;
    top: 0;
    bottom: 0;
  }
  .q {
    background: repeating-linear-gradient(135deg, var(--hl3) 0 1.5px, transparent 1.5px 7px), var(--bg-page);
  }
  .q:first-child {
    border-radius: var(--r-md) 0 0 var(--r-md);
  }
  .s {
    position: absolute;
    top: 50%;
    translate: -50% -50%;
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
  }
  .sun {
    left: 52%;
  }
  .sun.dim {
    color: var(--mute);
  }
  .m1 {
    left: 8%;
    background: var(--ink);
  }
  .n {
    width: 3px;
    margin-left: -1.5px;
    border-radius: var(--r-2);
    background: var(--accent);
    box-shadow: 0 0 0 1.5px var(--surface);
  }
  /* The hours 0 to 23 sit at their place on the bar of 24. */
  input {
    position: absolute;
    left: -14px;
    top: -6px;
    width: calc(100% * 23 / 24 + 28px);
    height: 84px;
    margin: 0;
    opacity: 0;
    pointer-events: none;
    appearance: none;
  }
  input::-webkit-slider-thumb {
    appearance: none;
    width: 28px;
    height: 84px;
    pointer-events: auto;
    cursor: ew-resize;
  }
  input::-moz-range-thumb {
    width: 28px;
    height: 84px;
    pointer-events: auto;
    cursor: ew-resize;
  }
  .h {
    position: absolute;
    top: -6px;
    bottom: -6px;
    width: 8px;
    margin-left: -4px;
    border-radius: 4px;
    background: var(--ink);
    box-shadow: 0 0 0 3px var(--surface);
    pointer-events: none;
    transition: scale var(--d1) var(--ease);
  }
  .h b {
    position: absolute;
    bottom: calc(100% + 6px);
    left: 50%;
    translate: -50% 0;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  input:hover + .h,
  input:active + .h {
    scale: 1.15 1;
  }
  input:focus-visible + .h {
    outline: 2px solid var(--focus);
    outline-offset: 4px;
  }
  .x {
    position: relative;
    height: 16px;
    margin-top: 12px;
    font-size: var(--t-micro);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .x span {
    position: absolute;
    translate: -50% 0;
  }
  .x span:first-child {
    translate: 0 0;
  }
  .x span:last-child {
    translate: -100% 0;
  }
  .say {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .say .lk {
    font-size: inherit;
    padding: 0;
  }
</style>
