<script lang="ts">
  // The start of a deploy as a setup (E-255): the app's name and who it is
  // for, the building blocks as switches, how people get in, storage,
  // settings and secrets. Beside it the app's receipt writes itself: what
  // it gets, what the person adds (+) and takes away (-). Only what differs
  // from what the platform found goes to the API. Adjusting a prepared app
  // (E-355) starts from its start; with nothing changed it stays as it is.
  import { api } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { BLOCKS, ENGINES, LOGINS, draftOf, draftProblems, has, money, parseEnv, receipt, secretName, setupFrom, type Deploy, type Draft } from "../../lib/deploy";
  import { mark } from "../../lib/logos";
  import { NAME } from "../../lib/package";
  import Mark from "../../lib/ui/Mark.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Switch from "./Switch.svelte";
  import { ic } from "./words";

  type Start = components["schemas"]["DeployStartRequest"];
  let {
    d,
    busy,
    onstart,
    verb,
    current,
    oncancel,
  }: {
    d: Pick<Deploy, "found" | "proposedName" | "detected">;
    busy: boolean;
    onstart: (body: Start) => void;
    verb?: string;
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
      draft = draftOf(d.found, current?.mode === "personal");
      if (current) {
        mode = current.mode;
        port = current.port ? String(current.port) : "";
      }
      seeded = true;
    }
  });

  const personal = $derived(mode === "personal");
  // The AI models cost money: own apps get them once an admin set what each
  // person may spend (E-492).
  let mine = $state<components["schemas"]["MyModels"]>();
  let asked = false;
  $effect(() => {
    if (!personal || asked) return;
    asked = true;
    api.GET("/v0/me/models").then(
      (r) => (mine = r.data),
      (e: unknown) => console.error("the AI limit did not load; the start says the same when it refuses", e),
    );
  });
  const shut = (b: (typeof BLOCKS)[number]) => (!personal ? "" : b.personal || (b.key === "models" && mine?.closed) || "");
  // The internet starts as it is for whom the app is, until the person says.
  let chose = false;
  $effect(() => {
    if (!chose) draft.blocks.internet.use = has(d.found, "internet", personal);
  });
  const nameProblem = $derived(appName && !NAME.test(appName) ? "A name starts with a letter and has lowercase letters, digits and dashes, up to 40." : "");
  const problems = $derived(draftProblems(draft, personal));
  const lines = $derived(receipt(d.found, draft, personal));
  const changed = $derived(setupFrom(d.found, draft, personal));
  const same = $derived(!!current && appName === current.name && mode === current.mode && Number(port || 0) === (current.port ?? 0) && !changed);
  const domain = location.hostname.startsWith("console.") ? location.hostname.slice("console.".length) : "";
  const brings = $derived(
    d.detected?.kind === "compose" && d.detected.services?.length
      ? `It brings ${d.detected.services.length} services of its own. A database, cache or storage among them becomes the cell's.`
      : d.found
        ? "What I found is on. Switch on what it still needs."
        : "Switch on what it needs. What its files ask for comes anyway.",
  );

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (same && oncancel) return oncancel();
    if (!appName || nameProblem || problems.length) return;
    const setup = setupFrom(d.found, draft, personal);
    onstart({ name: appName, mode, ...(port ? { port: Number(port) } : {}), ...(setup ? { setup } : {}) });
  }

  // A pasted .env file in a setting's name becomes one row per line; its
  // secrets become secrets, without their values.
  let moved = $state<string[]>([]);
  function paste(e: ClipboardEvent, i: number) {
    const text = e.clipboardData?.getData("text") ?? "";
    const rows = parseEnv(text);
    if (rows.length < 1 || !text.includes("=")) return;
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
  // A section's content in a few words: what the row shows closed.
  const many = (n: number, one: string, more: string) => `${n} ${n === 1 ? one : more}`;
  const extra = $derived(draft.ports.length + draft.hosts.length);
  const waysSummary = $derived(extra ? `its web address, ${many(extra, "more way in", "more ways in")}` : "its web address");
  const storageSummary = $derived(draft.storage.length ? `${many(draft.storage.length, "folder", "folders")}, ${draft.storage.reduce((n, x) => n + (Number(x.size) || 0), 0)} GiB, kept across restarts` : "nothing: it starts fresh after a restart");
  const settingsSummary = $derived(draft.settings.length ? "Values it starts with; each can change later" : "none");
  const secretsSummary = $derived(draft.secrets.length ? `${many(draft.secrets.length, "value", "values")} you enter once it runs` : "none");
  const blockMark = (k: string) => (k === "database" ? mark([draft.engine === "postgres" ? "postgresql" : draft.engine]) : k === "cache" ? mark(["redis"]) : k === "turn" ? mark(["webrtc"]) : undefined);
  // Each block in a person's words; the variables sit behind Change.
  const SAYS: Record<string, string> = {
    internet: "Websites and services outside the cell",
    database: "A database of its own, backed up with it",
    cache: "A fast cache of its own",
    bucket: "Room for uploads, backed up with it",
    turn: "Audio and video through firewalls",
    malwareScan: "Checks each file people give it",
    models: "The cell's AI models, with a key of its own",
    certificate: "A certificate for its own encrypted connections",
  };
  // What it uses shows; what it could also get waits one click deeper.
  let all = $state(false);
  const uses = (b: (typeof BLOCKS)[number]) => !shut(b) && (has(d.found, b.key, personal) || draft.blocks[b.key].use);
  const shownBlocks = $derived(all ? BLOCKS : BLOCKS.filter(uses));
  const more = $derived(BLOCKS.length - BLOCKS.filter(uses).length);
  // The variable editor of a block, and the one detail row open.
  let wiring = $state("");
  let row = $state("");
  const toggle = (k: string) => (row = row === k ? "" : k);
</script>

<section class="dsec setup" aria-labelledby="h-setup">
  <div class="ch"><span class="ct"><Icon name="tools" /><span>{current ? "Adjust it" : "Set it up"}</span></span>{#if oncancel}<button type="button" class="lk" onclick={oncancel}>Close</button>{/if}</div>
  <div class="ds-b"><b id="h-setup">{current ? "Change what I prepared" : "Name it, and say who it is for"}</b><span>{current ? "I prepare it again with your changes. Nothing is installed before you say so." : "What I found is set. Each row opens its details."}</span></div>

  <form class="sg" onsubmit={submit}>
    <div class="sl">
      <div class="nm2">
        <label class="lb" for="setup-name">Name, also its address</label>
        <span class="addr"><input id="setup-name" class="fi tt" bind:value={appName} oninput={() => (touched = true)} autocomplete="off" spellcheck="false" aria-invalid={!!nameProblem} />{#if domain}<span class="tt dom">.{domain}</span>{/if}</span>
        {#if nameProblem}<p class="bad">{nameProblem}</p>{/if}
      </div>
      <div class="who">
        <span class="lb">Who it is for</span>
        <Seg bind:value={mode} label="Who it is for" options={[["company", "The company"], ["personal", "Just me"]]} />
        <p class="hint">{personal ? "Only you open it, nobody approves it, and it goes away when you stop opening it. It runs in a sandbox and reaches nothing outside until you allow it." : "Everyone you let in can open it. You see what it gets before it installs."}</p>
      </div>

      <h4>What the cell runs for it</h4>
      <p class="hint">{brings}</p>
      {#each shownBlocks as b (b.key)}
        {@const x = draft.blocks[b.key]}
        {@const why = shut(b)}
        {@const off = !!why}
        {@const m = blockMark(b.key)}
        <div class="prow br" class:on={x.use && !off}>
          <span class="mt neu">{#if m}<Mark mark={m} size={16} />{:else}<Icon name={ic(b.icon)} />{/if}</span>
          <span class="nm">{b.title}{#if b.key === "database" && x.use && !off}<span class="dim"> · {ENGINES.find(([k]) => k === draft.engine)?.[1]}</span>{/if}<small>{why ? why : x.use && b.key === "models" && mine?.limit ? `Counts toward your AI limit: ${money(mine.spent, mine.currency)} of ${money(mine.limit, mine.currency)} this month.` : SAYS[b.key]}</small></span>
          <span class="tr">
            {#if x.use && !off && b.env}<button type="button" class="lk" aria-expanded={wiring === b.key} onclick={() => (wiring = wiring === b.key ? "" : b.key)}>{wiring === b.key ? "Done" : "Change"}</button>{/if}
            <Switch on={x.use && !off} label={b.title} disabled={off} onflip={() => ((x.use = !x.use), b.key === "internet" && (chose = true))} />
          </span>
        </div>
        {#if wiring === b.key && x.use && !off}
          <div class="wire">
            {#if b.key === "database"}
              <label><span>Engine</span><select class="fi" bind:value={draft.engine} aria-label="Database engine">{#each ENGINES as [k, t] (k)}<option value={k}>{t}</option>{/each}</select></label>
            {/if}
            <label><span>The app reads it from</span><input class="fi tt" bind:value={x.env} spellcheck="false" autocomplete="off" aria-label="{b.title}: variable" /></label>
            {#if b.keyEnv}<label><span>{b.key === "malwareScan" ? "and its port from" : "and its key from"}</span><input class="fi tt" bind:value={x.keyEnv} spellcheck="false" autocomplete="off" aria-label="{b.title}: {b.key === 'malwareScan' ? 'port' : 'key'} variable" /></label>{/if}
          </div>
        {/if}
      {/each}

      {#if more || all}<button type="button" class="lk more" onclick={() => (all = !all)}>{all ? "Show only what it uses" : `${more} more it could get ›`}</button>{/if}
      {#if !shownBlocks.length && !all}<p class="hint">It needs nothing of the cell yet.</p>{/if}

      <h4>How people get in</h4>
      <div class="prow">
        <span class="mt neu"><Icon name="lock" /></span>
        <span class="nm">Sign-in<small>{personal ? "Only you, through the cell's login." : LOGINS.find(([k]) => k === draft.login)?.[1]}</small></span>
        {#if !personal}<span class="tr"><Seg bind:value={draft.login} label="How people sign in" options={[["proxy", "Cell's login"], ["oidc", "Accounts"], ["none", "Open"]]} /></span>{/if}
      </div>
      <button type="button" class="prow sr xr" aria-expanded={row === "ways"} onclick={() => toggle("ways")}>
        <span class="mt neu"><Icon name="globe" /></span>
        <span class="nm">Ways in<small>{personal ? "A personal app opens no ports and no other names." : waysSummary}</small></span>
        <span class="tr"><i class="chev" class:up={row === "ways"}></i></span>
      </button>
      {#if row === "ways"}
        <div class="xb">
          <label class="ln"><span>Port it listens on</span><input class="fi tt" type="number" min="1" max="65535" bind:value={port} placeholder={d.detected?.port ? String(d.detected.port) : "found by the platform"} /></label>
          {#if !personal}
            <p class="hint">Ports on the cell's address for clients other than a browser (calls, games, mail), and further names. An admin opens each.</p>
            {#each draft.ports as p, i (i)}
              <div class="ed">
                <input class="fi tt" type="number" min="1" max="65535" bind:value={p.port} placeholder="7882" aria-label="Port" />
                <Seg bind:value={p.protocol} label="Protocol" options={[["TCP", "TCP"], ["UDP", "UDP"]]} />
                <input class="fi" bind:value={p.description} placeholder="What it is for" aria-label="What the port is for" />
                <button type="button" class="dr" aria-label="Remove port {p.port}" onclick={() => draft.ports.splice(i, 1)}><Icon name="x" size={14} /></button>
              </div>
            {/each}
            {#each draft.hosts as h, i (i)}
              <div class="ed">
                <span class="addr"><input class="fi tt" bind:value={h.subdomain} placeholder="turn" spellcheck="false" autocomplete="off" aria-label="Name" />{#if domain}<span class="tt dom">.{domain}</span>{/if}</span>
                <Seg bind:value={h.kind} label="Kind" options={[["http", "Web"], ["tcp", "TLS stream"]]} />
                <input class="fi tt" type="number" min="1" max="65535" bind:value={h.port} placeholder="port" aria-label="Port of the name" />
                <button type="button" class="dr" aria-label="Remove name {h.subdomain}" onclick={() => draft.hosts.splice(i, 1)}><Icon name="x" size={14} /></button>
              </div>
            {/each}
            <div class="adds">
              <button type="button" class="b sm" disabled={draft.ports.length >= 16} onclick={() => draft.ports.push({ port: "", protocol: "UDP", description: "" })}><Icon name="plus" />Port</button>
              <button type="button" class="b sm" disabled={draft.hosts.length >= 4} onclick={() => draft.hosts.push({ subdomain: "", kind: "http", port: "" })}><Icon name="plus" />Name</button>
            </div>
          {/if}
        </div>
      {/if}

      <h4>What it keeps and reads</h4>
      <button type="button" class="prow sr xr" aria-expanded={row === "storage"} onclick={() => toggle("storage")}>
        <span class="mt neu"><Icon name="server" /></span>
        <span class="nm">Storage<small>{storageSummary}</small></span>
        <span class="tr"><i class="chev" class:up={row === "storage"}></i></span>
      </button>
      {#if row === "storage"}
        <div class="xb">
          <p class="hint">Folders the app keeps across restarts and updates. Everything else starts fresh.</p>
          {#each draft.storage as x, i (i)}
            <div class="ed">
              <input class="fi tt" bind:value={x.path} placeholder="/data" spellcheck="false" autocomplete="off" aria-label="Folder" />
              <span class="gb"><input class="fi tt" type="number" min="0.1" step="any" bind:value={x.size} aria-label="Size in GiB" /><span>GiB</span></span>
              <button type="button" class="dr" aria-label="Remove folder {x.path}" onclick={() => draft.storage.splice(i, 1)}><Icon name="x" size={14} /></button>
            </div>
          {/each}
          <div class="adds"><button type="button" class="b sm" disabled={draft.storage.length >= 16} onclick={() => draft.storage.push({ path: "", size: "1" })}><Icon name="plus" />Folder</button></div>
        </div>
      {/if}
      <button type="button" class="prow sr xr" aria-expanded={row === "settings"} onclick={() => toggle("settings")}>
        <span class="mt neu"><Icon name="sliders" /></span>
        <span class="nm">Settings{draft.settings.length ? ` · ${draft.settings.length}` : ""}<small>{settingsSummary}</small></span>
        <span class="tr"><i class="chev" class:up={row === "settings"}></i></span>
      </button>
      {#if row === "settings"}
        <div class="xb">
          <p class="hint">Values the app reads from its environment. Paste an .env file into a name to add all of it.</p>
          {#each draft.settings as x, i (i)}
            <div class="ed">
              <input class="fi tt" bind:value={x.name} onpaste={(e) => paste(e, i)} placeholder="TZ" spellcheck="false" autocomplete="off" aria-label="Setting name" />
              {#if secretName(x.name)}
                <button type="button" class="b sm" onclick={() => makeSecret(i)}><Icon name="lock" />Make it a secret</button>
              {:else}
                <input class="fi tt" bind:value={x.value} placeholder="Europe/Berlin" spellcheck="false" autocomplete="off" aria-label="Value of {x.name || 'the setting'}" />
              {/if}
              <button type="button" class="dr" aria-label="Remove setting {x.name}" onclick={() => draft.settings.splice(i, 1)}><Icon name="x" size={14} /></button>
            </div>
          {/each}
          {#if moved.length}<p class="hint">{moved.join(", ")} went to the secrets: you enter {moved.length === 1 ? "its value" : "their values"} after the start.</p>{/if}
          <div class="adds"><button type="button" class="b sm" disabled={draft.settings.length >= 64} onclick={() => draft.settings.push({ name: "", value: "" })}><Icon name="plus" />Setting</button></div>
        </div>
      {/if}
      <button type="button" class="prow sr xr" aria-expanded={row === "secrets"} onclick={() => toggle("secrets")}>
        <span class="mt neu"><Icon name="key" /></span>
        <span class="nm">Secrets you enter{draft.secrets.length ? ` · ${draft.secrets.length}` : ""}<small>{secretsSummary}</small></span>
        <span class="tr"><i class="chev" class:up={row === "secrets"}></i></span>
      </button>
      {#if row === "secrets"}
        <div class="xb">
          <p class="hint">Passwords and keys only a person knows. Name them here; you enter their values after the start, and nobody reads them back.</p>
          {#each draft.secrets as x, i (i)}
            <div class="ed">
              <input class="fi tt" bind:value={x.name} placeholder="SMTP_PASSWORD" spellcheck="false" autocomplete="off" aria-label="Secret name" />
              <input class="fi" bind:value={x.description} placeholder="What it is, for the person who enters it" aria-label="What {x.name || 'the secret'} is" />
              <button type="button" class="dr" aria-label="Remove secret {x.name}" onclick={() => draft.secrets.splice(i, 1)}><Icon name="x" size={14} /></button>
            </div>
          {/each}
          <div class="adds"><button type="button" class="b sm" disabled={draft.secrets.length >= 16} onclick={() => draft.secrets.push({ name: "", description: "" })}><Icon name="plus" />Secret</button></div>
        </div>
      {/if}
    </div>

    <aside class="rc" aria-labelledby="h-receipt">
      <p class="rt" id="h-receipt"><b class="tt">{appName || "the app"}</b>{#if domain}<span class="tt">.{domain}</span>{/if}</p>
      <ul>
        {#each lines as l, i (i)}
          <li class:gone={l.mark === "-"} class:add={l.mark === "+"}>
            <span class="mk" aria-label={l.mark === "+" ? "added" : l.mark === "-" ? "removed" : undefined}>{l.mark}</span>
            <Icon name={ic(l.icon)} size={14} />
            <span>{l.text}</span>
          </li>
        {/each}
      </ul>
      {#if problems.length}<ul class="pr">{#each problems as p (p)}<li>{p}</li>{/each}</ul>{/if}
      <p class="hint">{personal ? "Installs at once, only for you." : "I prepare it; you see what it gets, then install it."}</p>
      <div class="go2">
        <button type="submit" class="b p" disabled={busy || (!same && (!appName || !!nameProblem || problems.length > 0))}>{same && oncancel ? "Keep it as it is" : (verb ?? (personal ? "Install it for me" : "Prepare it"))}</button>
        {#if oncancel && !same}<button type="button" class="b" onclick={oncancel}>Cancel</button>{/if}
      </div>
    </aside>
  </form>
</section>

<style>
  .tt {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
  }
  .setup .ch button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .sg {
    display: grid;
    grid-template-columns: minmax(0, 1.5fr) minmax(0, 1fr);
    gap: var(--s5) var(--s8);
    align-items: start;
  }
  .sl {
    min-width: 0;
  }
  .nm2,
  .who {
    display: grid;
    gap: 6px;
    justify-items: start;
    margin-bottom: var(--s4);
  }
  .lb,
  .ln span,
  .wire span {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .addr {
    display: flex;
    align-items: center;
    width: 100%;
    min-width: 0;
    border-radius: var(--r-sm);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  .addr:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .addr .fi {
    flex: 1;
    box-shadow: none !important;
    background: transparent;
  }
  .dom {
    padding-right: 12px;
    font-size: var(--t-sm);
    color: var(--mute);
    white-space: nowrap;
  }
  .fi {
    height: 36px;
    min-width: 0;
    width: 100%;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--bg-page);
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--hl);
    font-size: var(--t-sm);
    outline: 0;
  }
  .fi:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .hint {
    margin: 0 0 var(--s2);
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.4;
    text-wrap: pretty;
  }
  .bad {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--bad);
  }
  h4 {
    margin: var(--s5) 0 var(--s1);
    font-size: var(--t-micro);
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    color: var(--mute);
  }
  .br .nm {
    color: var(--mute);
  }
  .br.on .nm {
    color: var(--ink);
  }
  .dim {
    font-weight: 400;
    color: var(--mute);
  }
  .more {
    margin: var(--s2) 0 0 44px;
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .tr button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-size: var(--t-cap);
    cursor: pointer;
  }
  button.prow {
    width: calc(100% + 24px);
    margin: 0 -12px;
    border: 0;
    background: none;
    font: inherit;
    color: inherit;
    text-align: left;
  }
  .chev {
    width: 8px;
    height: 8px;
    border-right: 1.5px solid var(--mute);
    border-bottom: 1.5px solid var(--mute);
    transform: rotate(45deg) translateY(-2px);
    transition: transform var(--d1) var(--ease);
  }
  .chev.up {
    transform: rotate(-135deg) translateY(-2px);
  }
  .wire,
  .xb {
    display: grid;
    gap: 8px;
    margin: 0 0 var(--s2) 44px;
    padding: var(--s3);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .wire .fi,
  .xb .fi,
  .xb .addr {
    background: var(--surface);
  }
  .wire label,
  .ln {
    display: grid;
    gap: 4px;
  }
  .ed {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr) 28px;
    gap: 6px;
    align-items: center;
  }
  .ed:has(> :nth-child(3):last-child) {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 28px;
  }
  .gb {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .dr {
    width: 28px;
    height: 28px;
    border: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: none;
    color: var(--mute);
    cursor: pointer;
  }
  .dr:hover {
    background: var(--tint2);
    color: var(--ink);
  }
  .adds {
    display: flex;
    gap: 6px;
  }
  .rc {
    position: sticky;
    top: var(--s5);
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
    display: grid;
    gap: var(--s3);
  }
  .rt {
    margin: 0;
    font-size: var(--t-sm);
    overflow-wrap: anywhere;
  }
  .rt span {
    color: var(--mute);
  }
  .rc ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 6px;
  }
  .rc li {
    display: grid;
    grid-template-columns: 10px 16px minmax(0, 1fr);
    gap: 6px;
    align-items: center;
    font-size: var(--t-sm);
  }
  .mk {
    font-weight: 600;
    color: var(--mute);
  }
  .rc li.add .mk {
    color: var(--ok);
  }
  .rc li.gone {
    color: var(--mute);
    text-decoration: line-through;
  }
  .rc li.gone .mk {
    color: var(--bad);
  }
  .rc ul.pr li {
    display: block;
    color: var(--bad);
    font-size: var(--t-cap);
  }
  .go2 {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .go2 .b {
    height: 36px;
    padding: 0 18px;
  }
  .b:disabled {
    opacity: 0.5;
    cursor: default;
  }
  @container sec (max-width: 760px) {
    .sg {
      grid-template-columns: minmax(0, 1fr);
    }
    .rc {
      position: static;
    }
    .wire,
    .xb {
      margin-left: 0;
    }
    .ed {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .ed:has(> :nth-child(3):last-child) {
      grid-template-columns: minmax(0, 1fr) 28px;
    }
    .ed:has(> :nth-child(3):last-child) > :first-child {
      grid-column: 1 / -1;
    }
  }
  /* A switch or a chevron stays on its row when the section is narrow. */
  @container sec (max-width: 400px) {
    .br,
    .xr {
      grid-template-columns: 32px minmax(0, 1fr) auto;
    }
    .br .tr,
    .xr .tr {
      grid-column: auto;
      justify-self: end;
    }
  }
</style>
