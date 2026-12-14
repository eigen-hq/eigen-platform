<script lang="ts">
  // Outside tools (E-163), one click deeper on the AI page: the MCP servers
  // of other systems whose tools the cell's agents call. An agent calls only
  // the tools an admin marked read-only.
  import type { components } from "../../lib/api/schema";
  import { api, must } from "../../lib/api/client";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Sheet from "../../ds/Sheet.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import "../../ds/page/sheet.css";
  import { cap, keepEscape } from "./words";

  type Server = components["schemas"]["MCPServer"];
  type Tool = { name: string; description?: string; annotations?: { readOnlyHint?: boolean } };
  let { onclose }: { onclose: () => void } = $props();

  let servers = $state<Server[] | null>(null);
  let note = $state("");
  let busy = $state(false);
  let removing = $state("");
  // The form: a new server (editing "") or a change of one, and the server
  // as the form read it: a save names that version and keeps those marks.
  let editing = $state<string | null>(null);
  let read: Server | undefined;
  let form = $state({ name: "", url: "", description: "", agents: "", token: "", dropToken: false });
  const saved = $derived(servers?.find((r) => r.name === editing));
  const credential = $derived(saved?.credential ?? false);
  // The saved token stays only while the address does (the API drops it with a new one).
  const tokenHint = $derived(!credential ? "Optional" : form.url.trim() === saved?.url ? "Leave empty to keep the saved one" : "A new address needs the token again");
  // The server whose tools are open, the version its marks were read from,
  // its tools and the marks being set.
  let open = $state("");
  let openVersion = "";
  let tools = $state<Tool[] | null>(null);
  let marks = $state<string[]>([]);

  const fail = (e: unknown) => (note = e instanceof Error ? e.message : String(e));
  async function load() {
    try {
      servers = must(await api.GET("/v0/mcp-servers"));
    } catch (e) {
      fail(e);
    }
  }
  $effect(() => {
    load();
  });

  function edit(r?: Server) {
    note = "";
    editing = r?.name ?? "";
    read = r;
    form = { name: r?.name ?? "", url: r?.url ?? "", description: r?.description ?? "", agents: (r?.agents ?? ["ops"]).join(", "), token: "", dropToken: false };
  }

  // No token keeps the saved one while the URL stays; an empty one drops it.
  // version is the one read: a save from an older read answers 409.
  const put = (name: string, body: { url: string; description: string; agents: string[]; readOnly: string[]; token?: string; version: string }) =>
    api.PUT("/v0/mcp-servers/{name}", { params: { path: { name } }, body });

  async function save(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    try {
      if (editing === "" && servers?.some((r) => r.name === form.name.trim())) throw new Error(`A server named ${form.name.trim()} exists: change it instead.`);
      const agents = form.agents.split(",").map((a) => a.trim()).filter(Boolean);
      // A new endpoint may name other tools alike: its marks start empty.
      const old = read;
      const url = form.url.trim();
      const readOnly = old && old.url === url ? old.readOnly : [];
      const name = form.name.trim();
      const res = await put(name, { url, description: form.description.trim(), agents, readOnly, token: form.dropToken ? "" : form.token || undefined, version: old?.version ?? "" });
      // Changed meanwhile: the form shows what it says now, so a retry does not undo that.
      if (res.response.status === 409) {
        await load();
        edit(servers?.find((r) => r.name === name));
      }
      must(res);
      if (open === form.name.trim()) open = "";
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
      must(await api.DELETE("/v0/mcp-servers/{name}", { params: { path: { name } } }));
      removing = "";
      if (open === name) open = "";
      await load();
    } catch (e) {
      fail(e);
    } finally {
      busy = false;
    }
  }

  // An admin sees every tool. An answer counts only while its server's
  // tools are still the open ones.
  async function show(r: Server) {
    if (open === r.name) return void (open = "");
    const name = r.name;
    open = name;
    openVersion = r.version;
    tools = null;
    marks = [...r.readOnly];
    try {
      const all = must(await api.GET("/v0/mcp-servers/{name}/tools", { params: { path: { name } } })).tools as Tool[];
      if (open !== name) return;
      // A mark of a tool the server no longer offers stays visible, so it can be dropped.
      const gone = r.readOnly.filter((n) => !all.some((t) => t.name === n));
      tools = [...all, ...gone.map((name) => ({ name, description: "The server does not offer it now." }))];
    } catch (e) {
      if (open !== name) return;
      open = "";
      fail(e);
    }
  }
  // Each box sets its own tool's mark; marks of tools not listed stay.
  const toggle = (tool: string, on: boolean) => (marks = on ? [...marks, tool] : marks.filter((x) => x !== tool));

  async function mark(r: Server) {
    busy = true;
    try {
      // The version the marks were read from: a change since answers 409.
      const res = await put(r.name, { url: r.url, description: r.description, agents: r.agents, readOnly: marks, version: openVersion });
      // Changed meanwhile: the tools and marks are read again from what it says now.
      if (res.response.status === 409) {
        open = "";
        await load();
        const fresh = servers?.find((x) => x.name === r.name);
        if (fresh) await show(fresh);
      }
      must(res);
      open = "";
      note = "";
      await load();
    } catch (e) {
      fail(e);
    } finally {
      busy = false;
    }
  }

  const callers = (r: Server) => (r.agents.includes("*") ? "every agent calls it" : r.agents.length ? `${r.agents.map(cap).join(" and ")} ${r.agents.length === 1 ? "calls" : "call"} it` : "no agent calls it");
