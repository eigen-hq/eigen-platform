<script lang="ts">
  // Under attack (E-541): one switch that checks every browser for a while.
  // It works at once and ends by itself, so it is no change to approve.
  import { api, must } from "../../../../lib/api/client";
  import { ago } from "../../../../lib/time";
  import Failure from "../../../../lib/ui/Failure.svelte";
  import Icon from "../../../../ds/Icon.svelte";
  import Seg from "../../../../ds/page/Seg.svelte";
  import { either } from "./rules";
  import type { AppPage } from "../page.svelte";

  let { s }: { s: AppPage } = $props();
  const on = $derived(s.attack);
  let long = $state<"60" | "360" | "1440" | "10080">("60");
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let now = $state(Date.now());
  $effect(() => {
    if (!on) return;
    const t = setInterval(() => (now = Date.now()), 20_000);
    return () => clearInterval(t);
  });
  const left = $derived(on ? Math.max(0, Math.min(1, (Date.parse(on.until) - now) / (Date.parse(on.until) - Date.parse(on.since)))) : 0);
  const clock = (iso: string) => {
    const d = new Date(iso), t = d.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
    return d.toDateString() === new Date(now).toDateString() ? t : `${d.toLocaleDateString("en-GB", { weekday: "long" })}, ${t}`;
  };
  async function set(to: boolean) {
    busy = true;
    failed = null;
    try {
      must(await api.PUT("/v0/apps/{name}/under-attack", { params: { path: { name: s.name } }, body: to ? { on: true, minutes: Number(long), reason: "switched on in the console" } : { on: false, reason: "switched off in the console" } }));
      await s.readAttack();
      now = Date.now();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
</script>

<div class="at" class:on={!!on}>
  <span class="i"><Icon name="shield" size={20} /></span>
  <div class="t">
    {#if on}
      <b>Every browser is checked until {clock(on.until)}</b>
      <small>Since {ago(on.since)}{on.by ? `, switched on by ${s.names[on.by] ?? on.by}` : ""}{on.paths?.length ? `, only ${either(on.paths)}` : ""}. People notice nothing but a short wait on their first page; it ends by itself.</small>
      <span class="bar" role="img" aria-label="{Math.round(left * 100)} percent of the time is left"><i style:width="{left * 100}%"></i></span>
    {:else}
      <b>Under attack?</b>
      <small>When far too many visitors or crawlers come at once, every browser solves a small sum first. People hardly notice; most of the flood stops there.</small>
      {#if s.admin}<span class="long"><Seg bind:value={long} options={[["60", "An hour"], ["360", "6 hours"], ["1440", "A day"], ["10080", "A week"]]} label="For how long" /></span>{/if}
    {/if}
  </div>
  {#if s.admin}<button class="b" class:p={!on} disabled={busy} onclick={() => set(!on)}>{on ? "Stop the check" : busy ? "Switching on …" : "Check every visitor"}</button>{/if}
</div>
{#if failed}<Failure error={failed} doing="switching the visitor check of {s.title}" onretry={() => set(!on)} />{/if}

<style>
  .at {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .i {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    display: grid;
    place-items: center;
    background: var(--surface);
  }
  .on .i {
    background: var(--ink);
    color: var(--bg-page);
  }
  .t {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.35;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.4;
    text-wrap: pretty;
  }
  .long {
    margin-top: 8px;
  }
  .long :global(.seg2) {
    background: var(--surface);
    padding: 3px;
    font-size: var(--t-cap);
  }
  .long :global(.seg2 button) {
    padding: 4px 10px;
    white-space: nowrap;
  }
  .bar {
    display: block;
    height: 4px;
    margin-top: 8px;
    border-radius: var(--r-pill);
    background: var(--hl3);
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--ink);
    transition: width var(--d3) var(--ease);
  }
  @container sec (max-width: 520px) {
    .at {
      grid-template-columns: 32px minmax(0, 1fr);
    }
    .b {
      grid-column: 2;
      justify-self: start;
    }
  }
</style>
