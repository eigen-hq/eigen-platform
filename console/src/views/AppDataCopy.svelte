<script lang="ts">
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { obj, open, type Change } from "../lib/change";
  import { itemPath } from "../lib/route";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";

  type App = components["schemas"]["App"];

  // load reads the app page again once the request is in.
  let { app, changes, onchange, load }: { app: App; changes: Change[]; onchange: () => void; load: () => void } = $props();
  const why = (e: unknown) => (e instanceof Error ? e.message : String(e));
  const title = $derived(app.title || app.name);

  // A copy of company data in the owner's own app (E-493): asked here, an
  // admin approves it under Changes.
  type Source = Awaited<ReturnType<typeof listSources>>[number];
  const listSources = async (name: string) => must(await api.GET("/v0/apps/{name}/data-copy", { params: { path: { name } } }));
  const dataCopy = $derived(obj(obj(obj(app.spec).needs).database).copyOf as { app?: string; backup?: string } | undefined);
  const dataAsked = $derived(changes.find((c) => open(c) && c.action === "update" && !!obj(obj(obj(c.patch).needs).database).copyOf));
  let sources = $state<Source[] | null>(null);
  let sourcesFailed = $state("");
  let askingCopy = $state(false);
  async function pickSource() {
    sourcesFailed = "";
    try {
      sources = await listSources(app.name);
    } catch (e) {
      sourcesFailed = why(e);
    }
  }
  async function askCopy(from: string) {
    if (askingCopy) return;
    askingCopy = true;
    try {
      must(await api.POST("/v0/apps/{name}/data-copy", { params: { path: { name: app.name } }, body: { from } }));
      sources = null;
      onchange();
      load();
    } catch (e) {
      sourcesFailed = why(e);
    } finally {
      askingCopy = false;
    }
  }
</script>

<section class="sec" aria-labelledby="h-data">
  <div class="sec-head">
    <h2 id="h-data">Company data</h2>
    <span>a copy, never the live data</span>
  </div>
  <div class="data">
    <p>
      {#if dataCopy}
        Its database is a copy of the data of {dataCopy.app}, from the backup {dataCopy.backup}. What {title} writes stays in the copy; nobody else sees it, and it goes when {title} goes.
      {:else if dataAsked}
        A copy of company data waits for an admin. <a href={itemPath("/changes", dataAsked.name)}>See the request</a>
      {:else}
        Try {title} on real data: a copy of a company database from its last backup, in {title}'s own database. An admin reads whose app gets which data and says yes. It replaces what {title}'s database holds now.
      {/if}
    </p>
    {#if !dataCopy && !dataAsked}
      <button class="go" onclick={pickSource}>Work on a copy of company data<Icon name="arrow" size={13} stroke={2.2} /></button>
    {/if}
  </div>
  {#if sourcesFailed && !sources}<p class="fail" role="alert">{sourcesFailed}</p>{/if}
</section>

{#if sources}
  <Drawer title="Which data {title} works on" subtitle="A copy from each database's last backup. An admin approves it; then the copy replaces what {title}'s database holds now." onclose={() => (sources = null)}>
    {#if sourcesFailed}<p class="fail" role="alert">{sourcesFailed}</p>{/if}
    {#if !sources.length}
      <p class="empty plain">No company database has a backup yet. Once an app with a database was backed up, it shows here.</p>
    {:else}
      <ul class="list">
        {#each sources as s (s.app)}
          <li class="port reach">
            <span class="plug"><Logo keys={[s.app]} icon="database" size={28} title={s.title} /></span>
            <span class="txt">{s.title}<small>{s.size}, as of {new Date(s.at).toLocaleString("en", { dateStyle: "medium", timeStyle: "short" })}</small>{#if !s.fits}<small class="over">No machine has room for it: free disk first.</small>{/if}</span>
            <Button size="sm" disabled={askingCopy || !s.fits} onclick={() => askCopy(s.app)}>Ask an admin</Button>
          </li>
        {/each}
      </ul>
    {/if}
  </Drawer>
{/if}

<style>
  .data {
    display: grid;
    gap: 12px;
    justify-items: start;
    padding: 18px 20px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-panel);
    background: var(--color-surface);
  }
  .data p {
    margin: 0;
    max-width: 70ch;
  }
  small.over {
    white-space: normal;
    color: var(--color-warn-text);
  }




  .txt {
    flex: 1 1 140px;
    min-width: 0;
  }
  .txt small {
    display: block;
    font-size: 12px;
    color: var(--color-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .empty.plain {
    padding: 0;
  }
  /* A port: its number on the cell's address, where it leads, how it stands. */
  .port {
    display: grid;
    grid-template-columns: minmax(150px, auto) minmax(0, 1fr) auto;
    align-items: center;
    gap: 6px 18px;
    padding: 12px 18px 12px 15px;
    border-left: 3px solid transparent;
  }
  .plug {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    color: var(--color-muted);
  }
  /* What the app reaches: an icon, the name a person gave it, its address. */
  .port.reach {
    grid-template-columns: 32px minmax(0, 1fr) auto;
  }
  .reach .plug {
    display: inline-grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
  }
  @media (max-width: 640px) {
    .port.reach {
      grid-template-columns: 32px minmax(0, 1fr) auto;
    }
    .port.reach .txt {
      grid-row: auto;
      grid-column: 2;
    }
    .port {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .port .txt {
      grid-row: 2;
      grid-column: 1 / -1;
    }
  }
</style>
