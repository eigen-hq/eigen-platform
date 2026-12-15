<script lang="ts">
  // A running app's setup (E-361) in a sheet of its page: what the cell runs
  // for it, how people get in, and what it keeps and reads, each a row in
  // plain words that opens its editor under it. Only what differs from what
  // it has goes to the API, as on a deploy (E-255). Variable names, folders,
  // ports and names stay inside the editors or under "Show for technicians".
  import { distinct } from "./tech";
  import { untrack } from "svelte";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { BLOCKS, ENGINES, LOGINS, draftOf, draftProblems, money, parseEnv, receipt, secretName, setupFrom, type BlockKey, type Draft, type Setup } from "../../../lib/deploy";
  import { mark } from "../../../lib/logos";
  import { plural } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";
  import Row from "../../../ds/page/Row.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import Tech from "../../../ds/page/Tech.svelte";

  let {
    found,
    name,
    personal,
    onsave,
  }: {
    found: Setup | undefined;
    name: string;
    personal: boolean;
    onsave: (setup: Setup) => void | Promise<void>;
  } = $props();

  // Edits stay while the app is read again; "Put it back" starts over.
  let draft = $state<Draft>(untrack(() => draftOf(found, personal)));
  // The one row whose editor is open.
  let open = $state("");
  let busy = $state(false);

  // The AI models cost money: own apps get them once an admin set what each person may spend (E-492).
  let mine = $state<components["schemas"]["MyModels"]>();
  let mineFailed = $state<unknown>(null);
  let tries = $state(0);
  $effect(() => {
    if (!personal) return;
    void tries;
    let off = false;
    mineFailed = null;
    api
      .GET("/v0/me/models")
      .then(must)
      .then(
        (m) => !off && (mine = m),
        (e: unknown) => !off && (mineFailed = e),
      );
    return () => {
      off = true;
    };
  });

  type Block = (typeof BLOCKS)[number];
  const shut = (b: Block) => (!personal ? "" : b.personal || (b.key === "models" && mine?.closed) || "");
  const ICON: Record<BlockKey, IconName> = { internet: "globe", database: "db", cache: "db", bucket: "files", turn: "phone", malwareScan: "shield", models: "ai", certificate: "lock" };
  const SAYS: Record<BlockKey, string> = {
    internet: "Websites and services outside the cell",
    database: "A database of its own",
    cache: "A fast cache of its own",
    bucket: "A bucket of its own for files",
    turn: "Audio and video get through firewalls",
    malwareScan: "The cell checks each file people give it",
    models: "The cell's AI models, with a key of its own",
    certificate: "A certificate for its names, renewed by itself",
  };
  const engine = $derived(ENGINES.find(([k]) => k === draft.engine)?.[1] ?? "");
  const logo = (k: BlockKey) => (k === "database" ? mark([draft.engine === "postgres" ? "postgresql" : draft.engine]) : k === "cache" ? mark(["redis"]) : k === "turn" ? mark(["webrtc"]) : undefined);
  const noteOf = (b: Block) => {
    const x = draft.blocks[b.key];
    if (b.key === "models" && x.use && mine?.limit) return `Counts toward your AI limit: ${money(mine.spent, mine.currency)} of ${money(mine.limit, mine.currency)} this month`;
    return x.use || b.key !== "internet" ? SAYS[b.key] : "Finds nothing outside the cell";
  };

  const problems = $derived(draftProblems(draft, personal));
  const changed = $derived(setupFrom(found, draft, personal));
  const moves = $derived(receipt(found, draft, personal).filter((l) => l.mark));
  const domain = location.hostname.startsWith("console.") ? location.hostname.slice("console.".length) : "";

  const gb = (n: number) => `${Math.round(n * 100) / 100} GB`;
  const waysSays = $derived(
    [draft.ports.length ? plural(draft.ports.length, "port") : "", draft.hosts.length ? plural(draft.hosts.length, "more name") : ""].filter(Boolean).join(" and ") || "Only its web address",
  );
  const kept = $derived(draft.storage.reduce((n, s) => n + (Number(s.size) || 0), 0));

  const toggle = (k: string) => (open = open === k ? "" : k);
  const setUse = (k: BlockKey, on: boolean) => {
    draft.blocks[k].use = on;
    if (!on && open === k) open = "";
  };

  // A pasted .env file in a setting's name becomes one row per line; its secrets become secrets, without their values.
  let moved = $state<string[]>([]);
  function paste(e: ClipboardEvent, i: number) {
    const text = e.clipboardData?.getData("text") ?? "";
    const rows = parseEnv(text);
    if (rows.length < 1 || !text.includes("=")) return;
    e.preventDefault();
    const plain = rows.filter((r) => !secretName(r.name));
    const hidden = rows.filter((r) => secretName(r.name)).map((r) => r.name);
    draft.settings = [...draft.settings.filter((s, j) => j !== i && !rows.some((r) => r.name === s.name)), ...plain];
    draft.secrets = [...draft.secrets.filter((s) => !hidden.includes(s.name)), ...hidden.map((n) => ({ name: n, description: "" }))];
    moved = hidden;
  }
  function makeSecret(i: number) {
    const [s] = draft.settings.splice(i, 1);
    if (s && !draft.secrets.some((x) => x.name === s.name)) draft.secrets.push({ name: s.name, description: "" });
  }
  function reset() {
    draft = draftOf(found, personal);
    open = "";
    moved = [];
  }
  async function save() {
    if (!changed || problems.length || busy) return;
    busy = true;
    try {
      await onsave(changed);
    } finally {
      busy = false;
    }
  }

  const tech = $derived<[string, string][]>([
    ["Name in the cell", name],
    ...BLOCKS.filter((b) => b.env && draft.blocks[b.key].use && !shut(b)).map((b) => [b.title, [draft.blocks[b.key].env, b.keyEnv && draft.blocks[b.key].keyEnv].filter(Boolean).join(", ")] as [string, string]),
    ["Sign-in", personal ? "proxy" : draft.login],
    ...draft.ports.map((p) => [`Port ${p.port}/${p.protocol}`, p.description || "no description"] as [string, string]),
    ...draft.hosts.map((h) => [`Name ${h.subdomain}${domain ? `.${domain}` : ""}`, h.kind === "tcp" ? `TLS stream to port ${h.port}` : `web${h.port ? `, port ${h.port}` : ""}`] as [string, string]),
    ...draft.storage.map((s) => [`Folder ${s.path}`, `${s.size} GiB`] as [string, string]),
    ...draft.settings.map((s) => [`Setting ${s.name}`, s.value] as [string, string]),
    ...draft.secrets.map((s) => [`Secret ${s.name}`, s.description || "entered by a person"] as [string, string]),
  ]);
