<script lang="ts">
  // Knowledge (E-468, E-552): what the company's apps and people know, as a
  // space one moves through, and the same in words: a search, where it
  // comes from, the newest. People without a console role see it too: they
  // share and read knowledge (E-147). One entry opens beside the space under
  // /knowledge/<id>; what an app wrote has no ask box (E-478).
  import { untrack } from "svelte";
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { graphOf, groupOf, hubId, layout, type KKind } from "../../lib/kg3";
  import { logoKeys, mark as logo } from "../../lib/logos";
  import { newest, STALE } from "../../lib/newest";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import KnowledgeSpace from "../../ds/viz/KnowledgeSpace.svelte";
  import KnowledgeEntry from "../../views/KnowledgeEntry.svelte";
  import KnowledgeForm from "../../views/KnowledgeForm.svelte";
  import KnowledgeSearch from "../../views/KnowledgeSearch.svelte";
  import type { PageProps } from "../page";

  type Entry = components["schemas"]["ContextEntry"];
  type Graph = components["schemas"]["ContextGraph"];
  type App = components["schemas"]["App"];

  let { role, me, open, onnavigate }: PageProps = $props();
  const admin = $derived(role === "admin");

  let graph = $state.raw<Graph | null>(null);
  let failed = $state<unknown>(null);
  // Counts up when something changed, so an open entry is read again.
  let version = $state(0);
  async function load() {
    try {
      graph = must(await api.GET("/v0/context/graph"));
      failed = null;
      version++;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    untrack(load);
  });

  // The apps name the groups; without a console role there are none, and
  // the page works on (a 403 is no failure).
  let apps = $state<App[]>([]);
  let appsFailed = $state("");
  $effect(() => {
    if (role === "none") return;
    api
      .GET("/v0/apps")
      .then((a) => (apps = must(a)))
      .catch((e: unknown) => {
        if (!(e instanceof ApiError && e.problem.code === "forbidden")) appsFailed = e instanceof Error ? e.message : String(e);
      });
  });
  const byApp = $derived(new Map(apps.map((a) => [a.name, a])));
  const title = (g: string) => (g === "/guide" ? "Platform guide" : g === "/people" ? "Shared by people" : (byApp.get(g)?.title ?? g));
  const markOf = (g: string) => (g.startsWith("/") ? undefined : logo(logoKeys(byApp.get(g) ?? { name: g })));
  const colorOf = (g: string) => {
    const m = markOf(g);
    return m && "hex" in m ? `#${m.hex}` : undefined;
  };
  const pathOf = (g: string) => {
    const m = markOf(g);
    return m && "path" in m ? m.path : undefined;
  };

  // The space: the newest entries, a hub per group, laid out once per graph.
  const CAP = 400;
  const model = $derived(graph ? graphOf(graph, title, CAP) : null);
  const pos = $derived(model ? layout(model.nodes, model.edges) : new Map());
  const points = $derived(new Map((graph?.entries ?? []).map((e) => [e.id, e])));
  const groups = $derived.by(() => {
    const n = new Map<string, number>();
    for (const e of graph?.entries ?? []) if (e.kind !== "reference") n.set(groupOf(e), (n.get(groupOf(e)) ?? 0) + 1);
    return [...n].map(([key, count]) => ({ key, count })).sort((a, b) => b.count - a.count);
  });
  const own = $derived(groups.filter((g) => g.key !== "/guide").reduce((s, g) => s + g.count, 0));

  // What the person looks at: an app's page names its group (/knowledge#<app>).
  let selected = $state(location.hash.length > 1 && location.hash !== "#/search" ? hubId(decodeURIComponent(location.hash.slice(1))) : "");
  $effect(() => {
    if (open) selected = open;
  });

  // A search runs a moment after the last key and lights what it finds.
  let q = $state("");
  let found = $state<{ q: string; hits: Entry[] } | null>(null);
  let searchFailed = $state<unknown>(null);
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
        searchFailed = null;
      } catch (e) {
        searchFailed = e;
      }
    }, 200);
    return () => clearTimeout(t);
  });
  const hits = $derived(q.trim() && found ? found.hits : null);
  const lit = $derived(hits ? new Set(hits.map((h) => h.id)) : null);
  const close = $derived(hits?.filter((e) => e.similar).length ?? 0);
  const told = $derived(!hits ? "" : !hits.length ? "Nothing shared with you matches." : close === hits.length ? "No exact match. This comes closest:" : plural(hits.length - close, "match", "matches") + (close ? `, ${close} similar` : ""));

  // How the search finds things, for admins (E-483): one quiet line that opens the choice.
  let search = $state<components["schemas"]["KnowledgeSearch"] | null>(null);
  let choosing = $state(location.hash === "#/search");
  const how = $derived(
    !search ? "" : search.problem ? "The search has a problem" : search.state === "on" ? "Finds by meaning, too" : search.state === "reading" ? `Learning to find by meaning, ${search.read}%` : search.state === "starting" ? "Getting ready to find by meaning" : search.decide ? "Finds words only. Find by meaning, too?" : "Finds words only",
  );
  // Read again while it learns, so the line shows how far it is.
  $effect(() => {
    if (!admin) return;
    const look = () =>
      api
        .GET("/v0/knowledge-search")
        .then((a) => (search = must(a)))
        .catch((e: unknown) => console.error("how the search finds things did not load", e)); // what it last said stays; the search works without it
    if (!untrack(() => search)) look();
    const t = setInterval(look, search?.state === "reading" || search?.state === "starting" ? 3_000 : 60_000);
    return () => clearInterval(t);
  });

  // What the info beside the space says about the picked point.
  const KIND: Record<KKind, string> = { hub: "", document: "Document", ticket: "Case", person: "Contact", company: "Company", guide: "Guide page", note: "Shared by a person" };
  const info = $derived.by(() => {
    if (!model || !selected) return null;
    const n = model.nodes.find((x) => x.id === selected);
    if (!n) return null;
    const near = model.edges.flatMap((e) => (e.a === n.id ? [{ id: e.b, cross: e.kind === "cross" }] : e.b === n.id ? [{ id: e.a, cross: e.kind === "cross" }] : [])).filter((x) => !x.id.startsWith("hub:") || n.kind !== "hub");
    const named = near.map((x) => ({ ...x, label: model.nodes.find((m) => m.id === x.id)?.label ?? "" }));
    const app = n.group.startsWith("/") ? undefined : n.group;
    return { n, near: named, app, count: groups.find((g) => g.key === n.group)?.count ?? 0 };
  });
  function pick(id: string) {
    if (connecting && id && !id.startsWith("hub:")) return void connect(id);
    selected = id;
    if (open && id !== open) onnavigate("/knowledge");
  }

  // The path through the entries: going back retraces it.
  let trail = $state<string[]>([]);
  $effect(() => {
    const id = open;
    untrack(() => {
      if (!id) trail = [];
      else if (trail.at(-2) === id) trail = trail.slice(0, -1);
      else if (trail.at(-1) !== id) trail = [...trail, id];
    });
  });
  const before = $derived(trail.length > 1 ? trail.at(-2) : undefined);
  const back = $derived(before ? { title: points.get(before)?.title.replace(/^Guide: /, "") ?? "the entry before", go: () => history.back() } : undefined);
  const go = (id: string) => onnavigate(`/knowledge/${id}`);

  // Connecting: the next point picked, or found by name, belongs to the open entry (E-467).
  let connecting = $state<{ id: string; title: string } | null>(null);
  let wanted = $state("");
  let connectFailed = $state<unknown>(null);
  const offers = $derived.by(() => {
    const words = wanted.toLowerCase().trim().split(/\s+/).filter(Boolean);
    if (!words.length || !connecting) return [];
    return (graph?.entries ?? []).filter((e) => e.id !== connecting!.id && words.every((w) => e.title.toLowerCase().includes(w))).slice(0, 6);
  });
  async function connect(to: string) {
    if (!connecting || to === connecting.id) return;
    try {
      must(await api.PUT("/v0/context/{id}/links/{to}", { params: { path: { id: connecting.id, to } } }));
      connecting = null;
      await load();
    } catch (e) {
      connectFailed = e;
    }
  }
  $effect(() => {
    if (open !== connecting?.id) untrack(() => (connecting = null));
  });

  let form = $state<{ entry?: Entry } | null>(null);
  async function saved(e: Entry) {
    const fresh = !form?.entry;
    form = null;
    await load();
    if (fresh) go(e.id);
  }

  const newestRows = $derived(
    [...(graph?.entries ?? [])]
      .filter((e) => e.kind !== "guide" && e.kind !== "reference")
      .sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt))
      .slice(0, 6),
  );
  const head = $derived(
    !graph
      ? { title: "Reading what your company knows …", sub: "" }
      : own
        ? { title: `Your apps and people know ${plural(own, "thing")}.`, sub: `${plural(graph.links.length, "link")} between them${graph.more ? "; the newest 2,000 are here" : ""}. What is near each other belongs together.` }
        : { title: "Nothing shared yet.", sub: "So far only the platform's guide is here. Share a how-to, a policy or a link, and the people you pick, their assistants and the agents find it." },
  );
