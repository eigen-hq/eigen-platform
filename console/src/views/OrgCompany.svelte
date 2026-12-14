<script lang="ts">
  import { api, must } from "../lib/api/client";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Tile from "../lib/ui/Tile.svelte";
  import GuideHelp from "./GuideHelp.svelte";

  let { admin }: { admin: boolean } = $props();
  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));

  // The company's name, which apps show (E-544); "" while unset.
  let name = $state<string | null>(null);
  let failed = $state("");
  let form = $state<{ name: string } | null>(null);
  let saving = $state(false);
  let note = $state<{ text: string; bad?: boolean } | null>(null);

  async function load() {
    try {
      name = must(await api.GET("/v0/company")).name;
      failed = "";
    } catch (e) {
      failed = msg(e);
    }
  }
  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (!form || saving) return;
    saving = true;
    note = null;
    try {
      name = must(await api.PUT("/v0/company", { body: { name: form.name.trim() } })).name;
      form = null;
      note = { text: name ? `Apps that show the company's name show ${name} within a minute.` : "The name is cleared. Apps fall back to their own." };
    } catch (err) {
      note = { text: msg(err), bad: true };
    } finally {
      saving = false;
    }
  }
  $effect(() => {
    load();
  });
</script>

<section class="sec" aria-labelledby="h-company">
  <div class="sec-head">
    <h2 id="h-company">Company</h2>
    <span>the name your apps show</span>
    <span class="end"><GuideHelp slug="company-name" here="/organization" {admin} />{#if admin && name !== null}<Button kind="outline" size="sm" onclick={() => { form = { name: name ?? "" }; note = null; }}>{name ? "Change" : "Set the name"}</Button>{/if}</span>
  </div>
  {#if note && !form}<p class="note" class:fail={note.bad} role="status">{note.text}</p>{/if}
  {#if failed}<p class="fail" role="alert">{failed}</p>{/if}
  {#if name !== null}
    <div class="panel">
      {#if name}
        <p class="line"><Tile icon="building" tone="ok" size={28} /><span><strong>{name}</strong>: apps name the company this way, such as a shared space or an organization.</span></p>
      {:else}
        <p class="line"><Tile icon="building" size={28} /><span>No name yet. Apps guess one, often from an address, or use their own.</span></p>
      {/if}
    </div>
  {/if}
</section>

{#if form}
  <Drawer title="Company name" onclose={() => { form = null; note = null; }}>
    <form class="form" onsubmit={save}>
      {#if note?.bad}<p class="fail" role="alert">{note.text}</p>{/if}
      <label class="field">Name<input bind:value={form.name} maxlength="100" placeholder="Mueller Bau GmbH" autocomplete="organization" /></label>
      <p class="hint">As people know it. Empty clears it. Apps that show it get the new name within a minute.</p>
      <div class="buttons">
        <Button type="submit" disabled={saving}>{saving ? "Saving" : "Save"}</Button>
        <Button kind="plain" onclick={() => { form = null; note = null; }}>Cancel</Button>
      </div>
    </form>
  </Drawer>
{/if}

<style>
  .panel {
    padding: 18px 20px;
    border-radius: var(--radius-panel);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
  }
  .line {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    margin: 0;
    color: var(--color-text);
  }
  .line > span {
    padding-top: 3px;
  }
  .line strong {
    color: var(--color-ink);
    font-weight: 500;
  }
  .note {
    margin: 0 0 12px;
    padding: 10px 14px;
    border-radius: var(--radius-control);
    background: var(--color-ok-tile);
    color: var(--color-ink);
  }
  .note.fail {
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
  }
</style>
