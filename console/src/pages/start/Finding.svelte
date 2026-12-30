<script lang="ts">
  // How the search of the knowledge finds things (E-483), for admins: what
  // it makes of a word, whether it has read everything, and the three ways
  // it can work, each with where the texts go and what it takes. Nothing
  // changes before the button is pressed: the arrow keys walk the choices.
  // Without memory to spare the admin is asked once: the cell is picked if its
  // model just fits, else the first provider that has one. A sheet over
  // Knowledge, the ways as the design's options are.
  import { ask } from "../../shell/ask.svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { bytes } from "../../lib/change";
  import { inWords } from "../../lib/failure";
  import { mark } from "../../lib/logos";
  import Failure from "../../lib/ui/Failure.svelte";
  import Message from "../../lib/ui/Message.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import { decimal } from "../../lib/text";

  type Search = components["schemas"]["KnowledgeSearch"];
  type Way = "cell" | "provider" | "off";
  let { search = $bindable(), onclose }: { search: Search; onclose: () => void } = $props();

  const wayOf = (with_: string): Way => (with_ === "cell" || with_ === "off" ? with_ : "provider");
  const now = $derived(wayOf(search.with));
  // A cause in a sentence is for the person; what a program answered stands under "What runs".
  const why = $derived(search.problem && /^\p{Lu}.*\.$/su.test(search.problem) && inWords(search.problem) === search.problem ? search.problem : "");
  // A provider that has no model for it is no choice, and named as such.
  const able = $derived(search.providers.filter((p) => p.has !== "no"));
  const unable = $derived(search.providers.filter((p) => p.has === "no").map((p) => p.name));
  const ready = $derived(search.providers.find((p) => p.has === "yes"));
  // The cell's own model comes first wherever it fits, if only just.
  // svelte-ignore state_referenced_locally
  let pick = $state<Way>(!search.decide ? wayOf(search.with) : !search.room ? "cell" : ready ? "provider" : "off");
  // svelte-ignore state_referenced_locally
  let provider = $state(search.providers.find((p) => search.with.startsWith(`${p.name}/`))?.name ?? ready?.name ?? able[0]?.name ?? "");
  // svelte-ignore state_referenced_locally
  let model = $state(wayOf(search.with) === "provider" ? search.with.slice(search.with.indexOf("/") + 1) : "");
  const chosen = $derived(search.providers.find((p) => p.name === provider));
  // Without a name the platform takes the provider's small model for this.
  const by = $derived(pick !== "provider" ? pick : model.trim() ? `${provider}/${model.trim()}` : provider);
  const unnamed = $derived(pick === "provider" && !model.trim() && chosen?.has !== "yes");
  // Words only while nobody chose lasts until the platform starts a model
  // by itself: an admin may say that it stays.
  const changed = $derived(by !== search.with || (by === "off" && !search.by));
  const host = $derived(chosen?.host ?? "");
  const dollars = (v: number) => (v < 0.01 ? "less than one US cent" : `about $${decimal(v, 2, true)}`);

  const again = () => void api.GET("/v0/knowledge-search").then((r) => (search = must(r))).catch((e: unknown) => (failed = e));
  let busy = $state(false);
  let failed = $state<unknown>("");
  async function use(e: SubmitEvent) {
    e.preventDefault();
    if (busy || !changed) return;
    busy = true;
    failed = "";
    try {
      search = must(await api.PUT("/v0/knowledge-search", { body: { by } }));
      // The model it found for itself is the one in use now.
      if (pick === "provider") model = search.with.slice(search.with.indexOf("/") + 1);
    } catch (err) {
      failed = err;
    } finally {
      busy = false;
    }
  }
</script>

