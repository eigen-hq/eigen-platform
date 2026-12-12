<script lang="ts">
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { open, type Change } from "../lib/change";
  import { plural } from "../lib/text";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";

  type App = components["schemas"]["App"];
  // act runs an action and puts what became of it on the page; outcome says
  // what the API made of a change. asking is the page's one request at a time.
  type Act = (what: () => Promise<{ text: string; task?: string }>) => Promise<void>;
  import { askedPorts, portRows, portsChange, portsIn, proto, same, type Port, type PortRow, type Proto } from "../lib/ports";
  import { andList } from "../lib/deploy";

  // host is its address by name; copy and copied hand an address out; note
  // is the page's outcome, cleared when the drawer opens.
  let {
    app,
    admin,
    changes,
    act,
    outcome,
    asking = $bindable(),
    host,
    copy,
    copied,
    wantsCalls,
    note = $bindable(),
  }: {
    app: App;
    admin: boolean;
    changes: Change[];
    act: Act;
    outcome: (c: Change) => { text: string };
    asking: boolean;
    host: string;
    copy: (text: string) => void;
    copied: string;
    wantsCalls: boolean;
    note: { text: string; bad?: boolean; task?: string } | null;
  } = $props();
  const title = $derived(app.title || app.name);
  const path = $derived({ params: { path: { name: app.name } } });

  // Ports besides the web address (E-214). The drawer edits a draft of the
  // whole list, proposed as one change: the patch replaces the list, so a
  // second change made from the same list would drop the first one's ports.
  const asked = $derived(askedPorts(changes));
  const rows = $derived(portRows(app, asked));
  const declared = $derived(portsIn(app.spec) ?? []);
  const address = $derived(rows.find((r) => r.address)?.address);
  const blank = () => ({ port: null as number | null, protocol: "UDP" as Proto, name: "", description: "", targetPort: null as number | null, service: "" });
  let draft = $state<Port[] | null>(null);
  let adding = $state(blank());
  const suggested = $derived(adding.port ? `${adding.protocol.toLowerCase()}-${adding.port}` : "");
  const candidate = $derived.by((): Port | null => {
    if (!adding.port) return null;
    const p: Port = { name: adding.name.trim() || suggested, port: adding.port, protocol: adding.protocol };
    if (adding.description.trim()) p.description = adding.description.trim();
    if (adding.targetPort && adding.targetPort !== adding.port) p.targetPort = adding.targetPort;
    if (adding.service.trim()) p.service = adding.service.trim();
    return p;
  });
  const clash = $derived(candidate && draft?.find((d) => d.name === candidate.name || (d.port === candidate.port && proto(d) === proto(candidate))));
  const drafted = $derived(draft ? portsChange(declared, draft) : "");
  function editPorts() {
    note = null;
    adding = blank();
    draft = declared.map((p) => ({ ...p }));
  }
  function addPort(e: SubmitEvent) {
    e.preventDefault();
    if (!candidate || clash || !draft) return;
    draft = [...draft, candidate];
    adding = blank();
  }
  async function savePorts() {
    if (asking || !draft || !drafted) return;
    asking = true;
    const ports = draft;
    await act(async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { access: { ports } }, reason: `${drafted.charAt(0).toUpperCase()}${drafted.slice(1)}, from the console` } }));
      draft = null;
      return outcome(c);
    });
    asking = false;
  }
  const portTone = (r: PortRow) => (r.closing ? "neutral" : r.state === "Open" ? "ok" : r.state === "Blocked" ? "warn" : "neutral");
  const portWord = (r: PortRow) =>
    r.closing ? "Closing" : ({ Open: "Open", Internal: "Inside the cell", Waiting: "Opening", Blocked: "Blocked", Asked: "Asked for" } as const)[r.state];
  const leadsTo = (p: Port) => (p.service ? `to ${p.service}` : "to the app's web service");
</script>

