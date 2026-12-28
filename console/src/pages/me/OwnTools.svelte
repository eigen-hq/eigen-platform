<script lang="ts">
  // The person's tools outside the cell (E-1602): one press on the logo, sign
  // in there, and their assistants work in it too. A maker that wants the
  // company to register first is an admin's to do once, in ToolLogin. The
  // sign-in sends the browser back to this page with its code.
  import { api, must } from "../../lib/api/client";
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
  let failed = $state<{ what: string; error: unknown; again: () => void } | null>(null);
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
  async function connect(id: string, title: string, body: { name: string } | { address: string }) {
    busy = id;
    failed = null;
    said = "";
    try {
      const r = must(await api.POST("/v0/me/tools", { body }));
      if (r.authorizeUrl) return location.assign(r.authorizeUrl);
      address = "";
      byAddress = false;
      await load();
    } catch (e) {
      failed = { what: `connecting ${title}`, error: e, again: () => connect(id, title, body) };
    }
    busy = "";
  }
  const disconnect = (t: S["MyTool"]) =>
    act(t.name, `disconnecting ${t.title}`, async () => {
      must(await api.DELETE("/v0/me/tools/{name}", { params: { path: { name: t.name } } }));
      await load();
    });

  let byAddress = $state(false);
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
    <Row title={t.title} note={t.state === "signedOut" ? "Signed out" : `Connected ${ago(t.since)}`}>
      {#snippet lead()}<AppIcon title={t.title} mark={mark([t.name, t.title])} size={32} state={t.state === "signedOut" ? "need" : ""} />{/snippet}
      {#snippet trail()}
        {#if t.state === "signedOut"}<button class="b p" disabled={!!busy} onclick={() => connect(t.name, t.title, { name: t.name })}>Sign in again</button>{/if}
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
    {#if byAddress}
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
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .fl {
    margin-top: var(--s3);
  }
</style>
