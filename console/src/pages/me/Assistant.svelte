<script lang="ts">
  // Your assistant (E-140 to E-142, E-412, E-423, E-502, E-506): the picture
  // of the person's assistants, the cell and their apps; the one they
  // already use, connected in three steps with this cell's values; the one
  // of their own in the cell; what an assistant may do and did, each one
  // signed in with their account (each signs out on its own, E-430), and
  // for admins everyone's. For everyone, a person without a role too.
  import { api, must, signedIn } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { clientById, clientNamed, clients, names, unsupported } from "../../lib/clients";
  import { money } from "../../lib/deploy";
  import { mark } from "../../lib/logos";
  import { Word } from "../../lib/soul";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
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
  import Picks from "./Picks.svelte";
  import Step from "./Step.svelte";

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
  const on = $derived(new Set((assistants ?? []).map((a) => clientNamed(a.name)?.id)));

  // Their apps, for the other side of the picture; a key of their own shows on its app.
  let apps = $state<Reach[] | null>(null);
  let appsLost = $state<unknown>(null);
  async function loadApps() {
    try {
      const [list, keys] = await Promise.all([api.GET("/v0/me/apps").then(must), api.GET("/v0/me/app-keys").then(must)]);
      const own = new Set((keys.data ?? []).map((k) => k.app));
      apps = list.map((a) => ({ name: a.name, title: a.title, url: a.url, mark: mark([a.name, a.title]), own: own.has(a.name) }));
      appsLost = null;
    } catch (e) {
      appsLost = e;
    }
  }
  $effect(() => {
    loadApps();
  });

  let own = $state<components["schemas"]["MyAssistant"] | null>(null);
  const ownOn = $derived(!!own && own.state !== "off");
  const title = (a: Signed) => clientNamed(a.name)?.name ?? a.name;
  // An assistant renews its access every five minutes while it is connected.
  const live = (a: Signed) => !!a.lastUsed && Date.now() - Date.parse(a.lastUsed) < 6 * 60_000;
  const friends = $derived<Friend[]>(
    (assistants ?? []).map((a) => {
      const known = clientNamed(a.name);
      return { id: a.id, title: title(a), note: live(a) ? "Active just now" : a.lastUsed ? `Last active ${ago(a.lastUsed)}` : `Agreed ${ago(a.since)}`, mark: known && mark([known.logo]), live: live(a) };
    }),
  );
  const ghosts = clients.filter((c) => c.kind === "chat").slice(0, 4).map((c) => ({ title: c.name, mark: mark([c.logo]) }));
  const head = $derived(
    n ? `${names([...new Set((assistants ?? []).map(title))])} ${n === 1 ? "works" : "work"} in your name.` : ownOn ? "Your assistant works in your name." : "Let your assistant work in your name.",
  );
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

  // What I would do here: a sign-in nobody uses, and one's own that ran out of money.
  const QUIET = 60;
  const offers = $derived.by<(Offer | false)[]>(() => {
    const old = (assistants ?? []).find((a) => Date.now() - Date.parse(a.lastUsed ?? a.since) > QUIET * 864e5);
    return [
      !!own?.reached && own.limit < own.maxLimit && {
        key: `own-limit-${own.limit}`,
        say: "Your assistant used up its money for this month.",
        why: `It answers no mail until the month ends. I can raise its limit from ${money(own.limit, own.currency)} to ${money(own.maxLimit, own.currency)}, as much as an admin allows.`,
        yes: "Raise it",
        run: async () => {
          const was = own!.limit;
          own = must(await api.PATCH("/v0/me/assistant", { body: { limit: own!.maxLimit } }));
          return { said: `It works again, with up to ${money(own!.limit, own!.currency)} a month.`, undo: async () => (own = must(await api.PATCH("/v0/me/assistant", { body: { limit: was } }))) };
        },
      },
      !!old && {
        key: `unused-${old.id}`,
        say: `${title(old)} still holds a sign-in you no longer use.`,
        ask: "an assistant's sign-in I no longer use",
        why: `It was last active ${ago(old.lastUsed ?? old.since)}. A sign-in nobody uses is one more way in; it asks you to agree again when you want it back.`,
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

<Head title={head} sub="With your rights, never more. The one you already use connects in a minute; one of your own can live in the cell and answer your mail." />
<div class="dwrap of"><Offers {offers} about="Your assistant" /></div>

<div class="dwrap top">
  <section class="dsec">
    <Bridge
      {friends}
      {ghosts}
      {apps}
      own={ownOn ? { title: "Your own", mark: mark(["hermes"]), state: own!.state === "running" ? "" : own!.state === "paused" || own!.state === "stopped" ? "sleep" : own!.state === "failed" || own!.state === "signedOut" ? "need" : "work" } : undefined}
      face={(me?.username ?? "?").split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2)}
      onfriend={() => go("signed-in")}
      onconnect={() => go("connect")}
      onown={() => go("own")}
    />
    {#if appsLost && !apps}<Failure error={appsLost} doing="reading your apps" onretry={loadApps} />{/if}
  </section>
</div>

<div class="dh" id="connect"><span class="ct"><Icon name="chat" /><span>{n ? "Connect another one" : "Connect the one you already use"}</span></span></div>
<div class="dwrap">
  <section class="dsec path">
    <div>
      <ol class="steps"><Step n={1} title="Pick yours." done={!!pick && !cannot}><p>In a chat app, your code editor or a terminal. No password or key to copy: it signs in with your cell account.</p><Picks {pick} {on} onpick={choose} /></Step></ol>
    </div>
    <div>
      <Connect client={current} {cannot} {url} signed={assistants} />
      {#if cannot}<div class="addr"><span class="cap2">The cell's address for assistants</span><Copy value={url} /></div>{/if}
    </div>
  </section>
</div>

<div class="dh"><span class="ct"><Icon name="mail" /><span>One of your own, in the cell</span></span></div>
<div class="dwrap"><OwnAssistant {admin} bind:mine={own} /></div>

<div class="dh"><span class="ct"><Icon name="sec" /><span>What it may do, and what it did</span></span></div>
<div class="dgrid">
  <May {admin} />

  <div class="cardslot" id="signed-in">
    <Section icon="login" title="Signed in with your account" statement={assistants === null ? (lost ? "Your sign-ins did not load" : "Reading …") : n ? `${Word(n)} ${n === 1 ? "assistant" : "assistants"} signed in` : "None signed in yet"} caption="Signing one out takes its access back; what it holds works a few minutes more.">
      {#if lost && assistants === null}<Failure error={lost} doing="reading your sign-ins" onretry={load} />{/if}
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
  </div>

  {#if reads}<Did username={me?.username ?? ""} {apps} />{/if}
  <AppKeys wide={reads} />
  {#if admin}<Everyone />{/if}

  <AskBand title="Shall I help you connect it?" sub="Ask how it goes with yours, or what it may do." placeholder="What would you like to know?" about="Your assistant" suggest={["Which assistants can connect?", "What can my assistant do in our apps?", "Who in the company uses an assistant?"]} />

  <div class="dlast">
    <span>Every assistant's steps, and what to do when one does not connect, are in the guide.</span>
    <a class="lk" href="/guide/assistant">In the guide ›</a>
  </div>
</div>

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
  #connect,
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
