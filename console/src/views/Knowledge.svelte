<script lang="ts">
  // What people and apps of the cell know (E-147): how-tos, policies,
  // documents, tickets, customers. The page answers "what do we know, and
  // what belongs to this?" with a cloud one moves through (E-468), and with
  // a list that says the same in words: the same search, the same entries
  // and links. A person reads what is shared with everyone or their groups,
  // and what they own; only who reads two entries sees their link (E-466).
  import { untrack } from "svelte";
  import { api, must, type Caller } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { newest, STALE } from "../lib/newest";
  import { plural } from "../lib/text";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import GuideHelp from "./GuideHelp.svelte";
  import KnowledgeEntry from "./KnowledgeEntry.svelte";
  import KnowledgeForm from "./KnowledgeForm.svelte";
  import KnowledgeSearch from "./KnowledgeSearch.svelte";
  import type Cloud from "./KnowledgeCloud.svelte";

  type Entry = components["schemas"]["ContextEntry"];
  type Graph = components["schemas"]["ContextGraph"];
  type App = components["schemas"]["App"];

  // seesApps: whether the caller may list the apps (a console role). open is
  // the entry the address names.
  let { me, seesApps, open, onnavigate }: { me: Caller; seesApps: boolean; open?: string; onnavigate: (href: string) => void } = $props();
  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));

  // The cloud needs room and WebGL 2; the list does without either. Which
  // one a person likes is kept in this browser.
  const KEY = "cell.knowledge";
  let width = $state(innerWidth);
  const small = $derived(width <= 760);
  // Where both columns leave the cloud no room, an open entry takes the left one's.
  const alone = $derived(!!open && width < 1180);
  let flat = $state(false);
  let wish = $state<"cloud" | "list">(localStorage.getItem(KEY) === "list" ? "list" : "cloud");
  const cloudy = $derived(wish === "cloud" && !small && !flat);
  function choose(v: "cloud" | "list") {
    wish = v;
    localStorage.setItem(KEY, v);
  }
  let Cloud3D = $state<typeof Cloud | null>(null);
  let cloud = $state<Cloud>();
  $effect(() => {
    if (cloudy && !Cloud3D) import("./KnowledgeCloud.svelte").then((m) => (Cloud3D = m.default)).catch(() => (flat = true));
  });

  // The apps only name entries and the About choices: the page works without them.
  let apps = $state<App[]>([]);
  let appsFailed = $state("");
  $effect(() => {
    if (seesApps) api.GET("/v0/apps").then((a) => (apps = must(a))).catch((e: unknown) => (appsFailed = msg(e)));
  });
  const byApp = $derived(new Map(apps.map((a) => [a.name, a])));
  const title = (app: string) => byApp.get(app)?.title ?? app;

  let graph = $state.raw<Graph | null>(null);
  let failed = $state("");
  // Counts up when a link changed, so an open entry is read again.
  let version = $state(0);
  async function load() {
    try {
      graph = must(await api.GET("/v0/context/graph"));
      failed = "";
      version++;
    } catch (e) {
      failed = msg(e);
    }
  }
  $effect(() => {
    untrack(load);
  });

  // A search runs a moment after the last key: the API finds words in the
  // texts, the titles here add what it cut off.
  let q = $state("");
  let found = $state<{ q: string; hits: Entry[] } | null>(null);
  const searching = newest();
  $effect(() => {
    const text = q.trim();
    void version;
    const t = setTimeout(async () => {
      if (!text) return void (found = null);
      try {
        const answer = await searching(api.GET("/v0/context", { params: { query: { q: text, limit: 20 } } }));
        if (answer === STALE || q.trim() !== text) return;
        found = { q: text, hits: must(answer).filter((e) => e.kind !== "reference") };
        failed = "";
      } catch (e) {
        failed = msg(e);
      }
    }, 200);
    return () => clearTimeout(t);
  });
  type Row = Pick<Entry, "id" | "title" | "app" | "kind" | "updatedAt"> & { snippet?: string; similar?: boolean };
  const points = $derived(new Map((graph?.entries ?? []).map((e) => [e.id, e])));
  const hits = $derived.by((): Row[] | null => {
    if (!found || !q.trim()) return null;
    const words = found.q.toLowerCase().split(/\s+/);
    const byTitle = (graph?.entries ?? []).filter((e) => words.every((w) => e.title.toLowerCase().includes(w)) && !found!.hits.some((h) => h.id === e.id));
    return [...found.hits.filter((e) => !e.similar), ...byTitle.slice(0, 60), ...found.hits.filter((e) => e.similar)];
  });
  // What has the words comes first, what means something similar after it
  // (E-482): said once, where the second part starts.
  const close = $derived(hits?.filter((e) => e.similar).length ?? 0);
  const told = $derived.by(() => {
    if (!hits) return "";
    if (!hits.length) return "Nothing shared with you matches.";
    if (close === hits.length) return "Nothing has these words. This comes closest:";
    return plural(hits.length - close, "match", "matches") + (close ? `, ${close} similar` : "");
  });
  const turns = (list: Row[], i: number) => !!hits && !!list[i]?.similar && i > 0 && !list[i - 1]?.similar;

  // For an admin, how the search finds things (E-483): one quiet line that
  // opens the choice. It follows the reading while there is any.
  let search = $state<components["schemas"]["KnowledgeSearch"] | null>(null);
  // Home's row for that choice opens it (/knowledge#/search).
  let choosing = $state(location.hash === "#/search");
  const how = $derived(
    !search ? "" : search.problem ? "The search has a problem" : search.state === "on" ? "Finds by meaning, too" : search.state === "reading" ? `Learning to find by meaning, ${search.read}%` : search.state === "starting" ? "Getting ready to find by meaning" : search.decide ? "Finds words only. Find by meaning, too?" : "Finds words only",
  );
  $effect(() => {
    if (me.role !== "admin") return;
    const look = () => api.GET("/v0/knowledge-search").then((a) => (search = must(a))).catch(() => {}); // what it last said stays
    if (!search) untrack(look);
    const t = setInterval(look, search?.state === "on" || search?.state === "off" ? 60_000 : 3_000);
    return () => clearInterval(t);
  });
  // What the person looks at: what the search found, or one group, which
  // an app's page names in the address (/knowledge#bookstack).
  let shown = $state<string | null>(location.hash === "#/search" ? null : decodeURIComponent(location.hash.slice(1)) || null);
  const members = $derived(!hits && shown ? (graph?.entries ?? []).filter((e) => groupOf(e) === shown) : null);
  // Where the keys go on when what had them is gone: the way back of a group,
  // the group one came from, the entry opened from the list and the list again.
  let last = $state("");
  const land = (node: HTMLElement, here: boolean) => {
    if (here && document.activeElement === document.body) node.focus({ preventScroll: true });
  };
  function show(g: string | null) {
    last = g ?? last;
    shown = g;
  }
  function escape(e: KeyboardEvent) {
    // A question being written is not thrown away.
    if (e.key !== "Escape" || (e.target instanceof HTMLTextAreaElement && e.target.value)) return;
    if (connecting) stopConnecting();
    else leave();
  }
  let opener: Element | null = null;
  $effect(() => {
    const there = !!open;
    untrack(() => {
      if (there) opener ??= document.activeElement;
      else {
        if (opener instanceof HTMLElement && opener.isConnected) opener.focus({ preventScroll: true });
        opener = null;
      }
    });
  });
  function whole() {
    if (open) leave();
    [q, shown] = ["", null];
    cloud?.showAll();
  }
  const rows = $derived<Row[] | null>(hits ?? members);
  const matches = $derived(rows ? new Set(rows.map((h) => h.id)) : null);

  // Groups: the app an entry is in or about, the guide, what people shared.
  const groupOf = (e: { app?: string; kind?: string }) => e.app || (e.kind === "guide" ? "/guide" : "/people");
  const nameOf = (g: string) => (g === "/guide" ? "Platform guide" : g === "/people" ? "Shared by people" : title(g));
  const groups = $derived.by(() => {
    const n = new Map<string, number>();
    for (const e of graph?.entries ?? []) n.set(groupOf(e), (n.get(groupOf(e)) ?? 0) + 1);
    return [...n].map(([key, count]) => ({ key, count })).sort((a, b) => b.count - a.count);
  });
  const own = $derived(groups.filter((g) => g.key !== "/guide").reduce((s, g) => s + g.count, 0));
  const linked = $derived.by(() => {
    const n = new Map<string, number>();
    for (const l of graph?.links ?? []) for (const id of [l.from, l.to]) n.set(id, (n.get(id) ?? 0) + 1);
    return n;
  });

  // The path through the entries: each one opened has an address, so going
  // back retraces it, with the browser's button too.
  let trail = $state<string[]>([]);
  $effect(() => {
    const id = open;
    untrack(() => {
      if (!id) trail = [];
      else if (trail.at(-2) === id) trail = trail.slice(0, -1);
      else if (trail.at(-1) !== id) trail = [...trail, id];
    });
  });
  const titleAt = (id: string) => points.get(id)?.title.replace(/^Guide: /, "") ?? "the entry before";
  const before = $derived(trail.length > 1 ? trail.at(-2) : undefined);
  const back = $derived(before ? { title: titleAt(before), go: () => history.back() } : undefined);
  const go = (id: string) => onnavigate(`/knowledge/${id}`);
  const leave = () => onnavigate("/knowledge");
  // A press on the cloud opens an entry, or connects it with the one that
  // asks for it.
  let connecting = $state<{ id: string; title: string } | null>(null);
  let wanted = $state("");
  let connectFailed = $state("");
  async function pick(id: string) {
    if (!connecting) return go(id);
    if (id === connecting.id) return;
    try {
      must(await api.PUT("/v0/context/{id}/links/{to}", { params: { path: { id: connecting.id, to: id } } }));
      stopConnecting();
      await load();
    } catch (e) {
      connectFailed = msg(e);
    }
  }
  function startConnecting(e: Entry) {
    connecting = { id: e.id, title: e.title.replace(/^Guide: /, "") };
    [wanted, connectFailed] = ["", ""];
  }
  const stopConnecting = () => (connecting = null);
  $effect(() => {
    if (open !== connecting?.id) untrack(stopConnecting);
  });
  const offers = $derived.by(() => {
    const words = wanted.toLowerCase().trim().split(/\s+/).filter(Boolean);
    if (!words.length || !connecting) return [];
    return (graph?.entries ?? []).filter((e) => e.id !== connecting!.id && words.every((w) => e.title.toLowerCase().includes(w))).slice(0, 6);
  });

  let form = $state<{ entry?: Entry } | null>(null);
  async function saved(e: Entry) {
    const fresh = !form?.entry;
    form = null;
    await load();
    if (fresh) go(e.id);
  }
  async function gone() {
    leave();
    await load();
  }

  // What lies over the cloud: its middle is the middle of the rest.
  const inset = $derived({ left: alone ? 24 : 372, right: open ? 452 : 24, top: 64, bottom: 24 });
  const list = $derived<Row[]>(hits ?? [...(members ?? graph?.entries ?? [])].sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt)));
  let most = $state(60);
  $effect(() => {
    void rows;
    most = 60;
  });
