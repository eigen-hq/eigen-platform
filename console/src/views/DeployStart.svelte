<script lang="ts">
  // The start of a deploy as a setup (E-255): the app's name and who it is
  // for, the building blocks as switches, how people get in, storage,
  // settings and secrets. Beside it the app's receipt writes itself: what
  // it gets, what the person adds (+) and takes away (-). Only what differs
  // from what the platform found goes to the API. On a running app's page
  // (E-361) the same switches change its setup: app holds who it is for and
  // where the change goes, and the found setup is the app's own.
  import { api } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { BLOCKS, ENGINES, LOGINS, draftOf, draftProblems, has, money, parseEnv, receipt, secretName, setupFrom, type Deploy, type Draft, type Setup } from "../lib/deploy";
  import { NAME } from "../lib/package";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import { mark } from "../lib/logos";
  import Flip from "../lib/ui/Flip.svelte";
  import Mark from "../lib/ui/Mark.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";

  type Start = components["schemas"]["DeployStartRequest"];
  // verb names the button: a start prepares the app, an adjusted one
  // prepares it again (E-355). current is the start being adjusted: the
  // form begins with it, and with nothing changed its button keeps it.
  type App = { personal: boolean; onsave: (setup: Setup) => void };
  let {
    d,
    busy,
    onstart,
    verb,
    app,
    current,
    oncancel,
  }: {
    d: Pick<Deploy, "found" | "proposedName" | "detected">;
    busy: boolean;
    onstart?: (body: Start) => void;
    verb?: string;
    app?: App;
    current?: Pick<Start, "name" | "mode" | "port">;
    oncancel?: () => void;
  } = $props();

  let appName = $state("");
  let touched = false;
  let mode = $state<"company" | "personal">("company");
  let port = $state("");
  let draft = $state<Draft>(draftOf());
  let seeded = false;
  // The proposed name and the found setup arrive with the deploy; a person's
  // edits stay while it is read again.
  $effect(() => {
    if (!touched && (current?.name || d.proposedName)) appName = current?.name || d.proposedName || "";
    if (!seeded) {
      draft = draftOf(d.found, app?.personal ?? current?.mode === "personal");
      if (current) {
        mode = current.mode;
        port = current.port ? String(current.port) : "";
      }
      seeded = true;
    }
  });

  const personal = $derived(app ? app.personal : mode === "personal");
  // The AI models cost money: own apps get them once an admin set what each
  // person may spend (E-492).
  let mine = $state<components["schemas"]["MyModels"]>();
  let asked = false;
  $effect(() => {
    if (!personal || asked) return;
    asked = true;
    api.GET("/v0/me/models").then(
      (r) => (mine = r.data),
      () => {}, // the start says the same when it refuses
    );
  });
  const shut = (b: (typeof BLOCKS)[number]) => (!personal ? "" : b.personal || (b.key === "models" && mine?.closed) || "");
  // The internet starts as it is for whom the app is, until the person says.
  let chose = false;
  $effect(() => {
    if (!chose) draft.blocks.internet.use = has(d.found, "internet", personal);
  });
  const nameProblem = $derived(appName && !NAME.test(appName) ? "Starts with a letter; lowercase letters, digits and dashes, up to 40." : "");
  const problems = $derived(draftProblems(draft, personal));
  const lines = $derived(receipt(d.found, draft, personal));
  const changed = $derived(setupFrom(d.found, draft, personal));
  const same = $derived(!!current && appName === current.name && mode === current.mode && Number(port || 0) === (current.port ?? 0) && !changed);
  const domain = location.hostname.startsWith("console.") ? location.hostname.slice("console.".length) : "";
  const brings = $derived(
    d.detected?.kind === "compose" && d.detected.services?.length
      ? `The Compose file brings its own services: ${d.detected.services.join(", ")}. Packer makes a Postgres, MariaDB, MySQL, Redis or MinIO among them the cell's; switch on what it still lacks.`
      : d.found
        ? "This is what the platform found. Switch on what the app still needs, off what it does not use."
        : "Switch on what the app needs. The platform adds what its files ask for anyway.",
  );

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (same && oncancel) return oncancel();
    if (!appName || nameProblem || problems.length) return;
    const setup = setupFrom(d.found, draft, personal);
    if (app) {
      if (setup) app.onsave(setup);
      return;
    }
    onstart?.({ name: appName, mode, ...(port ? { port: Number(port) } : {}), ...(setup ? { setup } : {}) });
  }

  // A pasted .env file in a setting's name becomes one row per line; its
  // secrets become secrets, without their values.
  let moved = $state<string[]>([]);
  function paste(e: ClipboardEvent, i: number) {
    const rows = parseEnv(e.clipboardData?.getData("text") ?? "");
    if (rows.length < 1 || !(e.clipboardData?.getData("text") ?? "").includes("=")) return;
    e.preventDefault();
    const plain = rows.filter((r) => !secretName(r.name));
    const hidden = rows.filter((r) => secretName(r.name)).map((r) => r.name);
    draft.settings = [...draft.settings.filter((s, j) => j !== i && !rows.some((r) => r.name === s.name)), ...plain];
    draft.secrets = [...draft.secrets.filter((s) => !hidden.includes(s.name)), ...hidden.map((name) => ({ name, description: "" }))];
    moved = hidden;
  }
  function makeSecret(i: number) {
    const [s] = draft.settings.splice(i, 1);
    if (s && !draft.secrets.some((x) => x.name === s.name)) draft.secrets.push({ name: s.name, description: "" });
  }
  const count = (n: number) => (n ? String(n) : "");
  // A section's content in a few words: what the row shows closed.
  const list = (xs: string[], none: string) => (xs.length ? (xs.length > 3 ? `${xs.slice(0, 3).join(", ")} and ${xs.length - 3} more` : xs.join(", ")) : none);
  const waysSummary = $derived(
    [port ? `port ${port}` : d.detected?.port ? `port ${d.detected.port}` : "", draft.ports.length ? `${draft.ports.length} more ${draft.ports.length === 1 ? "port" : "ports"}` : "", draft.hosts.length ? `${draft.hosts.length} more ${draft.hosts.length === 1 ? "name" : "names"}` : ""].filter(Boolean).join(", ") || "a web address",
  );
  const storageSummary = $derived(list(draft.storage.map((x) => `${x.path || "a folder"} ${x.size || "?"} GiB`), "nothing kept: it starts fresh after a restart"));
  const settingsSummary = $derived(list(draft.settings.map((x) => x.name).filter(Boolean), "none"));
  const secretsSummary = $derived(list(draft.secrets.map((x) => x.name).filter(Boolean), "none"));
  const blockMark = (k: string) => (k === "database" ? mark([draft.engine === "postgres" ? "postgresql" : draft.engine]) : k === "cache" ? mark(["redis"]) : k === "turn" ? mark(["webrtc"]) : undefined);
  // The variable editor of a block, open for one at a time.
  let wiring = $state("");
