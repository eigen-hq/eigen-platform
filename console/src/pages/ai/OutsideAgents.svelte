<script lang="ts">
  // Agents outside the cell (A2A), one click deeper on the AI page: the
  // ones the cell's agents may ask (E-146), and the card an outside agent
  // reads to ask this cell (E-145).
  import type { components } from "../../lib/api/schema";
  import { api, must } from "../../lib/api/client";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import "../../ds/page/sheet.css";
  import { cap, keepEscape } from "./words";

  type Remote = components["schemas"]["RemoteAgent"];
  let { onclose }: { onclose: () => void } = $props();

  let remotes = $state<Remote[] | null>(null);
  // The cell's agents that answer over A2A, with their cards (E-160).
  let cards = $state<{ name: string; card: string }[]>([]);
  let note = $state("");
  let busy = $state(false);
  let removing = $state("");
  // The form: a new remote (editing "") or a change of one.
  let editing = $state<string | null>(null);
  let form = $state({ name: "", url: "", description: "", agents: "", token: "", dropToken: false });
  const saved = $derived(remotes?.find((r) => r.name === editing));
  const credential = $derived(saved?.credential ?? false);
  // The saved token stays only while the address does (the API drops it with a new one).
  const tokenHint = $derived(!credential ? "Optional" : form.url.trim() === saved?.url ? "Leave empty to keep the saved one" : "A new address needs the token again");

  const fail = (e: unknown) => (note = e instanceof Error ? e.message : String(e));
  async function load() {
    try {
      const [r, a] = await Promise.all([api.GET("/v0/remote-agents"), api.GET("/v0/agents")]);
      remotes = must(r);
      cards = must(a).flatMap((x) => (x.card ? [{ name: x.name, card: x.card }] : []));
    } catch (e) {
      fail(e);
    }
  }
  $effect(() => {
    load();
  });

  function edit(r?: Remote) {
    note = "";
    editing = r?.name ?? "";
    form = { name: r?.name ?? "", url: r?.url ?? "", description: r?.description ?? "", agents: (r?.agents ?? ["ops"]).join(", "), token: "", dropToken: false };
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      const agents = form.agents.split(",").map((a) => a.trim()).filter(Boolean);
      // No token keeps the saved one while the URL stays; an empty one drops it.
      const token = form.dropToken ? "" : form.token || undefined;
      must(await api.PUT("/v0/remote-agents/{name}", { params: { path: { name: form.name.trim() } }, body: { url: form.url.trim(), description: form.description.trim(), agents, token } }));
      editing = null;
      note = "";
      await load();
    } catch (e) {
      fail(e);
    } finally {
      busy = false;
    }
  }

  async function remove(name: string) {
    busy = true;
    try {
      must(await api.DELETE("/v0/remote-agents/{name}", { params: { path: { name } } }));
      removing = "";
      await load();
    } catch (e) {
      fail(e);
    } finally {
      busy = false;
    }
  }

  let copied = $state("");
  async function copy(card: string) {
    try {
      await navigator.clipboard.writeText(card);
      copied = card;
      setTimeout(() => (copied = ""), 1600);
    } catch {
      note = "Copy failed: select the text instead.";
    }
  }
  const askers = (r: Remote) => (r.agents.includes("*") ? "every agent asks it" : r.agents.length ? `${r.agents.map(cap).join(" and ")} ${r.agents.length === 1 ? "asks" : "ask"} it` : "no agent asks it");
</script>

<Sheet title="Outside agents" icon="robot" wide onclose={onclose}>
  <div {@attach keepEscape}>
    <p class="sh-p">Agents of other systems, such as a supplier's order desk. Your agents ask them when a task needs what they know.</p>
    {#if note}<p class="sh-said" role="status">{note}</p>{/if}
    {#if remotes === null && !note}<p class="sh-p">Reading them …</p>{/if}
    {#if editing !== null}
      <form class="frm" onsubmit={save}>
        <h3 class="sh-h">{editing ? `Change ${editing}` : "Add an agent"}</h3>
        <div class="two">
          <label>Name<input bind:value={form.name} disabled={editing !== ""} required placeholder="supplier-desk" /></label>
          <label>What it does<input bind:value={form.description} placeholder="Stock, delivery dates and order status" /></label>
        </div>
        <label>Its address<input inputmode="url" bind:value={form.url} required placeholder="https://..." /><small>Its A2A address (JSON-RPC), https. The cell does not read its card.</small></label>
        <label>Which of your agents may ask it<input bind:value={form.agents} placeholder="ops" /><small>Names, separated by commas; * for all, empty for none. Adding it approves these asks.</small></label>
        <label>Token<input type="password" autocomplete="off" bind:value={form.token} disabled={form.dropToken} placeholder={tokenHint} /><small>Goes with each call, only to this address.</small></label>
        {#if credential}<label class="tick"><input type="checkbox" bind:checked={form.dropToken} />Drop the saved token</label>{/if}
        <div class="acts">
          <button class="b p" disabled={busy || !form.name.trim() || !form.url.trim()}>{editing ? "Save the change" : "Add"}</button>
          <button type="button" class="b" onclick={() => (editing = null)}>Cancel</button>
        </div>
      </form>
    {:else}
      {#if remotes?.length}
        <div class="pcard">
          {#each remotes as r (r.name)}
            <Row icon="robot" title={r.name} note="{r.description ? `${r.description} · ` : ''}{askers(r)}{r.credential ? ', with a token' : ''}">
              {#snippet trail()}
                {#if removing === r.name}
                  <button class="b p rm" disabled={busy} onclick={() => remove(r.name)}>Remove</button><button class="b" onclick={() => (removing = "")}>Keep</button>
                {:else}
                  <button class="b" onclick={() => edit(r)}>Change</button><button class="b" onclick={() => (removing = r.name)}>Remove</button>
                {/if}
              {/snippet}
            </Row>
          {/each}
        </div>
        <Tech cells={remotes.map((r): [string, string] => [r.name, r.url])} />
      {/if}
      <div class="gh"><Ghost title="Add an agent" sub="By its A2A address" onclick={() => edit()} /></div>
    {/if}
    <h3 class="sh-h">Outside agents ask yours</h3>
    <p class="sh-p">An outside agent reads one of these cards to ask that agent of the cell. It signs in with an admin account of the cell.</p>
    <div class="pcard">
      {#each cards as c (c.name)}
        <Row icon="robot" title="{cap(c.name)} agent" note="its card">
          {#snippet trail()}<button class="b" aria-label="Copy the card address of {c.name}" onclick={() => copy(c.card)}><Icon name="copy" size={14} />{copied === c.card ? "Copied" : "Copy"}</button>{/snippet}
        </Row>
      {:else}
        <Row icon="robot" title={remotes ? "None answers yet" : "Reading the agents"} note="No agent of the cell answers over A2A." />
      {/each}
    </div>
    {#if cards.length}<Tech cells={cards.map((c): [string, string] => [`${cap(c.name)} agent`, c.card])} />{/if}
  </div>
</Sheet>

<style>
  .gh {
    margin-top: var(--s3);
  }
  .b.rm {
    background: var(--bad);
    color: #fff;
  }
</style>
