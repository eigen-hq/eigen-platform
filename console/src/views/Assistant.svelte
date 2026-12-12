<script lang="ts">
  // Your own assistant (E-140 to E-142, E-412, E-423): pick the assistant
  // you use, by kind, and connect it in a few steps with this cell's values
  // to copy, an install link where it has one, its config file to paste,
  // what to do when it fails; watch it sign in, see in plain words what it
  // may and may not do, and sign each one out (E-430). Above it the
  // person's own assistant in the cell (E-502), below it everyone's for
  // admins (E-506). For everyone, a person without a role too.
  import { tick } from "svelte";
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { clientById, clientNamed, clients, kinds, names, unsupported, type Client, type File } from "../lib/clients";
  import { inline, type Inline } from "../lib/prose";
  import { plural } from "../lib/text";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import ClientMark from "../lib/ui/ClientMark.svelte";
  import Code from "../lib/ui/Code.svelte";
  import CopyValue from "../lib/ui/CopyValue.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import EveryonesAssistants from "./EveryonesAssistants.svelte";
  import OwnAssistant from "./OwnAssistant.svelte";

  let { cell, admin }: { cell: string; admin: boolean } = $props();
  const url = $derived(`https://mcp.${cell}/mcp`);

  // No assistant first: the person picks theirs, and the page keeps it.
  const KEY = "assistant-client";
  let pick = $state(localStorage.getItem(KEY) ?? "");
  async function choose(c: { id: string }) {
    pick = c.id;
    localStorage.setItem(KEY, c.id);
    // On a phone the steps start below the picker: bring them up.
    await tick();
    const panel = document.getElementById("client");
    if (panel && panel.getBoundingClientRect().top > innerHeight * 0.6) panel.scrollIntoView({ block: "start", behavior: "smooth" });
  }
  const current: Client | undefined = $derived(clientById(pick));
  const cannot = $derived(unsupported.find((u) => u.id === pick));
  const steps = $derived(current?.steps(url) ?? []);
  // A file to paste copies whole; the text stays selectable if the
  // browser refuses.
  let copied = $state("");
  async function copy(f: File) {
    try {
      await navigator.clipboard.writeText(f.text);
      copied = f.path;
      setTimeout(() => (copied = ""), 1600);
    } catch (e) {
      note = e instanceof Error ? e.message : String(e);
    }
  }

  // The assistants the person agreed to, each a client of its own: read
  // again while the page is open, so the step just taken shows here.
  type Signed = components["schemas"]["Assistant"];
  let assistants = $state<Signed[] | null>(null);
  const signedIn = $derived(assistants?.length ?? 0);
  let note = $state("");
  let busy = $state("");
  async function load() {
    try {
      assistants = must(await api.GET("/v0/me/assistants"));
    } catch (e) {
      note = e instanceof Error ? e.message : String(e);
    }
  }
  $effect(() => {
    load();
    const t = setInterval(load, 4000);
    return () => clearInterval(t);
  });
  let confirming = $state(false);
  async function signOut(a?: Signed) {
    busy = a?.id ?? "all";
    try {
      if (a) {
        must(await api.DELETE("/v0/me/assistants/{id}", { params: { path: { id: a.id } } }));
        note = `${a.name} is signed out. It asks you to agree again next time; what it holds works for a few minutes more.`;
      } else {
        const n = must(await api.DELETE("/v0/me/assistants")).signedOut;
        note = n ? "Signed out. Each assistant asks you to agree again; what one holds works for a few minutes more." : "No assistant was signed in.";
      }
      confirming = false;
      await load();
    } catch (e) {
      note = `Signing out did not work: ${e instanceof Error ? e.message : String(e)}. Try again.`;
    } finally {
      busy = "";
    }
  }
</script>

