<script lang="ts">
  // Agents outside the cell (A2A), one click deeper on the AI page: the
  // ones the cell's agents may ask (E-146), and the card an outside agent
  // reads to ask this cell (E-145).
  import type { components } from "../../lib/api/schema";
  import { api, ApiError, must } from "../../lib/api/client";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import AgentPick from "./AgentPick.svelte";
  import { cap, keepEscape } from "./words";
  import Failure from "../../lib/ui/Failure.svelte";
  import { toClipboard } from "../../lib/clipboard";

  type Remote = components["schemas"]["RemoteAgent"];
  let { onclose }: { onclose: () => void } = $props();

  let remotes = $state<Remote[] | null>(null);
  // The cell's agents that answer over A2A, with their cards (E-160).
  let cards = $state<{ name: string; card: string }[]>([]);
  let note = $state<unknown>(null);
  let busy = $state(false);
  let removing = $state("");
  // The form: a new remote (editing "") or a change of one.
  let editing = $state<string | null>(null);
  let form = $state({ name: "", url: "", description: "", agents: [] as string[], token: "", dropToken: false });
  const saved = $derived(remotes?.find((r) => r.name === editing));
  const credential = $derived(saved?.credential ?? false);
  // The saved token stays only while the address does (the API drops it with a new one).
  const tokenHint = $derived(!credential ? "Optional" : form.url.trim() === saved?.url ? "Leave empty to keep the saved one" : "A new address needs the token again");

  const fail = (e: unknown) => (note = e);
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
    note = null;
    editing = r?.name ?? "";
    form = { name: r?.name ?? "", url: r?.url ?? "", description: r?.description ?? "", agents: [...(r?.agents ?? ["ops"])], token: "", dropToken: false };
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      // No token keeps the saved one while the URL stays; an empty one drops it.
      const token = form.dropToken ? "" : form.token || undefined;
      must(await api.PUT("/v0/remote-agents/{name}", { params: { path: { name: form.name.trim() } }, body: { url: form.url.trim(), description: form.description.trim(), agents: form.agents, token } }));
      editing = null;
      note = null;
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
      await toClipboard(card);
      copied = card;
      setTimeout(() => (copied = ""), 1600);
    } catch {
      note = new ApiError({ error: "This browser did not let me copy", code: "copy-refused", detail: "Select the text and copy it by hand." });
    }
  }
  const askers = (r: Remote) => (r.agents.includes("*") ? "every agent asks it" : r.agents.length ? `${r.agents.map(cap).join(", ")} ${r.agents.length === 1 ? "asks" : "ask"} it` : "no agent asks it");
</script>

<Sheet title="Outside agents" icon="robot" wide onclose={onclose}>
  <div {@attach keepEscape}>
    {#if note}<Failure error={note} doing="loading or changing outside agents" />{/if}
    {#if remotes === null && !note}<p class="sh-p">Loading them …</p>{/if}
    {#if editing !== null}
      <form class="frm" onsubmit={save}>
        <h3 class="sh-h">{editing ? `Change ${editing}` : "Add an agent"}</h3>
        <div class="two">
          <label>Name<input bind:value={form.name} disabled={editing !== ""} required placeholder="supplier-desk" /></label>
          <label>What it does<input bind:value={form.description} placeholder="Stock, delivery dates and order status" /></label>
        </div>
        <label>Its address<input inputmode="url" bind:value={form.url} required placeholder="https://..." /><small>its A2A address (JSON-RPC)</small></label>
        <AgentPick bind:value={form.agents} label="They may ask it without your approval" />
        <label>Token<input type="password" autocomplete="off" bind:value={form.token} disabled={form.dropToken} placeholder={tokenHint} /><small>goes only to this address</small></label>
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
      {/if}
      <div class="gh"><Ghost title="Add an agent" sub="Such as a supplier's order desk" onclick={() => edit()} /></div>
    {/if}
    <h3 class="sh-h">Outside agents ask yours</h3>
    <p class="sh-p">Each with its card. They sign in as an admin.</p>
    <div class="pcard">
      {#each cards as c (c.name)}
        <Row icon="robot" title="{cap(c.name)} agent" >
          {#snippet trail()}<button class="b" aria-label="Copy the card address of {c.name}" onclick={() => copy(c.card)}><Icon name="copy" size={14} />{copied === c.card ? "Copied" : "Copy"}</button>{/snippet}
        </Row>
      {:else}
        <Row icon="robot" title={remotes ? "None answers yet" : "Loading the agents"}  />
      {/each}
    </div>
    {#if cards.length || remotes?.length}<Tech cells={[...(remotes ?? []).map((r): [string, string] => [r.name, r.url]), ...cards.map((c): [string, string] => [`${cap(c.name)} agent`, c.card])]} />{/if}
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
