<script lang="ts">
  // When updates run (E-416, E-563): the hours, the place whose clock they
  // follow, and whether new builds of the company's own apps wait.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { plural } from "../../lib/text";
  import { browserZone, clockIn, describe, find, isUTC, span, zones, zoneTime } from "../../lib/zone";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Stepper from "../../ds/page/Stepper.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import NightDial from "../../ds/viz/NightDial.svelte";
  import Notice from "../../lib/ui/Notice.svelte";

  type Settings = components["schemas"]["UpdateSettings"];
  let { win, onchanged }: { win: Settings; onchanged: (w: Settings) => void } = $props();

  let busy = $state("");
  let done = $state<{ key: string; said: string }>();
  let failed = $state<{ key: string; error: unknown; again: () => void }>();
  async function put(key: string, body: components["schemas"]["UpdateSettingsRequest"], said: (w: Settings) => string) {
    busy = key;
    failed = undefined;
    try {
      const w = must(await api.PUT("/v0/update-settings", { body }));
      onchanged(w);
      start = hours = undefined;
      zoning = false;
      query = "";
      done = { key, said: said(w) };
    } catch (error) {
      failed = { key, error, again: () => void put(key, body, said) };
    } finally {
      busy = "";
    }
  }

  let start = $state<number>();
  let hours = $state<number>();
  const s0 = $derived(start ?? win.start);
  const h0 = $derived(hours ?? win.hours);
  const moved = $derived(s0 !== win.start || h0 !== win.hours);
  const preview = $derived(span(s0, h0, win.timeZone));
  const hh = (h: number) => `${String(h).padStart(2, "0")}:00`;
  const now = $derived(Number(clockIn(win.timeZone).slice(0, 2)) + Number(clockIn(win.timeZone).slice(3)) / 60);

  let zoning = $state(false);
  let query = $state("");
  const rows = $derived(query.trim() ? find(zones(), query).slice(0, 6) : [...new Set([win.timeZone || "UTC", ...(isUTC(browserZone()) ? [] : [browserZone()])])].map((z) => describe(z)));
</script>

{#snippet after(k: string)}
  {#if failed?.key === k}<Failure error={failed.error} onretry={failed.again} />{/if}
  {#if done?.key === k}<Notice>{done.said}</Notice>{/if}
{/snippet}

<div class="pcard w">
  <NightDial start={s0} hours={h0} {now} label="Apps update {preview.there}" />
  <div class="t">
    <b>Update window</b>
    <p>{preview.there}{preview.yours ? ` (${preview.yours})` : ""}<br />Each app is away for a minute or two.</p>
    <div class="st">
      <span>Starts at <Stepper label="Starts at" value={hh(s0)} down={() => (start = (s0 + 23) % 24)} up={() => (start = (s0 + 1) % 24)} /></span>
      <span>Open for <Stepper label="For how many hours" value={plural(h0, "hour")} down={() => (hours = h0 - 1)} up={() => (hours = h0 + 1)} min={h0 <= 1} max={h0 >= 24} /></span>
    </div>
    {#if moved}<div class="acts"><button type="button" class="b p" disabled={busy === "window"} onclick={() => put("window", { start: s0, hours: h0 }, (w) => `Saved. Apps update ${span(w.start, w.hours, w.timeZone).there}.`)}>Save</button><button type="button" class="b" onclick={() => (start = hours = undefined)}>Discard</button></div>{/if}
    {@render after("window")}
  </div>
</div>

<div class="pcard">
  <Row icon="globe" title="Where your company is" note={win.timeZone ? `${zoneTime(win.timeZone)}, ${clockIn(win.timeZone)} there now` : "Not set yet, so UTC counts"}>
    {#snippet trail()}<button type="button" class="b" onclick={() => (zoning = !zoning)}>{zoning ? "Cancel" : "Change"}</button>{/snippet}
  </Row>
  {#if zoning}
    <input class="zq" type="search" bind:value={query} placeholder="A city, such as New York" aria-label="Search a city or time zone" autocomplete="off" spellcheck="false" />
    {#each rows as z (z.id)}
      <button type="button" class="prow zr" class:on={z.id === win.timeZone} disabled={busy === "zone"} onclick={() => put("zone", { timeZone: z.id }, (w) => `Saved. The window now counts in ${zoneTime(w.timeZone)}.`)}>
        <span class="mt neu"><Icon name="globe" /></span>
        <span class="nm">{z.city}<small>{[z.region, z.name].filter(Boolean).join(" · ")}{z.id === browserZone() ? " · your browser" : ""}</small></span>
        <span class="tr">{clockIn(z.id)}</span>
      </button>
    {/each}
    {#if query.trim() && !rows.length}<p class="sh-p">No time zone is named so. Type the nearest large city in the same zone, such as Berlin for Munich.</p>{/if}
  {/if}
  {@render after("zone")}
</div>

<div class="pcard">
  <Row icon="tools" title="New builds of your own apps" note={win.sourceUpdates === "apply" ? "any time of day" : ""} />
  <div class="sg">
    <Seg
      label="New builds of your own apps"
      options={[["apply", "Apply by themselves"], ["wait", "Wait for an admin"]]}
      bind:value={() => win.sourceUpdates, (v) => v !== win.sourceUpdates && !busy && void put("source", { sourceUpdates: v }, () => (v === "apply" ? "New builds of your own apps now apply by themselves." : "New builds of your own apps now wait for an admin."))}
    />
  </div>
  {@render after("source")}
</div>
<div class="pcard">
  <Row icon="server" title="Restarts of your machines" note="after an update of their system" />
  <div class="sg">
    <Seg
      label="Restarts of your machines"
      options={[["apply", "In the update window"], ["wait", "By hand"]]}
      bind:value={() => win.restarts, (v) => v !== win.restarts && !busy && void put("restarts", { restarts: v }, () => (v === "apply" ? "Your machines now restart in the update window, one after the other." : "Your machines now restart only when somebody does it."))}
    />
  </div>
  {@render after("restarts")}
</div>
<Tech cells={[["Window opens", `${hh(win.start)} ${zoneTime(win.timeZone)}`], ["Open for", plural(win.hours, "hour")], ["Time zone", win.timeZone || "UTC"], ["New builds", win.sourceUpdates], ["Restarts", win.restarts]]} />

<style>
  .w {
    display: flex;
    flex-wrap: wrap;
    gap: 12px 24px;
    align-items: center;
    padding: 20px;
  }
  .t {
    flex: 1 1 260px;
  }
  .t p {
    margin: 4px 0 12px;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--mute);
  }
  .st {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 20px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .st span {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .st :global(.stp) {
    background: var(--surface);
    color: var(--ink);
  }
  .st :global(.stp button) {
    border: 0;
  }
  .acts {
    display: flex;
    gap: 6px;
    margin-top: 12px;
  }
  .sg {
    padding: 0 0 12px 44px;
  }
  .zq {
    width: 100%;
    height: 36px;
    margin: 4px 0 8px;
    padding: 0 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
  }
  .zr {
    width: 100%;
    padding: 8px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    text-align: left;
  }
  .zr:hover,
  .zr.on {
    background: var(--tint-ink);
  }
  @media (max-width: 720px) {
    .sg {
      padding-left: 0;
    }
  }
</style>