{#snippet text(parts: Inline[])}
  <!-- one line on purpose: whitespace between the tags would show in the text -->
  {#each parts as x, i (i)}{#if x.t === "bold"}<span class="label">{@render text(x.parts)}</span>{:else if x.t === "code" && /[\s/:.]/.test(x.v)}<CopyValue value={x.v} />{:else if x.t === "code"}<code>{x.v}</code>{:else}{x.v}{/if}{/each}
{/snippet}

{#snippet file(f: File)}
  <div class="code">
    <Code text={f.text} path={f.path} />
    <button type="button" class="copy" onclick={() => copy(f)} aria-label="Copy {f.path}"><Icon name={copied === f.path ? "check" : "copy"} size={14} stroke={2} />{copied === f.path ? "Copied" : "Copy"}</button>
  </div>
{/snippet}

<header class="page-head">
  <div>
    <h1>Your assistant</h1>
    <p>An assistant works with the cell in your name, with your rights: one of your own that lives in the cell and you write to by mail, or the one you already use in a chat app, your code editor or a terminal.</p>
  </div>
  <a class="guide" href="/guide/assistant"><Icon name="book" size={15} />In the guide</a>
</header>

<OwnAssistant {admin} />

<h2 class="part">The assistant you already use</h2>
<p class="lead">Connect it once; it signs in with your cell account, no password or key to copy.</p>

<div class="now" class:on={!!signedIn} role="status" aria-live="polite">
  <span class="dot" aria-hidden="true"></span>
  {#if assistants === null}
    <span>Reading</span>
  {:else if signedIn}
    <span><strong>Connected.</strong> {names(assistants.map((a) => a.name))} {signedIn === 1 ? "works" : "work"} with your account.</span>
  {:else}
    <span><strong>Not connected yet.</strong> Pick your assistant and follow its steps; this turns green as soon as it signs in.</span>
  {/if}
</div>

<section class="sec" aria-labelledby="h-connect">
  <h2 id="h-connect">Which assistant do you use?</h2>
  <div class="kinds">
    {#each kinds as k (k.id)}
      <div class="kind" role="group" aria-labelledby="k-{k.id}">
        <h3 id="k-{k.id}">{k.name}</h3>
        <div class="picks">
          {#each clients.filter((c) => c.kind === k.id) as c (c.id)}
            <button type="button" aria-pressed={pick === c.id} class:on={pick === c.id} onclick={() => choose(c)}>
              <ClientMark client={c} size={26} />
              <span class="nm">{c.name}{#if c.was}<small>formerly {c.was}</small>{/if}</span>
            </button>
          {/each}
        </div>
      </div>
    {/each}
    <div class="kind" role="group" aria-labelledby="k-not">
      <h3 id="k-not">Cannot connect yet</h3>
      <div class="picks">
        {#each unsupported as u (u.id)}
          <button type="button" class="off" aria-pressed={pick === u.id} class:on={pick === u.id} onclick={() => choose(u)}>
            <ClientMark client={u} size={26} />
            <span>{u.name}</span>
          </button>
        {/each}
      </div>
    </div>
  </div>

  {#if cannot}
    <div class="panel" id="client" aria-labelledby="h-client">
      <header>
        <ClientMark client={cannot} size={44} />
        <div>
          <h3 id="h-client">{cannot.name}</h3>
          <p>Cannot connect to the cell yet</p>
        </div>
      </header>
      <div class="blocked" role="note">
        <Icon name="lock" size={16} />
        <p>{cannot.why}</p>
      </div>
    </div>
  {:else if current}
    <div class="panel" id="client" aria-labelledby="h-client">
      <header>
        <ClientMark client={current} size={44} />
        <div>
          <h3 id="h-client">{current.name}</h3>
          <p>{current.where}</p>
        </div>
        {#if current.docs}<Button kind="plain" size="sm" href={current.docs} external><Icon name="external" size={14} />{current.name}'s own guide</Button>{/if}
      </header>

      <ol class="steps">
        {#each steps as s, i (i)}
          <li>
            <span class="n">{i + 1}</span>
            <div>
              <strong>{s.title}</strong>
              {#if s.text}<p>{@render text(inline(s.text, []))}</p>{/if}
              {#if s.install}<div class="act"><Button href={s.install.href}><Icon name="arrow" size={14} stroke={2} />{s.install.label}</Button></div>{/if}
              {#if s.copy}<CopyValue value={s.copy.value} box label={s.copy.label} />{/if}
              {#if s.file}{@render file(s.file)}{/if}
              {#if s.alt}
                <details class="alt">
                  <summary><Icon name="file" size={14} /><span>{s.alt.how ?? "Or add it by hand"}: <code>{s.alt.path}</code></span></summary>
                  {@render file(s.alt)}
                </details>
              {/if}
            </div>
          </li>
        {/each}
        <li>
          <span class="n">{steps.length + 1}</span>
          <div>
            <strong>Try it.</strong>
            <p>Ask {current.name} <CopyValue value={current.kind === "chat" ? "What happened on the cell this week?" : "Which apps run on the cell, and are they healthy?"} label="question" /></p>
            <p class="live" class:on={!!signedIn}><span class="dot" aria-hidden="true"></span>{assistants?.[0] ? `${assistants[0].name} signed in ${ago(assistants[0].since)}.` : "Waiting for it to sign in"}</p>
          </div>
        </li>
      </ol>
      <details class="trouble">
        <summary><Icon name="help" size={14} />When it does not connect</summary>
        <ul>
          {#if current.trouble}<li>{@render text(inline(current.trouble, []))}</li>{/if}
          <li>{@render text(inline("The sign-in page names an address you do not recognize: do not agree. A web assistant is named by the address it signs in at, such as `claude.ai` or `app.langdock.com`, never by the name it claims.", []))}</li>
          <li>{@render text(inline(`It finds no sign-in or says the server is unreachable: check that the address is exactly \`${url}\`.`, []))}</li>
          <li>{@render text(inline("It is connected but finds nothing: it has your rights. A person without a role sees only who they are and what is shared in Knowledge.", []))}</li>
        </ul>
      </details>
    </div>
  {:else}
    <p class="hint">Pick the assistant you use to see its steps for this cell.</p>
  {/if}
</section>

<section class="sec may" aria-labelledby="h-may">
  <h2 id="h-may">What it may do</h2>
  <div class="cols">
    <div>
      <h3><Icon name="check" size={15} stroke={2} />It can</h3>
      <ul>
        <li>read the apps, machines, backups and changes you may see, and how the cell is doing</li>
        <li>search what people shared with you in Knowledge, and the guide</li>
        <li>use the tools of the apps you may open</li>
        {#if admin}
          <li>ask the cell's agents for work and answer their questions</li>
          <li>bring in an app, which then waits for an admin</li>
        {/if}
      </ul>
    </div>
    <div>
      <h3><Icon name="lock" size={15} />Stays with you</h3>
      <ul>
        <li>approving or declining a change: it waits for you under Changes</li>
        <li>passwords, keys and every setting of the cell</li>
        <li>anything you may not do yourself: it has your rights, never more</li>
      </ul>
    </div>
  </div>
  <p class="small">What it does is in the change log and the audit log as yours, marked as done through your assistant.</p>
</section>

<section class="sec" aria-labelledby="h-out">
  <h2 id="h-out">Signed in with your account</h2>
  <p>Each assistant you agreed to, by the name the sign-in page showed you. Signing one out ends its sign-in: it asks you to agree again next time, and what it holds works for a few minutes more.</p>
  {#if assistants?.length}
    <ul class="signed">
      {#each assistants as a (a.id)}
        {@const known = clientNamed(a.name)}
        <li>
          <ClientMark client={{ logo: known?.logo ?? "" }} size={30} />
          <div class="who">
            <strong>{a.name}</strong>
            <span>Agreed {ago(a.since)}{#if a.lastUsed}, last active {ago(a.lastUsed)}{/if}</span>
          </div>
          <Button kind="outline" disabled={!!busy} onclick={() => signOut(a)}><Icon name="out" size={14} />{busy === a.id ? "Signing out" : "Sign out"}</Button>
        </li>
      {/each}
    </ul>
    {#if assistants.length > 1}
      <div class="row">
        {#if confirming}
          <Button kind="warn" disabled={!!busy} onclick={() => signOut()}><Icon name="out" size={14} />Yes, sign out {plural(signedIn, "assistant", "assistants")}</Button>
          <Button kind="plain" onclick={() => (confirming = false)}>Cancel</Button>
        {:else}
          <Button kind="plain" disabled={!!busy} onclick={() => (confirming = true)}>Sign out all</Button>
        {/if}
      </div>
    {/if}
  {:else if assistants}
    <p class="hint">None yet. An assistant shows here once you sign in from it and agree.</p>
  {/if}
  {#if note}<p class="small" role="status">{note}</p>{/if}
</section>

{#if admin}<EveryonesAssistants />{/if}

<style>
  .page-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 20px;
  }
  .page-head p {
    max-width: 62ch;
  }
  .guide {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex: none;
    margin-top: 10px;
    font-size: 13px;
    color: var(--color-muted);
    text-decoration: none;
  }
  .guide:hover {
    color: var(--color-ink);
  }
  .part {
    margin: 0 0 4px;
    font-size: 19px;
  }
  .lead {
    margin: 0 0 14px;
    color: var(--color-text);
  }
  .now {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 4px 0 34px;
    padding: 14px 16px;
    border-radius: 14px;
    background: var(--color-surface-2);
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .now.on {
    background: var(--color-ok-tile);
    box-shadow: none;
  }
  .dot {
    flex: none;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--color-muted);
  }
  .on .dot {
    background: var(--color-ok);
    box-shadow: 0 0 0 4px color-mix(in srgb, var(--color-ok) 22%, transparent);
  }
  .sec {
    margin-bottom: 40px;
  }
  .sec h2 {
    margin: 0 0 14px;
    font-size: 17px;
  }
  /* The assistants by kind: one row each, the kind's name beside it. */
  .kinds {
    display: flex;
    flex-direction: column;
    gap: 12px;
    margin-bottom: 22px;
  }
  .kind {
    display: grid;
    grid-template-columns: 120px 1fr;
    align-items: start;
    gap: 14px;
  }
  .kind h3 {
    margin: 0;
    padding-top: 12px;
    font-size: 12.5px;
    font-weight: 550;
    color: var(--color-muted);
  }
  .picks {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .picks button {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    padding: 7px 14px 7px 8px;
    border: 0;
    border-radius: 12px;
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line);
    color: var(--color-ink);
    font: inherit;
    font-size: 14px;
    font-weight: 550;
    cursor: pointer;
  }
  .picks button:hover {
    background: var(--color-hover);
  }
  .picks button.on {
    box-shadow: 0 0 0 2px var(--color-ink);
  }
  .nm {
    display: flex;
    flex-direction: column;
    line-height: 1.2;
  }
  .nm small {
    font-size: 11.5px;
    font-weight: 450;
    color: var(--color-muted);
  }
  .picks button.off {
    background: none;
    box-shadow: 0 0 0 1px var(--color-line) inset;
  }
  .picks button.off span {
    color: var(--color-muted);
  }
  .picks button.off.on {
    box-shadow: 0 0 0 2px var(--color-ink);
  }
  .hint {
    color: var(--color-muted);
  }
  .panel {
    scroll-margin-top: 96px;
    max-width: 820px;
    padding: 22px 24px 24px;
    border-radius: 16px;
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .panel > header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 14px;
    margin-bottom: 22px;
  }
  .panel > header > div {
    flex: 1 1 200px;
    min-width: 0;
  }
  .panel h3 {
    margin: 0;
    font-size: 17px;
  }
  .panel header p {
    margin: 2px 0 0;
    font-size: 13px;
    color: var(--color-muted);
  }
  .blocked {
    display: flex;
    gap: 12px;
    padding: 14px 16px;
    border-radius: 12px;
    background: var(--color-surface-2);
    color: var(--color-text);
  }
  .blocked p {
    margin: 0;
    line-height: 1.6;
  }
  /* The steps as one path, as in the guide. */
  .steps {
    display: flex;
    flex-direction: column;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .steps li {
    position: relative;
    display: grid;
    grid-template-columns: 30px minmax(0, 1fr);
    gap: 14px;
    padding-bottom: 22px;
    line-height: 1.65;
  }
  .steps li:last-child {
    padding-bottom: 0;
  }
  .steps li:not(:last-child)::before {
    content: "";
    position: absolute;
    left: 14.5px;
    top: 32px;
    bottom: 4px;
    width: 1px;
    background: var(--color-line);
  }
  .n {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    background: var(--color-ink);
    color: var(--color-on-ink);
    font-weight: 600;
    font-size: 13px;
  }
  .steps li > div {
    min-width: 0;
    padding-top: 3px;
  }
  .steps strong {
    display: block;
    color: var(--color-ink);
  }
  .steps p {
    margin: 2px 0 0;
  }
  .steps :global(.box) {
    margin-top: 8px;
  }
  .act {
    margin-top: 10px;
  }
  .live {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-top: 10px;
    font-size: 13.5px;
    color: var(--color-muted);
  }
  .live.on {
    color: var(--color-ink);
  }
  .label {
    font-weight: 600;
    color: var(--color-ink);
  }
  .alt {
    margin-top: 10px;
  }
  details summary {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: 13.5px;
    color: var(--color-muted);
    cursor: pointer;
  }
  details summary:hover {
    color: var(--color-ink);
  }
  .code {
    position: relative;
    max-height: 260px;
    margin-top: 10px;
    overflow: auto;
    border-radius: 10px;
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .copy {
    position: absolute;
    top: 8px;
    right: 8px;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 9px;
    border: 0;
    border-radius: 7px;
    background: var(--color-surface-2);
    box-shadow: 0 0 0 1px var(--color-line);
    color: var(--color-muted);
    font: inherit;
    font-size: 12.5px;
    cursor: pointer;
  }
  .copy:hover,
  .copy:focus-visible {
    color: var(--color-ink);
  }
  .trouble {
    margin-top: 24px;
    padding-top: 16px;
    border-top: 1px solid var(--color-line);
  }
  .trouble ul {
    display: flex;
    flex-direction: column;
    gap: 8px;
    margin: 12px 0 0;
    padding-left: 1.1em;
    line-height: 1.6;
  }
  code {
    padding: 0.05em 0.35em;
    border-radius: 5px;
    background: var(--color-tile);
    font-size: 0.86em;
  }
  .cols {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
    gap: 14px;
  }
  .cols > div {
    padding: 16px 18px;
    border-radius: 14px;
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .cols h3 {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0 0 8px;
    font-size: 14px;
  }
  .cols ul {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin: 0;
    padding-left: 1.1em;
    color: var(--color-text);
  }
  .small {
    margin: 12px 0 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .row {
    display: flex;
    gap: 8px;
    margin-top: 12px;
  }
  /* The signed-in assistants: logo, name, when, its own sign-out. */
  .signed {
    list-style: none;
    margin: 14px 0 0;
    padding: 0;
    border-radius: 14px;
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .signed li {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 12px 14px;
  }
  .signed li + li {
    border-top: 1px solid var(--color-line);
  }
  .who {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .who strong {
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .who span {
    font-size: 13px;
    color: var(--color-muted);
  }
  @media (max-width: 640px) {
    .kind {
      grid-template-columns: 1fr;
      gap: 6px;
    }
    .kind h3 {
      padding-top: 0;
    }
    .panel {
      padding: 18px 16px 20px;
    }
  }
</style>
