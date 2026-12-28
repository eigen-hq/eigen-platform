<script lang="ts">
  // The person's tools outside the cell (E-1602): one press on the logo, sign
  // in there, and their assistants work in it too. A maker that wants the
  // company to register first is an admin's to do once, in ToolLogin. The
  // sign-in sends the browser back to this page with its code.
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { mark } from "../../lib/logos";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import ToolLogin from "./ToolLogin.svelte";

  type S = components["schemas"];
  // The page may have read them already.
  let { admin, all = $bindable(null) }: { admin: boolean; all?: S["MyTools"] | null } = $props();
  let lost = $state<unknown>(null);
  let failed = $state<{ what: string; error: unknown; again?: () => void } | null>(null);
  let said = $state("");
  let busy = $state("");

  async function load() {
    try {
      all = must(await api.GET("/v0/me/tools"));
      lost = null;
    } catch (e) {
      lost = e;
    }
  }

  // An assistant's link to a tool without a sign-in: the person presses Connect.
  function asked() {
    const a = new URLSearchParams(location.search).get("connect");
    if (!a?.startsWith("https://")) return;
    history.replaceState(null, "", location.pathname);
    address = a;
    byAddress = true;
  }

  // Back from a tool's sign-in; the assistant's own is OwnAssistant's.
  async function back() {
    const q = new URLSearchParams(location.search);
    const code = q.get("code"), state = q.get("state") ?? "", error = q.get("error"), iss = q.get("iss");
    if (!state.startsWith("tool.") || (!code && !error)) return;
    history.replaceState(null, "", location.pathname);
    document.getElementById("tools")?.scrollIntoView();
    if (error) {
      if (error === "access_denied") said = "You did not agree, so nothing changed.";
      else failed = { what: "connecting your tool", error: new Error(q.get("error_description") || error), again: load };
      return;
    }
    await act("signin", "connecting your tool", async () => {
      all = must(await api.POST("/v0/me/tools/signin", { body: { code: code!, state, ...(iss ? { iss } : {}) } }));
    });
  }
  $effect(() => {
    asked();
    back().then(() => (all ? undefined : load()));
  });

  async function act(id: string, what: string, run: () => Promise<unknown>) {
    busy = id;
    failed = null;
    said = "";
    try {
      await run();
    } catch (e) {
      failed = { what, error: e, again: () => act(id, what, run) };
    }
    busy = "";
  }

  // The tile stays busy while the browser leaves for the sign-in.
  async function connect(id: string, title: string, body: { name?: string; address?: string; key?: string }) {
    busy = id;
    failed = null;
    said = "";
    try {
      const r = must(await api.POST("/v0/me/tools", { body }));
      if (r.authorizeUrl) return location.assign(r.authorizeUrl);
      address = "";
      byAddress = false;
      keyFor = null;
      await load();
    } catch (e) {
      if (e instanceof ApiError && e.problem.code === "tool-wants-key") {
        keyFor = body.name ? { id, title, body } : { id, title: new URL(body.address!).hostname, body };
        key = "";
        byAddress = false;
        busy = "";
        return;
      }
      failed = { what: `connecting ${title}`, error: e, again: body.key ? undefined : () => connect(id, title, body) }; // a key is put right in its field
    }
    busy = "";
  }
  const disconnect = (t: S["MyTool"]) =>
    act(t.name, `disconnecting ${t.title}`, async () => {
      must(await api.DELETE("/v0/me/tools/{name}", { params: { path: { name: t.name } } }));
      await load();
    });

  let byAddress = $state(false);
  // A tool that has no sign-in for assistants takes a key from their account there (E-1618).
  let keyFor = $state<{ id: string; title: string; body: { name?: string; address?: string } } | null>(null);
  let key = $state("");
  let address = $state("");
  let register = $state<S["ToolLogin"] | null>(null);
  const tools = $derived(all?.tools ?? []);
  const ready = $derived((all?.offers ?? []).filter((o) => !o.login));
  const waiting = $derived((all?.offers ?? []).filter((o) => o.login));
</script>

