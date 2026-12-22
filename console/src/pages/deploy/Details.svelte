<script lang="ts">
  // The setup's technical half (E-255), one tap deeper: how people sign in,
  // the ports and names it opens, the folders it keeps, the settings and
  // secrets it reads, and the variables its building blocks arrive in.
  import { BLOCKS, ENGINES, hide, parseEnv, secretName, type Draft } from "../../lib/deploy";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import Sheet from "../../ds/Sheet.svelte";
  import Seg from "../../ds/page/Seg.svelte";

  let { draft = $bindable(), port = $bindable(), personal, cell, found, onclose }: { draft: Draft; port: string; personal: boolean; cell: string; found?: number; onclose: () => void } = $props();

  type Part = "in" | "keeps" | "settings" | "secrets" | "wires";
  let part = $state<Part>("in");
  const n = (k: number) => (k ? ` ${k}` : "");
  const wired = $derived(BLOCKS.filter((b) => b.env && draft.blocks[b.key].use && !(personal && b.personal)));
  const parts = $derived<[Part, string][]>([
    ["in", "Ways in"],
    ["keeps", `Folders${n(draft.storage.length)}`],
    ["settings", `Settings${n(draft.settings.length)}`],
    ["secrets", `Secrets${n(draft.secrets.length)}`],
    ...(wired.length ? [["wires", "Variables"] as [Part, string]] : []),
  ]);
  const GATES: { key: Draft["login"]; icon: IconName; title: string; note: string }[] = [
    { key: "proxy", icon: "lock", title: "Cell's login", note: "Before they reach it" },
    { key: "oidc", icon: "team", title: "Accounts", note: "The app knows each person" },
    { key: "none", icon: "globe", title: "Open", note: "Anyone with the address" },
  ];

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
    moved = [draft.settings[i]!.name].filter(Boolean);
    hide(draft, i);
  }
</script>

