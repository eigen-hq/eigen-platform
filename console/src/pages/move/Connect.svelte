<script lang="ts">
  // The way in at the old provider (E-960). One button does what one hand
  // cannot: it copies what is entered there and opens the page. The other
  // ways wait below for companies whose rules forbid the usual one.
  import Icon from "@cell/ui/Icon.svelte";
  import Step from "../../ds/page/Step.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { clock24 } from "../../lib/time";
  import type { Give, Move } from "../../lib/switchover";
  import { toClipboard } from "../../lib/clipboard";
  import Fence from "../../ds/page/Fence.svelte";

  let { m, busy, onway, ongive }: { m: Move; busy: boolean; /** Another way in, or a fresh code. */ onway: (way: "code" | "link" | "key") => void; ongive: (body: Give) => void } = $props();
  const c = $derived(m.connect!);
  const google = $derived(m.provider === "google");
  // Which way in was opened, by its own words: the page asks again every few
  // seconds and gets the same way as a new object, which must not count as a
  // new one. The link outlasts a reload, since its person comes back to paste.
  const KEPT = "cell.move.opened";
  const way = $derived(c.allow ?? c.script ?? c.code ?? c.link ?? "");
  let opened = $state(sessionStorage.getItem(KEPT) ?? "");
  const went = $derived(!!way && opened === way);
  function leave() {
    opened = way;
    if (c.link) sessionStorage.setItem(KEPT, c.link);
  }
  let refused = $state(false);
  // The page opens in either case; without the clipboard the value stands there to select.
  function go(value: string) {
    leave();
    toClipboard(value).then(() => (refused = false), () => (refused = true));
  }
  // Microsoft ends this sign-in at localhost, in every company: the client it
  // belongs to knows no address of ours (E-1740). So the person carries it over.
  let address = $state("");
  const SAMPLE = "localhost/?code=1.AXkA8f…";
  let field = $state<HTMLInputElement>();
  const came = (a: string) => /[?&](code|error)=/.test(a);
  const bring = () => ongive({ address: address.trim() });
  async function paste() {
    try {
      address = await navigator.clipboard.readText();
    } catch {
      return field?.focus(); // the browser wants it pasted by hand
    }
    if (came(address)) bring();
    else field?.focus(); // the button they pressed goes, and it is theirs to change
  }
  let tenant = $state(""), client = $state(""), secret = $state("");
  let admin = $state("");
  let key = $state<{ name: string; text: string }>();
  let fix = $state(false);
  async function took(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (f) key = { name: f.name, text: await f.text() };
  }
</script>

