<script lang="ts">
  // Services from outside in one place (E-371): what a laptop, another
  // server or a BI tool may use of the cell, each closed until an admin
  // opens it for a client of its own. Sign-in, models and mail are managed
  // in their sections below; databases here (E-370).
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { plural } from "../lib/text";
  import Button from "../lib/ui/Button.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Tile from "../lib/ui/Tile.svelte";
  import type { IconName } from "../lib/ui/icons";

  type App = components["schemas"]["App"];
  type Client = components["schemas"]["DatabaseClient"];
  type Made = components["schemas"]["DatabaseClientMade"];

  let { admin }: { admin: boolean } = $props();
  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));
  // The console runs at console.<domain>.
  const domain = location.hostname.replace(/^console\./, "");

  let sso = $state<number | null>(null);
  let keys = $state<number | null>(null);
  let boxes = $state<components["schemas"]["Mailboxes"] | null>(null);
  let clients = $state<Client[] | null>(null);
  let apps = $state<App[]>([]);
  let failed = $state("");
  async function load() {
    const [s, k, b, c, a] = await Promise.allSettled([
      api.GET("/v0/sso-clients"),
      api.GET("/v0/models/keys"),
      api.GET("/v0/mailboxes"),
      api.GET("/v0/databases/clients"),
      api.GET("/v0/apps"),
    ]);
    try {
      if (s.status === "fulfilled") sso = must(s.value).length;
      if (k.status === "fulfilled") keys = must(k.value).length;
      if (b.status === "fulfilled") boxes = must(b.value);
      if (a.status === "fulfilled") apps = must(a.value);
      if (c.status === "rejected") throw c.reason;
      clients = must(c.value);
      failed = "";
    } catch (e) {
      failed = msg(e);
    }
  }
  $effect(() => {
    load();
  });

  // A company app's PostgreSQL opens; the API says why another does not.
  type Spec = { owner?: string; source?: { image?: unknown; helm?: unknown }; needs?: { database?: { engine?: string; size?: string }; sharedDatabase?: string } };
  const spec = (a: App) => a.spec as Spec;
  let databases = $derived(apps.filter((a) => spec(a).needs?.database?.engine === "postgres" && !spec(a).owner));
  // Databases of the cell on their own (E-372): apps without a workload
  // that other apps share by name.
  let blocks = $derived(databases.filter((a) => !spec(a).source?.image && !spec(a).source?.helm));
  const users = (b: App) => apps.filter((a) => spec(a).needs?.sharedDatabase === b.name).map((a) => a.title || a.name);
  let adding = $state<{ name: string; size: string } | null>(null);
  let asked = $state<{ text: string; bad?: boolean } | null>(null);
  async function addDatabase(e: SubmitEvent) {
    e.preventDefault();
    if (!adding || busy) return;
    busy = true;
    asked = null;
    const name = adding.name.trim();
    try {
      must(await api.POST("/v0/apps", { body: { name, database: { engine: "postgres", size: adding.size } } }));
      adding = null;
      asked = { text: `Database ${name} is asked for: it shows here once it runs. Apps use it with needs.sharedDatabase: ${name}.` };
      load();
    } catch (err) {
      asked = { text: msg(err), bad: true };
    } finally {
      busy = false;
    }
  }
  let open = $derived(new Set((clients ?? []).map((c) => c.app)).size);

  type Service = { id: string; icon: IconName; name: string; use: string; at: string; count: number | null; unit: string };
  let services = $derived<Service[]>([
    { id: "h-sso", icon: "lock", name: "Sign-in", use: "Outside services sign people in with their cell account", at: `auth.${domain}`, count: sso, unit: "service" },
    { id: "h-model-keys", icon: "spark", name: "Models", use: "An editor or a tool on a laptop calls the cell's models", at: `models.${domain}`, count: keys, unit: "key" },
    {
      id: "h-mailboxes",
      icon: "mail",
      name: "Mail",
      use: "People's mail programs on laptops and phones read and send",
      at: boxes ? `${boxes.host} · IMAP ${boxes.imapPort} · SMTP ${boxes.smtpPort}` : `mail.${domain}`,
      count: boxes ? boxes.mailboxes.length : null,
      unit: "mailbox",
    },
    { id: "h-databases", icon: "database", name: "Databases", use: "A BI tool, a laptop or another server reads an app's data", at: "cell.mesh.internal", count: clients ? clients.length : null, unit: "client" },
  ]);

  let form = $state<{ app: string; name: string; write: boolean; public: boolean } | null>(null);
  let made = $state<Made | null>(null);
  let note = $state<{ text: string; bad?: boolean } | null>(null);
  let busy = $state(false);
  let confirm = $state("");
  async function add(e: SubmitEvent) {
    e.preventDefault();
    if (!form || busy) return;
    busy = true;
    note = null;
    try {
      made = must(await api.POST("/v0/apps/{name}/database/clients", { params: { path: { name: form.app } }, body: { name: form.name.trim(), write: form.write, public: form.public } }));
      form = null;
      load();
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
      must(await api.DELETE("/v0/apps/{name}/database/clients/{client}", { params: { path: { name: c.app, client: c.name } } }));
      confirm = "";
      if (made?.app === c.app && made.name === c.name) made = null;
      note = { text: `Removed ${c.name}: its login to ${c.app} is gone.` };
      load();
    } catch (err) {
      note = { text: msg(err), bad: true };
    } finally {
      busy = false;
    }
  }
  // Where a client connects: the mesh, and the internet while one is public.
  const where = (c: Client) => {
    const o = c.outside;
    if (!o?.port) return o?.message || "opening";
    return c.public && o.public ? `${o.public}:${o.port}` : `${o.mesh || "cell.mesh.internal"}:${o.port}`;
  };
  const url = (m: Made) => `postgresql://${m.user}:${m.password}@${m.public && m.outside?.public ? m.outside.public : "cell.mesh.internal"}:${m.outside?.port ?? 5432}/${m.database}?sslmode=require`;
  let copied = $state("");
  async function copy(value: string) {
    try {
      await navigator.clipboard.writeText(value);
      copied = "Copied";
    } catch {
      copied = "Copy failed";
    }
    setTimeout(() => (copied = ""), 1600);
  }
