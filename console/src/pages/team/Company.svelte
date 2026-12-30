<script lang="ts">
  // The company itself (E-544, E-416, E-1130): the plate at its door with the
  // name apps show, the clock mails and the update window go by, and the
  // language new people are greeted in. The zone is set where the update
  // window is.
  import { api, must } from "../../lib/api/client";
  import { LANGUAGE, LANGUAGES, type Language } from "../../lib/languages";
  import { whenAt } from "../../lib/time";
  import { city, clockIn, isUTC } from "../../lib/zone";
  import Failure from "../../lib/ui/Failure.svelte";
  import { moment } from "../../shell/moment.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Clock from "../../ds/viz/Clock.svelte";
  import Notice from "../../lib/ui/Notice.svelte";

  let { name, language, admin, onchanged }: { name?: string; language?: Language; admin: boolean; onchanged: () => Promise<void> } = $props();
  // Read once somebody opens this. Without an answer its clock is left out: the update page says why.
  let zone = $state<string>();
  void api.GET("/v0/update-settings").then((r) => (zone = r.data?.timeZone));
  let form = $state<string | null>(null);
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let said = $state("");

  let now = $state(Date.now());
  $effect(() => {
    const t = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(t);
  });
  const place = $derived(zone && !isUTC(zone) ? city(zone) : "UTC");
  const at = $derived(clockIn(zone ?? "", new Date(now)));

  // Apps that run take it on at night: it restarts them (E-1247).
  async function put(body: { name: string; language?: Language }, done: (from?: string) => string) {
    if (busy) return;
    busy = true;
    failed = null;
    try {
      said = done(must(await api.PUT("/v0/company", { body })).appsFrom);
      moment.show("happy");
      await onchanged();
    } catch (err) {
      failed = err;
    } finally {
      busy = false;
    }
  }
  function save(e: SubmitEvent) {
    e.preventDefault();
    if (form === null) return;
    const n = form.trim();
    void put({ name: n }, (from) => {
      form = null;
      const wait = from && `It starts them anew, so I wait until ${whenAt(from)}, when nobody works in them.`;
      return n ? (wait ? `Saved. Your apps show it soon. ${wait}` : "Your apps show it within a minute.") : wait ? `Saved. Your apps show their own name again soon. ${wait}` : "Apps show their own name again.";
    });
  }
  const speak = (l: Language) => void put({ name: name ?? "", language: l }, () => `Done. The next invite is in ${LANGUAGE[l]}.`);
</script>

{#if name !== undefined}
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
        <svelte:element this={admin ? "a" : "div"} class="zone" href={admin ? "/updates" : undefined} aria-label="{at} {place}, the time zone{admin ? '. Change it' : ''}" role={admin ? undefined : "img"}>
          <Clock {now} {zone} size={80} />
          <span><b>{at}</b>{" "}<small>{place}</small></span>
        </svelte:element>
      {/if}
    </div>
    {#if name !== undefined && (language || admin)}
      <div class="tongue">
        <span><b>{language ? `I greet new people in ${LANGUAGE[language]}.` : "I greet new people in English."}</b> <small>Then everyone in the language they read.</small></span>
        {#if admin}<Seg label="The language new people are greeted in" options={LANGUAGES} bind:value={() => language ?? "en", speak} />{/if}
      </div>
    {/if}
    {#if said}<Notice>{said}</Notice>{/if}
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
    border: 1px solid var(--edge);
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
  .tongue {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s3) var(--s4);
    margin-top: var(--s3);
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .tongue > span:first-child {
    flex: 1 1 200px;
    display: grid;
    gap: 2px;
  }
  .tongue b {
    font-weight: 500;
  }
  .tongue small {
    font-size: var(--t-sm);
    color: var(--mute);
  }
</style>
