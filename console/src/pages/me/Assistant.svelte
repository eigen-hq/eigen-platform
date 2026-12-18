<script lang="ts">
  // Your assistant (E-140 to E-142, E-412, E-423, E-502, E-506): first the
  // person's own assistant in the cell; then the one they already use,
  // picked by its logo and connected in a sheet with this cell's values;
  // what an assistant may do, each one signed in with their account (each
  // signs out on its own, E-430), and for admins everyone's. For everyone,
  // a person without a role too.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { clientById, clientNamed, clients, kinds, unsupported } from "../../lib/clients";
  import { mark } from "../../lib/logos";
  import { Word } from "../../lib/soul";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Copy from "../guide/Copy.svelte";
  import AppKeys from "./AppKeys.svelte";
  import Connect from "./Connect.svelte";
  import Everyone from "./Everyone.svelte";
  import OwnAssistant from "./OwnAssistant.svelte";

  let { cell, admin }: { cell: string; admin: boolean } = $props();
  const url = $derived(`https://mcp.${cell}/mcp`);

  // The person picks theirs, and the page keeps it for the next visit.
  const KEY = "assistant-client";
  let pick = $state(localStorage.getItem(KEY) ?? "");
  let open = $state(false);
  function choose(id: string) {
    pick = id;
    localStorage.setItem(KEY, id);
    open = true;
  }
  const current = $derived(clientById(pick));
  const cannot = $derived(unsupported.find((u) => u.id === pick));

  // The assistants the person agreed to, each a client of its own: read
  // again while the page is open, so the step just taken shows here.
  type Signed = components["schemas"]["Assistant"];
  let assistants = $state<Signed[] | null>(null);
  let lost = $state<unknown>(null);
  async function load() {
    try {
      assistants = must(await api.GET("/v0/me/assistants"));
      lost = null;
    } catch (e) {
      lost = e;
    }
  }
  $effect(() => {
    load();
    const t = setInterval(load, 4000);
    return () => clearInterval(t);
  });
  const n = $derived(assistants?.length ?? 0);
  // Which known clients signed in, for the mark on their tile.
  const on = $derived(new Set((assistants ?? []).map((a) => clientNamed(a.name)?.id).filter(Boolean)));

  let busy = $state("");
  let said = $state("");
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  let confirming = $state(false);
  async function signOut(a?: Signed) {
    busy = a?.id ?? "all";
    failed = null;
    try {
      if (a) {
        must(await api.DELETE("/v0/me/assistants/{id}", { params: { path: { id: a.id } } }));
        said = `${a.name} is signed out. It asks you to agree again next time; what it holds works for a few minutes more.`;
      } else {
        const k = must(await api.DELETE("/v0/me/assistants")).signedOut;
        said = k ? "Signed out. Each assistant asks you to agree again; what one holds works for a few minutes more." : "No assistant was signed in.";
      }
      confirming = false;
      await load();
    } catch (e) {
      failed = { error: e, again: () => signOut(a) };
    } finally {
      busy = "";
    }
  }
</script>

<Head title="Your assistant works in your name." sub="With your rights, never more. One of your own lives in the cell and answers your mail; the one you already use connects in a minute." />

<OwnAssistant {admin} />