</script>

<section class="sec" aria-labelledby="h-outside">
  <div class="sec-head">
    <h2 id="h-outside">Services from outside</h2>
    <span>what a laptop, another server or a BI tool may use of the cell; each stays closed until you open it for a client of its own</span>
  </div>
  <ul class="list board">
    {#each services as s (s.id)}
      <li>
        <a class="svc row" href={`#${s.id}`}>
          <Tile icon={s.icon} tone={s.count ? "ok" : "neutral"} size={30} />
          <span class="what"><strong>{s.name}</strong><small>{s.use}</small></span>
          <code class="at mono">{s.at}</code>
          <span class="state">
            {#if s.count === null}<Tag>Not read</Tag>{:else if s.count === 0}<Tag>Closed</Tag>{:else}<Tag tone="ok">Open · {plural(s.count, s.unit, s.unit === "mailbox" ? "mailboxes" : undefined)}</Tag>{/if}
          </span>
        </a>
      </li>
    {/each}
  </ul>
</section>

<section class="sec" aria-labelledby="h-blocks">
  <div class="sec-head">
    <h2 id="h-blocks">Databases of the cell</h2>
    <span>a database on its own that several apps share, backed up and updated by itself; clients from outside reach it like an app's</span>
    {#if admin}<span class="end"><Button kind="outline" size="sm" onclick={() => { adding = { name: "", size: "5Gi" }; asked = null; }}>New database</Button></span>{/if}
  </div>
  {#if adding}
    <form class="add" onsubmit={addDatabase}>
      <label class="field">Name<input bind:value={adding.name} required pattern={"[a-z]([a-z0-9\\-]{0,38}[a-z0-9])?"} placeholder="reports" autocomplete="off" /></label>
      <label class="field">Size<select bind:value={adding.size}><option value="1Gi">1 GB</option><option value="5Gi">5 GB</option><option value="20Gi">20 GB</option><option value="100Gi">100 GB</option></select></label>
      {#if asked}<p class="note fail" role="alert">{asked.text}</p>{/if}
      <div class="buttons"><Button kind="primary" size="sm" type="submit" disabled={busy}>Add database</Button><Button kind="plain" size="sm" type="button" onclick={() => (adding = null)}>Cancel</Button></div>
    </form>
  {/if}
  {#if asked && !adding}<p class="note" class:fail={asked.bad} role="status">{asked.text}</p>{/if}
  <ul class="list">
    {#each blocks as b (b.name)}
      {@const u = users(b)}
      <li>
        <a class="block row" href={`/apps/${b.name}`}>
          <Tile icon="database" tone={b.phase === "Ready" ? "ok" : "neutral"} size={30} />
          <span class="what"><strong>{b.title || b.name}</strong><small>{u.length ? `shared by ${u.join(", ")}` : "no app uses it yet"} · PostgreSQL, {spec(b).needs?.database?.size ?? "1Gi"}</small></span>
          <code class="at mono">needs.sharedDatabase: {b.name}</code>
          <span class="state">{#if b.phase === "Ready"}<Tag tone="ok">Runs</Tag>{:else}<Tag>{b.phase || "Starting"}</Tag>{/if}</span>
        </a>
      </li>
    {:else}
      <li class="empty">No database of its own yet. One that several apps share (a shop and its reports, a form tool and a dashboard) is added here; each app names it in its manifest.</li>
    {/each}
  </ul>
</section>

<section class="sec" aria-labelledby="h-databases">
  <div class="sec-head">
    <h2 id="h-databases">Databases from outside</h2>
    <span>a login of its own per client, read only unless it may change data; devices in the cell's network by default</span>
    {#if admin && databases.length}<span class="end"><Button kind="outline" size="sm" onclick={() => { form = { app: databases[0]?.name ?? "", name: "", write: false, public: false }; note = null; }}>Add a client</Button></span>{/if}
  </div>
  {#if note && !form}<p class="note" class:fail={note.bad} role="status">{note.text}</p>{/if}
  {#if form}
    <form class="add" onsubmit={add}>
      <label class="field">Database of<select bind:value={form.app}>{#each databases as a (a.name)}<option value={a.name}>{a.title || a.name}</option>{/each}</select></label>
      <label class="field">Client<input bind:value={form.name} required pattern={"[a-z][a-z0-9\\-]{0,29}"} placeholder="reports" autocomplete="off" /></label>
      <label class="pick"><input type="checkbox" bind:checked={form.write} />It may change data (default: it only reads)</label>
      <label class="pick"><input type="checkbox" bind:checked={form.public} />It connects from the internet: the database then answers on the cell's address, not only in the cell's network</label>
      {#if note}<p class="note fail" role="alert">{note.text}</p>{/if}
      <div class="buttons"><Button kind="primary" size="sm" type="submit" disabled={busy}>Add</Button><Button kind="plain" size="sm" type="button" onclick={() => (form = null)}>Cancel</Button></div>
    </form>
  {/if}
  {#if made}
    {@const m = made}
    <div class="token" role="status">
      <p><strong>{m.name} logs in to {m.app} as {m.user}</strong>, password shown only now. It {m.write ? "reads and changes" : "reads"} the data, always over TLS{m.public ? ", from anywhere" : ", from devices in the cell's network"}.</p>
      <div class="copy">
        <code class="mono">{m.outside?.port ? url(m) : m.password}</code>
        <Button kind="outline" size="sm" onclick={() => copy(m.outside?.port ? url(m) : m.password)}>{copied || "Copy"}</Button>
        <Button kind="plain" size="sm" onclick={() => (made = null)}>Done</Button>
      </div>
      {#if !m.outside?.port}<p class="later">The address follows in the list once the database opens, within a minute.</p>{/if}
    </div>
  {/if}
  {#if failed}<p class="fail" role="alert">{failed}</p>{/if}
  {#if clients}
    <ul class="list">
      {#each clients as c (`${c.app}.${c.name}`)}
        <li>
          <div class="client row">
            <Tile icon="database" tone={c.public ? "warn" : "neutral"} size={30} />
            <span class="what"><strong>{c.name} <span class="of">in {c.app}</span></strong><small>{c.write ? "reads and changes data" : "reads only"} as <span class="mono">{c.user}</span>, added by {c.by}</small></span>
            <code class="at mono">{where(c)}</code>
            <span class="state">{#if c.public}<Tag tone="warn">Internet</Tag>{:else}<Tag>Cell network</Tag>{/if}</span>
            {#if admin}
              <span class="acts">
                {#if confirm === `${c.app}.${c.name}`}
                  <Button kind="warn" size="sm" disabled={busy} onclick={() => remove(c)}>Remove</Button><Button kind="plain" size="sm" onclick={() => (confirm = "")}>Keep</Button>
                {:else}
                  <Button kind="plain" size="sm" onclick={() => (confirm = `${c.app}.${c.name}`)}>Remove</Button>
                {/if}
              </span>
            {/if}
          </div>
        </li>
      {:else}
        <li class="empty">{open === 0 && databases.length ? "No database is open to the outside." : "No app has a PostgreSQL database to open yet."} A client gets a login of its own; devices in the cell's network reach it at cell.mesh.internal, and the internet only when you say so.</li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .svc,
  .client,
  .block {
    display: grid;
    grid-template-columns: 30px minmax(0, 1fr) minmax(0, 15rem) 8.5rem auto;
    align-items: center;
    gap: 14px;
    padding: 12px 20px;
    color: inherit;
    text-decoration: none;
  }
  .svc,
  .block {
    grid-template-columns: 30px minmax(0, 1fr) minmax(0, 15rem) 8.5rem;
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
  .of {
    font-weight: 400;
    color: var(--color-muted);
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
  .acts {
    display: flex;
    gap: 2px;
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
  .buttons {
    display: flex;
    gap: 6px;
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
  .token {
    margin: 0 0 12px;
    padding: 14px 16px;
    border-radius: var(--radius-box);
    background: var(--color-surface);
    border: 1px solid var(--color-line);
  }
  .token p {
    margin: 0;
    color: var(--color-text);
  }
  .token strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  .token .later {
    margin-top: 8px;
    font-size: 12.5px;
  }
  .copy {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: 10px;
  }
  .copy code {
    flex: 1 1 260px;
    min-width: 0;
    padding: 8px 12px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    border: 1px solid var(--color-hairline);
    font-size: 12.5px;
    overflow-wrap: anywhere;
    user-select: all;
  }
  @media (max-width: 720px) {
    .svc,
    .client,
    .block {
      grid-template-columns: 30px minmax(0, 1fr) auto;
    }
    .at {
      grid-column: 2 / -1;
    }
  }
</style>
