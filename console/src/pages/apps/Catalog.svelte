<script lang="ts">
  // The catalog (E-552): apps we picked and tested, exactly as the API
  // lists them. Each says first what it is for, then which product it is;
  // a click shows what the cell gives it, and Install sets it up. An
  // admin's own install is approved by the click (E-49, E-221).
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { purposeName } from "../../lib/apps";
  import { alreadyHere } from "../../lib/capabilities";
  import { ended, headline, type Change } from "../../lib/change";
  import { andList } from "../../lib/deploy";
  import { follow } from "../../lib/live";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { plural, quantity } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Hub from "../../ds/viz/Hub.svelte";
  import type { PageProps } from "../page";
  import AddOwn from "./AddOwn.svelte";

  type S = components["schemas"];
  type Entry = S["CatalogEntry"];

  let { cell, onnavigate }: PageProps = $props();
  let catalog = $state<Entry[] | null>(null);
  let apps = $state<S["App"][]>([]);
  let changes = $state<Change[]>([]);
  let failed = $state<unknown>(null);

  async function load() {
    try {
      const [c, a, ch] = await Promise.all([api.GET("/v0/catalog").then(must), api.GET("/v0/apps").then(must), api.GET("/v0/changes").then(must)]);
      catalog = c;
      apps = a;
      changes = ch.sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    const reload = coalesce(load);
    reload.run();
    const t = setInterval(reload.run, 15000);
    let soon: ReturnType<typeof setTimeout> | undefined;
    const stop = follow(
      (signal) => api.GET("/v0/events", { parseAs: "stream", signal }),
      () => {
        clearTimeout(soon);
        soon = setTimeout(reload.run, 300);
      },
      () => {},
    );
    return () => (clearInterval(t), clearTimeout(soon), reload.stop(), stop());
  });

  // An install on its way (asked) or refused (the failure), by catalog name.
  let asked = $state<Record<string, { text: string; error?: unknown }>>({});
  async function install(e: Entry) {
    asked[e.name] = { text: "Asking" };
    try {
      const ch = must(await api.POST("/v0/apps", { body: { catalog: e.name, reason: "installed from the catalog" } }));
      asked[e.name] = { text: "Being set up" };
      // An install has no app yet: its revision is "" (E-247).
      must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: ch.name } }, body: { revision: "" } }));
      await load();
      delete asked[e.name];
    } catch (err) {
      asked[e.name] = { text: "", error: err };
    }
  }

  // Installs not done yet, by app name, and the apps already here.
  const underway = $derived(
    new Map(changes.filter((c) => c.action === "install" && ["", "Pending", "WaitingForApproval", "Running"].includes(c.phase)).map((c) => [c.app, c.phase === "WaitingForApproval" ? "Waits for approval" : "Being set up"])),
  );
  const installed = $derived(new Map(apps.map((a) => [a.name, a])));
  const stateOf = (e: Entry): "own" | "here" | "coming" | "asked" | "free" =>
    e.perPerson ? "own" : installed.get(e.name) && installed.get(e.name)!.phase !== "Installing" ? "here" : underway.has(e.name) || installed.has(e.name) ? "coming" : asked[e.name] && !asked[e.name]!.error ? "asked" : "free";
  const coming = $derived((catalog ?? []).filter((e) => stateOf(e) === "coming" || stateOf(e) === "asked"));
  const free = $derived((catalog ?? []).filter((e) => stateOf(e) === "free"));
  const markOf = (e: Entry) => mark(logoKeys({ name: e.name, spec: e.manifest }));
  const purpose = (e: Entry) => purposeName(e.capabilities, e.usedFor);

  const head = $derived.by(() => {
    if (!catalog) return null;
    if (coming.length)
      return {
        title: coming.length === 1 ? `${purpose(coming[0]!) || coming[0]!.title} is on the way.` : `${coming.length} apps are on the way.`,
        sub: `I am setting ${coming.length === 1 ? coming[0]!.title : "them"} up. Once ${coming.length === 1 ? "it runs, it is" : "they run, they are"} under Your apps. You need to do nothing.`,
        acting: true,
      };
    if (!catalog.length) return { title: "The catalog is empty.", sub: "Bring your own app instead, from a link or its files.", acting: false };
    return {
      title: free.length ? `${plural(free.length, "app is", "apps are")} ready for you.` : "Everything in the catalog is here.",
      sub: "Each comes with its own address, the cell's sign-in, nightly backups of its data and updates that roll back when they fail.",
      acting: false,
    };
  });
  $effect(() => dots.set("/catalog", coming.length ? "warn" : undefined));

  // What the cell gives an app, in words a person who never ran a server reads.
  function gets(e: Entry): [IconName, string, string][] {
    if (e.perPerson) return [["user", "One for each person", "Each switches their own on, in their name"], ["mail", "Mail", "It writes from its own address"], ["backup", "Backups", "Its memory, every night"]];
    const out: [IconName, string, string][] = [];
    out.push(e.auth === "oidc" ? ["login", "Sign-in", "With each person's cell account"] : e.auth === "proxy" ? ["lock", "Sign-in", "The cell's sign-in stands in front"] : ["globe", "Open", "Anyone with the link opens it"]);
    if (e.database) out.push(["db", "Database", `A ${e.database === "postgres" ? "PostgreSQL" : e.database === "mariadb" ? "MariaDB" : "MySQL"} database of its own`]);
    if (e.storage) out.push(["files", "Room for files", quantity(e.storage)]);
    if (e.bucket) out.push(["cloud", "Room for uploads", "Grows with use"]);
    if (e.knowledge) out.push(["know", "Knowledge", "What people write in it is found in Knowledge"]);
    if (e.downloads.length) out.push(["phone", "Apps for devices", andList([...new Set(e.downloads.map((d) => ({ desktop: "computers", ios: "iPhone", android: "Android" })[d.platform]))])]);
    if (e.database || e.storage || e.bucket || e.source === "helm") out.push(["backup", "Backups", "Every night"]);
    out.push(["globe", "Address", `${e.subdomain}.${cell}`]);
    return out;
  }

  let peek = $state<Entry | null>(null);
  let adding = $state(false);
  const newest = $derived(changes.find((c) => c.action === "install"));
  const titleOf = (app: string) => apps.find((a) => a.name === app)?.title || catalog?.find((e) => e.name === app)?.title || app;
