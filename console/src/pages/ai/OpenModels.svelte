<script lang="ts">
  // Which open model the cell runs itself (E-1560): the ones that work on its
  // machines, the best fitting one picked already, or any other by the link
  // to its page. What it needs is worked out; nobody types a file or a size.
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { modelLogo } from "../../lib/aimodels";
  import { bytes } from "../../lib/change";
  import { mark } from "../../lib/logos";
  import { quantity } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import Message from "../../lib/ui/Message.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { Grow } from "../storage/grow.svelte";
  import GrowSheet from "../storage/GrowSheet.svelte";

  type OpenModel = components["schemas"]["OpenModel"];
  let { picked = $bindable(), start = "", fresh = false, disabled = false }: { picked?: OpenModel; /** The one picked first, by name. */ start?: string; /** Leaves out what runs already. */ fresh?: boolean; disabled?: boolean } = $props();
  const id = $props.id();

  let known = $state<OpenModel[] | null>(null);
  let failed = $state<unknown>(null);
  /** The one behind the link, once it is found. */
  let other = $state<OpenModel | null>(null);
  let link = $state("");
  let linking = $state(false);
  let finding = $state(false);
  let lost = $state<unknown>(null);

  const list = $derived((known ?? []).filter((m) => !fresh || !m.running));
  const best = $derived(list.find((m) => m.recommended) ?? list[0]);
  async function load() {
    try {
      known = must(await api.GET("/v0/models/open"));
      failed = null;
      if (!picked) picked = list.find((m) => m.name === start) ?? best;
      else if (picked !== other) picked = list.find((m) => m.name === picked!.name) ?? best;
      if (fresh && !list.length) linking = true;
    } catch (e) {
      failed = e;
    }
  }
  void untrack(() => load());
  const grow = new Grow(() => void load());

  async function find() {
    if (!link.trim() || finding) return;
    finding = true;
    lost = null;
    try {
      other = must(await api.GET("/v0/models/open", { params: { query: { link: link.trim() } } }))[0] ?? null;
      // One the list has already is picked there, not shown twice.
      const same = list.find((m) => m.file === other?.file);
      if (same) other = null;
      if (same ?? other) picked = (same ?? other)!;
    } catch (e) {
      lost = e;
    } finally {
      finding = false;
    }
  }
  const all = $derived(other ? [...list, other] : list);
  const room = (m: OpenModel) => (m.running ? "Runs here" : m.copies === undefined ? "" : m.copies ? "Fits" : "No room now");
  const tight = $derived(!!picked && !picked.running && picked.copies === 0);
  const smaller = $derived(best && best !== picked && best.copies ? best : undefined);
</script>

{#if failed}<Failure error={failed} doing="loading the open models" onretry={load} />{/if}
{#if known}
  <div class="models" role="radiogroup" aria-label="Which model">
    {#each all as m (m.file)}
      <label class:on={picked === m}>
        <input type="radio" name={id} checked={picked === m} onchange={() => (picked = m)} {disabled} />
        <AppIcon title={m.title} mark={mark(modelLogo(m.name))} size={36} />
        <span class="t">
          <b>{m.title}{#if m.recommended}<em>Recommended</em>{/if}</b>
          {#if m.says}<small>{m.says}</small>{:else}<small>From {m.maker || "its own server"}{m.license ? `, license ${m.license}` : ""}. I have not tried this one.</small>{/if}
          <small class="need">{quantity(m.memory)} of memory, {bytes(m.size)} to download{#if room(m)}<i class:none={!m.running && m.copies === 0}>{room(m)}</i>{/if}</small>
        </span>
      </label>
    {/each}
  </div>
  {#if linking}
    <div class="link">
      <label>Link to the model's page
        <input type="url" bind:value={link} {disabled} autocomplete="off" placeholder="https://huggingface.co/google/gemma-4-E4B-it" onkeydown={(e) => e.key === "Enter" && (e.preventDefault(), void find())} onpaste={() => setTimeout(find)} />
      </label>
      <button type="button" class="b" disabled={disabled || finding || !link.trim()} onclick={find}>{finding ? "Looking …" : "Find it"}</button>
    </div>
    {#if lost}<Failure error={lost} doing="finding an open model by its link" />{/if}
  {:else}
    <button type="button" class="lk more" onclick={() => (linking = true)}><Icon name="search" size={14} />Another model, by its link</button>
  {/if}
  {#if tight && picked}
    <Message title="No machine has {quantity(picked.memory)} free for {picked.title}." mood="ask">
      {#snippet says()}<p>{smaller ? `${smaller.title} fits now. ` : ""}If you take this one anyway, it waits and starts by itself once there is room.</p>{/snippet}
      {#snippet way()}
        <div class="acts">
          {#if smaller}<button type="button" class="b p" onclick={() => (picked = smaller)}>Take {smaller.title}</button>{/if}
          {#if grow.href}<a class="b" class:p={!smaller} href={grow.href} target="_blank" rel="noopener">Add a machine<Icon name="out" size={14} /></a>
          {:else}<button type="button" class="b" class:p={!smaller} onclick={() => grow.start({ memory: 2 ** 30 * Number.parseFloat(picked!.memory) })}>Add a machine</button>{/if}
        </div>
      {/snippet}
    </Message>
  {/if}
{:else if !failed}<small>Looking what fits on your machines …</small>{/if}
{#if grow.open}<GrowSheet {grow} />{/if}

<style>
  .models {
    display: grid;
    gap: 8px;
  }
  .models label {
    position: relative;
    display: grid;
    grid-template-columns: 36px minmax(0, 1fr);
    gap: 12px;
    align-items: start;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--mute);
    cursor: pointer;
    transition: box-shadow var(--d2) var(--ease);
  }
  @media (hover: hover) {
    .models label:hover {
      box-shadow: inset 0 0 0 1px var(--hl3);
    }
  }
  .models label.on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .models label:focus-within:has(:focus-visible) {
    outline: 2px solid var(--focus, var(--accent));
    outline-offset: 2px;
  }
  .models input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
  .t {
    display: grid;
    gap: 3px;
    min-width: 0;
  }
  .t b {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px 8px;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--ink);
    overflow-wrap: anywhere;
  }
  em {
    font-style: normal;
    font-size: var(--t-cap);
    font-weight: 500;
    padding: 1px 8px;
    border-radius: var(--r-pill);
    background: var(--surface);
  }
  small {
    font-size: var(--t-cap);
    line-height: 1.4;
    text-wrap: pretty;
  }
  .need i {
    white-space: nowrap;
    font-style: normal;
    color: var(--ink);
    margin-left: 10px;
  }
  .need i.none {
    color: var(--warn-ink);
  }
  .link {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px;
    align-items: end;
  }
  .link .b {
    height: 36px;
  }
  .more {
    justify-self: start;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
</style>
