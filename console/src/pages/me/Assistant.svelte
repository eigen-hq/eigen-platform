<script lang="ts">
  // Your assistant (E-140 to E-142, E-412, E-423, E-502, E-506): the picture
  // of the person's assistants, the cell and their apps; the one they
  // already use, connected in three steps with this cell's values; the one
  // of their own in the cell; what an assistant may do and did, each one
  // signed in with their account (each signs out on its own, E-430), and
  // for admins everyone's. For everyone, a person without a role too.
  import { untrack } from "svelte";
  import { fullName } from "../../lib/api/auth";
  import { api, must, signedIn } from "../../lib/api/client";
  import { upToDate } from "../../lib/visit.svelte";
  import type { components } from "../../lib/api/schema";
  import { atWork, clientById, clientNamed, clients, unsupported } from "../../lib/clients";
  import { money } from "../../lib/deploy";
  import { mark } from "../../lib/logos";
  import { Word } from "../../lib/soul";
  import { initials } from "../../lib/team";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import { holds } from "@cell/ui/holds";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Copy from "../guide/Copy.svelte";
  import AppKeys from "./AppKeys.svelte";
  import Bridge, { type Friend, type Reach } from "./Bridge.svelte";
  import Connect from "./Connect.svelte";
  import Did from "./Did.svelte";
  import Everyone from "./Everyone.svelte";
  import May from "./May.svelte";
  import OwnAssistant from "./OwnAssistant.svelte";
  import OwnDesk from "./OwnDesk.svelte";
  import OwnTools from "./OwnTools.svelte";
  import Picks from "./Picks.svelte";
  import Step from "./Step.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  let { cell, admin }: { cell: string; admin: boolean } = $props();
  const url = $derived(`https://mcp.${cell}/mcp`);
  const me = signedIn();
  const reads = $derived(admin || me?.role === "auditor");

  // The person picks theirs, and the page keeps it for the next visit.
  const KEY = "assistant-client";
  let pick = $state(localStorage.getItem(KEY) ?? "");
  function choose(id: string) {
    pick = id;
    localStorage.setItem(KEY, id);
  }
  const current = $derived(clientById(pick));
  const cannot = $derived(unsupported.find((u) => u.id === pick));

  // The assistants the person agreed to, each a client of its own: read
  // again while the page is open, so the step just taken shows here.
  type Signed = components["schemas"]["Assistant"];
  let assistants = $state<Signed[] | null>(null);
  let lost = $state<unknown>(null);
  async function load(from = api) {
    try {
      // Their own is one of the sign-ins, and its tools stand above the way to connect another, so the page knows all three before it shows any.
      const [all, mine, has] = await Promise.all([
        from.GET("/v0/me/assistants").then(must),
        untrack(() => own) ?? from.GET("/v0/me/assistant").then(must).catch(() => null),
        untrack(() => tools) ?? from.GET("/v0/me/tools").then(must).catch(() => null),
      ]);
      own ??= mine;
      tools ??= has;
      assistants = all;
      lost = null;
    } catch (e) {
      lost = e;
    }
  }
  upToDate(load, { every: 4000 });
  // The connected ones: their own in the cell signs in too, but lives and
  // sleeps there, and its card says how it is.
  let own = $state<components["schemas"]["MyAssistant"] | null>(null);
  let tools = $state<components["schemas"]["MyTools"] | null>(null);
  const connected = $derived((assistants ?? []).filter((a) => !own?.app || a.id !== `cell-assistant-${own.app}`));
  const n = $derived(connected.length);
  const signedN = $derived(assistants?.length ?? 0);
  // Which known clients signed in, for the mark on their tile.
  const on = $derived(new Set(connected.map((a) => clientNamed(a.name)?.id)));

  // Their apps, for the other side of the picture; a key of their own shows on its app.
  let apps = $state<Reach[] | null>(null);
  let appsLost = $state<unknown>(null);
  async function loadApps() {
    try {
      const [list, keys] = await Promise.all([api.GET("/v0/me/apps").then(must), api.GET("/v0/me/app-keys").then(must)]);
      const own = new Set((keys.data ?? []).map((k) => k.app));
      apps = list.flatMap((a) => (a.url ? [{ name: a.name, title: a.title, url: a.url, mark: mark([a.name, a.title]), own: own.has(a.name) }] : []));
      appsLost = null;
    } catch (e) {
      appsLost = e;
    }
  }
  $effect(() => {
    loadApps();
  });

  const ownOn = $derived(!!own && own.state !== "off");
  const ownFirst = $derived(!!own && !(own.state === "off" && own.unavailable && !own.needsAddress));
  const title = (a: Signed) => clientNamed(a.name)?.name ?? a.name;
  // An assistant renews its access every five minutes while it is connected.
  const live = (a: Signed) => !!a.lastUsed && Date.now() - Date.parse(a.lastUsed) < 6 * 60_000;
  const friends = $derived<Friend[]>(
    connected.map((a) => {
      const known = clientNamed(a.name);
      return { id: a.id, title: title(a), note: live(a) ? "Active now" : `Active ${ago(a.lastUsed ?? a.since)}`, mark: known && mark([known.logo]), live: live(a) };
    }),
  );
  const ghosts = clients.filter((c) => c.kind === "chat").slice(0, 4).map((c) => ({ title: c.name, mark: mark([c.logo]) }));
  const head = $derived(atWork(connected.map(title), own?.state));
  const go = (id: string) => document.getElementById(id)?.scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "start" });

  let busy = $state("");
  let said = $state("");
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  let confirming = $state(false);
  const one = async (a: Signed) => must(await api.DELETE("/v0/me/assistants/{id}", { params: { path: { id: a.id } } }));
  async function signOut(a?: Signed) {
    busy = a?.id ?? "all";
    failed = null;
    try {
      if (a) {
        await one(a);
        said = `${title(a)} is signed out, for good within a few minutes.`;
      } else {
        const k = must(await api.DELETE("/v0/me/assistants")).signedOut;
        said = k ? "All are signed out, for good within a few minutes." : "No assistant was signed in.";
      }
      confirming = false;
      await load();
    } catch (e) {
      failed = { error: e, again: () => signOut(a) };
    } finally {
      busy = "";
    }
  }

  // The card of the sign-ins shows once there is one, or word of one.
  const signedCard = $derived(signedN > 0 || !!said || (!!lost && !assistants));

  // What I would do here: a sign-in nobody uses, and one's own that ran out of money.
  const QUIET = 60;
  const offers = $derived.by<(Offer | false)[]>(() => {
    const old = connected.find((a) => Date.now() - Date.parse(a.lastUsed ?? a.since) > QUIET * 864e5);
    return [
      !!own?.reached && own.limit < own.maxLimit && {
        key: `own-limit-${own.limit}`,
        say: "Your assistant's money is used up.",
        why: "It answers no mail until next month.",
        yes: `Raise it to ${money(own.maxLimit, own.currency)}`,
        run: async () => {
          const was = own!.limit;
          own = must(await api.PATCH("/v0/me/assistant", { body: { limit: own!.maxLimit } }));
          return { said: `It works again, with up to ${money(own!.limit, own!.currency)} a month.`, undo: async () => (own = must(await api.PATCH("/v0/me/assistant", { body: { limit: was } }))) };
        },
      },
      !!old && {
        key: `unused-${old.id}`,
        say: `You no longer use ${title(old)}.`,
        ask: "an assistant's sign-in I no longer use",
        why: `It can still come in. Last active ${ago(old.lastUsed ?? old.since)}.`,
        yes: "Sign it out",
        run: async () => {
          await one(old);
          await load();
          return { said: `Done. ${title(old)} is signed out.` };
        },
      },
    ];
  });
