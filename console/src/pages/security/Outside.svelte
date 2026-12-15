<script lang="ts">
  // What laptops, other servers and tools may use of the cell (E-371), as
  // a sheet: each way stays closed until an admin opens it for a client of
  // its own. The cell's own shared databases are added here (E-372); a
  // tool's login to a database is given under Databases (E-370, E-418).
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { ENGINES, engineOf, type Engine } from "../../lib/dbconnect";
  import { mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { plural, quantity } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";

  type App = components["schemas"]["App"];
  type Client = components["schemas"]["DatabaseClient"];

  let { admin }: { admin: boolean } = $props();
  // The console runs at console.<domain>.
  const domain = location.hostname.replace(/^console\./, "");

  let sso = $state<number | null>(null);
  let keys = $state<number | null>(null);
  let boxes = $state<components["schemas"]["Mailboxes"] | null>(null);
  let clients = $state<Client[] | null>(null);
  let apps = $state<App[]>([]);
  let failed = $state<unknown>(null);
  async function load() {
    const [s, k, b, c, a] = await Promise.allSettled([api.GET("/v0/sso-clients"), api.GET("/v0/models/keys"), api.GET("/v0/mailboxes"), api.GET("/v0/databases/clients"), api.GET("/v0/apps")]);
    try {
      if (s.status === "fulfilled") sso = must(s.value).length;
      if (k.status === "fulfilled") keys = must(k.value).length;
      if (b.status === "fulfilled") boxes = must(b.value);
      if (a.status === "fulfilled") apps = must(a.value);
      if (c.status === "rejected") throw c.reason;
      clients = must(c.value);
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    load();
  });

  // A company app's database, whatever its engine; a personal app's stays its owner's (E-431).
  type Spec = { owner?: string; copyOf?: unknown; source?: { image?: unknown; helm?: unknown }; needs?: { database?: { engine?: Engine; size?: string }; sharedDatabase?: string } };
  const spec = (a: App) => a.spec as Spec;
  const databases = $derived(apps.filter((a) => spec(a).needs?.database && !spec(a).owner && !spec(a).copyOf));
  const engine = (a: App) => engineOf(spec(a).needs?.database?.engine);
  // The cell's own databases (E-372): no workload, other apps share them by name.
  const blocks = $derived(databases.filter((a) => !spec(a).source?.image && !spec(a).source?.helm));
  const users = (b: App) => apps.filter((a) => spec(a).needs?.sharedDatabase === b.name).map((a) => a.title || a.name);
  const title = (name: string) => apps.find((a) => a.name === name)?.title || name;

  type Way = { icon: IconName; name: string; use: string; count: number | null; unit: string; href: string };
  const ways = $derived<Way[]>([
    { icon: "login", name: "Sign-in", use: "outside services sign people in with their cell account", count: sso, unit: "service", href: "/access" },
    { icon: "spark", name: "Models", use: "an editor or a tool on a laptop asks the cell's models", count: keys, unit: "key", href: "/ai" },
    { icon: "mail", name: "Mail", use: "mail programs on laptops and phones read and send", count: boxes ? boxes.mailboxes.length : null, unit: "mailbox", href: "/mail" },
    { icon: "db", name: "Databases", use: "a BI tool, a laptop or a server reads an app's data", count: clients ? clients.length : null, unit: "login", href: "/databases" },
  ]);

  let busy = $state(false);
  let adding = $state<{ name: string; size: string; engine: Engine } | null>(null);
  let note = $state("");
  let slip = $state<{ error: unknown; again: () => void } | null>(null);
  const SIZES: [string, string][] = [["1Gi", "1 GB"], ["5Gi", "5 GB"], ["20Gi", "20 GB"], ["100Gi", "100 GB"]];
  async function addDatabase(e: SubmitEvent) {
    e.preventDefault();
    if (!adding || busy) return;
    busy = true;
    slip = null;
    const name = adding.name.trim();
    try {
      const en = engineOf(adding.engine);
      must(await api.POST("/v0/apps", { body: { name, database: { engine: en.key, size: adding.size } } }));
      adding = null;
      note = `The ${en.name} database ${name} is on its way: it shows here once it runs, and apps name it to share it.`;
      load();
    } catch (err) {
      slip = { error: err, again: () => addDatabase(e) };
    } finally {
      busy = false;
    }
  }
  let confirm = $state("");
  async function remove(c: Client) {
    busy = true;
    slip = null;
    try {
      must(await api.DELETE("/v0/apps/{name}/database/clients/{client}", { params: { path: { name: c.app, client: c.name } } }));
      confirm = "";
      note = `${c.name} has no login to ${title(c.app)} any more.`;
      load();
    } catch (err) {
      slip = { error: err, again: () => remove(c) };
    } finally {
      busy = false;
    }
  }
</script>

{#if note}<p class="said" role="status"><Icon name="check" size={14} />{note}</p>{/if}
{#if slip}<Failure error={slip.error} onretry={slip.again} />{/if}
{#if failed}<Failure error={failed} doing="reading what connects from outside" onretry={load} />{/if}

<span class="cap2 apc">Each closed until you open it for one</span>
<div class="blk">
  {#each ways as w (w.name)}
    <Row icon={w.icon} title={w.name} note={w.use} href={w.href}>
      {#snippet trail()}{#if w.count === null}<span class="qt">not read</span>{:else if w.count}<Ok text="open · {plural(w.count, w.unit, w.unit === 'mailbox' ? 'mailboxes' : undefined)}" />{:else}<span class="qt">closed</span>{/if}{/snippet}
    </Row>
  {/each}
</div>

<span class="cap2 apc">The cell's own databases</span>
<div class="blk two">
  {#each blocks as b (b.name)}
    {@const u = users(b)}
    <Row title={b.title || b.name} note="{engine(b).name}, {quantity(spec(b).needs?.database?.size ?? '1Gi')} · {u.length ? `shared by ${u.join(', ')}` : 'no app uses it yet'}" href={itemPath("/apps", b.name)}>
      {#snippet lead()}<AppIcon title={engine(b).name} mark={mark([engine(b).logo])} size={32} />{/snippet}
      {#snippet trail()}{#if b.phase === "Ready"}<Ok text="runs" />{:else}<span class="qt">{b.phase || "starting"}</span>{/if}{/snippet}
    </Row>
  {:else}
    <Row icon="db" title="None yet" note="one database that several apps share, such as a shop and its reports" />
  {/each}
  {#if admin}
    {#if adding}
      <form class="add" onsubmit={addDatabase}>
        <div class="chips" role="group" aria-label="Engine">
          {#each ENGINES as en (en.key)}<button type="button" class:on={adding.engine === en.key} aria-pressed={adding.engine === en.key} title={en.when} onclick={() => (adding!.engine = en.key)}><AppIcon title={en.name} mark={mark([en.logo])} size={18} />{en.name}</button>{/each}
        </div>
        <p class="hint">{engineOf(adding.engine).when}</p>
        <div class="chips" role="group" aria-label="Size">
          {#each SIZES as [v, l] (v)}<button type="button" class:on={adding.size === v} aria-pressed={adding.size === v} onclick={() => (adding!.size = v)}>{l}</button>{/each}
        </div>
        <span class="line">
          <input bind:value={adding.name} required pattern={"[a-z]([a-z0-9\\-]{0,38}[a-z0-9])?"} placeholder="Its name, such as reports" aria-label="Name" autocomplete="off" />
          <button type="button" class="b sm" onclick={() => (adding = null)}>Cancel</button>
          <button class="b p sm" disabled={busy}>Add it</button>
        </span>
      </form>
    {:else}
      <div class="pline"><button class="b sm" onclick={() => ((adding = { name: "", size: "5Gi", engine: "postgres" }), (note = ""))}><Icon name="plus" size={14} />New database</button></div>
    {/if}
  {/if}
</div>

<span class="cap2 apc">Tools with a login to a database</span>
<div class="blk two">
  {#each clients ?? [] as c (`${c.app}.${c.name}`)}
    <Row title="{c.name} in {title(c.app)}" note="{c.write ? 'reads and changes data' : 'reads only'} · {c.public ? 'from the internet' : c.owner ? `${c.owner}'s devices` : 'from the cell network'} · added by {c.by}">
      {#snippet lead()}<AppIcon title={engineOf(c.engine).name} mark={mark([engineOf(c.engine).logo])} size={32} />{/snippet}
      {#snippet trail()}
        {#if admin}
          {#if confirm === `${c.app}.${c.name}`}<button class="b sm" onclick={() => (confirm = "")}>Keep</button><button class="b p sm" disabled={busy} onclick={() => remove(c)}>Remove</button>
          {:else}<button class="b sm" onclick={() => (confirm = `${c.app}.${c.name}`)}>Remove</button>{/if}
        {/if}
      {/snippet}
    </Row>
  {:else}
    <Row icon="db" title="No tool has a login" note="a tool gets one of its own, read only unless it may change data" />
  {/each}
  {#if admin}<div class="pline"><a class="lk" href="/databases">Give a tool a login under Databases ›</a></div>{/if}
</div>

<Tech cells={[["Sign-in", `auth.${domain}`], ["Models", `models.${domain}`], ["Mail", boxes ? `${boxes.host}, IMAP ${boxes.imapPort}, SMTP ${boxes.smtpPort}` : `mail.${domain}`], ["Databases", "cell.mesh.internal"], ...(clients ?? []).map((c) => [`${c.name} logs in as`, `${c.user} at ${c.outside?.port ? `${c.public && c.outside.public ? c.outside.public : c.outside.mesh || "cell.mesh.internal"}:${c.outside.port}` : "opening"}`] as [string, string])]} />

<style>
  .said {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
  }
  .apc {
    display: block;
    margin: var(--s4) 0 8px;
  }
  .apc:first-of-type {
    margin-top: 0;
  }
  .blk {
    border-radius: var(--r-md);
    background: var(--bg-page);
    padding: 4px 16px;
  }
  .blk :global(.prow .mt.neu) {
    background: var(--surface);
  }
  .qt {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  .add {
    display: grid;
    gap: 8px;
    padding: 8px 0 12px;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chips button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 28px;
    padding: 4px 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 500;
    cursor: pointer;
  }
  .chips button.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .hint {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .line {
    display: flex;
    gap: 6px;
  }
  .line input {
    flex: 1;
    min-width: 0;
    height: 30px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    border: 1px solid var(--line);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-cap);
  }
  .pline .b {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin-left: 0;
  }
  @media (max-width: 520px) {
    .two :global(.prow) {
      grid-template-columns: 32px minmax(0, 1fr);
    }
    .two :global(.prow .tr) {
      grid-column: 2;
      justify-self: start;
    }
  }
</style>