{#snippet gone(what: string, onclick: () => void)}<button type="button" class="dr" aria-label="Remove {what}" {onclick}><Icon name="x" size={14} /></button>{/snippet}

<Sheet title="Details" icon="sliders" wide {onclose}>
  <div class="top"><Seg bind:value={part} label="Which details" options={parts} /></div>

  {#if part === "in"}
    {#if personal}
      <p class="hint">Only you open it, through the cell's sign-in.</p>
    {:else}
      <div class="gates" role="group" aria-label="How people sign in">
        {#each GATES as g (g.key)}<button type="button" class:on={draft.login === g.key} class:open={g.key === "none"} aria-pressed={draft.login === g.key} onclick={() => (draft.login = g.key)}><span><Icon name={g.icon} size={18} /></span><b>{g.title}</b><small>{g.note}</small></button>{/each}
      </div>
    {/if}
    <label class="ln"><span>Port it listens on</span><input class="fi tt" type="number" min="1" max="65535" bind:value={() => port, (v) => (port = v ? String(v) : "")} placeholder={found ? String(found) : "I find it"} /></label>
    {#if !personal}
      <h3>More ports, for calls, games or mail</h3>
      {#each draft.ports as p, i (i)}
        <div class="ed four">
          <input class="fi tt" type="number" min="1" max="65535" bind:value={() => p.port, (v) => (p.port = v ? String(v) : "")} placeholder="7882" aria-label="Port" />
          <Seg bind:value={p.protocol} label="Protocol" options={[["TCP", "TCP"], ["UDP", "UDP"]]} />
          <input class="fi" bind:value={p.description} placeholder="What it is for" aria-label="What the port is for" />
          {@render gone(`port ${p.port}`, () => draft.ports.splice(i, 1))}
        </div>
      {/each}
      <button type="button" class="b sm" disabled={draft.ports.length >= 16} onclick={() => draft.ports.push({ port: "", protocol: "UDP", description: "" })}><Icon name="plus" />Port</button>
      <h3>More names</h3>
      {#each draft.hosts as h, i (i)}
        <div class="ed four">
          <span class="addr"><input class="fi tt" bind:value={h.subdomain} placeholder="turn" spellcheck="false" autocomplete="off" aria-label="Name" /><span class="tt dom">.{cell}</span></span>
          <Seg bind:value={h.kind} label="Kind" options={[["http", "Web"], ["tcp", "TLS stream"]]} />
          <input class="fi tt" type="number" min="1" max="65535" bind:value={() => h.port, (v) => (h.port = v ? String(v) : "")} placeholder="port" aria-label="Port of the name" />
          {@render gone(`name ${h.subdomain}`, () => draft.hosts.splice(i, 1))}
        </div>
      {/each}
      <button type="button" class="b sm" disabled={draft.hosts.length >= 4} onclick={() => draft.hosts.push({ subdomain: "", kind: "http", port: "" })}><Icon name="plus" />Name</button>
    {/if}
  {:else if part === "keeps"}
    <p class="hint">Everything outside these folders starts fresh after a restart.</p>
    {#each draft.storage as x, i (i)}
      <div class="ed">
        <input class="fi tt" bind:value={x.path} placeholder="/data" spellcheck="false" autocomplete="off" aria-label="Folder" />
        <span class="gb"><input class="fi tt" type="number" min="0.1" step="any" bind:value={() => x.size, (v) => (x.size = v ? String(v) : "")} aria-label="Size in GiB" /><span>GiB</span></span>
        {@render gone(`folder ${x.path}`, () => draft.storage.splice(i, 1))}
      </div>
    {/each}
    <button type="button" class="b sm" disabled={draft.storage.length >= 16} onclick={() => draft.storage.push({ path: "", size: "1" })}><Icon name="plus" />Folder</button>
  {:else if part === "settings"}
    <p class="hint">Everyone who sees the app's setup can read these. Is one a password, a key or any access? Press its lock to make it a secret. Paste a whole .env file into a name to add all of it.</p>
    {#each draft.settings as x, i (i)}
      <div class="ed" class:locks={!secretName(x.name)}>
        <input class="fi tt" bind:value={x.name} onpaste={(e) => paste(e, i)} placeholder="TZ" spellcheck="false" autocomplete="off" aria-label="Setting name" />
        {#if secretName(x.name)}
          <button type="button" class="b sm" onclick={() => makeSecret(i)}><Icon name="lock" />Make it a secret</button>
        {:else}
          <input class="fi tt" bind:value={x.value} placeholder="Europe/Berlin" spellcheck="false" autocomplete="off" aria-label="Value of {x.name || 'the setting'}" />
          <button type="button" class="dr" aria-label="Make {x.name || 'this setting'} a secret" title="Make it a secret" onclick={() => makeSecret(i)}><Icon name="lock" size={14} /></button>
        {/if}
        {@render gone(`setting ${x.name}`, () => draft.settings.splice(i, 1))}
      </div>
    {/each}
    {#if moved.length}<p class="hint">{moved.join(", ")} {moved.length === 1 ? "is a secret" : "are secrets"} now. You enter {moved.length === 1 ? "its value" : "their values"} after the start.</p>{/if}
    <button type="button" class="b sm" disabled={draft.settings.length >= 64} onclick={() => draft.settings.push({ name: "", value: "" })}><Icon name="plus" />Setting</button>
  {:else if part === "secrets"}
    <p class="hint">Name them here. You enter the values after the start, and nobody reads them back.</p>
    {#each draft.secrets as x, i (i)}
      <div class="ed">
        <input class="fi tt" bind:value={x.name} placeholder="SMTP_PASSWORD" spellcheck="false" autocomplete="off" aria-label="Secret name" />
        <input class="fi" bind:value={x.description} placeholder="What it is" aria-label="What {x.name || 'the secret'} is" />
        {@render gone(`secret ${x.name}`, () => draft.secrets.splice(i, 1))}
      </div>
    {/each}
    <button type="button" class="b sm" disabled={draft.secrets.length >= 16} onclick={() => draft.secrets.push({ name: "", description: "" })}><Icon name="plus" />Secret</button>
  {:else}
    <p class="hint">Where the app reads each from.</p>
    {#each wired as b (b.key)}
      {@const x = draft.blocks[b.key]}
      <div class="wr">
        <b>{b.title}</b>
        {#if b.key === "database"}<select class="fi" bind:value={draft.engine} aria-label="Database engine">{#each ENGINES as [k, t] (k)}<option value={k}>{t}</option>{/each}</select>{/if}
        <input class="fi tt" bind:value={x.env} spellcheck="false" autocomplete="off" aria-label="{b.title}: variable" />
        {#if b.keyEnv}<input class="fi tt" bind:value={x.keyEnv} spellcheck="false" autocomplete="off" aria-label="{b.title}: {b.key === 'malwareScan' ? 'port' : 'key'} variable" />{/if}
      </div>
    {/each}
  {/if}
</Sheet>

<style>
  .tt {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
  }
  .top {
    margin-bottom: var(--s4);
    overflow-x: auto;
  }
  .hint {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    color: var(--mute);
  }
  h3 {
    margin: var(--s5) 0 var(--s2);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .gates {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
    margin-bottom: var(--s4);
  }
  .gates button {
    display: grid;
    justify-items: center;
    gap: 4px;
    padding: 16px 10px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    font-size: var(--t-sm);
    text-align: center;
    cursor: pointer;
  }
  .gates span {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    margin-bottom: 4px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
  .gates .on {
    box-shadow: inset 0 0 0 2px var(--ink);
  }
  .gates .on span {
    background: var(--ink);
    color: var(--bg-page);
  }
  .gates .on.open span {
    background: var(--warn);
    color: var(--ink);
  }
  .gates b {
    font-weight: 600;
  }
  .gates small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ln {
    display: grid;
    gap: 4px;
    max-width: 220px;
    font-size: var(--t-cap);
    color: var(--mute);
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
  .addr {
    display: flex;
    align-items: center;
    min-width: 0;
  }
  .dom {
    padding-left: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  .ed {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 28px;
    gap: 6px;
    align-items: center;
    margin-bottom: 8px;
  }
  .four {
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr) 28px;
  }
  .locks {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 28px 28px;
  }
  .gb {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .dr {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--mute);
    cursor: pointer;
  }
  .dr:hover {
    background: var(--tint2);
    color: var(--ink);
  }
  .wr {
    display: flex;
    gap: 8px;
    align-items: center;
    margin-bottom: 8px;
    font-size: var(--t-sm);
  }
  .wr b {
    flex: 0 0 150px;
    font-weight: 600;
  }
  .b:disabled {
    opacity: 0.5;
    cursor: default;
  }
  @media (max-width: 560px) {
    .four {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .wr {
      flex-direction: column;
      align-items: stretch;
    }
    .wr b {
      flex: none;
    }
  }
</style>