</script>

<section class="sec" aria-labelledby="h-start">
  <div class="sec-head"><h2 id="h-start">{app ? "Its setup" : "Set it up and start it"}</h2><span>{app ? "What it has now; each row opens its details." : "What the platform found is set. Each row opens its details."}</span></div>
  <form class="start" onsubmit={submit}>
    <div class="groups">
      {#if !app}
        <div class="top">
          <label class="field nm">Name, also its address
            <span class="addr"><input class="mono" bind:value={appName} oninput={() => (touched = true)} autocomplete="off" spellcheck="false" aria-invalid={!!nameProblem} />{#if domain}<span class="mono dim">.{domain}</span>{/if}</span></label>
          <div class="who">
            <span class="lbl">Who it is for</span>
            <Segmented bind:value={mode} label="Who it is for" options={[["company", "The company"], ["personal", "Just me"]]} />
          </div>
          {#if nameProblem}<p class="problem">{nameProblem}</p>{/if}
          <p class="lead">{personal ? "Only you open it, nobody approves it, and it goes away when you stop opening it. It runs in a sandbox and reaches nothing outside until you allow it." : "Everyone you let in can open it. You see what it gets before it installs."}</p>
        </div>
      {/if}

      <div class="rows" role="group" aria-label="What the cell runs for it">
        <p class="rh">What the cell runs for it</p>
        {#if !app}<p class="lead small">{brings}</p>{/if}
        {#each BLOCKS as b (b.key)}
          {@const x = draft.blocks[b.key]}
          {@const why = shut(b)}
          {@const off = !!why}
          {@const m = blockMark(b.key)}
          <div class="row-b" class:on={x.use && !off}>
            <span class="glyph">{#if m}<Mark mark={m} size={16} />{:else}<Icon name={b.icon} size={16} />{/if}</span>
            <span class="what">
              <strong>{b.title}{#if b.key === "database" && x.use && !off}{" "}<span class="dim">{ENGINES.find(([k]) => k === draft.engine)?.[1]}</span>{/if}</strong>
              <small>{why ? why : x.use && b.key === "models" && mine?.limit ? `Counts toward your AI limit: ${money(mine.spent, mine.currency)} of ${money(mine.limit, mine.currency)} this month.` : x.use && b.env ? `The app reads it from ${[x.env, b.keyEnv && x.keyEnv].filter(Boolean).join(" and ")}.` : b.text}</small>
            </span>
            {#if x.use && !off && b.env}<button type="button" class="edit" aria-expanded={wiring === b.key} onclick={() => (wiring = wiring === b.key ? "" : b.key)}>{wiring === b.key ? "Done" : "Change"}</button>{/if}
            <span class="flip"><Flip on={x.use && !off} label={b.title} disabled={off} onflip={() => ((x.use = !x.use), b.key === "internet" && (chose = true))} /></span>
            {#if wiring === b.key && x.use && !off}
              <div class="wire">
                {#if b.key === "database"}
                  <label><span>Engine</span><select class="input" bind:value={draft.engine} aria-label="Database engine">{#each ENGINES as [k, t] (k)}<option value={k}>{t}</option>{/each}</select></label>
                {/if}
                <label><span>The app reads it from</span><input class="input mono" bind:value={x.env} spellcheck="false" autocomplete="off" aria-label="{b.title}: variable" /></label>
                {#if b.keyEnv}<label><span>{b.key === "malwareScan" ? "and its port from" : "and its key from"}</span><input class="input mono" bind:value={x.keyEnv} spellcheck="false" autocomplete="off" aria-label="{b.title}: {b.key === 'malwareScan' ? 'port' : 'key'} variable" /></label>{/if}
              </div>
            {/if}
          </div>
        {/each}
      </div>

      <div class="rows" role="group" aria-label="How people get in">
        <p class="rh">How people get in</p>
        <div class="row-b static">
          <span class="glyph"><Icon name="lock" size={16} /></span>
          <span class="what"><strong>Sign-in</strong><small>{personal ? "Only you, through the cell's login." : LOGINS.find(([k]) => k === draft.login)?.[1]}{#if app && !personal} It stays as installed: to change it, remove the app and install it again.{/if}</small></span>
          {#if !personal && !app}<Segmented bind:value={draft.login} label="How people sign in" options={[["proxy", "Cell's login"], ["oidc", "Cell accounts"], ["none", "Open"]]} />{/if}
        </div>
        <details class="row-d" open={false}>
          <summary><span class="glyph"><Icon name="globe" size={16} /></span><span class="what"><strong>Ways in</strong><small>{personal ? "A personal app opens no ports and no other names." : waysSummary}</small></span><span class="chev" aria-hidden="true"></span></summary>
          <div class="body">
            {#if !app}<label class="field port">Port it listens on
              <input class="mono" type="number" min="1" max="65535" bind:value={port} placeholder={d.detected?.port ? String(d.detected.port) : "found by the platform"} /></label>{/if}
            {#if !personal}
              <p class="lead">Ports on the cell's address for clients other than a browser (calls, games, mail), and further names. An admin opens each.</p>
              {#each draft.ports as p, i (i)}
                <div class="row-edit ports">
                  <input class="input mono" type="number" min="1" max="65535" bind:value={p.port} placeholder="7882" aria-label="Port" />
                  <Segmented bind:value={p.protocol} label="Protocol" options={[["TCP", "TCP"], ["UDP", "UDP"]]} />
                  <input class="input" bind:value={p.description} placeholder="What it is for" aria-label="What the port is for" />
                  <button type="button" class="drop" aria-label="Remove port {p.port}" onclick={() => draft.ports.splice(i, 1)}><Icon name="x" size={14} /></button>
                </div>
              {/each}
              {#each draft.hosts as h, i (i)}
                <div class="row-edit hosts">
                  <span class="host"><input class="input mono" bind:value={h.subdomain} placeholder="turn" spellcheck="false" autocomplete="off" aria-label="Name" />{#if domain}<span class="mono">.{domain}</span>{/if}</span>
                  <Segmented bind:value={h.kind} label="Kind" options={[["http", "Web"], ["tcp", "TLS stream"]]} />
                  <input class="input mono" type="number" min="1" max="65535" bind:value={h.port} placeholder="port" aria-label="Port of the name" />
                  <button type="button" class="drop" aria-label="Remove name {h.subdomain}" onclick={() => draft.hosts.splice(i, 1)}><Icon name="x" size={14} /></button>
                </div>
              {/each}
              <div class="adds">
                <Button kind="plain" size="sm" disabled={draft.ports.length >= 16} onclick={() => draft.ports.push({ port: "", protocol: "UDP", description: "" })}><Icon name="plus" size={13} stroke={2} />Port</Button>
                <Button kind="plain" size="sm" disabled={draft.hosts.length >= 4} onclick={() => draft.hosts.push({ subdomain: "", kind: "http", port: "" })}><Icon name="plus" size={13} stroke={2} />Name</Button>
              </div>
            {/if}
          </div>
        </details>
      </div>

      <div class="rows" role="group" aria-label="What it keeps and reads">
        <p class="rh">What it keeps and reads</p>
        <details class="row-d">
          <summary><span class="glyph"><Icon name="disk" size={16} /></span><span class="what"><strong>Storage</strong><small>{storageSummary}</small></span><span class="chev" aria-hidden="true"></span></summary>
          <div class="body">
            <p class="lead">Folders the app keeps across restarts and updates. Everything else starts fresh.</p>
            {#each draft.storage as x, i (i)}
              <div class="row-edit storage">
                <input class="input mono" bind:value={x.path} placeholder="/data" spellcheck="false" autocomplete="off" aria-label="Folder" />
                <span class="size"><input class="input mono" type="number" min="0.1" step="any" bind:value={x.size} aria-label="Size in GiB" /><span>GiB</span></span>
                <button type="button" class="drop" aria-label="Remove folder {x.path}" onclick={() => draft.storage.splice(i, 1)}><Icon name="x" size={14} /></button>
              </div>
            {/each}
            <div class="adds"><Button kind="plain" size="sm" disabled={draft.storage.length >= 16} onclick={() => draft.storage.push({ path: "", size: "1" })}><Icon name="plus" size={13} stroke={2} />Folder</Button></div>
          </div>
        </details>
        <details class="row-d">
          <summary><span class="glyph"><Icon name="wrench" size={16} /></span><span class="what"><strong>Settings <span class="dim">{count(draft.settings.length)}</span></strong><small>{settingsSummary}</small></span><span class="chev" aria-hidden="true"></span></summary>
          <div class="body">
            <p class="lead">Values the app reads from its environment. Paste an .env file into a name to add all of it.</p>
            {#each draft.settings as x, i (i)}
              <div class="row-edit settings">
                <input class="input mono" bind:value={x.name} onpaste={(e) => paste(e, i)} placeholder="TZ" spellcheck="false" autocomplete="off" aria-label="Setting name" />
                {#if secretName(x.name)}
                  <Button kind="outline" size="sm" onclick={() => makeSecret(i)}><Icon name="lock" size={13} stroke={2} />Make it a secret</Button>
                {:else}
                  <input class="input mono" bind:value={x.value} placeholder="Europe/Berlin" spellcheck="false" autocomplete="off" aria-label="Value of {x.name || 'the setting'}" />
                {/if}
                <button type="button" class="drop" aria-label="Remove setting {x.name}" onclick={() => draft.settings.splice(i, 1)}><Icon name="x" size={14} /></button>
              </div>
            {/each}
            {#if moved.length}<p class="lead"><Icon name="lock" size={13} stroke={2} />{moved.join(", ")} went to Secrets: you enter {moved.length === 1 ? "its value" : "their values"} after the start.</p>{/if}
            <div class="adds"><Button kind="plain" size="sm" disabled={draft.settings.length >= 64} onclick={() => draft.settings.push({ name: "", value: "" })}><Icon name="plus" size={13} stroke={2} />Setting</Button></div>
          </div>
        </details>
        <details class="row-d">
          <summary><span class="glyph"><Icon name="key" size={16} /></span><span class="what"><strong>Secrets you enter <span class="dim">{count(draft.secrets.length)}</span></strong><small>{secretsSummary}</small></span><span class="chev" aria-hidden="true"></span></summary>
          <div class="body">
            <p class="lead"><Icon name="lock" size={13} stroke={2} />Passwords and keys only a person knows. Name them here; you enter their values after the start, and nobody reads them back.</p>
            {#each draft.secrets as x, i (i)}
              <div class="row-edit settings">
                <input class="input mono" bind:value={x.name} placeholder="SMTP_PASSWORD" spellcheck="false" autocomplete="off" aria-label="Secret name" />
                <input class="input" bind:value={x.description} placeholder="What it is, so the person who enters it knows" aria-label="What {x.name || 'the secret'} is" />
                <button type="button" class="drop" aria-label="Remove secret {x.name}" onclick={() => draft.secrets.splice(i, 1)}><Icon name="x" size={14} /></button>
              </div>
            {/each}
            {#if !app}<div class="adds"><Button kind="plain" size="sm" disabled={draft.secrets.length >= 16} onclick={() => draft.secrets.push({ name: "", description: "" })}><Icon name="plus" size={13} stroke={2} />Secret</Button></div>{/if}
          </div>
        </details>
      </div>
    </div>

    <aside class="receipt" aria-labelledby="h-receipt">
      <h3 id="h-receipt"><span class="mono">{appName || "the app"}</span>{#if domain}<span class="dom mono">.{domain}</span>{/if}</h3>
      <ul>
        {#each lines as l, i (i)}
          <li class:gone={l.mark === "-"}>
            <span class="mark mono" aria-label={l.mark === "+" ? "added" : l.mark === "-" ? "removed" : undefined}>{l.mark}</span>
            <Icon name={l.icon} size={14} />
            <span class="text">{l.text}{#if l.detail}<small class="mono">{l.detail}</small>{/if}</span>
          </li>
        {/each}
      </ul>
      {#if problems.length}
        <ul class="problems">{#each problems as p (p)}<li>{p}</li>{/each}</ul>
      {/if}
      {#if app}
        <p class="decides">{personal ? "Applies at once; the app restarts with it." : "Goes through the app's approval, then the app restarts with it."}</p>
        <Button type="submit" size="lg" disabled={busy || !changed || problems.length > 0}>{changed ? "Save the change" : "Nothing changed yet"}</Button>
      {:else}
        <p class="decides">{personal ? "Installs at once, only for you." : "The platform prepares it; you see what it gets, then install it."}</p>
        <div class="go">
          <Button type="submit" size="lg" disabled={busy || (!same && (!appName || !!nameProblem || problems.length > 0))}>{same && oncancel ? "Keep it as it is" : (verb ?? (personal ? "Install it for me" : "Prepare it"))}</Button>
          {#if oncancel && !same}<Button kind="plain" onclick={oncancel}>Cancel</Button>{/if}
        </div>
      {/if}
    </aside>
  </form>
</section>

<style>
  .start {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 320px;
    gap: 28px;
    align-items: start;
  }
  .groups {
    display: grid;
    gap: 22px;
    min-width: 0;
  }
  .top {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: end;
    gap: 10px 16px;
  }
  .top .lead,
  .top .problem {
    grid-column: 1 / -1;
  }
  .addr {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .addr input {
    flex: 1;
    min-width: 0;
  }
  .who {
    display: grid;
    gap: 6px;
  }
  .lbl {
    font-size: 13px;
    color: var(--color-text);
  }
  .lead {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .lead.small {
    padding: 0 16px 8px;
  }
  .dim {
    font-weight: 400;
    color: var(--color-muted);
  }
  .port {
    max-width: 220px;
  }
  .problem {
    margin: 0;
    font-size: 13px;
    color: var(--color-warn-ink);
  }
  input[aria-invalid="true"] {
    border-color: var(--color-warn);
  }

  /* Rows, as in settings: what it is and what it is set to, closed; its editor one click deeper. */
  .rows {
    display: grid;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-panel);
    background: var(--color-surface);
    overflow: hidden;
  }
  .rh {
    margin: 0;
    padding: 14px 16px 8px;
    font-size: 12.5px;
    font-weight: 500;
    color: var(--color-muted);
  }
  .row-b,
  .row-d summary {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) auto auto;
    align-items: center;
    gap: 12px;
    min-height: 58px;
    padding: 10px 16px;
  }
  .row-b + .row-b,
  .row-b + .row-d,
  .row-d + .row-d,
  .rh + .row-b,
  .rh + .row-d,
  .lead.small + .row-b {
    border-top: 1px solid var(--color-hairline);
  }
  .row-b.static {
    grid-template-columns: 32px minmax(0, 1fr) auto;
  }
  .glyph {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 10px;
    background: var(--color-tile);
    color: var(--color-text);
  }
  .row-b.on .glyph {
    background: var(--color-logo);
    box-shadow: 0 0 0 1px var(--color-line);
    color: #3d3a33;
  }
  .what {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .what strong {
    font-size: 14px;
    font-weight: 600;
    color: var(--color-ink);
  }
  .what small {
    font-size: 12.5px;
    line-height: 1.45;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .row-b:not(.on):not(.static) .what strong {
    color: var(--color-text);
  }
  .edit {
    border: 0;
    padding: 4px 8px;
    border-radius: var(--radius-chip);
    background: none;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .edit:hover {
    background: var(--color-hover);
    color: var(--color-ink);
  }
  .flip {
    grid-column: 4;
  }
  .wire {
    grid-column: 2 / -1;
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
    gap: 8px;
    padding: 4px 0 6px;
  }
  .wire label {
    display: grid;
    gap: 4px;
    font-size: 12px;
    color: var(--color-muted);
  }
  .wire .input {
    height: 32px;
    font-size: 12.5px;
  }
  .row-d summary {
    grid-template-columns: 32px minmax(0, 1fr) auto;
    cursor: pointer;
    list-style: none;
  }
  .row-d summary::-webkit-details-marker {
    display: none;
  }
  .row-d summary:hover {
    background: var(--color-hover);
  }
  .chev {
    width: 7px;
    height: 7px;
    margin-right: 6px;
    border-right: 1.5px solid var(--color-muted);
    border-bottom: 1.5px solid var(--color-muted);
    transform: rotate(-45deg);
    transition: transform 0.16s ease;
  }
  .row-d[open] .chev {
    transform: rotate(45deg);
  }
  .body {
    display: grid;
    gap: 10px;
    padding: 4px 16px 16px 60px;
  }
  .row-edit {
    display: grid;
    align-items: center;
    gap: 8px;
  }
  .row-edit .input {
    width: 100%;
    min-width: 0;
    height: 34px;
    font-size: 13px;
  }
  .ports {
    grid-template-columns: 96px auto minmax(0, 1fr) auto;
  }
  .hosts {
    grid-template-columns: minmax(0, 1fr) auto 96px auto;
  }
  .storage {
    grid-template-columns: minmax(0, 1fr) 130px auto;
  }
  .settings {
    grid-template-columns: minmax(0, 0.8fr) minmax(0, 1.2fr) auto;
  }
  .host,
  .size {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .drop {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 30px;
    height: 30px;
    border: 0;
    border-radius: var(--radius-control);
    background: none;
    color: var(--color-muted);
  }
  .drop:hover {
    background: var(--color-hover);
    color: var(--color-ink);
  }
  .adds {
    display: flex;
    gap: 4px;
    margin-left: -8px;
  }

  /* The receipt: what the app gets, writing itself as the person chooses. */
  .receipt {
    position: sticky;
    top: 24px;
    display: grid;
    gap: 14px;
    padding: 18px 18px 20px;
    border-radius: var(--radius-panel);
    background: var(--color-surface);
    box-shadow: var(--shadow-raised);
    border: 1px solid var(--color-line);
  }
  .receipt h3 {
    margin: 0;
    padding-bottom: 12px;
    border-bottom: 1px dashed var(--color-line-strong);
    font-size: 15px;
    font-weight: 600;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .dom {
    font-weight: 400;
    color: var(--color-muted);
  }
  .receipt ul {
    display: grid;
    gap: 9px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .receipt li {
    display: grid;
    grid-template-columns: 10px 14px minmax(0, 1fr);
    align-items: start;
    gap: 8px;
    font-size: 13px;
    color: var(--color-ink);
  }
  .receipt li :global(svg) {
    margin-top: 2px;
    color: var(--color-text);
  }
  .mark {
    font-size: 13px;
    color: var(--color-ink);
  }
  .text {
    display: grid;
    gap: 1px;
    min-width: 0;
  }
  .text small {
    font-size: 11.5px;
    color: var(--color-muted);
    overflow-wrap: anywhere;
  }
  .gone .text {
    color: var(--color-muted);
    text-decoration: line-through;
  }
  .receipt .problems {
    gap: 6px;
    padding: 10px 12px;
    border-radius: var(--radius-control);
    background: var(--color-warn-bg);
  }
  .problems li {
    display: block;
    font-size: 12.5px;
    color: var(--color-warn-text);
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .decides {
    margin: 0;
    padding-top: 12px;
    border-top: 1px dashed var(--color-line-strong);
    font-size: 12.5px;
    color: var(--color-text);
  }

  @media (max-width: 980px) {
    .start {
      grid-template-columns: minmax(0, 1fr);
    }
    .receipt {
      position: static;
    }
  }
  @media (max-width: 640px) {
    .top {
      grid-template-columns: minmax(0, 1fr);
    }
    .row-b.static {
      grid-template-columns: 32px minmax(0, 1fr);
    }
    .row-b.static > :global(.seg) {
      grid-column: 1 / -1;
    }
    .body {
      padding-left: 16px;
    }
    .ports,
    .hosts {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .ports .input:not(.mono),
    .hosts .input[type="number"] {
      grid-column: 1;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .chev {
      transition: none;
    }
  }
</style>