<div class="dh"><span class="ct"><Icon name="chat" /><span>The assistant you already use</span></span>{#if n}<span class="cflag ok"><i></i>Connected</span>{/if}</div>
<div class="dwrap">
  <section class="dsec">
    <div class="ds-b first">
      <b>{assistants === null ? (lost ? "Your sign-ins did not load" : "Looking for your sign-ins …") : n === 1 ? `${assistants[0]!.name} works with your account` : n ? `${Word(n)} assistants work with your account` : "Connect the one you already use"}</b>
      <span>In a chat app, your code editor or a terminal. It signs in with your cell account: no password or key to copy. Pick yours for its steps.</span>
    </div>
    {#if lost && assistants === null}<Failure error={lost} doing="reading your sign-ins" onretry={load} />{/if}
    <div class="kinds">
      {#each kinds as k (k.id)}
        <div class="kind">
          <span class="cap2">{k.name}</span>
          <div class="picks">
            {#each clients.filter((c) => c.kind === k.id) as c (c.id)}
              <button type="button" class:on={pick === c.id} aria-pressed={pick === c.id} onclick={() => choose(c.id)}>
                <span class="ic"><AppIcon title={c.name} mark={mark([c.logo])} size={44} />{#if on.has(c.id)}<i class="tick"><Icon name="check" size={10} /></i>{/if}</span>
                <span class="nm">{c.name}{#if c.was}<small>was {c.was}</small>{/if}</span>
              </button>
            {/each}
          </div>
        </div>
      {/each}
      <div class="kind">
        <span class="cap2">Cannot connect yet</span>
        <div class="picks">
          {#each unsupported as u (u.id)}
            <button type="button" class="no" aria-pressed={pick === u.id} onclick={() => choose(u.id)}>
              <span class="ic"><AppIcon title={u.name} mark={mark([u.logo])} size={44} /><i class="lock"><Icon name="lock" size={10} /></i></span>
              <span class="nm">{u.name}</span>
            </button>
          {/each}
        </div>
      </div>
    </div>
    <p class="addr"><span class="cap2">The cell's address for assistants</span><Copy value={url} /></p>
  </section>
</div>

<div class="dgrid">
  <Section icon="sec" title="What it may do" statement="Your rights, never more" caption="What it does is in the change log and the audit log as yours, marked as done through your assistant.">
    <Row icon="eye" title="Reads what you may see" note="Apps, machines, backups, changes and how the cell is doing" />
    <Row icon="know" title="Searches what is shared with you" note="Knowledge and the guide" />
    <Row icon="tools" title="Uses your apps' tools" note="In the apps you may open" />
    {#if admin}<Row icon="robot" title="Asks the cell's agents for work" note="An app it brings in waits for an admin" />{/if}
    <div class="lg-d">Stays with you</div>
    <Row icon="check" title="Approving a change" note="It waits for you under Changes" />
    <Row icon="key" title="Passwords, keys and settings" note="It never sees or changes them" />
  </Section>

  <Section icon="login" title="Signed in with your account" statement={assistants === null ? "Reading …" : n ? `${Word(n)} ${n === 1 ? "assistant" : "assistants"} signed in` : "None signed in yet"} caption="By the name the sign-in page showed you. Signing one out ends its sign-in; what it holds works a few minutes more.">
    {#each assistants ?? [] as a (a.id)}
      {@const known = clientNamed(a.name)}
      <Row title={a.name} note={`Agreed ${ago(a.since)}${a.lastUsed ? `, last active ${ago(a.lastUsed)}` : ""}`}>
        {#snippet lead()}<AppIcon title={a.name} mark={known ? mark([known.logo]) : undefined} size={32} />{/snippet}
        {#snippet trail()}<button class="b" disabled={!!busy} onclick={() => signOut(a)}>{busy === a.id ? "Signing out …" : "Sign out"}</button>{/snippet}
      </Row>
    {:else}
      {#if assistants}<p class="small">An assistant shows here once you sign in from it and agree.</p>{/if}
    {/each}
    {#if n > 1}
      <div class="pact">
        {#if confirming}
          <button class="b bad" disabled={!!busy} onclick={() => signOut()}>Yes, sign out {Word(n).toLowerCase()} assistants</button>
          <button class="b" onclick={() => (confirming = false)}>Cancel</button>
        {:else}
          <button class="b" disabled={!!busy} onclick={() => (confirming = true)}>Sign out all</button>
        {/if}
      </div>
    {/if}
    {#if failed}<div class="fl"><Failure error={failed.error} doing="signing out" onretry={failed.again} /></div>{/if}
    {#if said}<p class="small" role="status">{said}</p>{/if}
  </Section>

  <AppKeys />

  {#if admin}<Everyone />{/if}

  <div class="dlast">
    <span>Every assistant's steps, and what to do when one does not connect, are in the guide.</span>
    <a class="lk" href="/guide/assistant">In the guide ›</a>
  </div>
</div>

{#if open && (current || cannot)}
  <Sheet title={cannot ? cannot.name : `Connect ${current!.name}`} icon="spark" wide onclose={() => (open = false)}>
    <Connect client={current} {cannot} {url} signed={assistants} />
  </Sheet>
{/if}

<style>
  .cflag.ok {
    font-weight: 500;
    color: var(--t2);
  }
  .cflag.ok i {
    background: var(--ok);
    animation: none;
  }
  /* The kinds side by side as far as they fit, each a row of logos. */
  .kinds {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s4) var(--s8);
    margin-top: var(--s4);
  }
  .kind {
    display: grid;
    gap: 4px;
    min-width: 0;
  }
  .kind .cap2 {
    padding-left: 4px;
    font-size: var(--t-cap);
  }
  /* The assistants as apps on a phone: a logo, its name under it. */
  .picks {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }
  .picks button {
    width: 92px;
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 6px;
    padding: 10px 4px 8px;
    border-radius: var(--r-md);
    background: none;
    font-size: var(--t-cap);
    font-weight: 500;
    line-height: 1.25;
    text-align: center;
    transition: background var(--d1) var(--ease);
  }
  .picks button:hover {
    background: var(--tint-ink);
  }
  .picks button.on {
    background: var(--bg-page);
  }
  .picks .nm {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .picks small {
    display: block;
    font-weight: 400;
    color: var(--mute);
    font-size: var(--t-micro);
  }
  .ic {
    position: relative;
  }
  .ic i {
    position: absolute;
    right: -4px;
    bottom: -4px;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    box-shadow: 0 0 0 2px var(--surface);
  }
  .tick {
    background: var(--ok);
    color: var(--white);
  }
  .lock {
    background: var(--bg-page);
    color: var(--mute);
  }
  .no .ic :global(.tile) {
    opacity: 0.45;
  }
  .no .nm {
    color: var(--mute);
  }
  .addr {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px 12px;
    margin: var(--s4) 0 0;
    padding-top: var(--s3);
    border-top: 1px solid var(--hl);
    font-size: var(--t-sm);
  }
  .addr .cap2 {
    font-size: var(--t-cap);
  }
  .small {
    margin: var(--s3) 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .fl {
    margin-top: var(--s3);
  }
  .b.bad {
    background: var(--bad);
    color: var(--white);
    box-shadow: none;
  }
  @container sec (max-width: 620px) {
    .picks button {
      width: 76px;
    }
  }
</style>
