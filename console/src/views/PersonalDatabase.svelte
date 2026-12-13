<script lang="ts">
  // A personal app's database on its owner's own devices (E-431): the
  // owner opens it to a program on their laptop, such as DBeaver or Excel,
  // without anyone's approval. It gets a login of its own, and only the
  // owner's devices in the cell's network reach it, never the internet.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { engineOf } from "../lib/dbconnect";
  import Button from "../lib/ui/Button.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import DbClientMade from "./DbClientMade.svelte";

  type Client = components["schemas"]["DatabaseClient"];
  type Made = components["schemas"]["DatabaseClientMade"];
  let { app, title, engine }: { app: string; title: string; engine?: string } = $props();
  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));
  const domain = location.hostname.replace(/^console\./, "");
  let e = $derived(engineOf(engine));

  let clients = $state<Client[] | null>(null);
  let failed = $state("");
  async function load() {
    try {
      clients = must(await api.GET("/v0/databases/clients")).filter((c) => c.app === app);
      failed = "";
    } catch (err) {
      failed = msg(err);
    }
  }
  $effect(() => {
    load();
  });

  let form = $state<{ name: string; write: boolean } | null>(null);
  let made = $state<Made | null>(null);
  let note = $state<{ text: string; bad?: boolean } | null>(null);
  let busy = $state(false);
  let confirm = $state("");
  async function add(ev: SubmitEvent) {
    ev.preventDefault();
    if (!form || busy) return;
    busy = true;
    note = null;
    try {
      made = must(await api.POST("/v0/apps/{name}/database/clients", { params: { path: { name: app } }, body: { name: form.name.trim(), write: form.write } }));
      form = null;
      await load();
      waitForAddress();
    } catch (err) {
      note = { text: msg(err), bad: true };
    } finally {
      busy = false;
    }
  }
  async function remove(c: Client) {
    if (busy) return;
    busy = true;
    try {
      must(await api.DELETE("/v0/apps/{name}/database/clients/{client}", { params: { path: { name: app, client: c.name } } }));
      confirm = "";
      if (made?.name === c.name) made = null;
      note = { text: `Closed to ${c.name}: its login is gone.` };
      load();
    } catch (err) {
      note = { text: msg(err), bad: true };
    } finally {
      busy = false;
    }
  }
  // The database opens for its first program within a minute: the card
  // waits for its address, the password kept only in this page.
  // The wait ends when the page closes.
  let shown = true;
  $effect(() => () => (shown = false));
  async function waitForAddress() {
    for (let i = 0; i < 40 && shown && made && !made.outside?.port; i++) {
      const now = clients?.find((c) => c.name === made?.name)?.outside;
      if (now?.port) {
        made = { ...made, outside: now };
        return;
      }
      await new Promise((r) => setTimeout(r, 3000));
      await load();
    }
  }
  const where = (c: Client) => (c.outside?.port ? `${c.outside.mesh || "cell.mesh.internal"}:${c.outside.port}` : c.outside?.message || "opening");
</script>

<section class="sec" aria-labelledby="h-devices">
  <div class="sec-head">
    <h2 id="h-devices">Your devices</h2>
    <span>open its {e.name} database to a program on your laptop, such as DBeaver or Excel; only your devices in the cell's network reach it</span>
    {#if !form}<span class="end"><Button kind="outline" size="sm" onclick={() => { form = { name: "", write: false }; note = null; }}>Open to a program</Button></span>{/if}
  </div>
  {#if note && !form}<p class="note" class:fail={note.bad} role="status">{note.text}</p>{/if}
  {#if form}
    <form class="add" onsubmit={add}>
      <label class="field">Program<input bind:value={form.name} required pattern={"[a-z][a-z0-9\\-]{0,29}"} maxlength={e.key === "mysql" ? 24 : 30} placeholder="dbeaver" autocomplete="off" /><small class="hint">What connects, such as dbeaver, excel or a script; its login is outside_ and the name.</small></label>
      <label class="pick"><input type="checkbox" bind:checked={form.write} />It may change data (default: it only reads)</label>
      {#if note}<p class="note fail" role="alert">{note.text}</p>{/if}
      <div class="buttons"><Button kind="primary" size="sm" type="submit" disabled={busy}>Open</Button><Button kind="plain" size="sm" type="button" onclick={() => (form = null)}>Cancel</Button></div>
    </form>
  {/if}
  {#if made}<DbClientMade {made} {title} ondone={() => (made = null)} />{/if}
  {#if failed}<p class="note fail" role="alert">{failed}</p>{/if}
  {#if clients}
    <ul class="list">
      {#each clients as c (c.name)}
        <li class="client">
          <Logo keys={[e.logo]} title={e.name} icon="database" size={30} />
          <span class="what"><strong>{c.name}</strong><small>{c.write ? "reads and changes data" : "reads only"} as <span class="mono">{c.user}</span></small></span>
          <code class="at mono">{where(c)}</code>
          <span class="state"><Tag>Your devices</Tag></span>
          <span class="acts">
            {#if confirm === c.name}
              <Button kind="warn" size="sm" disabled={busy} onclick={() => remove(c)}>Close</Button><Button kind="plain" size="sm" onclick={() => (confirm = "")}>Keep</Button>
            {:else}
              <Button kind="plain" size="sm" onclick={() => (confirm = c.name)}>Close</Button>
            {/if}
          </span>
        </li>
      {:else}
        <li class="empty">Only {title} reaches its database now. Open it to a program on your laptop: it gets a login of its own and connects through the cell's network, where only your devices may reach it.</li>
      {/each}
    </ul>
    <p class="hint tip">Your laptop joins the cell's network with the Tailscale app, signed in at <span class="mono">mesh.{domain}</span> with your cell account.</p>
  {/if}
</section>

<style>
  .client {
    display: grid;
    grid-template-columns: 30px minmax(0, 1fr) minmax(0, 15rem) 8.5rem auto;
    align-items: center;
    gap: 14px;
    padding: 12px 20px;
  }
  .what strong,
  .what small {
    display: block;
  }
  .what strong {
    font-weight: 500;
  }
  .what small {
    font-size: 12.5px;
    color: var(--color-text);
  }
  .at {
    font-size: 12.5px;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .state {
    display: flex;
    justify-content: flex-end;
  }
  .acts,
  .buttons {
    display: flex;
    gap: 6px;
  }
  .add {
    display: grid;
    gap: 10px;
    margin: 0 0 12px;
    padding: 14px 16px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
  }
  .pick {
    display: flex;
    gap: 8px;
    align-items: baseline;
    font-size: 13px;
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
  .hint {
    display: block;
    margin: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .tip {
    margin-top: 10px;
  }
  @media (max-width: 720px) {
    .client {
      grid-template-columns: 30px minmax(0, 1fr) auto;
    }
    .at {
      grid-column: 2 / -1;
    }
    .state {
      grid-column: 2;
      justify-content: flex-start;
    }
  }
</style>