{#snippet tile(o: S["ToolOffer"], onclick?: () => void)}
  <button type="button" disabled={!!busy || !onclick} class:busy={busy === o.name} {onclick}>
    <AppIcon title={o.title} mark={mark([o.name, o.title])} size={44} />
    <span>{busy === o.name ? "Opening …" : o.title}</span>
  </button>
{/snippet}

<Section
  icon="tools"
  title="Connected tools"
  wide
  hold="assistant/tools"
  ready={!!all || !!lost}
  statement={!all ? (lost ? "Your tools did not load" : "Loading …") : busy === "signin" ? "Connecting …" : tools.length ? "Your assistant works in these too" : "Let your assistant into the tools you already use"}
  caption={all && !tools.length ? "Only you and your assistant get in." : ""}
>
  {#if lost && !all}<Failure error={lost} doing="loading your tools" onretry={load} />{/if}
  {#each tools as t (t.name)}
    <Row title={t.title} note={t.state === "signedOut" ? (t.key ? "The key no longer works" : "Signed out") : `Connected ${ago(t.since)}`}>
      {#snippet lead()}<AppIcon title={t.title} mark={mark([t.name, t.title])} size={32} state={t.state === "signedOut" ? "need" : ""} />{/snippet}
      {#snippet trail()}
        {#if t.state === "signedOut"}<button class="b p" disabled={!!busy} onclick={() => connect(t.name, t.title, { name: t.name })}>{t.key ? "New key" : "Sign in again"}</button>{/if}
        <button class="b" disabled={!!busy} aria-label="Disconnect {t.title}" onclick={() => disconnect(t)}>{busy === t.name ? "One moment …" : "Disconnect"}</button>
      {/snippet}
    </Row>
  {/each}
  {#if failed}<div class="fl"><Failure error={failed.error} doing={failed.what} onretry={failed.again} /></div>{/if}
  {#if said}<p class="small" role="status">{said}</p>{/if}

  {#if all}
    {#if ready.length}<div class="tiles" class:gap={tools.length > 0}>{#each ready as o (o.name)}{@render tile(o, () => connect(o.name, o.title, { name: o.name }))}{/each}</div>{/if}
    {#if waiting.length}
      <p class="cap">{admin ? "Set up once for everyone" : "Your IT has to set these up first"}</p>
      <div class="tiles" class:off={!admin}>
        {#each waiting as o (o.name)}{@render tile(o, admin ? () => (register = all?.logins?.find((l) => l.name === o.login) ?? null) : undefined)}{/each}
      </div>
    {/if}
    {#if keyFor}{@const k = keyFor}
      <form class="frm by" {@attach (f) => (f.scrollIntoView({ block: "center" }), f.querySelector("input")?.focus())} onsubmit={(e) => (e.preventDefault(), connect("key", k.title, { ...k.body, key: key.trim() }))}>
        <label>Key from your {k.title} account<input type="password" bind:value={key} required maxlength="4000" autocomplete="off" disabled={!!busy} /></label>
        <p class="small">Under API keys or access tokens in the settings there. Your assistant may do what the key allows.</p>
        <div class="acts"><button class="b p" disabled={!!busy || !key.trim()}>{busy === "key" ? "Connecting …" : "Connect"}</button><button type="button" class="b" disabled={!!busy} onclick={() => (keyFor = null)}>Cancel</button></div>
      </form>
    {:else if byAddress}
      <form class="frm by" {@attach (f) => f.scrollIntoView({ block: "center" })} onsubmit={(e) => (e.preventDefault(), connect("address", "this tool", { address: address.trim() }))}>
        <label>MCP address<input type="url" bind:value={address} required maxlength="512" pattern="https://.+" placeholder="https://mcp.example.com/mcp" autocomplete="off" disabled={!!busy} /></label>
        <div class="acts"><button class="b p" disabled={!!busy || !address.trim()}>{busy === "address" ? "Connecting …" : "Connect"}</button><button type="button" class="b" disabled={!!busy} onclick={() => (byAddress = false)}>Cancel</button></div>
      </form>
    {:else}<button type="button" class="lk by" onclick={() => (byAddress = true)}>Another tool, by its MCP address ›</button>{/if}
  {/if}
</Section>

{#if register && all}
  <ToolLogin maker={register} back={all.back ?? ""} opens={waiting.filter((o) => o.login === register!.name).map((o) => o.title)} onclose={() => (register = null)} onchange={(a) => (all = a)} />
{/if}

<style>
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(6rem, 1fr));
    gap: 4px;
  }
  .tiles.gap {
    margin-top: var(--s4);
  }
  .tiles button {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 8px;
    padding: 12px 4px 10px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 500;
    line-height: 1.25;
    text-align: center;
    overflow-wrap: anywhere;
    transition: background var(--d1) var(--ease);
  }
  .tiles button:not(:disabled):hover {
    background: var(--bg-page);
  }
  .tiles.off :global([data-icon]) {
    filter: grayscale(1);
    opacity: 0.5;
  }
  .cap,
  .small {
    margin: var(--s4) 0 var(--s2);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .by {
    margin-top: var(--s4);
  }
  .by .small {
    margin: calc(-1 * var(--s2)) 0 0;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .fl {
    margin-top: var(--s3);
  }
</style>
