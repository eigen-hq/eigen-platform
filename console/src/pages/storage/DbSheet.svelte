<script lang="ts">
  // One database up close (E-552): back to a minute, the tools with a login
  // of their own (E-370, E-418), and what it is for technicians.
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import type { Change } from "../../lib/change";
  import { engineOf } from "../../lib/dbconnect";
  import { logoKeys, mark } from "../../lib/logos";
  import { sizeOf as big } from "../../lib/room";
  import { quantity } from "../../lib/text";
  import { ago, day } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import BackTo from "./BackTo.svelte";
  import ClientMade from "./ClientMade.svelte";
  import { reach, type Client, type Db } from "./databases";

  type S = components["schemas"];
  let { db, app, clients, changes, give = false, onload, onclose }: { db: Db; app?: S["App"]; clients: Client[]; changes: Change[]; /** Opens on the form for a tool. */ give?: boolean; onload: () => Promise<void>; onclose: () => void } = $props();

  const title = $derived(db.title || db.app);
  let adding = $state(untrack(() => give));
  let form = $state({ name: "", write: false, public: false });
  let made = $state<S["DatabaseClientMade"] | null>(null);
  let doing = $state(false);
  let failed = $state<unknown>(null);
  let late = $state<unknown>(null);
  async function add() {
    doing = true;
    failed = null;
    try {
      made = must(await api.POST("/v0/apps/{name}/database/clients", { params: { path: { name: db.app } }, body: { name: form.name.trim(), write: form.write, public: form.public } }));
      adding = false;
      form = { name: "", write: false, public: false };
      void address();
      await onload();
    } catch (e) {
      failed = e;
    } finally {
      doing = false;
    }
  }
  // The database opens for its first client within a minute: the card waits for its address.
  async function address() {
    late = null;
    try {
      for (let i = 0; i < 40 && made && !made.outside?.port; i++) {
        await new Promise((r) => setTimeout(r, 3000));
        const now = must(await api.GET("/v0/databases/clients")).find((c) => c.app === made?.app && c.name === made?.name)?.outside;
        if (now?.port && made) made = { ...made, outside: now };
      }
    } catch (e) {
      late = e;
    }
  }
</script>

<Sheet {title} icon="db" wide page={app ? `/apps/${encodeURIComponent(app.name)}` : undefined} {onclose}>
  {#snippet lead()}<AppIcon {title} mark={app ? mark(logoKeys(app)) : undefined} size={32} />{/snippet}
  <div class="ds-b first">
    <b>{db.size === null ? "Its size is not read" : big(db.size)}</b>
    <span>{engineOf(db.engine).name} database{app && app.title !== title ? ` of ${app.title || app.name}` : ""}{db.size === null ? "." : db.growth ? `, ${db.growth > 0 ? "+" : ""}${big(db.growth)} since ${day(db.growthSince ?? "")}.` : ", hardly growing."}{app && app.phase !== "Ready" ? (app.phase === "Paused" ? " The app is paused." : " The app needs a look.") : ""}</span>
  </div>

  <h3 class="sh">Bring it back</h3>
  {#if db.restore.length}<BackTo {db} {title} {changes} ondone={onload} />
  {:else}
    <Row icon="backup" title="Only whole backups" note={db.engine === "postgres" ? "It reaches no minute yet: that starts with the app's next backup." : `${engineOf(db.engine).name} comes back only as a whole backup of the app.`}>
      {#snippet trail()}<a class="b" href="/backups#back">Backups</a>{/snippet}
    </Row>
  {/if}

  <h3 class="sh">Tools outside the cell</h3>
  {#each clients as c (c.name)}
    <Row icon="key" title={c.name} note={`${reach(c)} · added by ${c.by} ${ago(c.created)}`} />
  {/each}
  {#if made}
    <ClientMade {made} {title} ondone={() => (made = null)} />
    {#if late}<Failure error={late} doing="waiting for the database's address" onretry={address} />{/if}
  {:else if adding}
    <form onsubmit={(e) => (e.preventDefault(), add())}>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="in" bind:value={form.name} autofocus required maxlength="30" placeholder="What the tool is, such as power-bi" aria-label="The tool's name" />
      <label class="chk"><input type="checkbox" bind:checked={form.write} />May change data</label>
      <label class="chk"><input type="checkbox" bind:checked={form.public} />From the internet</label>
      <span class="ac"><button class="b p" disabled={doing}>Give it a login</button><button type="button" class="b" onclick={() => (adding = false)}>Cancel</button></span>
    </form>
    {#if failed}<Failure error={failed} onretry={add} />{/if}
  {:else}
    {#if !clients.length}<p class="cap2">A BI tool or a spreadsheet gets a login of its own: it reads this database, always encrypted.</p>{/if}
    <div class="pact"><button class="b" onclick={() => (adding = true)}><Icon name="plus" size={14} />Give a tool access</button></div>
  {/if}

  <Tech cells={[["Engine", engineOf(db.engine).name], ["Room", quantity(db.room)], ["Size read", db.sizeAt ? ago(db.sizeAt) : "never"], ["App", db.app]]} />
</Sheet>

<style>
  .sh {
    margin: var(--s5) 0 var(--s2);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  form {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 14px;
  }
  .in {
    flex: 1 1 220px;
    height: 32px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--hl);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
  }
  .chk {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-sm);
  }
  .ac {
    display: flex;
    gap: 6px;
  }
</style>
