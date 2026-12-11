<script lang="ts">
  // How the search of the knowledge finds things (E-483), for admins: what
  // it makes of a word, whether it has read everything, and the three ways
  // it can work, each with where the texts go and what it takes. Nothing
  // changes before the button is pressed: the arrow keys walk the choices.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { bytes } from "../lib/change";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";

  type Search = components["schemas"]["KnowledgeSearch"];
  type Way = "cell" | "provider" | "off";
  let { search = $bindable(), onclose }: { search: Search; onclose: () => void } = $props();

  const wayOf = (with_: string): Way => (with_ === "cell" || with_ === "off" ? with_ : "provider");
  const now = $derived(wayOf(search.with));
  // svelte-ignore state_referenced_locally
  let pick = $state<Way>(wayOf(search.with));
  // svelte-ignore state_referenced_locally
  let provider = $state(search.providers.find((p) => search.with.startsWith(`${p.name}/`))?.name ?? search.providers[0]?.name ?? "");
  // svelte-ignore state_referenced_locally
  let model = $state(wayOf(search.with) === "provider" ? search.with.slice(search.with.indexOf("/") + 1) : "");
  const by = $derived(pick === "provider" ? `${provider}/${model.trim()}` : pick);
  // Words only while nobody chose lasts until the platform starts a model
  // by itself: an admin may say that it stays.
  const changed = $derived(by !== search.with || (by === "off" && !search.by));
  const host = $derived(search.providers.find((p) => p.name === provider)?.host ?? "");

  let busy = $state(false);
  let failed = $state("");
  async function use(e: SubmitEvent) {
    e.preventDefault();
    if (busy || !changed) return;
    busy = true;
    failed = "";
    try {
      search = must(await api.PUT("/v0/knowledge-search", { body: { by } }));
    } catch (err) {
      failed = err instanceof Error ? err.message : String(err);
    } finally {
      busy = false;
    }
  }
</script>