<section class="dsec wide in"><Fence>
  <div class="ways">
    {#if google && c.allow}
      <div class="ds-b first"><b>Allow it at Google</b></div>
      <ol class="steps">
        <Step n={1} state="done" title="The key is here" />
        <Step n={2} state="now" title="Press Authorize" note="Everything on the page is filled in already. It takes Google up to a few minutes to apply it.">
          <div class="act"><a class="b p" href={c.allow} target="_blank" rel="noopener noreferrer" onclick={leave}>Open the page at Google<Icon name="go" size={12} /></a></div>
        </Step>
      </ol>
      {#if went}<Notice kind="wait">I look every few seconds and go on by myself.</Notice>{/if}
      <p class="other"><button type="button" class="lk" aria-expanded={fix} onclick={() => (fix = !fix)}>I manage Google with another address</button></p>
      {#if fix}
        <form class="frm" onsubmit={(e) => (e.preventDefault(), ongive({ admin: admin.trim() }))}>
          <label>The address you manage Google with<input type="email" spellcheck="false" bind:value={admin} placeholder="you@example.com" autocomplete="email" /></label>
          <div class="acts"><button class="b p" disabled={busy || !admin.trim()}>Use this one</button></div>
        </form>
      {/if}
    {:else if google && c.way === "script" && c.script}
      <div class="ds-b first"><b>Two minutes in Google's own window</b><span>You need to be a super administrator of your company there.</span></div>
      <ol class="steps">
        <Step n={1} state={went ? "done" : "now"} title="Open Google's window" note="It opens in a new tab, and the command is copied. Sign in with the account you manage Google with, and press Continue.">
          <div class="act"><a class="b" class:p={!went} href={c.shell} target="_blank" rel="noopener noreferrer" onclick={() => go(c.script!)}><Icon name="copy" size={14} />Copy the command and open Google</a></div>
        </Step>
        <Step n={2} state={went ? "now" : "later"} title="Paste it and press Enter" note="Google asks once whether its window may do this: press Authorize. It then makes me a key that can only read, and hands it over." always={refused}>
          {#if refused}<p class="small">Your browser did not let me copy it. Select it here:</p><pre class="cmd">{c.script}</pre>{/if}
        </Step>
        <Step n={3} state="later" title="Allow the key" note="One more click. The way there shows here once the key has come." />
      </ol>
      {#if went}<Notice kind="wait">I wait here for the key and go on by myself.</Notice>{/if}
      <details class="other"><summary>What does the command do?</summary><p>It sets up a project for the move in your Google account and a key in it, and sends the key here. The key can do nothing until you allow it, and I delete it at the end.</p><pre class="cmd">{c.script}</pre></details>
      <p class="other"><button type="button" class="lk" disabled={busy} onclick={() => onway("key")}>I have a key file already</button></p>
    {:else if google}
      <div class="ds-b first"><b>Give me the key file</b><span>The key of a service account that may read for everyone in your company. The guide says how to create one.</span></div>
      <form class="frm" onsubmit={(e) => (e.preventDefault(), ongive({ key: key!.text, admin: admin.trim() }))}>
        <label class="file" class:has={key}><Icon name={key ? "check" : "key"} size={18} /><span>{key?.name ?? "Choose the key file"}<small>ends in .json</small></span><input class="vh" type="file" accept=".json,application/json" onchange={took} /></label>
        <label>The address you manage Google with<input type="email" spellcheck="false" bind:value={admin} placeholder="you@example.com" autocomplete="email" /></label>
        <div class="acts"><button class="b p" disabled={busy || !key || !admin.trim()}>{busy ? "One moment …" : "Continue"}</button><a class="b" href="/guide/move-access-by-hand">How to create one</a></div>
      </form>
      <p class="other"><button type="button" class="lk" disabled={busy} onclick={() => onway("code")}>Back to the easy way</button></p>
    {:else if c.way === "code"}
      {#if c.code}
        <div class="ds-b first"><b>Enter this code at Microsoft</b><span>You need to be an administrator of your company there.</span></div>
        <div class="code"><span class="big" aria-label="The code {c.code.split('').join(' ')}">{c.code}</span></div>
        <div class="act"><a class="b p" href={c.url} target="_blank" rel="noopener noreferrer" onclick={() => go(c.code!)}><Icon name="copy" size={14} />Copy it and open Microsoft</a></div>
        <p class="small">Paste the code there, sign in and agree to what I may read. {#if c.expires}The code works until {clock24(c.expires)}.{/if}</p>
        {#if went}<Notice kind="wait">{refused ? "Your browser did not let me copy it: type it over. " : ""}I notice when you are signed in, and go on by myself.</Notice>{/if}
      {:else}
        <div class="ds-b first"><b>The code ran out</b><span>Each one works for a quarter of an hour. Nothing was changed.</span></div>
        <div class="act"><button class="b p" disabled={busy} onclick={() => onway("code")}>{busy ? "One moment …" : "Give me a new code"}</button></div>
      {/if}
      <details class="other"><summary>Microsoft does not take the code?</summary><p>Some companies switch codes off for safety. A link does the same.</p><button type="button" class="b" disabled={busy} onclick={() => onway("link")}>Sign in with a link instead</button></details>
    {:else if c.way === "link"}
      <div class="ds-b first"><b>Sign in with a link</b><span>You need to be an administrator of your company at Microsoft.</span></div>
      <ol class="steps">
        <Step n={1} state={went ? "done" : "now"} title="Sign in at Microsoft" note="After the sign-in that tab shows an error page. That is right: leave it open.">
          <div class="act"><a class="b" class:p={!went} href={c.link} target="_blank" rel="noopener noreferrer" onclick={leave}>Open Microsoft<Icon name="go" size={12} /></a></div>
        </Step>
        <Step n={2} state={went ? "now" : "later"} title="Paste the address of the error page" note={went ? "Click the address line of that tab, copy all of it and paste it here." : ""}>
          <div class="tab" aria-hidden="true"><div class="bar"><i></i><i></i><i></i><span>{SAMPLE}</span></div><p>This page cannot be reached</p></div>
          <form class="frm" onsubmit={(e) => (e.preventDefault(), bring())}>
            <input bind:this={field} bind:value={address} onpaste={() => setTimeout(() => came(address) && bring())} aria-label="The address of the error page" autocomplete="off" spellcheck="false" />
            <div class="acts">{#if address.trim()}<button class="b p" disabled={busy}>{busy ? "One moment …" : "Continue"}</button>{:else}<button type="button" class="b p" disabled={busy} onclick={paste}><Icon name="copy" size={14} />Paste the address</button>{/if}</div>
          </form>
        </Step>
      </ol>
      <details class="other"><summary>That does not work either?</summary><p>Then someone who looks after your Microsoft 365 makes the registration by hand, and you enter it here.</p><button type="button" class="b" disabled={busy} onclick={() => onway("key")}>Enter a registration</button></details>
    {:else}
      <div class="ds-b first"><b>Enter a registration created by hand</b><span>For companies whose rules allow nothing else. The guide lists the rights it needs.</span></div>
      <form class="frm" onsubmit={(e) => (e.preventDefault(), ongive({ tenant: tenant.trim(), clientId: client.trim(), clientSecret: secret.trim() }))}>
        <label>Directory (tenant) ID<input bind:value={tenant} autocomplete="off" spellcheck="false" /></label>
        <label>Application (client) ID<input bind:value={client} autocomplete="off" spellcheck="false" /></label>
        <label>Client secret, its value<input type="password" bind:value={secret} autocomplete="new-password" /></label>
        <div class="acts"><button class="b p" disabled={busy || !tenant.trim() || !client.trim() || !secret.trim()}>{busy ? "One moment …" : "Continue"}</button><a class="b" href="/guide/move-access-by-hand">How to create one</a></div>
      </form>
      <p class="other"><button type="button" class="lk" disabled={busy} onclick={() => onway("code")}>Back to the easy way</button></p>
    {/if}
  </div>
  <aside>
    <span class="cap2">What I do there</span>
    <ul>
      <li><Icon name="eye" size={16} /><span><b>I read</b>who works there, and their mail, calendars, contacts and files</span></li>
      <li><Icon name="lock" size={16} /><span><b>I change nothing</b>no mail is marked as read, nothing is moved or deleted</span></li>
      <li><Icon name="out" size={16} /><span><b>I leave by myself</b>once the move is over, I take my access away</span></li>
    </ul>
  </aside>
</Fence></section>

<style>
  .in {
    display: grid;
    grid-template-columns: minmax(0, 1.5fr) minmax(240px, 1fr);
    gap: var(--s5) var(--s8);
    align-items: start;
  }
  .ways {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
    min-width: 0;
  }
  .ways > .ds-b {
    margin-bottom: 0;
  }
  /* With large text a long button wraps instead of leaving the page. */
  .ways .b {
    height: auto;
    min-height: var(--h-m);
    padding-block: 6px;
    line-height: 1.2;
    white-space: normal;
  }
  .steps {
    margin: 0;
    padding: 0;
  }
  .code {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
    padding: var(--s5);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .big {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
    font-size: clamp(26px, 9cqi, 40px);
    font-weight: 600;
    letter-spacing: 0.12em;
    user-select: all;
  }
  /* The tab at Microsoft, so that nobody takes this page's own address. */
  .tab {
    max-width: 420px;
    margin-bottom: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    overflow: hidden;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 10px 12px;
  }
  .bar i {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--line);
  }
  .bar span {
    flex: 1;
    min-width: 0;
    margin-left: 6px;
    padding: 5px 12px;
    border-radius: 99px;
    outline: 2px solid var(--focus);
    color: var(--ink);
    font-size: var(--t-sm);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tab p {
    margin: 0;
    padding: 14px 12px 20px;
    text-align: center;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .small {
    font-size: var(--t-sm);
  }
  .other {
    margin: 0;
    font-size: var(--t-sm);
  }
  .other .lk {
    text-align: left;
    white-space: normal;
  }
  details.other summary {
    width: fit-content;
    cursor: pointer;
    color: var(--mute);
  }
  details.other summary:hover {
    color: var(--ink);
  }
  details.other p {
    margin: 8px 0;
    max-width: 56ch;
    line-height: 1.45;
    color: var(--t2);
  }
  .cmd {
    max-height: 260px;
    margin: 8px 0 0;
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-family: "Geist Mono Variable", ui-monospace, monospace;
    font-size: var(--t-cap);
    line-height: 1.5;
    overflow: auto;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: all;
  }
  .file {
    display: flex !important;
    align-items: center;
    gap: 12px !important;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--ink) !important;
    font-size: var(--t-sm) !important;
    font-weight: 500;
    cursor: pointer;
  }
  .file small {
    display: block;
    font-weight: 400;
  }
  .file:focus-within {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  .file.has :global(svg) {
    color: var(--ok);
  }
  aside {
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  aside ul {
    display: grid;
    gap: var(--s4);
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
  }
  aside li {
    display: grid;
    grid-template-columns: 20px minmax(0, 1fr);
    gap: 10px;
    font-size: var(--t-sm);
    line-height: 1.4;
    color: var(--mute);
  }
  aside b {
    display: block;
    color: var(--ink);
    font-weight: 600;
  }
  aside li :global(svg) {
    margin-top: 1px;
    color: var(--ink);
  }
  @container sheet (max-width: 750px) {
    .in {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
