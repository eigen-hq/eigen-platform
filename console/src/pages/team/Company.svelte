<script lang="ts">
  // The company itself (E-544, E-416): the plate at its door with the name
  // apps show, and the clock mails and the update window go by. The zone is
  // set where the update window is.
  import { api, must } from "../../lib/api/client";
  import { city, isUTC } from "../../lib/zone";
  import Failure from "../../lib/ui/Failure.svelte";
  import { moment } from "../../shell/moment.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Section from "../../ds/page/Section.svelte";

  let { name, zone, admin, onchanged }: { name?: string; zone?: string; admin: boolean; onchanged: () => Promise<void> } = $props();
  let form = $state<string | null>(null);
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let said = $state("");

  let now = $state(Date.now());
  $effect(() => {
    const t = setInterval(() => (now = Date.now()), 20000);
    return () => clearInterval(t);
  });
  const place = $derived(zone && !isUTC(zone) ? city(zone) : "UTC");
  const at = $derived.by(() => {
    const parts = new Intl.DateTimeFormat("en-GB", { hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZone: zone || "UTC" }).formatToParts(now);
    const n = (t: string) => Number(parts.find((p) => p.type === t)!.value);
    return { h: n("hour"), m: n("minute"), text: parts.map((p) => p.value).join("") };
  });

  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (form === null || busy) return;
    busy = true;
    failed = null;
    try {
      const n = must(await api.PUT("/v0/company", { body: { name: form.trim() } })).name;
      form = null;
      said = n ? "Your apps show it within a minute." : "Apps show their own name again.";
      moment.show("happy");
      await onchanged();
    } catch (err) {
      failed = err;
    } finally {
      busy = false;
    }
  }
</script>

{#if name !== undefined || zone !== undefined}
  <Section icon="home" title="Your company" statement={name || "What is it called?"}>
    <div class="row">
      {#if name !== undefined}
        {#if form !== null}
          <form class="plate" onsubmit={save}>
            <!-- svelte-ignore a11y_autofocus -->
            <input bind:value={form} maxlength="100" autocomplete="organization" placeholder="Mueller Bau GmbH" aria-label="The company's name" autofocus />
            <span><button class="b p sm" disabled={busy}>{busy ? "Saving …" : "Save"}</button><button type="button" class="b sm" onclick={() => (form = null)}>Cancel</button></span>
          </form>
        {:else}
          <button type="button" class="plate" class:no={!name} disabled={!admin} onclick={() => ((form = name ?? ""), (said = ""))} aria-label="The company's name: {name || 'not set'}{admin ? '. Change it' : ''}">
            <b>{name || "Your name here"}</b>{#if admin}<i><Icon name="tools" size={13} /></i>{/if}
          </button>
        {/if}
      {/if}
      {#if zone !== undefined}
        <svelte:element this={admin ? "a" : "div"} class="zone" href={admin ? "/updates" : undefined} aria-label="{at.text} {place}, the time zone{admin ? '. Change it' : ''}" role={admin ? undefined : "img"}>
          <svg viewBox="0 0 64 64" aria-hidden="true">
            <circle cx="32" cy="32" r="29" />
            {#each [0, 90, 180, 270] as r (r)}<path class="t" d="M32 7v5" transform="rotate({r} 32 32)" />{/each}
            <path d="M32 32V18" transform="rotate({(at.h % 12) * 30 + at.m / 2} 32 32)" /><path class="m" d="M32 32V11" transform="rotate({at.m * 6} 32 32)" />
          </svg>
          <span><b>{at.text}</b>{" "}<small>{place}</small></span>
        </svelte:element>
      {/if}
    </div>
    {#if said}<p class="said" role="status"><Icon name="check" size={14} />{said}</p>{/if}
    {#if failed}<Failure error={failed} />{/if}
  </Section>
{/if}

<style>
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: stretch;
    gap: var(--s3);
    margin-top: var(--s4);
  }
  .plate {
    position: relative;
    flex: 1 1 200px;
    display: grid;
    place-content: center;
    gap: 8px;
    min-height: 112px;
    padding: var(--s4);
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    text-align: center;
    cursor: pointer;
  }
  /* Its four screws. */
  .plate::before {
    content: "";
    position: absolute;
    inset: 8px;
    --s: radial-gradient(circle, var(--mute) 0 2px, transparent 2.5px);
    background:
      var(--s) 0 0 / 6px 6px no-repeat,
      var(--s) 100% 0 / 6px 6px no-repeat,
      var(--s) 0 100% / 6px 6px no-repeat,
      var(--s) 100% 100% / 6px 6px no-repeat;
    pointer-events: none;
  }
  .plate.no {
    color: var(--mute);
  }
  :global(:root[data-lv]) .plate:not(.no) {
    box-shadow: 0 0 44px -20px var(--g2), inset 0 1px color-mix(in oklch, var(--g2) 45%, transparent);
  }
  .plate:disabled {
    color: var(--ink);
    cursor: default;
  }
  .plate b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    overflow-wrap: anywhere;
  }
  .plate i {
    position: absolute;
    right: -8px;
    top: -8px;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 4px var(--surface);
  }
  .plate span {
    position: relative;
    display: flex;
    justify-content: center;
    gap: 6px;
  }
  input {
    position: relative;
    height: 36px;
    width: 100%;
    padding: 0 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--line);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    text-align: center;
    min-width: 0;
  }
  .zone {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-decoration: none;
  }
  a.zone:hover {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  svg {
    width: 72px;
    height: 72px;
  }
  circle,
  path {
    fill: none;
    stroke: var(--ink);
    stroke-width: 3;
    stroke-linecap: round;
  }
  circle {
    stroke: color-mix(in oklch, var(--ink) 14%, transparent);
    stroke-width: 2;
  }
  .m {
    stroke-width: 2;
  }
  .t {
    stroke: var(--mute);
    stroke-width: 1.5;
  }
  .zone b {
    display: block;
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    font-variant-numeric: tabular-nums;
  }
  .zone small {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .said {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
  }
</style>