</script>

{#snippet change(k: string, label: string)}<button type="button" class="lk" aria-expanded={open === k} aria-label="{open === k ? 'Done with' : 'Change'} {label}" onclick={() => toggle(k)}>{open === k ? "Done" : "Change"}</button>{/snippet}

<div class="ap-h">
  <div class="ap-s">
    <span class="ap-n">{personal ? "A change applies at once; the app restarts with it." : "A change goes through the app's approval; the app restarts with it."}</span>
    <span class="ap-z"><span class="zs {changed ? 'wait' : 'ok'}"><i></i>{changed ? "Changed, not saved yet" : "As it runs now"}</span></span>
  </div>
</div>

<h3 class="ax-h">What the cell runs for it</h3>
<div class="ax-card">
  {#each BLOCKS as b (b.key)}
    {@const x = draft.blocks[b.key]}
    {@const why = shut(b)}
    {@const m = logo(b.key)}
    <Row title={b.key === "database" && x.use && !why ? `${b.title}, ${engine}` : b.title} note={why || noteOf(b)} off={!!why || !x.use}>
      {#snippet lead()}{#if m}<AppIcon title={b.title} mark={m} size={32} />{:else}<span class="mt neu"><Icon name={ICON[b.key]} /></span>{/if}{/snippet}
      {#snippet trail()}
        <span class="tw">
          {#if x.use && !why && b.env}{@render change(b.key, b.title)}{/if}
          {#if !why}<Seg bind:value={() => (x.use ? "on" : "off"), (v) => setUse(b.key, v === "on")} options={[["off", "Off"], ["on", "On"]]} label={b.title} />{/if}
        </span>
      {/snippet}
    </Row>
    {#if open === b.key && x.use && !why}
      <div class="ax-open ax-form">
        {#if b.key === "database"}
          <span class="ax-fl">Engine<span class="ax-chips">{#each ENGINES as [k, t] (k)}<button type="button" class:on={draft.engine === k} aria-pressed={draft.engine === k} onclick={() => (draft.engine = k)}>{t}</button>{/each}</span></span>
        {/if}
        <div class="ax-two">
          <label class="ax-fl">The app reads it from<input class="ax-mono" bind:value={x.env} spellcheck="false" autocomplete="off" /></label>
          {#if b.keyEnv}<label class="ax-fl">{b.key === "malwareScan" ? "and its port from" : "and its key from"}<input class="ax-mono" bind:value={x.keyEnv} spellcheck="false" autocomplete="off" /></label>{/if}
        </div>
      </div>
    {/if}
  {/each}
</div>
{#if mineFailed}<Failure error={mineFailed} doing="reading what your own apps may spend on AI" onretry={() => tries++} />{/if}

<h3 class="ax-h">How people get in</h3>
<div class="ax-card">
  <Row icon="lock" title="Sign-in" note={personal ? "Only you, through the cell's login" : `${LOGINS.find(([k]) => k === draft.login)?.[1] ?? ""}. It stays as installed: to change it, install the app again`} />
  {#if personal}
    <Row icon="globe" title="Ways in" note="A personal app opens no ports and no other names" />
  {:else}
    <Row icon="globe" title="Ways in" note={waysSays}>{#snippet trail()}{@render change("ways", "ways in")}{/snippet}</Row>
    {#if open === "ways"}
      <div class="ax-open ax-form">
        <p class="ax-note">Ports on the cell's address for clients other than a browser, such as calls, games or mail, and further names. An admin opens each.</p>
        {#each draft.ports as p, i (i)}
          <div class="ed ports">
            <label class="ax-fl">Port<input type="number" min="1" max="65535" bind:value={p.port} placeholder="7882" /></label>
            <span class="ax-fl">Protocol<span class="ax-chips">{#each ["TCP", "UDP"] as const as v (v)}<button type="button" class:on={p.protocol === v} aria-pressed={p.protocol === v} onclick={() => (p.protocol = v)}>{v}</button>{/each}</span></span>
            <label class="ax-fl">What it is for<input bind:value={p.description} placeholder="Calls" /></label>
            <button type="button" class="lk rm" aria-label="Remove port {p.port}" onclick={() => draft.ports.splice(i, 1)}>Remove</button>
          </div>
        {/each}
        {#each draft.hosts as h, i (i)}
          <div class="ed hosts">
            <label class="ax-fl">Name{#if domain}<small>.{domain}</small>{/if}<input class="ax-mono" bind:value={h.subdomain} placeholder="turn" spellcheck="false" autocomplete="off" /></label>
            <span class="ax-fl">Kind<span class="ax-chips">{#each [["http", "Web"], ["tcp", "TLS stream"]] as const as [v, t] (v)}<button type="button" class:on={h.kind === v} aria-pressed={h.kind === v} onclick={() => (h.kind = v)}>{t}</button>{/each}</span></span>
            <label class="ax-fl">Its port<input type="number" min="1" max="65535" bind:value={h.port} placeholder="port" /></label>
            <button type="button" class="lk rm" aria-label="Remove name {h.subdomain}" onclick={() => draft.hosts.splice(i, 1)}>Remove</button>
          </div>
        {/each}
        <div class="ax-acts">
          <button type="button" class="b" disabled={draft.ports.length >= 16} onclick={() => draft.ports.push({ port: "", protocol: "UDP", description: "" })}><Icon name="plus" size={13} />Port</button>
          <button type="button" class="b" disabled={draft.hosts.length >= 4} onclick={() => draft.hosts.push({ subdomain: "", kind: "http", port: "" })}><Icon name="plus" size={13} />Name</button>
        </div>
      </div>
    {/if}
  {/if}
</div>

<h3 class="ax-h">What it keeps and reads</h3>
<div class="ax-card">
  <Row icon="server" title="Storage" note={draft.storage.length ? `${plural(draft.storage.length, "folder")} kept across restarts, ${gb(kept)}` : "Nothing kept: it starts fresh after a restart"}>{#snippet trail()}{@render change("storage", "storage")}{/snippet}</Row>
  {#if open === "storage"}
    <div class="ax-open ax-form">
      <p class="ax-note">Folders the app keeps across restarts and updates. Everything else starts fresh.</p>
      {#each draft.storage as s, i (i)}
        <div class="ed storage">
          <label class="ax-fl">Folder<input class="ax-mono" bind:value={s.path} placeholder="/data" spellcheck="false" autocomplete="off" /></label>
          <label class="ax-fl">Size in GB<input type="number" min="0.1" step="any" bind:value={s.size} /></label>
          <button type="button" class="lk rm" aria-label="Remove folder {s.path}" onclick={() => draft.storage.splice(i, 1)}>Remove</button>
        </div>
      {/each}
      <div class="ax-acts"><button type="button" class="b" disabled={draft.storage.length >= 16} onclick={() => draft.storage.push({ path: "", size: "1" })}><Icon name="plus" size={13} />Folder</button></div>
    </div>
  {/if}
  <Row icon="sliders" title="Settings" note={draft.settings.length ? plural(draft.settings.length, "value it reads", "values it reads") : "None"}>{#snippet trail()}{@render change("settings", "settings")}{/snippet}</Row>
  {#if open === "settings"}
    <div class="ax-open ax-form">
      <p class="ax-note">Values the app reads from its environment. Paste an .env file into a name to add all of it.</p>
      {#each draft.settings as s, i (i)}
        <div class="ed pair">
          <label class="ax-fl">Name<input class="ax-mono" bind:value={s.name} onpaste={(e) => paste(e, i)} placeholder="TZ" spellcheck="false" autocomplete="off" /></label>
          {#if secretName(s.name)}
            <span class="ax-fl">It holds a secret<span class="ax-acts"><button type="button" class="b" onclick={() => makeSecret(i)}><Icon name="lock" size={13} />Make it a secret</button></span></span>
          {:else}
            <label class="ax-fl">Value<input class="ax-mono" bind:value={s.value} placeholder="Europe/Berlin" spellcheck="false" autocomplete="off" /></label>
          {/if}
          <button type="button" class="lk rm" aria-label="Remove setting {s.name}" onclick={() => draft.settings.splice(i, 1)}>Remove</button>
        </div>
      {/each}
      {#if moved.length}<p class="ax-note">{moved.join(", ")} went to the secrets: {moved.length === 1 ? "its value is" : "their values are"} entered under Keys once saved.</p>{/if}
      <div class="ax-acts"><button type="button" class="b" disabled={draft.settings.length >= 64} onclick={() => draft.settings.push({ name: "", value: "" })}><Icon name="plus" size={13} />Setting</button></div>
    </div>
  {/if}
  <Row icon="key" title="Secrets you enter" note={draft.secrets.length ? plural(draft.secrets.length, "password or key a person enters", "passwords or keys a person enters") : "None"}>{#snippet trail()}{#if draft.secrets.length}{@render change("secrets", "secrets")}{/if}{/snippet}</Row>
  {#if open === "secrets"}
    <div class="ax-open ax-form">
      <p class="ax-note">Passwords and keys only a person knows. Their values are entered under Keys, and nobody reads them back.</p>
      {#each draft.secrets as s, i (i)}
        <div class="ed pair">
          <label class="ax-fl">Name<input class="ax-mono" bind:value={s.name} placeholder="SMTP_PASSWORD" spellcheck="false" autocomplete="off" /></label>
          <label class="ax-fl">What it is<input bind:value={s.description} placeholder="So the person who enters it knows" /></label>
          <button type="button" class="lk rm" aria-label="Remove secret {s.name}" onclick={() => draft.secrets.splice(i, 1)}>Remove</button>
        </div>
      {/each}
    </div>
  {/if}
</div>

{#if moves.length}
  <h3 class="ax-h">What changes</h3>
  <div class="ax-card">
    {#each moves as l, i (i)}<Row icon={l.mark === "+" ? "plus" : "x"} title={l.text} note={l.mark === "+" ? "Added" : "Taken away"} />{/each}
  </div>
{/if}
{#if problems.length}<ul class="probs" role="alert">{#each problems as p (p)}<li class="ax-note bad">{p}</li>{/each}</ul>{/if}
<div class="ax-acts gap">
  <button type="button" class="b p" disabled={busy || !changed || problems.length > 0} onclick={save}>{busy ? "Saving" : changed ? "Save the change" : "Nothing changed yet"}</button>
  {#if changed}<button type="button" class="b" disabled={busy} onclick={reset}>Put it back</button>{/if}
</div>
<Tech cells={distinct(tech)} />

<style>
  .tw {
    display: inline-flex;
    align-items: center;
    gap: 12px;
  }
  /* One entry of a list being edited: its fields side by side, Remove at the end. */
  .ed {
    display: grid;
    align-items: end;
    gap: 8px;
  }
  .ports {
    grid-template-columns: 96px auto minmax(0, 1fr) auto;
  }
  .hosts {
    grid-template-columns: minmax(0, 1fr) auto 96px auto;
  }
  .storage {
    grid-template-columns: minmax(0, 1fr) 120px auto;
  }
  .pair {
    grid-template-columns: minmax(0, 0.8fr) minmax(0, 1.2fr) auto;
  }
  .rm {
    padding-bottom: 9px;
  }
  .probs {
    margin: var(--s3) 0 0;
    padding: 0;
    list-style: none;
  }
  .gap {
    margin-top: var(--s4);
  }
  @media (max-width: 560px) {
    .ed {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .ed > :nth-child(3) {
      grid-column: 1;
    }
  }
</style>