{#if rows.length || admin}
  <section class="sec" aria-labelledby="h-ports">
    <div class="sec-head">
      <h2 id="h-ports">Ports</h2>
      <span>{declared.length ? `${plural(declared.length, "port")} besides the web address` : "only the web address"}</span>
      {#if admin && !app.owner}
        <span class="end">
          {#if asked}<span class="muted">A port change is on its way.</span>{:else}<button class="go" onclick={editPorts}>Change ports<Icon name="arrow" size={13} stroke={2.2} /></button>{/if}
        </span>
      {/if}
    </div>
    {#if rows.length}
      <ul class="list ports">
        {#each rows as r (`${r.state}:${r.name}`)}
          <li class="port {portTone(r)}" class:closing={r.closing}>
            <span class="plug">
              <Tag mono>{r.protocol}</Tag><b class="num">{r.port}</b>
              {#if r.targetPort && r.targetPort !== r.port}<Icon name="arrow" size={12} stroke={2} /><span class="num inner">{r.targetPort}</span>{/if}
            </span>
            <span class="txt">{r.name}<small>{r.description || leadsTo(r)}</small></span>
            <span class="where">
              {#if r.address && !r.closing}
                <!-- By name first: it outlives a move to another address (E-442). -->
                {@const at = `${host || r.address}:${r.port}`}
                <button class="addr" onclick={() => copy(at)} aria-label="Copy {at}" title={host ? `Also ${r.address}:${r.port}` : undefined}>
                  {at}<Icon name={copied === at ? "check" : "copy"} size={12} stroke={2} />
                </button>
              {/if}
              <Tag tone={portTone(r)}>{portWord(r)}</Tag>
            </span>
            {#if !r.closing && (r.state === "Blocked" || r.state === "Internal" || (r.state === "Waiting" && r.message))}
              <p class="why">{r.message || "An admin sees why."}</p>
            {/if}
          </li>
        {/each}
      </ul>
      {#if app.certificate}
        {@const c = app.certificate}
        <p class="quiet-note tip cert">
          <Icon name="shield" size={13} stroke={2} />
          {c.ready
            ? `${title} encrypts its own connections with a certificate for ${andList(c.names)}, renewed by itself.`
            : `${title} waits for the certificate it encrypts its own connections with${c.message ? `: ${c.message}` : ""}.`}
        </p>
      {/if}
      {#if rows.some((r) => r.state === "Open")}
        <p class="quiet-note tip">A firewall your provider runs in front of the machine must let open ports through as well.</p>
      {/if}
    {:else if app.owner}
      <p class="empty plain">A personal app opens no ports: only its owner reaches it, through the cell's login. Make it a company app to open one.</p>
    {:else}
      <p class="empty plain">{wantsCalls ? `Besides its call server's ports, ${title} is reached on its web address only.` : `${title} is reached on its web address only. Calls, games, mail or devices that speak past the web need a port of their own.`}</p>
    {/if}
  </section>
{/if}

{#if admin && draft}
  <Drawer title="Ports of {title}" subtitle="Each port opens on the cell's address{address ? ` ${address}` : ''} and leads into the app. The new list is a change: it applies once someone approves it." onclose={() => (draft = null)}>
    <div class="form">
      {#if draft.length}
        <ul class="list drafted">
          {#each draft as p (p.name)}
            <li class="line">
              <span class="plug"><Tag mono>{proto(p)}</Tag><b class="num">{p.port}</b></span>
              <span class="txt">{p.name}<small>{p.description || leadsTo(p)}</small></span>
              {#if !declared.some((d) => same(d, p))}<Tag>New</Tag>{/if}
              <button class="x" aria-label="Close port {p.name}" onclick={() => (draft = draft!.filter((d) => d !== p))}><Icon name="x" size={14} stroke={2} /></button>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="hint">No port besides the web address.</p>
      {/if}

      <form class="add" onsubmit={addPort}>
        <h3>Add a port</h3>
        <div class="pair">
          <label class="field">Port <input class="mono" type="number" min="1" max="65535" required bind:value={adding.port} placeholder="7882" /></label>
          <span class="field">Protocol <Segmented label="Protocol" bind:value={adding.protocol} options={[["UDP", "UDP"], ["TCP", "TCP"]]} /></span>
        </div>
        <label class="field">Name <input class="mono" bind:value={adding.name} placeholder={suggested || "media"} pattern={"[a-z]([a-z0-9\\-]{0,13}[a-z0-9])?"} maxlength="15" autocomplete="off" spellcheck="false" /></label>
        <label class="field">What it is for <input bind:value={adding.description} maxlength="200" placeholder="Calls from browsers and phones" autocomplete="off" /></label>
        <details>
          <summary>The app listens on another port or service</summary>
          <div class="pair">
            <label class="field">Port in the app <input class="mono" type="number" min="1" max="65535" bind:value={adding.targetPort} placeholder={adding.port ? String(adding.port) : "same"} /></label>
            <label class="field">Service <input class="mono" bind:value={adding.service} placeholder="the web service" autocomplete="off" spellcheck="false" /></label>
          </div>
          <p class="hint">For an app of several services, such as a chart: the service whose pods take the port. It may read {"{{ .app.name }}"}.</p>
        </details>
        {#if candidate}
          <p class="route" aria-live="polite">
            <span>{address ?? "cell address"}<b>:{candidate.port}</b>/{proto(candidate).toLowerCase()}</span>
            <Icon name="arrow" size={13} stroke={2} />
            <span>{candidate.service ?? title}<b>:{candidate.targetPort ?? candidate.port}</b></span>
          </p>
        {/if}
        {#if clash}<p class="fail" role="alert">The list has {clash.name === candidate?.name ? `a port named ${clash.name}` : `${proto(clash)} ${clash.port}`} already.</p>{/if}
        <Button type="submit" kind="outline" disabled={!candidate || !!clash}><Icon name="plus" size={14} stroke={2} />Add to the list</Button>
      </form>

      {#if drafted}<p class="hint">This {drafted}. A firewall your provider runs in front of the machine must let new ports through as well.</p>{/if}
      {#if note?.bad}<p class="fail" role="alert">{note.text}</p>{/if}
      <div class="actions">
        <Button onclick={savePorts} disabled={!drafted || asking}>Propose</Button>
        <Button kind="plain" onclick={() => (draft = null)}>Cancel</Button>
      </div>
    </div>
  </Drawer>
{/if}

<style>

  .id {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 10px;
    margin: 4px 0 12px;
    font-size: 13px;
  }
  .name {
    font-size: 15px;
    font-weight: 500;
    color: var(--color-ink);
  }
  .open {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 40px;
    padding: 0 16px 0 18px;
    border-radius: var(--radius-tile);
    background: var(--color-ink);
    color: var(--color-on-ink);
    font-weight: 500;
    white-space: nowrap;
  }
  .open:hover {
    background: color-mix(in srgb, var(--color-ink) 88%, var(--color-bg));
  }

  .note {
    margin: 16px 0 0;
    padding: 10px 14px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
  }

  .from {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .quiet-note {
    margin: 0 0 12px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .quiet-note.tip {
    margin: 10px 0 0;
  }
  .quiet-note.cert {
    display: flex;
    gap: 6px;
    align-items: baseline;
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    min-height: 54px;
    padding: 8px 18px;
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
  .access {
    display: grid;
    gap: 12px;
    justify-items: start;
    padding: 16px 18px;
    border-radius: var(--radius-panel);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
  }
  /* The second copy: two machines side by side, the second one filled once copied. */
  .copy {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 10px 18px;
    padding: 14px 18px 14px 15px;
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-line);
    border-left: 3px solid var(--color-line-strong);
    background: var(--color-surface);
  }
  .copy.on {
    border-left-color: var(--color-ok);
  }
  .copy .txt {
    font-size: 13.5px;
    color: var(--color-text);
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
  .port.ok {
    border-left-color: var(--color-ok);
  }
  .port.warn {
    border-left-color: var(--color-warn-edge);
    background: color-mix(in srgb, var(--color-warn-bg) 45%, transparent);
  }
  .plug {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    color: var(--color-muted);
  }
  .num {
    font-family: var(--font-mono);
    font-size: 20px;
    font-weight: 600;
    letter-spacing: -0.02em;
    font-variant-numeric: tabular-nums;
    color: var(--color-ink);
  }
  .num.inner {
    font-size: 14px;
    font-weight: 500;
    color: var(--color-text);
  }
  .closing .num {
    color: var(--color-muted);
    text-decoration: line-through;
  }
  .where {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    justify-self: end;
  }
  .addr {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 26px;
    padding: 0 10px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-chip);
    background: var(--color-surface);
    color: var(--color-ink);
    font-family: var(--font-mono);
    font-size: 12.5px;
    cursor: copy;
  }
  .addr:hover {
    border-color: var(--color-line-strong);
  }
  .why {
    grid-column: 2 / -1;
    margin: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .why::first-letter {
    text-transform: uppercase;
  }
  .warn .why {
    color: var(--color-warn-text);
  }
  .muted {
    color: var(--color-muted);
  }
  .x {
    display: inline-grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border: 0;
    border-radius: var(--radius-control);
    background: none;
    color: var(--color-muted);
  }
  .x:hover {
    background: var(--color-hover);
    color: var(--color-ink);
  }
  .drafted,
  .add {
    justify-self: stretch;
  }
  .add {
    display: grid;
    gap: 12px;
    padding: 16px 18px;
    border: 1px dashed var(--color-line-strong);
    border-radius: var(--radius-panel);
  }
  .add h3 {
    margin: 0;
    font-size: 14px;
    font-weight: 500;
  }
  .add > :global(.btn) {
    justify-self: start;
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: start;
    gap: 12px;
  }
  summary {
    font-size: 13px;
    color: var(--color-text);
    cursor: pointer;
  }
  details[open] summary {
    margin-bottom: 12px;
  }
  details .hint {
    margin-top: 10px;
  }
  .route {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin: 0;
    padding: 12px 14px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    font-family: var(--font-mono);
    font-size: 13px;
    color: var(--color-text);
  }
  .route b {
    font-weight: 600;
    color: var(--color-ink);
  }
  /* A need of the app: its reason reads in full. */
  .port.need {
    grid-template-columns: 24px minmax(0, 1fr) auto;
  }
  .need .txt small {
    white-space: normal;
  }
  @media (max-width: 560px) {
    .port.need {
      grid-template-columns: 24px minmax(0, 1fr);
    }
    .need .where {
      grid-column: 2;
      justify-self: start;
      flex-wrap: wrap;
    }
  }
  @media (max-width: 640px) {
    .port {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .port .txt {
      grid-row: 2;
      grid-column: 1 / -1;
    }
    .port .where {
      grid-row: 3;
      grid-column: 1 / -1;
      justify-self: start;
    }
    .why {
      grid-column: 1 / -1;
    }
  }
  .hint {
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .form {
    display: grid;
    gap: 14px;
    justify-items: start;
  }
  .form .field {
    justify-self: stretch;
  }
</style>
