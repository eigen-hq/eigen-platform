<script lang="ts">
  // A personal app's database on its owner's own devices (E-431): the
  // owner opens it to a program on their laptop, such as DBeaver or Excel,
  // without anyone's approval. It gets a login of its own, and only the
  // owner's devices in the cell's network reach it, never the internet.
  import { distinct } from "./tech";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { engineOf } from "../../../lib/dbconnect";
  import { mark } from "../../../lib/logos";
  import { plural } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import ClientMade from "./ClientMade.svelte";

  type Client = components["schemas"]["DatabaseClient"];
  type Made = components["schemas"]["DatabaseClientMade"];
  let { app, title, engine }: { app: string; title: string; engine?: string } = $props();
  const domain = location.hostname.replace(/^console\./, "");
  const e = $derived(engineOf(engine));

  let clients = $state<Client[] | null>(null);
  let failed = $state<unknown>(null);
  async function load() {
    try {
      clients = must(await api.GET("/v0/databases/clients")).filter((c) => c.app === app);
      failed = null;
    } catch (err) {
      failed = err;
    }
  }
  $effect(() => {
    load();
  });

  let form = $state<{ name: string; write: boolean } | null>(null);
  let made = $state<Made | null>(null);
  let said = $state("");
  let refused = $state<unknown>(null);
  let busy = $state(false);
  let confirm = $state("");
  async function add(ev: SubmitEvent) {
    ev.preventDefault();
    if (!form || busy) return;
    busy = true;
    refused = null;
    try {
      made = must(await api.POST("/v0/apps/{name}/database/clients", { params: { path: { name: app } }, body: { name: form.name.trim(), write: form.write } }));
      form = null;
      await load();
      waitForAddress();
    } catch (err) {
      refused = err;
    } finally {
      busy = false;
    }
  }
  async function remove(c: Client) {
    if (busy) return;
    busy = true;
    refused = null;
    try {
      must(await api.DELETE("/v0/apps/{name}/database/clients/{client}", { params: { path: { name: app, client: c.name } } }));
      confirm = "";
      if (made?.name === c.name) made = null;
      said = `Closed to ${c.name}: its login is gone.`;
      load();
    } catch (err) {
      refused = err;
    } finally {
      busy = false;
    }
  }
  // The database opens for its first program within a minute: the card
  // waits for its address, the password kept only in this page.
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
</script>

<div class="ap-h">
  <div class="ap-s">
    <span class="ap-n">Its {e.name} database, for a program on your laptop such as DBeaver or Excel.</span>
    <span class="ap-z"><span class="zs {clients?.length ? 'ok' : 'none'}"><i></i>{clients?.length ? `Open to ${plural(clients.length, "program")}` : `Only ${title} reaches it`}</span><span>never from the internet</span></span>
  </div>
  {#if !form}<span class="ap-a"><button class="b" onclick={() => ((form = { name: "", write: false }), (said = ""), (refused = null))}><Icon name="plus" size={13} />Open to a program</button></span>{/if}
</div>

{#if said}<p class="ax-note">{said}</p>{/if}
{#if form}
  <form class="ax-form ax-pic" onsubmit={add}>
    <label class="ax-fl">Which program
      <input bind:value={form.name} required pattern={"[a-z][a-z0-9\\-]{0,29}"} maxlength={e.key === "mysql" ? 24 : 30} placeholder="dbeaver" autocomplete="off" />
      <small>Such as dbeaver, excel or a script, in small letters.</small>
    </label>
    <span class="ax-chips">
      <button type="button" class:on={!form.write} onclick={() => (form!.write = false)}>Only reads</button>
      <button type="button" class:on={form.write} onclick={() => (form!.write = true)}>May change data</button>
    </span>
    {#if refused}<Failure error={refused} doing="opening the database of {title}" />{/if}
    <div class="ax-acts"><button class="b p" type="submit" disabled={busy}>Open</button><button class="b" type="button" onclick={() => (form = null)}>Cancel</button></div>
  </form>
{/if}
{#if made}<ClientMade {made} {title} ondone={() => (made = null)} />{/if}

{#if clients}
  {#if clients.length}
    <div class="ax-card">
      {#each clients as c (c.name)}
        <Row title={c.name} note="{c.write ? 'Reads and changes data' : 'Reads only'}{c.outside?.port ? '' : `, ${c.outside?.message || 'opening'}`}">
          {#snippet lead()}<AppIcon title={e.name} mark={mark([e.logo])} size={32} />{/snippet}
          {#snippet trail()}
            {#if confirm === c.name}<button class="b p" disabled={busy} onclick={() => remove(c)}>Close it</button><button class="b" onclick={() => (confirm = "")}>Keep</button>
            {:else}<button class="lk" onclick={() => (confirm = c.name)}>Close ›</button>{/if}
          {/snippet}
        </Row>
      {/each}
    </div>
    <Tech cells={distinct(clients.map((c) => [c.name, `${c.user} at ${c.outside?.port ? `${c.outside.mesh || "cell.mesh.internal"}:${c.outside.port}` : "no address yet"}`] as [string, string]))} />
  {:else if !form && !made}
    <p class="ax-note">It gets a login of its own and connects through the cell's network, where only your devices reach it.</p>
  {/if}
  <p class="ax-note">Your laptop joins the cell's network with the Tailscale app, signed in at mesh.{domain} with your cell account.</p>
{/if}
{#if failed && !refused}<Failure error={failed} doing="reading who reaches the database of {title}" onretry={load} />{/if}

<style>
  form {
    margin-bottom: var(--s3);
  }
</style>
