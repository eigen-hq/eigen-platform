<script lang="ts">
  // Where an app lives (E-1690): the machine it runs on with how much of its
  // memory it needed at most, and how much room its data has; where the data
  // is kept twice, the second machine beside it with the line that keeps both
  // in step.
  import { mb } from "../../../lib/container";
  import { quantity } from "../../../lib/text";
  import Icon from "@cell/ui/Icon.svelte";
  import Tank from "../../../ds/viz/Tank.svelte";
  import Wires from "../../../ds/viz/Wires.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const homes = $derived(app.data?.machines ?? []);
  const here = $derived(s.machines.length ? s.machines.join(", ") : (homes[0] ?? ""));
  const second = $derived(s.copyOn ? homes.find((m) => !s.machines.includes(m)) : undefined);
  const go = $derived(s.nodes.length > 1 ? () => s.show("placement") : undefined);
  const full = $derived(s.week?.limit ? Math.round((s.week.peak / s.week.limit) * 100) : 0);
</script>

<div class="home" class:two={s.copyOn}>
  {#if s.copyOn}<Wires wires={[{ from: "one", to: "two", state: second ? "works" : "rest", dashed: !second, both: true }]} />{/if}
  <svelte:element this={go ? "button" : "div"} type={go ? "button" : undefined} role={go ? undefined : "group"} class="m" data-at="one" onclick={go}>
    <span class="n"><Icon name="server" size={20} /><span><small>Where it runs</small><b>{here || (s.paused ? "nothing, it is paused" : "your cell")}</b></span></span>
    {#if s.week?.limit || s.copyOn}<dl>
      {#if s.week?.limit}<div><dt>Memory</dt><dd>{mb(s.week.peak)} <small>of {mb(s.week.limit)} at most</small></dd></div>{/if}
      {#if s.copyOn}<div><dt>Storage</dt><dd>{app.data ? quantity(app.data.size) : ""} <small>for its data</small></dd></div>{/if}
    </dl>{/if}
    {#if s.week?.limit}<Tank round height={96} pct={full} bad={full >= 90} label="It used {full} percent of its memory at most this week"><b class="p">{full} %</b></Tank>{/if}
  </svelte:element>
  {#if s.copyOn}
    <button type="button" class="m" data-at="two" onclick={() => s.show("store")}>
      <span class="n"><Icon name="copy" size={20} /><span><small>Second copy</small><b>{second ?? "being made"}</b></span></span>
      <dl><div><dt>Storage</dt><dd>{app.data ? quantity(app.data.size) : ""} <small>the same data, always in step</small></dd></div></dl>
    </button>
  {/if}
</div>

<style>
  .home {
    position: relative;
    display: grid;
    gap: 40px;
    margin: var(--s4) 0 var(--s3);
  }
  .two {
    grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr);
  }
  .m {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-content: center;
    align-items: center;
    gap: var(--s4) var(--s5);
    padding: var(--s4) var(--s5);
    color: inherit;
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  button.m:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .m > :is(.n, dl) {
    grid-column: 1;
  }
  .m > :global(.tk) {
    grid-column: 2;
    grid-row: 1 / span 2;
  }
  .n {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  .n > :global(svg) {
    flex: none;
    color: var(--mute);
  }
  .n b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.25;
    overflow-wrap: anywhere;
  }
  small {
    font-size: var(--t-cap);
    font-weight: 400;
    color: var(--mute);
  }
  dl {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 28px;
    margin: 0;
    font-size: var(--t-sm);
  }
  dt {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  dd {
    margin: 0;
    font-weight: 600;
    line-height: 1.35;
    font-variant-numeric: tabular-nums;
  }
  .p {
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.1;
  }
  @container sec (max-width: 620px) {
    .two {
      grid-template-columns: minmax(0, 1fr);
      gap: 24px;
    }
  }
</style>