<Drawer title="How the search finds things" subtitle="For everyone who searches the knowledge, and for their assistants and the agents" {onclose}>
  <div class="all">
    <!-- What a search for "sick leave" finds, so nobody has to know how. -->
    <figure class:words={pick === "off"}>
      <span class="typed"><Icon name="search" size={14} />sick leave</span>
      <ul>
        <li><Icon name="check" size={14} stroke={2} /><span><strong>Form for sick leave</strong><small>has the words</small></span></li>
        <li class="meant"><Icon name={pick === "off" ? "x" : "check"} size={14} stroke={2} /><span><strong lang="de">Abwesenheit: bis neun Uhr melden</strong><small>{pick === "off" ? "is not found: it has other words" : "means the same, in other words or another language"}</small></span></li>
      </ul>
    </figure>

    <div class="state" class:bad={!!search.problem} role="status">
      {#if search.problem}
        <p><strong>It finds words, and by meaning only what it has read so far.</strong> {search.problem}</p>
        <p>It tries again by itself. {now === "provider" ? "If it stays like this, check the provider under Organization, or let the cell read the texts itself." : "If it stays like this, look at the machines: the model needs memory and the internet once, to download."}</p>
      {:else if search.state === "on"}
        <p><strong>It finds by meaning.</strong> It has read everything, and reads what is new or changed within a minute.</p>
      {:else if search.state === "reading"}
        <p><strong>It is reading: {search.read}%.</strong> What it has not read yet is found by its words.</p>
        <span class="track" aria-hidden="true"><span style:width="{Math.max(2, search.read)}%"></span></span>
      {:else if search.state === "starting"}
        <p><strong>{now === "cell" ? "Its model is on the way." : "It is getting ready."}</strong> {now === "cell" ? (search.room ? `It waits for memory: ${search.room}.` : "The cell downloads it once, about 140 MB.") : ""} Until then the search finds words.</p>
      {:else}
        <p><strong>It finds words only.</strong> {search.by === "" ? "It starts to understand meaning by itself once people or apps have shared something and a machine has plenty of memory free." : ""}</p>
      {/if}
    </div>

    <form onsubmit={use}>
      <fieldset>
        <legend>Who reads the texts</legend>
        <label class:on={pick === "cell"}>
          <input type="radio" name="way" value="cell" bind:group={pick} />
          <span class="mark"><Icon name="cell" size={18} /></span>
          <span class="what">
            <strong>This cell</strong>
            <span>A small model on your own machine. No text leaves the cell.</span>
            {#if search.room}<small class="warn">No room right now: {search.room}. It would start as soon as there is.</small>
            {:else}<small>Takes {bytes(search.memory)} of memory{#if search.machine}; {search.machine} has {bytes(search.free)} free{/if}.</small>{/if}
          </span>
        </label>
        <label class:on={pick === "provider"} class:closed={!search.providers.length}>
          <input type="radio" name="way" value="provider" bind:group={pick} disabled={!search.providers.length} />
          <span class="mark">{#if provider}<Logo keys={[provider]} icon="globe" size={20} title={provider} />{:else}<Icon name="globe" size={18} />{/if}</span>
          <span class="what">
            <strong>A provider</strong>
            {#if search.providers.length}<span>The text of every entry goes to {host || "the provider"}, and so does every search. Takes no memory here.</span>
            {:else}<span>None of the cell's providers can do this. One with an OpenAI-compatible API can: <a href="/organization#h-models">add it under Organization</a>.</span>{/if}
          </span>
        </label>
        {#if pick === "provider"}
          <div class="model">
            {#if search.providers.length > 1}<label>Provider<select bind:value={provider}>{#each search.providers as p (p.name)}<option value={p.name}>{p.name}</option>{/each}</select></label>{/if}
            <label>Its model for embeddings<input bind:value={model} required maxlength="150" placeholder="as the provider names it, such as mistral-embed" autocomplete="off" spellcheck="false" /></label>
          </div>
        {/if}
        <label class:on={pick === "off"}>
          <input type="radio" name="way" value="off" bind:group={pick} />
          <span class="mark"><Icon name="search" size={18} /></span>
          <span class="what"><strong>Nobody, find words only</strong><span>Finds entries that have the words one types. Nothing runs for it.</span></span>
        </label>
      </fieldset>
      {#if failed}<p class="fail" role="alert">{failed}</p>{/if}
      {#if changed}
        <div class="apply">
          <Button type="submit" disabled={busy || (pick === "provider" && !model.trim())}>{busy ? "One moment" : pick === "provider" ? `Send the texts to ${host || provider}` : pick === "cell" ? "Let the cell read them" : "Find words only"}</Button>
          <p>{pick === "off" ? "It stays so until you choose another way." : "It reads everything once; the search keeps working meanwhile."}</p>
        </div>
      {/if}
    </form>

    <details>
      <summary>What runs</summary>
      <dl>
        <dt>In use</dt><dd class="mono">{search.with === "cell" ? search.model : search.with === "off" ? "none" : search.with}</dd>
        <dt>Chosen by</dt><dd>{search.by ? "an admin" : "the platform"}</dd>
        <dt>The cell's model</dt><dd><span class="mono">{search.model}</span>, open (MIT), more than 100 languages</dd>
      </dl>
    </details>
  </div>
</Drawer>

<style>
  .all {
    display: grid;
    gap: 24px;
  }
  p {
    margin: 0;
  }
  figure {
    display: grid;
    gap: 2px;
    margin: 0;
    padding: 18px 20px;
    border-radius: var(--radius-panel);
    background: var(--color-tile);
  }
  .typed {
    justify-self: start;
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 14px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
    background: var(--color-surface);
    color: var(--color-ink);
  }
  figure ul {
    margin: 0 0 0 15px;
    padding: 12px 0 0;
    border-left: 1px solid var(--color-line);
    list-style: none;
  }
  figure li {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 5px 0 5px 18px;
    color: var(--color-ok-ink, var(--color-ink));
  }
  figure li :global(svg) {
    flex: none;
    margin-top: 3px;
  }
  figure li span {
    display: grid;
    color: var(--color-ink);
  }
  figure strong {
    font-weight: 500;
  }
  figure small {
    color: var(--color-muted);
    font-size: 12.5px;
  }
  .words .meant,
  .words .meant strong {
    color: var(--color-muted);
  }
  .words .meant strong {
    text-decoration: line-through;
  }
  .state {
    display: grid;
    gap: 8px;
    color: var(--color-text);
  }
  .state strong {
    color: var(--color-ink);
    font-weight: 550;
  }
  .state.bad {
    padding: 12px 16px;
    border-radius: var(--radius-control);
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
    overflow-wrap: anywhere;
  }
  .state.bad strong {
    color: inherit;
  }
  .track {
    height: 5px;
    border-radius: 3px;
    background: var(--color-track);
    overflow: hidden;
  }
  .track span {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--color-ok-dot);
    transition: width 0.4s ease;
  }
  fieldset {
    display: grid;
    gap: 8px;
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    margin-bottom: 10px;
    padding: 0;
    font-size: 14px;
    font-weight: 550;
  }
  fieldset > label {
    position: relative;
    display: flex;
    gap: 14px;
    padding: 14px 16px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
    cursor: pointer;
  }
  fieldset > label:hover {
    background: var(--color-hover);
  }
  fieldset > label.on {
    border-color: var(--color-ink);
    box-shadow: 0 0 0 1px var(--color-ink);
  }
  fieldset > label.closed {
    cursor: default;
    background: none;
  }
  fieldset > label > input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
  fieldset > label:has(input:focus-visible) {
    outline: 2px solid var(--color-agent);
    outline-offset: 2px;
  }
  .mark {
    flex: none;
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    color: var(--color-text);
  }
  .what {
    display: grid;
    gap: 3px;
    color: var(--color-text);
    font-size: 13.5px;
    line-height: 1.5;
  }
  .what strong {
    color: var(--color-ink);
    font-size: 14.5px;
    font-weight: 550;
  }
  .what small {
    color: var(--color-muted);
    font-size: 12.5px;
  }
  .what small.warn {
    color: var(--color-warn-text);
  }
  .what a {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .model {
    display: flex;
    flex-wrap: wrap;
    gap: 12px;
    padding: 2px 0 8px;
  }
  .model label {
    flex: 1 1 160px;
    display: grid;
    gap: 6px;
    font-size: 13px;
  }
  .model label:last-child {
    flex-grow: 3;
  }
  .model input,
  .model select {
    width: 100%;
    height: 38px;
    padding: 0 12px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
    background: var(--color-surface);
    color: var(--color-ink);
    font: inherit;
    font-size: 14px;
  }
  .apply {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 16px;
    margin-top: 16px;
  }
  .apply p {
    flex: 1 1 220px;
    color: var(--color-muted);
    font-size: 12.5px;
  }
  form .fail {
    margin-top: 12px;
    overflow-wrap: anywhere;
  }
  summary {
    color: var(--color-text);
    font-size: 13px;
    cursor: pointer;
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 6px 18px;
    margin: 12px 0 0;
    font-size: 13px;
  }
  dt {
    color: var(--color-muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
</style>
