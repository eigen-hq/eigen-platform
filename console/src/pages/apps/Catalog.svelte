<script lang="ts">
  // The catalog (E-552, E-577): say what you need and the fitting apps
  // stand there; below, the shelf of apps we picked and tested, what brings
  // something new first. Each opens what comes with it; Install sets it up
  // and the sheet shows the way to the happy end. An admin's own install is
  // approved by the click (E-49, E-221). Your own app is the second way.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { purposeName } from "../../lib/apps";
  import { brings, shelf } from "../../lib/catalog";
  import { ended, headline, type Change } from "../../lib/change";
  import { waitsForRoom } from "../../lib/fits";
  import { logoKeys, mark } from "../../lib/logos";
  import { upToDate } from "../../lib/visit.svelte";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import { soon } from "../../shell/code.svelte";
  import { dots } from "../../shell/dots.svelte";
  import { moment } from "../../shell/moment.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Section from "../../ds/page/Section.svelte";
  import type { PageProps } from "../page";
  import AddOwn, { FORM } from "./AddOwn.svelte";
  import Bring from "./catalog/Bring.svelte";
  import EntrySheet from "./catalog/Entry.svelte";
  import Find from "./catalog/Find.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  type S = components["schemas"];
  type Entry = S["CatalogEntry"];

  let { admin, cell, onnavigate }: PageProps = $props();
  let catalog = $state<Entry[] | null>(null);
  let apps = $state<S["App"][]>([]);
  let changes = $state<Change[]>([]);
  let requests = $state<S["Request"][]>([]);
  let failed = $state<unknown>(null);

  async function load(from = api) {
    try {
      const [c, a, ch, rq] = await Promise.all([from.GET("/v0/catalog").then(must), from.GET("/v0/apps").then(must), from.GET("/v0/changes").then(must), from.GET("/v0/requests").then(must)]);
      requests = rq;
      catalog = c;
      apps = a;
      changes = ch.sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  soon(() => catalog, FORM);
  upToDate(load, { every: 15000, on: true });

  // An install on its way (asked) or refused (the failure), by catalog name.
  let asked = $state<Record<string, { text: string; error?: unknown }>>({});
  // What was installed from here: its end is said where it began.
  let mine = $state<string[]>([]);
  async function install(e: Entry, whenRoom = false) {
    mine = [...mine, e.name];
    peek = e.name;
    asked[e.name] = { text: "Asking" };
    try {
      must(await api.POST("/v0/apps", { body: { catalog: e.name, reason: "installed from the catalog", whenRoom } }));
      asked[e.name] = { text: "Being set up" };
      await load();
      delete asked[e.name];
    } catch (err) {
      asked[e.name] = { text: "", error: err };
    }
  }

  // Takes back an install that waits for room.
  async function drop(e: Entry) {
    const c = changes.find((x) => x.app === e.name && waitsForRoom(x));
    mine = mine.filter((n) => n !== e.name);
    try {
      if (c) must(await api.POST("/v0/changes/{name}/reject", { params: { path: { name: c.name } }, body: {} }));
      await load();
    } catch (err) {
      asked[e.name] = { text: "", error: err };
    }
  }

  // Installs not done yet, by app name, and the apps already here.
  const WAITS = "Waits for room";
  const YES = "Waits for approval";
  const underway = $derived(
    new Map(changes.filter((c) => c.action === "install" && ["", "Pending", "WaitingForApproval", "Running"].includes(c.phase)).map((c) => [c.app, waitsForRoom(c) ? WAITS : c.phase === "WaitingForApproval" ? YES : "Being set up"])),
  );
  const installed = $derived(new Map(apps.map((a) => [a.name, a])));
  const stateOf = (e: Entry): "own" | "here" | "coming" | "waits" | "asked" | "free" =>
    e.perPerson ? "own" : underway.get(e.name) === WAITS && !installed.has(e.name) ? "waits" : installed.get(e.name) && installed.get(e.name)!.phase !== "Installing" ? "here" : underway.has(e.name) || installed.has(e.name) ? "coming" : asked[e.name] && !asked[e.name]!.error ? "asked" : "free";
  // One that waits for a yes is not on its way (E-1289).
  const unsaid = $derived((catalog ?? []).filter((e) => stateOf(e) === "coming" && underway.get(e.name) === YES));
  const coming = $derived((catalog ?? []).filter((e) => !unsaid.includes(e) && (stateOf(e) === "coming" || stateOf(e) === "asked")));
  const held = $derived((catalog ?? []).filter((e) => stateOf(e) === "waits"));
  const free = $derived((catalog ?? []).filter((e) => stateOf(e) === "free"));
  const markOf = (e: Entry) => mark(logoKeys({ name: e.name, title: e.title, spec: e.manifest }));
  const purpose = (e: Entry) => purposeName(e.capabilities, e.usedFor);

  const head = $derived.by(() => {
    if (!catalog) return null;
    if (coming.length) return { title: coming.length === 1 ? `${coming[0]!.title} is on the way.` : `${coming.length} apps are on the way.`, sub: "I am setting up. You can go on.", acting: true };
    if (unsaid.length) return { title: `${unsaid.length === 1 ? `${unsaid[0]!.title} waits` : `${unsaid.length} apps wait`} for approval.`, sub: `${unsaid.length === 1 ? "It starts" : "They start"} right after it.`, acting: false };
    if (held.length) return { title: `${held.length === 1 ? `${held[0]!.title} waits` : `${held.length} apps wait`} for room.`, sub: `${held.length === 1 ? "It starts by itself" : "They start by themselves"} once there is some.`, acting: false };
    if (!catalog.length) return { title: "The catalog is empty.", sub: "Bring your own app instead.", acting: false };
    return { title: free.length ? `${plural(free.length, "app is", "apps are")} ready for you.` : "You have every app in the catalog.", sub: "", acting: false };
  });
  $effect(() => dots.set("/catalog", coming.length ? "warn" : undefined));
  // Says it in the corner when one came up that was asked for here.
  let told: string[] = [];
  $effect(() => {
    for (const n of mine) {
      const a = installed.get(n);
      if (a?.phase !== "Ready" || told.includes(n)) continue;
      told.push(n);
      moment.show("happy", `${a.title || n} is ready.`, `/apps/${encodeURIComponent(n)}`);
    }
  });

  const isHere = (e: Entry) => stateOf(e) === "here";
  const lies = $derived(shelf(catalog ?? [], apps, isHere));
  const ideas = $derived([...new Set(free.flatMap((e) => brings(e, apps).map((j) => j.title)))]);
  // What somebody asked for and the catalog has.
  const offers = $derived.by((): (Offer | false | undefined)[] => {
    const r = requests.find((x) => x.waits && x.plan?.way === "catalog");
    return [r && { key: `asked/${r.id}/${r.people.length}`, say: `I would add ${r.plan!.title}.`, why: `${r.people.length > 1 ? `${r.people.length} people ask` : "Someone asks"} for it.`, yes: `Add ${r.plan!.title}`, href: `/changes/requests/${encodeURIComponent(r.id)}` }];
  });

  // What does that job leads here with the app it recommends.
  let peek = $state(decodeURIComponent(location.hash.slice(1)));
  const open = $derived(catalog?.find((e) => e.name === peek));
  let adding = $state<"" | "link" | "archive" | "file">("");
  const installs = $derived(changes.filter((c) => c.action === "install"));
  const titleOf = (app: string) => apps.find((a) => a.name === app)?.title || catalog?.find((e) => e.name === app)?.title || app;
</script>

{#if failed && !catalog}
  <Unread what="the catalog" error={failed} onretry={() => load()} />
{:else if !catalog || !head}
  <Waiting title="Looking at the catalog" />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} about="Catalog" />

  <div class="dgrid top">
    <Find {ideas} onpick={(n) => (peek = n)} />
    <Offers {offers} about="Catalog" />

    <section class="dsec wide"><Fence>
      <div class="ch"><span class="ct"><Icon name="apps" /><h2>Picked and tested</h2></span></div>
      <ul class="shelf">
        {#each lies as e, i (e.name)}
          {@const st = stateOf(e)}
          {@const moving = (st === "coming" && underway.get(e.name) !== YES) || st === "asked"}
          <li class:here={st === "here"} style:--i={i}>
            <button type="button" class="t" onclick={() => (peek = e.name)} aria-label="{purpose(e) && purpose(e) !== e.title ? `${purpose(e)}: ` : ""}{e.title}. See what comes with it">
              <span class="ic" class:moving><AppIcon title={e.title} mark={markOf(e)} state={moving ? "new" : st === "here" ? "" : undefined} size={phone.current ? 56 : 84} />{#if st === "here"}<i><Icon name="check" size={13} /></i>{/if}</span>
              <b>{e.usedFor || e.capabilities[0]?.title || e.title}</b>{" "}<small>{(e.usedFor || e.capabilities[0]?.title || e.title) === e.title ? "" : e.title}</small>
            </button>
            {#if st === "free"}<button type="button" class="b" onclick={() => install(e)} aria-label={asked[e.name]?.error ? `Try again: ${e.title}` : `Install ${e.title}`}>{asked[e.name]?.error ? "Try again" : "Install"}</button>
            {:else if st === "own"}<a class="b" href="/assistant" aria-label="Turn on {e.title}">Turn on</a>
            {:else if st === "here"}<a class="b" href="/apps/{encodeURIComponent(e.name)}" aria-label="Open {e.title}">Open</a>
            {:else}<span class="mv">{underway.get(e.name) ?? asked[e.name]?.text ?? "Being set up"}</span>{/if}
          </li>
        {/each}
      </ul>
    </Fence></section>

    <Section icon="tools" title="New app" statement="Or bring your own" wide><Bring onpick={(w) => (adding = w)} /></Section>
    {#if installs[0]}<Last text="Last here: {headline(installs[0], titleOf(installs[0].app))}, {ended(installs[0]).label.toLowerCase()}, {ago(installs[0].createdAt)}" label="your apps" changes={installs} title={titleOf} {admin} onundone={() => load()} />{/if}
  </div>
{/if}

{#if open}
  {#key open.name}<EntrySheet e={open} {apps} {cell} state={stateOf(open)} asked={mine.includes(open.name)} error={asked[open.name]?.error} oninstall={(whenRoom) => install(open, whenRoom)} ondrop={() => drop(open)} onclose={() => (peek = "")} />{/key}
{/if}
{#if adding}<AddOwn what={adding} {onnavigate} onclose={() => (adding = "")} />{/if}

<style>
  .top {
    margin-top: var(--s8);
  }
  .shelf {
    list-style: none;
    margin: 0;
    padding: var(--s5) 0 var(--s2);
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: var(--s8) var(--s3);
  }
  li {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 12px;
  }
  .t {
    display: grid;
    justify-items: center;
    gap: 2px;
    max-width: 100%;
    background: none;
    text-align: center;
  }
  .t b {
    margin-top: 14px;
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.25;
    text-wrap: balance;
  }
  .t small,
  .mv {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .t small {
    min-height: 1.4em;
  }
  .mv {
    line-height: 30px;
    color: var(--ink);
    font-weight: 500;
  }
  .ic {
    position: relative;
    display: inline-grid;
    transition: transform var(--d2) var(--ease);
  }
  .t:hover .ic,
  .t:focus-visible .ic {
    transform: translateY(-5px) scale(1.04);
  }
  .ic i {
    position: absolute;
    right: -7px;
    bottom: -7px;
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--surface);
    box-shadow: 0 0 0 3px var(--surface);
  }
  .moving::before {
    content: "";
    position: absolute;
    inset: -8px;
    border-radius: 27px;
    padding: 2.5px;
    background: conic-gradient(from var(--ang) in oklch, transparent 0 35%, var(--g1), var(--g2), var(--g3), var(--g4));
    -webkit-mask: linear-gradient(#000 0 0) content-box exclude, linear-gradient(#000 0 0);
    mask: linear-gradient(#000 0 0) content-box exclude, linear-gradient(#000 0 0);
  }
  li .b {
    text-decoration: none;
  }
  @media (prefers-reduced-motion: no-preference) {
    li {
      animation: pop 0.45s calc(var(--i) * 45ms) var(--ease) backwards;
    }
    .moving::before {
      animation: ang 2.6s linear infinite;
      animation-play-state: var(--gplay, running);
    }
  }
  @media (max-width: 720px) {
    .top {
      margin-top: var(--s4);
    }
    /* As in the store of a phone: a line each, and the button at its end. */
    .shelf {
      grid-template-columns: minmax(0, 1fr);
      gap: 0;
      padding: var(--s2) 0 0;
    }
    li {
      grid-template-columns: minmax(0, 1fr) auto;
      align-items: center;
      align-content: center;
      min-height: 76px;
    }
    .t {
      grid-template-columns: 56px minmax(0, 1fr);
      grid-template-rows: auto auto;
      column-gap: 14px;
      width: 100%;
      justify-items: start;
      text-align: left;
    }
    .ic {
      grid-row: 1 / span 2;
    }
    .t b {
      align-self: end;
      margin: 0;
      font-weight: 500;
    }
    .t b:has(+ small:empty) {
      grid-row: 1 / span 2;
      align-self: center;
    }
    .t small {
      min-height: 0;
      font-size: var(--t-sm);
    }
    li .b {
      height: 36px;
      background: var(--bg-page);
      color: var(--link);
      font-weight: 600;
    }
  }
</style>
