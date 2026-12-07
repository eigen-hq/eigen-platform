<script module lang="ts">
  import { api, must } from "../lib/api/client";
  import { browserZone, isUTC } from "../lib/zone";

  let adopted: Promise<void> | undefined;
  /**
   * The cell takes the time zone of the first admin's browser, without
   * asking them (E-416): once a page load, on whichever page they open,
   * while none is set. A browser that says UTC (servers, privacy browsers)
   * says nothing about where the company is; the next admin's sets it.
   */
  export function adoptZone(): Promise<void> {
    return (adopted ??= (async () => {
      const zone = browserZone();
      if (isUTC(zone)) return;
      try {
        const win = must(await api.GET("/v0/update-settings"));
        if (!win.timeZone) must(await api.PUT("/v0/update-settings", { body: { timeZone: zone } }));
      } catch (e) {
        // Nobody asked for it: the window stays in UTC, and Updates on the
        // Apps page shows it and lets an admin pick the zone.
        console.warn("could not set the cell's time zone to the browser's", e);
      }
    })());
  }
</script>

<script lang="ts">
  // The cell's update window (E-380) in the cell's time zone, where the
  // company is (E-416): apps that update by themselves take the catalog's
  // new versions in it. Below it, whether a company app's new builds from
  // the repository it follows apply themselves (E-385).
  import type { components } from "../lib/api/schema";
  import { clockIn, describe, find, span, zones, zoneTime } from "../lib/zone";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";
  import Tag from "../lib/ui/Tag.svelte";

  let { admin }: { admin: boolean } = $props();
  let win = $state<components["schemas"]["UpdateSettings"] | null>(null);
  let failed = $state("");
  let editing = $state(false);
  let saving = $state(false);
  let start = $state(1);
  let hours = $state(4);
  let zone = $state("UTC");
  let query = $state("");

  $effect(() => {
    // An admin's first visit sets the zone before the window is shown.
    (admin ? adoptZone() : Promise.resolve()).then(() => api.GET("/v0/update-settings")).then(
      (r) => (win = must(r)),
      (e) => (failed = e instanceof Error ? e.message : String(e)),
    );
  });

  const shown = $derived(win ? span(win.start, win.hours, win.timeZone) : null);
  const preview = $derived(span(start, hours || 1, zone));
  const mine = browserZone();
  // Typing searches every zone; before that the list offers the zone set
  // and the browser's.
  const typed = $derived(editing && query.trim() !== "");
  const matches = $derived(typed ? find(zones(), query) : []);
  const rows = $derived(typed ? matches.slice(0, 40) : [...new Set([zone, ...(isUTC(mine) ? [] : [mine])])].map((id) => describe(id)));
  const hint = $derived(
    typed && !matches.length
      ? "No time zone is named so. Type the nearest large city in the same time zone, as Berlin for Munich or Los Angeles for Seattle."
      : matches.length > rows.length
        ? `${matches.length - rows.length} more: keep typing.`
        : typed
          ? ""
          : "Type a city to find its time zone. The update window, the daily mail to IT and the warnings before a personal app goes use it.",
  );

  // Enter in the search picks the first zone found instead of saving the
  // form with the one picked before.
  function pickFirst(e: KeyboardEvent) {
    if (e.key !== "Enter" || !typed) return;
    e.preventDefault();
    const first = matches[0];
    if (first) {
      zone = first.id;
      query = "";
    }
  }
  function edit() {
    if (!win) return;
    start = win.start;
    hours = win.hours;
    zone = win.timeZone || (isUTC(mine) ? "UTC" : mine);
    query = "";
    failed = "";
    editing = true;
  }
  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (saving) return;
    saving = true;
    failed = "";
    try {
      win = must(await api.PUT("/v0/update-settings", { body: { start, hours, timeZone: zone } }));
      editing = false;
    } catch (err) {
      failed = err instanceof Error ? err.message : String(err);
    } finally {
      saving = false;
    }
  }
  async function setSource(v: "apply" | "wait") {
    failed = "";
    try {
      win = must(await api.PUT("/v0/update-settings", { body: { sourceUpdates: v } }));
    } catch (err) {
      failed = err instanceof Error ? err.message : String(err);
    }
  }
</script>