<Sheet title="How the search finds things" icon="search" mid asks={false} {onclose}>
  <p class="sh-p">For everyone who searches the knowledge, and for their assistants and the agents.</p>
  <!-- What a search for "sick leave" finds, so nobody has to know how. -->
  <figure class:words={pick === "off"}>
    <span class="typed"><Icon name="search" size={14} />sick leave</span>
    <ul>
      <li><Icon name="check" size={14} /><span><b>Form for sick leave</b><small>has the words</small></span></li>
      <li class="meant"><Icon name={pick === "off" ? "x" : "check"} size={14} /><span><b lang="de">Abwesenheit: bis neun Uhr melden</b><small>{pick === "off" ? "is not found: it has other words" : "means the same, in other words or another language"}</small></span></li>
    </ul>
  </figure>

  <div class="state" role={search.problem ? undefined : "status"}>
    {#if search.problem}
      <Message title="The search does not find everything right now" mood="sorry" broke>
        {#snippet says()}{#if why}<p>{why}</p>{/if}<p>It finds words, and by meaning only what it has read so far.</p>{/snippet}
      </Message>
      <p>It tries again by itself. {now === "provider" ? "If it stays like this, look at the provider and the budget on AI, or let the cell read the texts itself." : "If it stays like this, look at the machines: the model needs memory and the internet once, to download."}</p>
    {:else if search.state === "on"}
      <p><b>It finds by meaning.</b> It has read everything, and reads what is new or changed within a minute.{#if now === "provider"}{" "}What it costs counts on <a class="lk" href="/ai">AI</a>.{/if}</p>
    {:else if search.state === "reading"}
      <p><b>It is reading: {search.read}%.</b> What it has not read yet is found by its words.</p>
      <Bar pct={Math.max(1, search.read)} label="{search.read}% read" />
    {:else if search.state === "starting"}
      <p><b>{now === "cell" ? "Its model is on the way." : "It is getting ready."}</b> {now === "cell" ? (search.room ? `It waits for memory: ${search.room}.` : "The cell downloads it once, about 140 MB.") : ""} Until then the search finds words.</p>
    {:else if search.decide}
      <p><b>It finds words only.</b> To find by meaning, something has to read the texts once, and no machine of the cell has the memory to spare. {#if !search.room}So you decide: its model just fits on {search.machine}, {ready ? "a provider reads them, " : ""}or nobody does.{:else if ready}So you decide: a provider reads them, or nobody does.{:else}Two things would turn it on: a machine with {bytes(3 * search.memory)} of memory free, then it starts by itself; or a model provider that can do this{unable.length ? `, which ${unable.join(" and ")} cannot` : ""}.{/if}</p>
    {:else}
      <p><b>It finds words only.</b> {search.by === "" ? "It starts to understand meaning by itself once people or apps have shared something and a machine has plenty of memory free." : ""}</p>
    {/if}
  </div>

  <form class="frm" onsubmit={use}>
    <fieldset>
      <legend>Who reads the texts</legend>
      <label class="way" class:on={pick === "cell"}>
        <input type="radio" name="way" value="cell" bind:group={pick} />
        <span class="mt neu"><Icon name="server" /></span>
        <span class="nm">This cell<small>A small model on your own machine. No text leaves the cell.</small>
          {#if search.room}<small class="bad">No room right now: {search.room}. It would start as soon as there is.</small>
          {:else}<small>Takes {bytes(search.memory)} of memory{#if search.machine}; {search.machine} has {bytes(search.free)} free{/if}.</small>{/if}
        </span>
      </label>
      <label class="way" class:on={pick === "provider"} class:closed={!able.length}>
        <input type="radio" name="way" value="provider" bind:group={pick} disabled={!able.length} />
        {#if provider}<AppIcon title={provider} mark={mark([provider])} size={24} />{:else}<span class="mt neu"><Icon name="globe" /></span>{/if}
        <span class="nm">A provider
          {#if able.length}
            <small>The text of every entry goes to {host || "the provider"}, and so does every search. Takes no memory here.</small>
            {#if chosen?.cost != null}<small>Reading everything there is now costs {dollars(chosen.cost)}, with a small model it has for this.</small>{/if}
          {:else}<small>{#if unable.length}{unable.join(" and ")} {unable.length > 1 ? "have" : "has"} no model for this. Many others do: <a class="lk" href="/ai">add one on AI</a>.{:else}There is no AI yet. <button type="button" class="lk" onclick={() => ask.connect(again)}>Connect one</button>{/if}</small>{/if}
        </span>
      </label>
      {#if pick === "provider"}
        <div class="model">
          {#if able.length > 1}<label>Provider<select bind:value={provider} onchange={() => (model = "")}>{#each able as p (p.name)}<option value={p.name}>{p.name}</option>{/each}</select></label>{/if}
          {#snippet name()}
            <label>Its model for embeddings
              <input bind:value={model} required={chosen?.has !== "yes"} maxlength="150" list="embedders" placeholder={chosen?.models[0] ?? "as the provider names it"} autocomplete="off" spellcheck="false" />
              <small>{chosen?.has === "yes" ? "Empty: the cheapest one that knows what German and English texts have in common." : chosen?.problem ? `Its list of models is not there: ${chosen.problem}.` : "Its list of models does not say which one does this: its documentation does."}</small>
            </label>
          {/snippet}
          {#if chosen?.has === "yes"}<details open={now === "provider"}><summary class="lk">Name the model yourself</summary>{@render name()}</details>{:else}{@render name()}{/if}
          <datalist id="embedders">{#each chosen?.models ?? [] as m (m)}<option value={m}></option>{/each}</datalist>
        </div>
      {/if}
      <label class="way" class:on={pick === "off"}>
        <input type="radio" name="way" value="off" bind:group={pick} />
        <span class="mt neu"><Icon name="search" /></span>
        <span class="nm">Nobody, find words only<small>Finds entries that have the words one types. Nothing runs for it.</small></span>
      </label>
    </fieldset>
    {#if failed}<Failure error={failed} doing="changing how the search finds things" />{/if}
    {#if changed}
      <div class="acts">
        <button type="submit" class="b p" disabled={busy || unnamed}>{busy ? (pick === "provider" && !model.trim() ? "Trying its models" : "One moment") : pick === "provider" ? `Send the texts to ${host || provider}` : pick === "cell" ? "Let the cell read them" : "Find words only"}</button>
        <small>{pick === "off" ? "It stays so until you choose another way." : "It reads everything once; the search keeps working meanwhile."}</small>
      </div>
    {/if}
  </form>

  <details class="raw">
    <summary>What runs</summary>
    <dl>
      <dt>In use</dt><dd class="mono">{search.with === "cell" ? search.model : search.with === "off" ? "none" : search.with}</dd>
      <dt>Chosen by</dt><dd>{search.by ? "an admin" : "the platform"}</dd>
      <dt>The cell's model</dt><dd><span class="mono">{search.model}</span>, open (MIT), more than 100 languages</dd>
      {#if search.problem && !why}<dt>What it said</dt><dd class="mono">{search.problem}</dd>{/if}
    </dl>
  </details>
</Sheet>

<style>
  p {
    margin: 0;
  }
  figure {
    display: grid;
    gap: 2px;
    margin: var(--s3) 0 var(--s4);
    padding: var(--s3) var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .typed {
    justify-self: start;
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 14px;
    border-radius: var(--r-pill);
    background: var(--surface);
    font-size: var(--t-sm);
  }
  figure ul {
    margin: 0 0 0 15px;
    padding: 10px 0 0;
    border-left: 1px solid var(--line);
    list-style: none;
  }
  figure li {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 4px 0 4px 16px;
    color: var(--ok);
    font-size: var(--t-sm);
  }
  figure li :global(svg) {
    flex: none;
    margin-top: 3px;
  }
  figure li span {
    display: grid;
    color: var(--ink);
  }
  figure b {
    font-weight: 500;
  }
  figure small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .words .meant,
  .words .meant b {
    color: var(--mute);
  }
  .words .meant b {
    text-decoration: line-through;
  }
  .state {
    display: grid;
    gap: 8px;
    margin-bottom: var(--s4);
    font-size: var(--t-sm);
    color: var(--t2);
    line-height: 1.45;
  }
  .state b {
    color: var(--ink);
  }
  legend {
    font-weight: 600;
    color: var(--ink);
  }
  .frm .way {
    position: relative;
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    align-items: start;
    gap: 12px;
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--ink);
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .way > :global(:nth-child(2)) {
    justify-self: center;
  }
  .way.on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .way.closed {
    cursor: default;
  }
  .way > input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
  .way:has(input:focus-visible) {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .nm {
    display: grid;
    gap: 2px;
    font-weight: 600;
  }
  .nm small {
    font-weight: 400;
  }
  .model {
    display: grid;
    gap: 8px;
    padding: 4px 0 4px 44px;
  }
  .model summary {
    cursor: pointer;
    font-size: var(--t-cap);
  }
  .acts {
    align-items: center;
  }
  .raw {
    margin-top: var(--s4);
    font-size: var(--t-sm);
  }
  .raw summary {
    cursor: pointer;
    color: var(--link);
  }
  dl {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 4px 16px;
    margin: 8px 0 0;
    font-size: var(--t-cap);
  }
  dt {
    color: var(--mute);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
</style>