</script>

{#snippet mark(app: string | undefined, kind: string | undefined, size: number)}
  {#if app}<AppIcon title={title(app)} mark={markOf(app)} {size} />
  {:else}<span class="mt neu" style:width="{size}px" style:height="{size}px"><Icon name={kind === "guide" ? "book" : "team"} size={Math.round(size * 0.55)} /></span>{/if}
{/snippet}

{#snippet groupLead(g: string)}
  {#if g.startsWith("/")}<span class="mt neu"><Icon name={g === "/guide" ? "book" : "team"} /></span>{:else}<AppIcon title={title(g)} mark={markOf(g)} size={32} />{/if}
{/snippet}

<Head title={head.title} sub={head.sub} />

<div class="dwrap dtop kq">
  <label class="find">
    <Icon name="search" size={16} />
    <input type="search" bind:value={q} placeholder="Search titles and texts" aria-label="Search the knowledge" onkeydown={(e) => e.key === "Enter" && hits?.[0] && go(hits[0].id)} />
  </label>
  <button type="button" class="b p share" onclick={() => (form = {})}><Icon name="plus" size={14} />Share something</button>
  {#if how}<button type="button" class="lk how" class:bad={!!search?.problem} onclick={() => (choosing = true)}>{how}</button>{/if}
</div>

{#if failed}<div class="dwrap dtop"><Failure error={failed} onretry={load} /></div>{/if}
{#if searchFailed}<div class="dwrap dtop"><Failure error={searchFailed} doing="the search" /></div>{/if}

{#if model && model.nodes.length}
  <div class="dwrap space">
    <div class="kgrid" class:open={!!open}>
      <div class="kgwrap">
        <KnowledgeSpace nodes={model.nodes} edges={model.edges} {pos} {selected} {lit} {colorOf} {pathOf} onpick={pick} />
        <div class="info" aria-live="polite">
          {#if connecting}
            <b>What belongs to {connecting.title}?</b>
            <div>Tap its point in the space, or find it by name beside it.</div>
          {:else if info}
            {@const i = info}
            <b>{i.n.label}</b>
            <div>{i.n.kind === "hub" ? plural(i.count, "entry", "entries") : `${KIND[i.n.kind]}${i.app ? ` from ${title(i.app)}` : ""}`}</div>
            {#if i.near.length}
              <ul>
                {#each i.near.slice(0, 8) as x (x.id)}<li><button type="button" class="lk" onclick={() => pick(x.id)}>{x.label}</button>{#if x.cross}<span class="xp">another app</span>{/if}</li>{/each}
                {#if i.near.length > 8}<li class="more">and {i.near.length - 8} more</li>{/if}
              </ul>
            {/if}
            <div class="ia">
              {#if i.n.kind !== "hub" && open !== i.n.id}<button type="button" class="b p" onclick={() => go(i.n.id)}>Open</button>{/if}
              {#if i.n.kind === "hub" && i.app && byApp.has(i.app)}<a class="lk" href="/apps/{encodeURIComponent(i.app)}">Open {title(i.app)} ›</a>{/if}
            </div>
          {:else}
            <b>Your knowledge</b>
            <div>What is in your apps and what people share, as a space. Drag to turn it, scroll or pinch to fly in, tap a point to bring it forward.{graph && graph.entries.length > CAP ? ` The newest ${CAP} are drawn; the search finds all.` : ""}</div>
          {/if}
        </div>
      </div>
      {#if open}
        <aside class="dsec entry" aria-label="The entry">
          <div class="ch"><span class="ct"><Icon name="know" /><span>Entry</span></span><a class="lk" href="/knowledge" aria-label="Close the entry"><Icon name="x" size={14} /></a></div>
          {#if connecting}
            <div class="connect">
              <label class="find"><Icon name="search" size={15} /><input type="search" bind:value={wanted} placeholder="Title of the other entry" aria-label="Title of the other entry" /></label>
              {#if connectFailed}<Failure error={connectFailed} doing="connecting the two entries" />{/if}
              {#each offers as e (e.id)}
                <button type="button" class="prow sr pick" onclick={() => connect(e.id)}>{@render mark(e.app, e.kind, 28)}<span class="nm">{e.title}<small>{title(groupOf(e))}</small></span></button>
              {/each}
              <button type="button" class="b" onclick={() => (connecting = null)}>Cancel</button>
            </div>
          {:else}
            {#key open}
              <KnowledgeEntry
                id={open}
                {version}
                {admin}
                appAsks={(a) => byApp.has(a)}
                {back}
                {mark}
                {title}
                onopen={go}
                onchange={load}
                onedit={(entry) => (form = { entry })}
                ongone={() => (onnavigate("/knowledge"), load())}
                onconnect={(e) => ((connecting = { id: e.id, title: e.title.replace(/^Guide: /, "") }), (wanted = ""), (connectFailed = null))}
              />
            {/key}
          {/if}
        </aside>
      {/if}
    </div>
    <div class="lg2"><span><i></i>belongs together</span><span><i class="ln2"></i>is in this app</span><span><i class="ln4"></i>across apps</span></div>
  </div>
{/if}

{#if graph}
  <div class="dgrid">
    {#if hits}
      <Section icon="search" title="Found" statement={told} caption={close && close < hits.length ? "What has your words comes first, then what means something similar." : ""} wide>
        {#each hits as e, i (e.id)}
          {#if e.similar && i > 0 && !hits[i - 1]?.similar}<div class="lg-d">Means something similar</div>{/if}
          <Row title={e.title.replace(/^Guide: /, "")} note={e.snippet || title(groupOf(e))} href="/knowledge/{e.id}">
            {#snippet lead()}{@render mark(e.app, e.kind, 32)}{/snippet}
          </Row>
        {/each}
      </Section>
    {/if}
    <Section icon="know" title="Where it comes from" statement={plural(groups.length, "source")} caption="Tap one to see its part of the space.">
      {#each groups as g (g.key)}
        <button type="button" class="prow sr" onclick={() => pick(hubId(g.key))} aria-pressed={selected === hubId(g.key)}>
          {@render groupLead(g.key)}<span class="nm">{title(g.key)}<small>{plural(g.count, "entry", "entries")}</small></span>
        </button>
      {/each}
    </Section>
    <Section icon="team" title="Newest" statement={newestRows[0] ? `Last shared ${ago(newestRows[0].updatedAt)}` : "Nothing shared yet"} caption="What people and apps added or changed last.">
      {#each newestRows as e (e.id)}
        <Row title={e.title} note="{title(groupOf(e))} · {ago(e.updatedAt)}{e.mine ? ' · yours' : ''}" href="/knowledge/{e.id}">
          {#snippet lead()}{@render mark(e.app, e.kind, 32)}{/snippet}
        </Row>
      {/each}
      <div class="ghost"><Ghost title="Share something" sub="A how-to, a policy, a decision or a link. You pick who reads it." onclick={() => (form = {})} /></div>
    </Section>
    <AskBand title="Questions about what is shared?" sub="Ask what is here, who can read it, or how the search finds things. I do not read what apps wrote for you." placeholder="What do you want to know?" about="/knowledge" suggest={["How does the search find things?", "Who can read what I share?"]} />
  </div>
{/if}

{#if choosing && search}
  <KnowledgeSearch
    bind:search
    onclose={() => {
      choosing = false;
      version++;
      if (location.hash === "#/search") history.replaceState(history.state, "", location.pathname);
    }}
  />
{/if}
{#if form}
  <KnowledgeForm {me} {apps} {appsFailed} entry={form.entry} onclose={() => (form = null)} onsaved={saved} />
{/if}

<style>
  .kq {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2) var(--s3);
  }
  .find {
    flex: 1 1 260px;
    display: flex;
    align-items: center;
    gap: 10px;
    height: 44px;
    padding: 0 16px;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--mute);
  }
  .find input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    font: inherit;
    color: var(--ink);
    outline: 0;
  }
  .find:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--accent);
  }
  .share {
    height: 44px;
    padding: 0 18px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--primary);
    color: var(--on-primary);
    font: inherit;
    font-weight: 500;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    cursor: pointer;
  }
  .how {
    flex-basis: 100%;
    border: 0;
    background: none;
    padding: 0 16px;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
    text-align: left;
  }
  .how.bad {
    color: var(--bad);
  }
  .space {
    margin-top: var(--s3);
  }
  .kgrid {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s3);
  }
  .kgrid.open {
    grid-template-columns: minmax(0, 1fr) minmax(0, 400px);
  }
  .kgwrap {
    background: var(--surface);
    border-radius: var(--r-lg);
    box-shadow: var(--shadow-sm);
    position: relative;
    overflow: hidden;
  }
  .info {
    position: absolute;
    left: 0;
    bottom: 0;
    max-width: 340px;
    margin: 0 var(--s3) var(--s3);
    background: color-mix(in oklch, var(--surface) 80%, transparent);
    backdrop-filter: blur(var(--blur, 12px));
    border-radius: var(--r-md);
    padding: var(--s3);
    font-size: var(--t-cap);
    box-shadow: var(--shadow-sm);
  }
  .info b {
    font-size: var(--t-body);
    display: block;
  }
  .info ul {
    margin: 6px 0 0;
    padding-left: 16px;
  }
  .info .lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
    text-align: left;
  }
  .info .more {
    color: var(--mute);
  }
  .ia {
    display: flex;
    gap: var(--s3);
    align-items: center;
    margin-top: var(--s2);
  }
  .ia .b {
    height: 30px;
    padding: 0 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--primary);
    color: var(--on-primary);
    font: inherit;
    cursor: pointer;
  }
  .xp {
    font-size: var(--t-micro);
    color: var(--accent-ink);
    background: var(--accent-soft);
    border-radius: var(--r-pill);
    padding: 0 6px;
    margin-left: 4px;
  }
  .entry {
    max-height: 640px;
    overflow: auto;
  }
  .entry .ch {
    margin-bottom: var(--s3);
  }
  .connect {
    display: grid;
    gap: var(--s2);
  }
  .connect .find {
    background: var(--bg-page);
    flex: none;
  }
  .pick {
    width: 100%;
    border: 0;
    background: none;
    font: inherit;
    text-align: left;
    color: inherit;
  }
  .connect > .b {
    justify-self: start;
  }
  button.prow.sr {
    width: 100%;
    border: 0;
    background: none;
    font: inherit;
    color: inherit;
    text-align: left;
  }
  button.prow.sr[aria-pressed="true"] {
    background: var(--tint);
  }
  .ghost {
    margin-top: var(--s3);
  }
  .lg2 {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 16px;
    font-size: var(--t-cap);
    color: var(--mute);
    margin-top: var(--s2);
  }
  .lg2 span {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .lg2 i {
    display: inline-block;
    width: 28px;
    height: 0;
    border-top: 1.6px solid var(--mute);
  }
  .lg2 i.ln2 {
    border-top: 2px dotted var(--mute);
  }
  .lg2 i.ln4 {
    border-color: var(--accent);
    border-top-width: 2px;
  }
  @container sheet (max-width: 900px) {
    .kgrid.open {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 720px) {
    .info {
      position: static;
      max-width: none;
    }
  }
</style>
