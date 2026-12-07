<script lang="ts">
  // Your own assistant (E-140 to E-142, E-412): connect Claude Code, Claude
  // or another MCP client in a few steps with this cell's values to copy,
  // watch it sign in, see in plain words what it may and may not do, and
  // sign them all out. For everyone, a person without a role too.
  import { api, must } from "../lib/api/client";
  import { clients, type Client } from "../lib/clients";
  import { plural } from "../lib/text";
  import Button from "../lib/ui/Button.svelte";
  import ClientMark from "../lib/ui/ClientMark.svelte";
  import CopyValue from "../lib/ui/CopyValue.svelte";
  import Icon from "../lib/ui/Icon.svelte";

  let { cell, admin }: { cell: string; admin: boolean } = $props();
  const url = $derived(`https://mcp.${cell}/mcp`);
  const command = $derived(`claude mcp add --transport http cell ${url}`);
  let pick = $state<Client["id"]>("code");

  // Signed in with the person's account: read again while the page is open,
  // so the step the person just took shows here.
  let signedIn = $state<number | null>(null);
  let note = $state("");
  let busy = $state(false);
  async function load() {
    try {
      signedIn = must(await api.GET("/v0/me/assistants")).signedIn;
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
  async function signOut() {
    busy = true;
    try {
      const n = must(await api.DELETE("/v0/me/assistants")).signedOut;
      note = n ? "Signed out. Each assistant asks you to sign in again; what it holds works for a few minutes more." : "No assistant was signed in.";
      confirming = false;
      await load();
    } catch (e) {
      note = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }
</script>

<header class="page-head">
  <div>
    <h1>Your assistant</h1>
    <p>Claude, Claude Code or another assistant works with the cell in your name, with your rights. Connect it once; it signs in with your cell account, no password or key to copy.</p>
  </div>
  <a class="guide" href="/guide/assistant"><Icon name="book" size={15} />In the guide</a>
</header>

<div class="now" class:on={!!signedIn} role="status" aria-live="polite">
  <span class="dot" aria-hidden="true"></span>
  {#if signedIn === null}
    <span>Reading</span>
  {:else if signedIn}
    <span><strong>Connected.</strong> {plural(signedIn, "assistant is", "assistants are")} signed in with your account.</span>
  {:else}
    <span><strong>Not connected yet.</strong> Follow the steps below; this turns green as soon as your assistant signs in.</span>
  {/if}
</div>

<section class="sec" aria-labelledby="h-connect">
  <h2 id="h-connect">Connect</h2>
  <div class="clients" role="tablist" aria-label="Your assistant">
    {#each clients as c (c.id)}
      <button role="tab" aria-selected={pick === c.id} class:on={pick === c.id} onclick={() => (pick = c.id)}>
        <ClientMark client={c} />
        <span><strong>{c.name}</strong><small>{c.where}</small></span>
      </button>
    {/each}
  </div>

  <div role="tabpanel" aria-label={clients.find((c) => c.id === pick)?.name}>
  <ol class="steps">
    {#if pick === "code"}
      <li>
        <span class="n">1</span>
        <div><strong>Add the cell to Claude Code.</strong> In a terminal on your computer:<CopyValue value={command} box label="command" /></div>
      </li>
      <li>
        <span class="n">2</span>
        <div><strong>Sign in.</strong> Start Claude Code and type <CopyValue value="/mcp" label="command" />, choose <code>cell</code> and sign in. Your browser opens the cell's sign-in page: sign in with your cell account and agree once.</div>
      </li>
      <li>
        <span class="n">3</span>
        <div><strong>Try it.</strong> Ask Claude Code <CopyValue value="Which apps run on the cell, and are they healthy?" label="question" /></div>
      </li>
    {:else if pick === "claude"}
      <li>
        <span class="n">1</span>
        <div><strong>Add a custom connector.</strong> In Claude, open the settings, then Connectors, and add a custom connector with this address:<CopyValue value={url} box label="address" /></div>
      </li>
      <li>
        <span class="n">2</span>
        <div><strong>Sign in.</strong> Connect it: Claude opens the cell's sign-in page. Sign in with your cell account and agree once. Claude's apps on your computer and phone use it too.</div>
      </li>
      <li>
        <span class="n">3</span>
        <div><strong>Try it.</strong> Ask Claude <CopyValue value="What happened on the cell this week?" label="question" /></div>
      </li>
    {:else}
      <li>
        <span class="n">1</span>
        <div><strong>Add the cell as an MCP server.</strong> Over HTTP, with this address:<CopyValue value={url} box label="address" /></div>
      </li>
      <li>
        <span class="n">2</span>
        <div><strong>Sign in in the browser.</strong> The client finds the cell's sign-in by itself. It works when the sign-in comes back to <code>http://localhost</code> or <code>http://127.0.0.1</code> on any port, as with Claude Code and the MCP Inspector; a web app that comes back to another address cannot sign in yet.</div>
      </li>
    {/if}
  </ol>
  </div>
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
  <h2 id="h-out">Sign out</h2>
  <p>All your assistants share one sign-in, so the cell cannot tell them apart. Signing out ends every one of them; each asks you to sign in again, and what one already holds works for a few minutes more.</p>
  <div class="row">
    {#if confirming}
      <Button kind="warn" disabled={busy} onclick={signOut}><Icon name="out" size={14} />Yes, sign out {signedIn ? plural(signedIn, "assistant", "assistants") : "all"}</Button>
      <Button kind="plain" onclick={() => (confirming = false)}>Cancel</Button>
    {:else}
      <Button kind="outline" disabled={busy || !signedIn} onclick={() => (confirming = true)}><Icon name="out" size={14} />Sign out all assistants</Button>
    {/if}
  </div>
  {#if note}<p class="small" role="status">{note}</p>{/if}
</section>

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
  .clients {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 10px;
    margin-bottom: 26px;
  }
  .clients button {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 14px;
    border: 0;
    border-radius: 14px;
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .clients button:hover {
    background: var(--color-hover);
  }
  .clients button.on {
    box-shadow: 0 0 0 2px var(--color-ink);
  }
  .clients span {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .clients small {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  /* The steps as one path, as in the guide. */
  .steps {
    display: flex;
    flex-direction: column;
    max-width: 760px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .steps li {
    position: relative;
    display: grid;
    grid-template-columns: 30px 1fr;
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
  .steps :global(.box) {
    margin-top: 8px;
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
</style>