</script>

{#snippet theirs()}
  <div class="dh"><span class="ct"><Icon name="robot" /><h2>Your own assistant</h2></span></div>
  <div class="dwrap"><OwnAssistant {admin} {cell} bind:mine={own} /></div>
  {#if own?.state === "running"}<OwnDesk name={own.name || "Your assistant"} {cell} />{/if}
  <div class="dwrap tools" id="tools"><OwnTools {admin} {cell} name={own?.state === "running" ? own.name || "Your assistant" : ""} bind:all={tools} /></div>
{/snippet}

{#snippet outside()}
  {#if ownFirst}{@render another()}{/if}
  {#if !phone.current}<div class="dwrap" class:top={!ownFirst}>
    <section class="dsec" {@attach holds("assistant/bridge", !!apps || !!appsLost)}><Fence>
      <Bridge
        {friends}
        {ghosts}
        {apps}
        own={ownOn ? { title: "Your own", mark: mark(["hermes"]), state: own!.state === "running" ? "" : own!.state === "paused" || own!.state === "stopped" ? "sleep" : own!.state === "failed" || own!.state === "signedOut" || own!.state === "noAddress" || own!.state === "waiting" ? "need" : "work" } : undefined}
        face={initials(fullName() || (me?.username ?? "?"))}
        onfriend={() => go("signed-in")}
        onconnect={() => go("connect")}
        onown={() => go("own")}
      />
      {#if appsLost && !apps}<Failure error={appsLost} doing="loading your apps" onretry={loadApps} />{/if}
    </Fence></section>
  </div>{/if}
  {#if !ownFirst}{@render another()}{/if}
  <div class="dwrap">
    <section class="dsec path" class:one={n > 0 && !pick}><Fence>
      <div>
        <ol class="steps"><Step n={1} title="Pick yours." done={!!pick && !cannot}><Picks {pick} {on} onpick={choose} /></Step></ol>
      </div>
      {#if !n || pick}<div>
        <Connect client={current} {cannot} {url} signed={assistants} />
        {#if cannot}<div class="addr"><span class="cap2">The cell's address for assistants</span><Copy value={url} /></div>{/if}
      </div>{/if}
    </Fence></section>
  </div>
{/snippet}

{#snippet another()}
  <div class="dh" id="connect"><span class="ct"><Icon name="chat" /><h2>{n ? "Connect another one" : "Connect the one you use"}</h2></span></div>
{/snippet}

<!-- The picture above is of both, so it comes whole. -->
{#if (assistants && (apps || appsLost)) || lost}
  <Head title={head} />
  <div class="dwrap of"><Offers {offers} about="Your assistant" /></div>

  <!-- What works for them comes first; the ones from outside follow. Who cannot have one of their own starts with those. -->
  {#if ownFirst}{@render theirs()}{@render outside()}{:else}{@render outside()}{@render theirs()}{/if}

  <div class="dh"><span class="ct"><Icon name="sec" /><h2>In your hands</h2></span></div>
  <div class="dgrid">
    <May {admin} />

    {#if signedCard}<div class="cardslot" id="signed-in">
      <Section icon="login" title="Signed in with your account" statement={signedN ? `${Word(signedN)} ${signedN === 1 ? "assistant" : "assistants"} signed in` : said ? "None signed in now" : "Your sign-ins did not load"}>
        {#if lost && assistants === null}<Failure error={lost} doing="loading your sign-ins" onretry={() => load()} />{/if}
        {#each assistants ?? [] as a (a.id)}
          {@const known = clientNamed(a.name)}
          <Row title={a.name} note={`agreed ${ago(a.since)}${a.lastUsed ? ` · active ${ago(a.lastUsed)}` : ""}`}>
            {#snippet lead()}<AppIcon title={a.name} mark={known ? mark([known.logo]) : undefined} size={32} />{/snippet}
            {#snippet trail()}<button class="b" disabled={!!busy} onclick={() => signOut(a)}>{busy === a.id ? "Signing out …" : "Sign out"}</button>{/snippet}
          </Row>
        {/each}
        {#if signedN > 1}
          <div class="pact">
            {#if confirming}
              <button class="b bad" disabled={!!busy} onclick={() => signOut()}>Yes, sign out {Word(signedN).toLowerCase()} assistants</button>
              <button class="b" onclick={() => (confirming = false)}>Cancel</button>
            {:else}
              <button class="b" disabled={!!busy} onclick={() => (confirming = true)}>Sign out all</button>
            {/if}
          </div>
        {/if}
        {#if failed}<div class="fl"><Failure error={failed.error} doing="signing out" onretry={failed.again} /></div>{/if}
        {#if said}<p class="small" role="status">{said}</p>{/if}
      </Section>
    </div>{/if}

    {#if reads}<Did username={me?.username ?? ""} {apps} />{/if}
    <AppKeys wide={reads !== signedCard} />
    {#if admin}<Everyone />{/if}

    <AskBand title="Shall I help you connect it?" sub="" placeholder="Ask about your assistant" about="Your assistant" suggest={["Which assistants can connect?", "What can it do in our apps?", "Who uses one here?"]} />

    <div class="dlast">
      <span>Every assistant, step by step.</span>
      <a class="lk" href="/guide/assistant">In the guide ›</a>
    </div>
  </div>
{:else}
  <Waiting title="Looking at your assistants" />
{/if}

<style>
  .of,
  .top {
    margin-top: var(--s5);
  }
  .of:not(:has(*)) {
    display: none;
  }
  .path {
    display: grid;
    grid-template-columns: minmax(0, 0.95fr) minmax(0, 1fr);
    gap: var(--s5) var(--s6);
    align-items: start;
  }
  .path.one {
    grid-template-columns: minmax(0, 1fr);
  }
  .path > div {
    min-width: 0;
  }
  .addr {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px 12px;
    margin-top: var(--s3);
    font-size: var(--t-sm);
  }
  .addr .cap2 {
    font-size: var(--t-cap);
  }
  .cardslot {
    display: grid;
    min-width: 0;
  }
  .path {
    margin-top: var(--s4);
  }
  .tools {
    margin-top: var(--s4);
  }
  #connect,
  #tools,
  .cardslot {
    scroll-margin-top: var(--s5);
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
  @media (max-width: 1000px) {
    .path {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