{#if win && shown}
  <section class="sec" aria-labelledby="h-updates">
    <div class="sec-head">
      <h2 id="h-updates">Updates</h2>
      <span>One try a night for each app</span>
    </div>
    <div class="keep">
      <Icon name="clock" size={16} />
      <span>
        Apps update {shown.night ? "at night, " : ""}<strong>{shown.there}</strong>{#if shown.yours}{" "}<span class="yours">({shown.yours})</span>{/if}. Those that update by
        themselves take the catalog's new versions then: each update backs the app up first, does nothing if that fails, and puts the backup back if the app is not healthy after
        it.
      </span>
      {#if admin}<Button kind="outline" size="sm" onclick={edit}>Change</Button>{/if}
    </div>
    <div class="keep">
      <Icon name="code" size={16} />
      <span>
        {win.sourceUpdates === "apply" ? "A company app's new build from the repository it follows applies by itself, any time of day:" : "A company app's new build from the repository it follows waits for an admin:"}
        a backup first, and the backup back if the app is not healthy. A new app, more access, outbound ports and more storage always wait for an admin. An app's own choice on its page wins.
      </span>
      {#if admin}
        <Segmented
          label="New builds of company apps"
          value={win.sourceUpdates}
          onpick={setSource}
          options={[
            ["wait", "Wait for an admin"],
            ["apply", "Apply by themselves"],
          ]}
        />
      {/if}
    </div>
    {#if failed && !editing}<p class="fail" role="alert">{failed}</p>{/if}
  </section>
{:else if failed && !editing}
  <p class="fail" role="alert">{failed}</p>
{/if}

{#if editing}
  <Drawer title="When apps update" subtitle="Pick hours when nobody needs the apps: each one is away for a minute or two while it updates." onclose={() => (editing = false)}>
    <form onsubmit={save}>
      <fieldset class="zones">
        <legend>Where your company is</legend>
        <label class="search">
          <Icon name="search" size={16} />
          <input type="search" bind:value={query} placeholder="Search a city or time zone, e.g. New York" aria-label="Search a city or time zone" autocomplete="off" spellcheck="false" onkeydown={pickFirst} />
        </label>
        {#each rows as z (z.id)}
          <label class="zone" class:on={zone === z.id}>
            <input type="radio" name="zone" value={z.id} bind:group={zone} />
            <span class="name">
              <strong>{z.city}</strong>
              <small>{[z.region, z.name].filter(Boolean).join(" · ")}</small>
            </span>
            {#if z.id === mine}<Tag>Your browser</Tag>{/if}
            <span class="now" title="The time there now">{clockIn(z.id)}</span>
          </label>
        {/each}
        <p class="hint" aria-live="polite">{hint}</p>
      </fieldset>
      <div class="hours">
        <label class="field"
          >Starts at, {zoneTime(zone)}
          <select bind:value={start}>
            {#each Array.from({ length: 24 }, (_, h) => h) as h (h)}<option value={h}>{String(h).padStart(2, "0")}:00</option>{/each}
          </select>
        </label>
        <label class="field">For how many hours<input type="number" min="1" max="24" step="1" required bind:value={hours} /></label>
      </div>
      <p class="preview">
        <Icon name="clock" size={16} />
        <span
          >Apps update {preview.night ? "at night, " : ""}<strong>{preview.there}</strong>{#if preview.yours}{" "}({preview.yours}){/if}, through daylight saving.</span
        >
      </p>
      {#if failed}<p class="fail" role="alert">{failed}</p>{/if}
      <div><Button type="submit" size="lg" disabled={saving}>Save</Button></div>
    </form>
  </Drawer>
{/if}

<style>
  .keep {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 24px;
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-line);
    background: var(--color-surface);
  }
  .keep + .keep {
    margin-top: 8px;
  }
  .keep > span {
    flex: 1 1 240px;
  }
  .yours {
    color: var(--color-muted);
  }
  @media (max-width: 640px) {
    .keep {
      flex-wrap: wrap;
    }
  }
  .keep strong,
  .preview strong {
    font-weight: 500;
  }
  form {
    display: grid;
    gap: 20px;
  }
  .zones {
    display: grid;
    gap: 8px;
    margin: 0;
    padding: 0;
    border: 0;
    min-width: 0;
  }
  .zones legend {
    padding: 0;
    margin-bottom: 8px;
    font-size: 13px;
    color: var(--color-text);
  }
  .search {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 40px;
    padding: 0 12px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
    background: var(--color-surface);
    color: var(--color-muted);
  }
  .search:focus-within {
    outline: 2px solid var(--color-agent);
    outline-offset: -1px;
  }
  .search input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: 0;
    background: none;
    color: var(--color-ink);
    font-size: 14px;
  }
  .zone {
    position: relative;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 14px;
    cursor: pointer;
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .zone.on {
    box-shadow: 0 0 0 2px var(--color-ink);
  }
  .zone input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
  .zone:has(input:focus-visible) {
    outline: 2px solid var(--color-agent);
    outline-offset: 2px;
  }
  .name {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 2px;
  }
  .name strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  .name small,
  .hint {
    font-size: 12px;
    color: var(--color-muted);
  }
  .now {
    font-family: var(--font-mono);
    font-size: 13px;
    color: var(--color-text);
  }
  .hint {
    margin: 0;
  }
  .hours {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
  }
  @media (max-width: 480px) {
    .hours {
      grid-template-columns: 1fr;
    }
  }
  .preview {
    display: flex;
    gap: 10px;
    margin: 0;
    padding: 12px 14px;
    border-radius: var(--radius-box);
    background: var(--color-tile);
    color: var(--color-text);
    font-size: 13px;
    line-height: 1.5;
  }
  .preview :global(svg) {
    flex: none;
    margin-top: 2px;
  }
</style>