</script>

{#snippet mark(app: string | undefined, kind: string | undefined, size: number)}
  {#if app}<Logo app={byApp.get(app) ?? { name: app }} title={title(app)} {size} />{:else}<Logo icon={kind === "guide" ? "book" : "users"} {size} />{/if}
{/snippet}
{#snippet groupMark(g: string, _size: number)}
  <span class="em">{@render mark(g.startsWith("/") ? undefined : g, g === "/guide" ? "guide" : undefined, 22)}</span>
{/snippet}

{#snippet entryPanel(id: string)}
  {#if connecting}
    <div class="connect">
      <p><strong>What belongs to {connecting.title}?</strong>{cloudy ? "Press its point in the cloud, or find it by name." : "Find it by name."}</p>
      <!-- svelte-ignore a11y_autofocus -->
      <label class="search"><Icon name="search" size={15} /><input type="search" bind:value={wanted} autofocus placeholder="Title of the other entry" aria-label="Title of the other entry" /></label>
      {#if connectFailed}<p class="fail" role="alert">{connectFailed}</p>{/if}
      <ul class="hits">
        {#each offers as e (e.id)}
          <li><button onclick={() => pick(e.id)}>{@render mark(e.app, e.kind, 26)}<span><strong>{e.title}</strong><small>{nameOf(groupOf(e))}</small></span></button></li>
        {/each}
      </ul>
      <Button kind="plain" onclick={stopConnecting}>Cancel</Button>
    </div>
  {:else}
    <KnowledgeEntry {id} {version} admin={me.role === "admin"} appAsks={(a) => byApp.has(a)} {back} {mark} {title} onopen={go} onchange={load} onedit={(entry) => (form = { entry })} ongone={gone} onconnect={startConnecting} />
  {/if}
{/snippet}

{#snippet searchBox()}
  <label class="search">
    <Icon name="search" size={16} />
    <input type="search" bind:value={q} placeholder="Search titles and texts" aria-label="Search" onkeydown={(e) => e.key === "Enter" && hits?.[0] && go(hits[0].id)} />
  </label>
{/snippet}

{#snippet searchHow()}
  {#if search}<button class="how" class:bad={!!search.problem} class:ask={search.decide} onclick={() => (choosing = true)}><Icon name={search.problem ? "alert" : "search"} size={13} stroke={2} />{how}</button>{/if}
{/snippet}

{#snippet about()}
  {#if !graph}Reading what the cell knows.
  {:else if !own}Nothing shared yet: so far only the platform's guide is here. Share a how-to, a policy or a link, and the people you pick, their assistants and the agents find it.
  {:else}{plural(own, "entry", "entries")} from your apps and people{groups.some((g) => g.key === "/guide") ? ", and the platform's guide" : ""}.{graph.more ? " These are the newest 2,000." : ""}{/if}
{/snippet}

<svelte:window bind:innerWidth={width} />

{#if cloudy}
  <div class="space" class:alone>
    {#if graph && Cloud3D}
      <Cloud3D bind:this={cloud} {graph} {groupOf} {nameOf} mark={groupMark} behind="/guide" selected={open ?? null} {matches} {inset} onpick={pick} ongroup={(g) => ((q = ""), show(g))} onleave={leave} onfail={() => (flat = true)} />
    {/if}
    <div class="side">
      <header>
        <h1>Knowledge</h1>
        <p>{@render about()} What is near each other belongs together.</p>
      </header>
      {@render searchBox()}
      {#if failed}<p class="fail" role="alert">The knowledge cannot be read: {failed}</p>{/if}
      {#if rows}
        {#if hits}<p class="count" role="status">{told}</p>
        {:else if shown}<button class="group" aria-label="Back to all groups" use:land={true} onclick={() => show(null)}><span class="turn"><Icon name="right" size={14} stroke={2} /></span>{@render groupMark(shown, 22)}<strong>{nameOf(shown)}</strong><small>{rows.length}</small></button>{/if}
        <ul class="hits" class:tight={!hits}>
          {#each rows as e, i (e.id)}
            {#if turns(rows, i)}<li class="part">Means something similar</li>{/if}
            <li><button class:on={e.id === open} onclick={() => go(e.id)}>{#if hits}{@render mark(e.app, e.kind, 26)}{/if}<span><strong>{e.title.replace(/^Guide: /, "")}</strong>{#if hits}<small>{e.snippet || nameOf(groupOf(e))}</small>{/if}</span></button></li>
          {/each}
        </ul>
      {:else}
        <ul class="hits groups" aria-label="Where it comes from">
          {#each groups as g (g.key)}
            <li><button use:land={g.key === last} onclick={() => show(g.key)}>{@render groupMark(g.key, 22)}<span><strong>{nameOf(g.key)}</strong></span><small>{g.count}</small></button></li>
          {/each}
        </ul>
      {/if}
      {@render searchHow()}
    </div>
    <div class="top">
      <GuideHelp slug="knowledge" here="/knowledge" admin={me.role === "admin"} />
      <Segmented value="cloud" options={[["cloud", "Cloud"], ["list", "List"]]} label="Show as" onpick={choose} />
      <Button onclick={() => (form = {})}><Icon name="plus" size={14} stroke={2} />Share something</Button>
    </div>
    {#if open}
      <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
      <aside class="panel" aria-label="The entry" onkeydown={escape}>
        <button class="close" onclick={leave} aria-label="Close the entry"><Icon name="x" size={15} stroke={2} /></button>
        {@render entryPanel(open)}
      </aside>
    {/if}
    <div class="tools" role="group" aria-label="Move the cloud">
      <button onclick={() => cloud?.closer(0.6)} aria-label="Closer" title="Closer"><Icon name="plus" size={16} stroke={2} /></button>
      <button onclick={() => cloud?.closer(1.6)} aria-label="Further away" title="Further away"><span aria-hidden="true">&minus;</span></button>
      <button class="word" onclick={whole}>Whole cloud</button>
    </div>
  </div>
{:else}
  <header class="page-head">
    <div>
      <h1>Knowledge</h1>
      <p>{@render about()}</p>
    </div>
    <GuideHelp slug="knowledge" here="/knowledge" admin={me.role === "admin"} />
  </header>
  <section class="sec" aria-labelledby="h-knowledge">
    <div class="bar">
      {@render searchBox()}
      {#if groups.length > 1}
        <select class="from" aria-label="Where it comes from" value={hits ? "" : (shown ?? "")} onchange={(e) => ((q = ""), show(e.currentTarget.value || null))}>
          <option value="">From everywhere</option>
          {#each groups as g (g.key)}<option value={g.key}>{nameOf(g.key)} ({g.count})</option>{/each}
        </select>
      {/if}
      {#if !small && !flat}<Segmented value="list" options={[["cloud", "Cloud"], ["list", "List"]]} label="Show as" onpick={choose} />{/if}
      <Button onclick={() => (form = {})}><Icon name="plus" size={14} stroke={2} />Share something</Button>
    </div>
    <div class="sec-head">
      <h2 id="h-knowledge">{hits ? "Best matches" : shown ? nameOf(shown) : "Newest"}</h2>
      <span role="status">{hits ? told : graph ? plural(list.length, "entry", "entries") : ""}</span>
      <span class="end">{@render searchHow()}</span>
    </div>
    {#if failed}<p class="fail" role="alert">The knowledge cannot be read: {failed}</p>{/if}
    {#if list.length}
      <ul class="list">
        {#each list.slice(0, most) as e, i (e.id)}
          {#if turns(list, i)}<li class="part wide">Means something similar</li>{/if}
          <li class="row">
            <button class="entry" onclick={() => go(e.id)}>
              {@render mark(e.app, e.kind, 30)}
              <span class="txt"><strong>{e.title}</strong><small>{e.snippet || nameOf(groupOf(e))}</small></span>
              {#if linked.get(e.id)}<Tag>{linked.get(e.id)} linked</Tag>{/if}
              <small class="by">{ago(e.updatedAt)}</small>
            </button>
          </li>
        {/each}
      </ul>
      {#if list.length > most}<div class="more"><Button kind="outline" onclick={() => (most += 100)}>Show more</Button></div>{/if}
    {:else if graph && !hits}
      <p class="empty plain">Nothing is here yet.</p>
    {:else if !graph && !failed}
      <p class="empty plain">Reading</p>
    {/if}
  </section>
  {#if open}
    <Drawer title="Entry" onclose={leave}>{@render entryPanel(open)}</Drawer>
  {/if}
{/if}

{#if choosing && search}
  <KnowledgeSearch bind:search onclose={() => {
    choosing = false;
    version++;
    if (location.hash === "#/search") history.replaceState(history.state, "", location.pathname);
  }} />
{/if}
{#if form}
  <KnowledgeForm {me} {apps} {appsFailed} entry={form.entry} onclose={() => (form = null)} onsaved={saved} />
{/if}

<style>
  /* The cloud is the page: it fills what the console's bar leaves, and what
     one reads or presses lies over it. */
  .space {
    position: fixed;
    inset: 64px 0 0;
    overflow: hidden;
    background: var(--color-bg);
  }
  .side {
    position: absolute;
    inset: 0 auto 0 0;
    display: flex;
    flex-direction: column;
    gap: 16px;
    width: 372px;
    padding: 28px 24px 24px 32px;
    pointer-events: none;
    background: linear-gradient(90deg, var(--color-bg) 80%, transparent);
  }
  .alone .side {
    display: none;
  }
  .alone .tools {
    left: 24px;
  }
  .side > :global(*) {
    pointer-events: auto;
  }
  .side header {
    pointer-events: none;
  }
  h1 {
    margin: 0;
    font-size: 40px;
    font-weight: 500;
    line-height: 1.05;
    letter-spacing: -0.035em;
  }
  .side header p {
    margin: 10px 0 0;
    color: var(--color-text);
  }
  .count {
    margin: 0;
    color: var(--color-muted);
    font-size: 12.5px;
  }
  .how {
    flex: none;
    align-self: flex-start;
    display: inline-flex;
    align-items: center;
    gap: 7px;
    margin: 0 -8px;
    padding: 5px 8px;
    border: 0;
    border-radius: var(--radius-chip);
    background: none;
    color: var(--color-muted);
    font-size: 12.5px;
  }
  .side .how {
    margin-top: auto;
  }
  .how:hover {
    background: var(--color-hover);
    color: var(--color-ink);
  }
  .how.ask {
    color: var(--color-ink);
  }
  .how.bad {
    color: var(--color-warn-text);
  }
  .part {
    padding: 14px 10px 4px;
    color: var(--color-muted);
    font-size: 12.5px;
  }
  .part.wide {
    padding: 18px 16px 6px;
  }
  .hits {
    min-height: 0;
    margin: 0 -10px;
    padding: 0 0 8px;
    overflow-y: auto;
    overscroll-behavior: contain;
    scrollbar-width: thin;
    list-style: none;
  }
  .hits button {
    display: flex;
    align-items: center;
    gap: 11px;
    width: 100%;
    padding: 7px 10px;
    border: 0;
    border-radius: var(--radius-control);
    background: none;
    text-align: left;
  }
  .hits button:hover,
  .hits button.on {
    background: var(--color-hover);
  }
  .hits button > span:not(.em) {
    flex: 1;
    display: grid;
    min-width: 0;
  }
  .hits strong {
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .hits small {
    color: var(--color-muted);
    font-size: 12px;
    font-variant-numeric: tabular-nums;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .hits.tight button {
    padding-block: 5px;
  }
  .group {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 0 -10px -8px;
    padding: 8px 10px;
    border: 0;
    border-radius: var(--radius-control);
    background: none;
    color: var(--color-text);
    text-align: left;
  }
  .group:hover {
    background: var(--color-hover);
  }
  .turn {
    display: inline-flex;
    transform: scaleX(-1);
  }
  .group strong {
    flex: 1;
    color: var(--color-ink);
    font-weight: 600;
  }
  .group small {
    color: var(--color-muted);
    font-size: 12px;
  }
  .em {
    display: inline-flex;
  }
  .top {
    position: absolute;
    top: 24px;
    right: 24px;
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .panel {
    position: absolute;
    top: 76px;
    right: 24px;
    bottom: 24px;
    width: 420px;
    padding: 22px 24px 28px;
    overflow: hidden auto;
    overscroll-behavior: contain;
    scrollbar-width: thin;
    border-radius: var(--radius-panel);
    background: color-mix(in srgb, var(--color-surface-2) 93%, transparent);
    backdrop-filter: blur(18px);
    box-shadow: var(--shadow-menu);
  }
  .close {
    position: absolute;
    top: 14px;
    right: 14px;
    z-index: 1;
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border: 0;
    border-radius: var(--radius-control);
    background: none;
    color: var(--color-text);
  }
  .close:hover {
    background: var(--color-hover);
    color: var(--color-ink);
  }
  .tools {
    position: absolute;
    left: 372px;
    bottom: 24px;
    display: flex;
    gap: 2px;
    padding: 3px;
    border-radius: var(--radius-control);
    background: var(--color-tile);
  }
  .tools button {
    display: grid;
    place-items: center;
    min-width: 32px;
    height: 30px;
    padding: 0 8px;
    border: 0;
    border-radius: calc(var(--radius-control) - 2px);
    background: none;
    color: var(--color-text);
    font-size: 12.5px;
  }
  .tools button > span {
    font-size: 18px;
    line-height: 1;
  }
  .tools button:hover {
    background: var(--color-surface);
    color: var(--color-ink);
  }
  .connect {
    display: grid;
    gap: 14px;
    justify-items: start;
  }
  .connect p {
    display: grid;
    gap: 4px;
    margin: 0;
    padding-right: 28px;
    color: var(--color-text);
  }
  .connect p strong {
    color: var(--color-ink);
    font-size: 17px;
    font-weight: 550;
    letter-spacing: -0.01em;
  }
  .connect .search,
  .connect .hits {
    width: 100%;
  }
  .connect .hits {
    width: calc(100% + 20px);
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    margin-bottom: 28px;
  }
  .bar .search {
    flex: 1 1 320px;
  }
  .from {
    flex: 0 1 220px;
    min-width: 140px;
    height: 42px;
    padding: 0 10px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
    background: var(--color-surface);
    color: var(--color-ink);
    font: inherit;
    font-size: 14px;
  }
  .search {
    flex: none;
    display: flex;
    align-items: center;
    gap: 10px;
    height: 42px;
    padding: 0 14px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
    background: var(--color-surface);
    color: var(--color-muted);
  }
  .search:focus-within {
    outline: 2px solid var(--color-agent);
    outline-offset: -1px;
  }
  .search input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: 0;
    background: none;
    color: var(--color-ink);
    font-size: 15px;
  }
  .entry {
    display: flex;
    align-items: center;
    gap: 14px;
    width: 100%;
    padding: 12px 16px;
    border: 0;
    background: none;
    color: inherit;
    text-align: left;
  }
  .txt {
    display: grid;
    flex: 1;
    gap: 2px;
    min-width: 0;
  }
  .txt strong {
    font-weight: 500;
  }
  .txt small,
  .by {
    color: var(--color-muted);
    font-size: 12.5px;
  }
  .txt small {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .by {
    flex: none;
    width: 110px;
    text-align: right;
  }
  .more {
    margin-top: 16px;
  }
  .empty.plain {
    padding: 0;
  }
  @media (max-width: 760px) {
    .from {
      flex: 1 1 140px;
    }
    .entry {
      flex-wrap: wrap;
    }
    .by {
      width: auto;
    }
  }
</style>