</script>

<Sheet title="Outside tools" icon="tools" wide onclose={onclose}>
  <div {@attach keepEscape}>
    <p class="sh-p">Tools of other systems, such as a wiki or a ticket desk, lent to your agents. They call only the tools you marked as reading.</p>
    {#if note}<p class="sh-said" role="status">{note}</p>{/if}
    {#if servers === null && !note}<p class="sh-p">Reading them …</p>{/if}
    {#if editing !== null}
      <form class="frm" onsubmit={save}>
        <h3 class="sh-h">{editing ? `Change ${editing}` : "Add a system"}</h3>
        <div class="two">
          <label>Name<input bind:value={form.name} disabled={editing !== ""} required placeholder="wiki" /></label>
          <label>What it does<input bind:value={form.description} placeholder="Search and read the company wiki" /></label>
        </div>
        <label>Its address<input inputmode="url" bind:value={form.url} required placeholder="https://..." /><small>Its MCP address (streamable HTTP), https. It stays in a Secret, so it may carry a key. A new one drops the token and the tool marks.</small></label>
        <label>Which of your agents may call it<input bind:value={form.agents} placeholder="ops" /><small>Names, separated by commas; * for all, empty for none. They call only the tools you mark.</small></label>
        <label>Token<input type="password" autocomplete="off" bind:value={form.token} disabled={form.dropToken} placeholder={tokenHint} /><small>Goes with each call, only to this address.</small></label>
        {#if credential}<label class="tick"><input type="checkbox" bind:checked={form.dropToken} />Drop the saved token</label>{/if}
        <div class="acts">
          <button class="b p" disabled={busy || !form.name.trim() || !form.url.trim()}>{editing ? "Save the change" : "Add"}</button>
          <button type="button" class="b" onclick={() => (editing = null)}>Cancel</button>
        </div>
      </form>
    {:else}
      {#each servers ?? [] as r (r.name)}
        {@const bad = !!r.lastCall && !r.lastCall.ok}
        <div class="pcard" class:need={bad}>
          <Row icon="tools" title={r.name} note="{r.description ? `${r.description} · ` : ''}{callers(r)}, {r.readOnly.length ? plural(r.readOnly.length, 'tool marked', 'tools marked') : 'no tool marked yet'}">
            {#snippet trail()}
              {#if removing === r.name}
                <button class="b p rm" disabled={busy} onclick={() => remove(r.name)}>Remove</button><button class="b" onclick={() => (removing = "")}>Keep</button>
              {:else}
                <button class="b" class:p={open !== r.name && !r.readOnly.length} onclick={() => show(r)}>{open === r.name ? "Close" : "Tools"}</button>
                <button class="b" disabled={busy} onclick={() => edit(r)}>Change</button>
                <button class="b" onclick={() => (removing = r.name)}>Remove</button>
              {/if}
            {/snippet}
          </Row>
          <div class="st"><span class="zs {bad ? 'bad' : r.lastCall ? '' : 'off'}"><i></i>{r.lastCall ? (r.lastCall.ok ? `answered ${ago(r.lastCall.at)}` : `did not answer ${ago(r.lastCall.at)}`) : "not called since its last save"}</span>{#if bad}<span class="why">Check its address and token.</span>{/if}</div>
          {#if open === r.name}
            <div class="tl">
              {#if tools === null}
                <p class="sh-p">Asking {r.name} for its tools …</p>
              {:else}
                <p class="sh-p">Your agents call only the tools marked here. Any other tool, only a person calls.</p>
                {#each tools as t (t.name)}
                  <label class="tk">
                    <input type="checkbox" checked={marks.includes(t.name)} onchange={(e) => toggle(t.name, e.currentTarget.checked)} />
                    <span><b>{t.name}</b>{#if t.annotations?.readOnlyHint}<em>it says it only reads</em>{/if}{#if t.description}<small>{t.description}</small>{/if}</span>
                  </label>
                {:else}
                  <p class="sh-p">{r.name} offers no tools.</p>
                {/each}
                <div class="acts"><button class="b p" disabled={busy} onclick={() => mark(r)}>Save the marks</button><button class="b" onclick={() => (open = "")}>Cancel</button></div>
              {/if}
            </div>
          {/if}
        </div>
      {/each}
      {#if servers?.length}<Tech cells={servers.flatMap((r): [string, string][] => [[r.name, r.url], ...(r.lastCall?.error ? [[`${r.name}: last error`, r.lastCall.error] as [string, string]] : [])])} />{/if}
      <div class="gh"><Ghost title="Add a system" sub="By its MCP address" onclick={() => edit()} /></div>
    {/if}
  </div>
</Sheet>

<style>
  .gh {
    margin-top: var(--s3);
  }
  .pcard.need {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .st {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    align-items: center;
    padding: 0 0 10px 44px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .st .zs {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .tl {
    padding: 4px 0 12px 44px;
    display: grid;
    gap: 6px;
  }
  .tk {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    font-size: var(--t-sm);
  }
  .tk input {
    margin-top: 3px;
  }
  .tk span {
    display: grid;
    gap: 1px;
  }
  .tk em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--ok);
  }
  .tk small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .acts {
    display: flex;
    gap: 6px;
    margin-top: 6px;
  }
  .b.rm {
    background: var(--bad);
    color: #fff;
  }
  @media (max-width: 720px) {
    .st,
    .tl {
      padding-left: 0;
    }
  }
</style>