</script>

{#snippet action(e: Entry)}
  {@const st = stateOf(e)}
  {#if st === "own"}<a class="b" href="/assistant">Switch on</a>
  {:else if st === "here"}<a class="b" href="/apps/{encodeURIComponent(e.name)}">Open</a>
  {:else if st === "coming" || st === "asked"}<span class="cflag warn"><i></i><span>{asked[e.name]?.text || underway.get(e.name) || "Being set up"}</span></span>
  {:else}<button class="b p" onclick={() => install(e)}>{asked[e.name]?.error ? "Try again" : "Install"}</button>{/if}
{/snippet}

{#if failed && !catalog}
  <Head title="Catalog" />
  <div class="dwrap dtop"><Failure error={failed} doing="reading the catalog" onretry={load} /></div>
{:else if !catalog || !head}
  <Head title="Looking at the catalog …" />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} about="Catalog" />

  <div class="dh">
    <span class="ct"><Icon name="apps" /><span>Picked and tested</span></span>
    <span class="dh-n">{plural(catalog.length, "app")}</span>
  </div>
  <div class="pgrid">
    {#each catalog as e, i (e.name)}
      {@const p = purpose(e)}
      {@const st = stateOf(e)}
      <div class="cw pa" class:warn={st === "coming" || st === "asked"} style:--i={i}>
        <div class="pa-t">
          <AppIcon title={e.title} mark={markOf(e)} state={st === "coming" || st === "asked" ? "new" : ""} size={44} />
          <span class="pa-n"><button class="ov" onclick={() => (peek = e)}><b>{p || e.title}</b></button><small>{p ? e.title : e.category}</small></span>
        </div>
        <div class="pa-w">{e.description}</div>
        {#if asked[e.name]?.error}<div class="act"><Failure error={asked[e.name]!.error} doing="installing {e.title}" onretry={() => install(e)} /></div>{/if}
        <div class="pa-b">
          <span class="pz">{st === "here" ? "Already here" : e.perPerson ? "One for each person" : e.category}</span>
          <span class="act">{@render action(e)}</span>
        </div>
      </div>
    {/each}
    <Ghost title="Your own app" sub="Not in here? From a link, an image or its files" onclick={() => (adding = true)} />
  </div>

  <div class="dgrid">
    <AskBand title="Not in there?" sub="Tell me what you need. I find the right app and set it up." placeholder="What do you need?" about="Catalog" suggest={["We need a tool for invoices", "What is there for time tracking?", "We want to run an app of our own"]} />
    <Section icon="sec" title="What every app gets" statement="It belongs from the first minute" caption="You set nothing up. A new app joins the same services as your other apps.">
      <Hub
        center="New app"
        nodes={[
          { icon: "login", title: "Sign-in", note: "one account for everything" },
          { icon: "backup", title: "Backups", note: "every night, when it keeps data" },
          { icon: "up", title: "Updates", note: "backed up first, rolled back if they fail" },
          { icon: "globe", title: "Address", note: `its own, under ${cell}, with a certificate` },
        ]}
      />
    </Section>
    <Section icon="tools" title="Something of your own" statement="Your own apps run here too" caption="What runs as a container I can take in: from a repository, an image, its files or a Compose file.">
      <Row icon="tools" title="Your own app" note="From a link, an image or its files">{#snippet trail()}<button class="b p" onclick={() => (adding = true)}>Start</button>{/snippet}</Row>
      <Row icon="x" title="Remove it again" note="Any time; you choose whether its data stays" />
    </Section>
    {#if newest}<Last text="Last here: {headline(newest, titleOf(newest.app))}, {ended(newest).label.toLowerCase()}, {ago(newest.createdAt)}" label="your apps" />{/if}
  </div>
{/if}

{#if peek}
  {@const e = peek}
  {@const same = installed.has(e.name) ? [] : alreadyHere(apps, e.capabilities.map((j) => j.capability))}
  <Sheet title={purpose(e) || e.title} icon="apps" onclose={() => (peek = null)}>
    <div class="ph">
      <AppIcon title={e.title} mark={markOf(e)} size={44} />
      <span class="pn"><b>{e.title} {e.version}</b><small>{e.description}</small></span>
    </div>
    {#each gets(e) as [icon, t, n] (t)}<Row {icon} title={t} note={n} />{/each}
    {#if same.length}
      <p class="same">{andList(same.slice(0, 3).map((x) => x.app.title || x.app.name))} {same.length === 1 ? "is" : "are"} already here for {andList([...new Set(same.flatMap((x) => x.jobs.map((j) => j.title.toLowerCase())))])}.</p>
    {/if}
    {#if asked[e.name]?.error}<Failure error={asked[e.name]!.error} doing="installing {e.title}" onretry={() => install(e)} />{/if}
    <div class="pact">{@render action(e)}</div>
  </Sheet>
{/if}
{#if adding}<AddOwn {onnavigate} onclose={() => (adding = false)} />{/if}

<style>
  .pgrid {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--s3);
    padding: 0 var(--pad);
    margin-top: var(--s3);
  }
  .cw {
    background: var(--surface);
    border-radius: var(--r-lg);
    padding: var(--s4);
    display: flex;
    flex-direction: column;
    gap: var(--s4);
    position: relative;
    animation: rise 0.3s calc(var(--i, 0) * 24ms) var(--ease) both;
    transition: background var(--d2) var(--ease);
  }
  .cw:hover,
  .cw:focus-within {
    background: color-mix(in oklch, var(--ink) 4%, var(--surface));
  }
  .cw.warn {
    border: 1.5px solid transparent;
    padding: calc(var(--s4) - 1.5px);
    background: linear-gradient(var(--surface), var(--surface)) padding-box, var(--grad) border-box;
  }
  .pa-t {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .pa-n {
    min-width: 0;
    flex: 1;
    display: grid;
    gap: 1px;
  }
  .pa-n b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .pa-n small {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  /* The name opens the peek; it covers the whole card. */
  .ov {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    color: inherit;
    text-align: left;
    cursor: pointer;
    outline: 0;
    min-width: 0;
  }
  .ov::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: var(--r-lg);
  }
  .ov:focus-visible::after {
    box-shadow: 0 0 0 2px var(--ink);
  }
  .pa-w {
    font-size: var(--t-sm);
    line-height: 1.35;
    color: var(--t2);
    margin-top: calc(var(--s2) * -1);
  }
  .pa-b {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin-top: auto;
    min-height: 30px;
  }
  .pz {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
    min-width: 0;
  }
  .act {
    position: relative;
    z-index: 1;
    flex: none;
  }
  .act .b {
    height: 30px;
    padding: 0 14px;
    font-size: var(--t-sm);
    text-decoration: none;
  }

  .ph {
    display: flex;
    gap: 12px;
    align-items: center;
    margin-bottom: var(--s3);
  }
  .pn {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .pn small {
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .same {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .pact {
    margin-top: var(--s4);
  }

  @container sheet (max-width: 1001px) {
    .pgrid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @container sheet (max-width: 611px) {
    .pgrid {
      grid-template-columns: minmax(0, 1fr);
    }
    .pa-w {
      display: none;
    }
  }
  @media (max-width: 720px) {
    .pgrid {
      padding: 0 var(--s4);
    }
  }
</style>
