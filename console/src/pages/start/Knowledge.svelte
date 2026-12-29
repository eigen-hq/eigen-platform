<script lang="ts">
  import { hueOf } from "../../lib/appcolor.svelte";
  // Knowledge (E-468, E-552): what the company's apps and people know, as a
  // space one moves through, and the same in words: a search, where it
  // comes from, the newest. People without a console role see it too: they
  // share and read knowledge (E-147). One entry opens beside the space under
  // /knowledge/<id>; what an app wrote has no ask box (E-478).
  import { untrack } from "svelte";
  import { api, isForbidden, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { andList } from "../../lib/deploy";
  import { boxOf, recall } from "../../lib/draft";
  import { groupNames } from "../../lib/groupname";
  import { bare } from "../../lib/guide";
  import { graphOf, groupOf, hubId, layout, type KKind } from "../../lib/kg3";
  import { logoKeys, mark as logo } from "../../lib/logos";
  import { newest, STALE } from "@cell/ui/newest";
  import { plural } from "../../lib/text";
  import { upToDate } from "../../lib/visit.svelte";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Message from "../../lib/ui/Message.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import KnowledgeSpace from "../../ds/viz/KnowledgeSpace.svelte";
  import type { PageProps } from "../page";
  import EntryView from "./Entry.svelte";
  import Finding from "./Finding.svelte";
  import Share from "./Share.svelte";

  type Entry = components["schemas"]["ContextEntry"];
  type Graph = components["schemas"]["ContextGraph"];
  type Everything = components["schemas"]["Search"];
  type App = components["schemas"]["App"];

  let { role, me, open, onnavigate }: PageProps = $props();
  const admin = $derived(role === "admin");

  let graph = $state.raw<Graph | null>(null);
  let failed = $state<unknown>(null);
  // Counts up when something changed, so an open entry is read again.
  let version = $state(0);
  async function load(from = api) {
    try {
      const names = role === "none" ? undefined : from.GET("/v0/apps").then(must);
      names?.then(
        (a) => (apps = a),
        // Without a console role there are none, and the page works on (a 403 is no failure).
        (e: unknown) => {
          if (!isForbidden(e)) appsFailed = e instanceof Error ? e.message : String(e);
        },
      );
      graph = must(await from.GET("/v0/context/graph"));
      failed = null;
      version++;
    } catch (e) {
      failed = e;
    }
  }
  upToDate(load);

  // The apps name the groups.
  let apps = $state<App[]>([]);
  let appsFailed = $state("");
  const byApp = $derived(new Map(apps.map((a) => [a.name, a])));
  const title = (g: string) => (g === "/guide" ? "Platform guide" : g === "/people" ? "Shared by people" : (byApp.get(g)?.title ?? g));
  const markOf = (g: string) => (g.startsWith("/") ? undefined : logo(logoKeys(byApp.get(g) ?? { name: g })));
  const colorOf = (g: string) => {
    const m = markOf(g);
    if (m && "hex" in m) return `#${m.hex}`;
    return m || g.startsWith("/") ? undefined : getComputedStyle(document.documentElement).getPropertyValue(`--app-${hueOf(title(g))}`).trim();
  };
  const pathOf = (g: string) => {
    const m = markOf(g);
    return m && "path" in m ? m.path : undefined;
  };

  const imageOf = (g: string) => {
    const m = markOf(g);
    return m && "url" in m ? m.url : undefined;
  };

  // The space: the newest entries, a hub per group, laid out once per graph.
  const CAP = 400;
  const model = $derived(graph ? graphOf(graph, title, CAP) : null);
  const drawn = $derived(!!model?.nodes.length);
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
  // What their apps have about it right now (E-1215) comes once they stop typing: each app is asked anew.
  let live = $state<{ q: string; apps: Everything["apps"]; unreached: Everything["unreached"] } | null>(null);
  const looking = newest();
  $effect(() => {
    const text = q.trim();
    if (text.length < 3) return void (live = null);
    const t = setTimeout(async () => {
      try {
        const answer = await looking(api.GET("/v0/me/search", { params: { query: { q: text.slice(0, 200), limit: 3 } } }));
        if (answer !== STALE && q.trim() === text) live = { q: text, ...must(answer) };
      } catch (e) {
        if (q.trim() === text) searchFailed = e;
      }
    }, 600);
    return () => clearTimeout(t);
  });
  const inApps = $derived(hits && live ? live.apps.flatMap((a) => a.found.map((f) => ({ app: a.app, title: f.title ?? a.title, note: f.text ? `${a.title}: ${f.text}` : a.title, href: f.url ?? a.url }))) : []);
  const silent = $derived(hits && live ? live.unreached.map((a) => a.title) : []);
  const lit = $derived(hits ? new Set(hits.map((h) => h.id)) : null);
  const close = $derived(hits?.filter((e) => e.similar).length ?? 0);
  const told = $derived(!hits ? "" : !hits.length ? "Nothing shared with you matches." : close === hits.length ? "No exact match. This comes closest:" : plural(hits.length - close, "match", "matches") + (close ? `, ${close} similar` : ""));

  // How the search finds things, for admins (E-483): one quiet line that opens the choice.
  let search = $state<components["schemas"]["KnowledgeSearch"] | null>(null);
  let choosing = $state(location.hash === "#/search");
  const how = $derived(
    !search || search.problem ? "" : search.state === "on" ? "Finds by meaning, too" : search.state === "reading" ? `Learning to find by meaning, ${search.read}%` : search.state === "starting" ? "Getting ready to find by meaning" : search.decide ? "Finds words only. Find by meaning, too?" : "Finds words only",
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
  const back = $derived(before ? { title: bare(points.get(before)?.title ?? "") || "the entry before", go: () => history.back() } : undefined);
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

  // What someone was writing opens again with its words (E-1056).
  let form = $state<{ entry?: Entry } | null>(untrack(() => (recall(boxOf(me.username, "share", "")) ? {} : null)));
  async function saved(e: Entry) {
    const fresh = !form?.entry;
    form = null;
    await load();
    if (fresh) go(e.id);
  }

  // The apps an admin can bring in (E-920): those that keep something in the
  // cell and do not write here by themselves; the ones not in it first.
  const FEW = 6;
  let everyApp = $state(false);
  type Spec = { knowledge?: { read?: boolean }; needs?: { context?: boolean; database?: object; volumes?: object[]; bucket?: boolean }; source?: { helm?: object; image?: object } };
  const sources = $derived(
    apps
      .filter((a) => !a.owner && !a.copyOf)
      .flatMap((a) => {
        const s = a.spec as Spec;
        const n = s.needs ?? {};
        const itself = !!n.context;
        const chart = !!s.source?.helm;
        return itself || chart || (s.source?.image && (n.database || n.volumes?.length || n.bucket)) ? [{ a, on: itself || !!s.knowledge?.read }] : [];
      })
      .sort((x, y) => Number(x.on) - Number(y.on) || title(x.a.name).localeCompare(title(y.a.name))),
  );
  const off = $derived(sources.filter((x) => !x.on).length);

  const fromApps = $derived(groups.filter((g) => !g.key.startsWith("/")).length);
  const proposals = $derived.by((): (Offer | null | undefined | false)[] => [
    !!search?.decide && { key: "search-decide", say: "I only find the exact words so far.", why: "To find what means the same, something has to read the texts once. You say who: this cell, a provider, or nobody.", yes: "Choose", open: () => (choosing = true) },
    !!graph && !!own && !groups.some((g) => g.key === "/people") && { key: "first-share", say: "Nobody has shared a how-to yet.", why: "One page on something people keep asking, such as how to call in sick, saves everyone the question. You pick who reads it.", yes: "Write one", open: () => (form = {}) },
  ]);

  const newestRows = $derived(
    [...(graph?.entries ?? [])]
      .filter((e) => e.kind !== "guide" && e.kind !== "reference")
      .sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt))
      .slice(0, 5),
  );
  const head = $derived(
    !graph
      ? { title: "Knowledge", sub: "" }
      : own
        ? { title: "What one knows, everyone finds.", sub: `${plural(own, "thing")} from ${[fromApps && plural(fromApps, "app"), groups.some((g) => g.key === "/people") && "your people"].filter(Boolean).join(" and ")}${graph.more ? "; the newest 2,000 are here" : ""}.` }
        : { title: "Nothing shared yet.", sub: "So far only the platform's guide is here." },
  );
</script>

{#snippet mark(app: string | undefined, kind: string | undefined, size: number)}
  {#if app}<AppIcon title={title(app)} mark={markOf(app)} {size} />
  {:else}<span class="mt neu" style:width="{size}px" style:height="{size}px"><Icon name={kind === "guide" ? "book" : "team"} size={Math.round(size * 0.55)} /></span>{/if}
{/snippet}

{#if graph}<Head title={head.title} sub={head.sub} />{:else if !failed}<Waiting title="Reading what your company knows" />{/if}

{#if failed}<Unread what="what your company knows" error={failed} stale={!!graph} onretry={() => load()} />{/if}

<!-- Nothing stands under the wait: it would move once the page is there. -->
{#if graph || failed}
<div class="dwrap dtop kq">
  <label class="find">
    <Icon name="search" size={16} />
    <input type="search" bind:value={q} placeholder="What are you looking for?" aria-label="Search the knowledge" onkeydown={(e) => e.key === "Enter" && hits?.[0] && go(hits[0].id)} />
  </label>
  <button type="button" class="b p share" onclick={() => (form = {})}><Icon name="plus" size={14} />Share something</button>
  {#if how}<button type="button" class="lk how" onclick={() => (choosing = true)}>{how}</button>{/if}
</div>

{#if searchFailed}<div class="dwrap dtop"><Failure error={searchFailed} doing="the search" /></div>
{:else if search?.problem}
  <div class="dwrap dtop">
    <Message title="The search does not find everything right now" mood="sorry" broke>
      {#snippet says()}<p>It finds your exact words. What says the same in other words may be missing until it works again.</p>{/snippet}
      {#snippet way()}<div class="acts"><button type="button" class="b p" onclick={() => (choosing = true)}>See what helps</button></div>{/snippet}
    </Message>
  </div>
{/if}

<div class="dgrid of"><Offers offers={proposals} about="Knowledge" max={1} /></div>
{/if}

<!-- What is open or found shows also while there is no space to draw yet. -->
{#if drawn || open || hits}
  <div class="dwrap space">
    <div class="kgrid" class:open={drawn && (!!open || !!hits)}>
      {#if drawn && model}<div class="kgwrap">
        <KnowledgeSpace nodes={model.nodes} edges={model.edges} {pos} {selected} {lit} {colorOf} {pathOf} {imageOf} onpick={pick} />
        <div class="info" class:quiet={!connecting && (!info || open === info.n.id)} aria-live="polite">
          {#if connecting}
            <b>What belongs to {connecting.title}?</b>
            <div>Tap its point, or find it by name.</div>
          {:else if info && open !== info.n.id}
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
          {:else if graph && !open && graph.entries.length > CAP}The newest {CAP} are drawn. The search finds all.{/if}
        </div>
      </div>{/if}
      {#if open}
        <aside class="dsec entry" aria-label="The entry">
          <div class="ch"><span class="ct"><Icon name="know" /><h2>Entry</h2></span><a class="lk" href="/knowledge" aria-label="Close the entry"><Icon name="x" size={14} /></a></div>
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
              <EntryView
                id={open}
                {version}
                {admin}
                appAsks={(a) => byApp.has(a)}
                {back}
                {mark}
                {title}
                onopen={go}
                onchange={() => load()}
                onedit={(entry) => (form = { entry })}
                ongone={() => (onnavigate("/knowledge"), load())}
                onconnect={(e) => ((connecting = { id: e.id, title: bare(e.title) }), (wanted = ""), (connectFailed = null))}
              />
            {/key}
          {/if}
        </aside>
      {:else if hits}
        <aside class="dsec entry" aria-label="Found">
          <div class="ch"><span class="ct"><Icon name="search" /><h2>Found</h2></span><button type="button" class="lk" aria-label="Clear the search" onclick={() => (q = "")}><Icon name="x" size={14} /></button></div>
          {#if inApps.length}
            <h3 class="lg-d">In your apps right now</h3>
            {#each inApps as f, i (i)}
              <Row title={f.title} note={f.note} href={f.href} away>
                {#snippet lead()}{@render mark(f.app, undefined, 32)}{/snippet}
              </Row>
            {/each}
            <h3 class="lg-d">Written down</h3>
          {/if}
          <div class="ds-b first" role="status"><b>{told}</b>{#if inApps.length}<span class="vh">{plural(inApps.length, "match", "matches")} in your apps</span>{/if}</div>
          {#each hits as e, i (e.id)}
            {#if e.similar && i > 0 && !hits[i - 1]?.similar}<h3 class="lg-d">Means something similar</h3>{/if}
            <Row title={bare(e.title)} note={e.snippet || title(groupOf(e))} href="/knowledge/{e.id}">
              {#snippet lead()}{@render mark(e.app, e.kind, 32)}{/snippet}
            </Row>
          {/each}
          {#if silent.length}<p class="small">{andList(silent)} did not answer just now, so what is in there is missing here.</p>{/if}
          {#if !hits.length}<p class="small">Try other words, or write it down yourself.</p><div class="pact"><button type="button" class="b" onclick={() => (form = {})}>Share something</button></div>{/if}
        </aside>
      {/if}
    </div>
    {#if groups.length}<div class="src" role="group" aria-label="Where it comes from">
      <span class="cap2">Where it comes from</span>
      {#each groups as g (g.key)}
        <button type="button" aria-pressed={selected === hubId(g.key)} onclick={() => pick(selected === hubId(g.key) ? "" : hubId(g.key))}>{@render mark(g.key.startsWith("/") ? undefined : g.key, g.key === "/guide" ? "guide" : undefined, 20)}{title(g.key)}<small>{g.count}</small></button>
      {/each}
    </div>{/if}
  </div>
{/if}

{#if graph}
  <div class="dgrid">
    <Section wide icon="team" title="Newest" statement={newestRows[0] ? `Last shared ${ago(newestRows[0].updatedAt)}` : "Nothing shared yet"}>
      <div class="papers">
        {#each newestRows as e, i (e.id)}
          <a class="paper" href="/knowledge/{e.id}" style:--i={i}>
            <span class="pf">{@render mark(e.app, e.kind, 22)}{title(groupOf(e))}</span>
            <b>{e.title}</b>
            <small>{ago(e.updatedAt)}{e.mine ? ", yours" : ""}</small>
          </a>
        {/each}
        <button type="button" class="paper new" onclick={() => (form = {})}><Icon name="plus" size={18} /><b>Share something</b></button>
      </div>
    </Section>
    {#if admin && sources.length}
      <Section wide icon="apps" title="Your apps" statement={off === sources.length ? "Nobody finds what is in your apps yet" : off ? `${plural(off, "app")} still ${off === 1 ? "keeps" : "keep"} what ${off === 1 ? "it knows" : "they know"} to ${off === 1 ? "itself" : "themselves"}` : "Everything in your apps is found"} caption={off ? "Bring one in, and everyone who may open it finds what is in it, by asking. It is only read, and you can take it out again." : ""}>
        <div class="srcs">
          {#each everyApp ? sources : sources.slice(0, FEW) as { a, on } (a.name)}
            <a class="src1" class:on href="/apps/{encodeURIComponent(a.name)}#knowledge">{@render mark(a.name, undefined, 40)}<span><b>{title(a.name)}</b><small>{on ? "In it" : a.firstSignIn.pending ? "Only admins would find it until it is set up" : a.groups.length ? `Only ${andList(groupNames(a.groups))} would find it` : "Everyone would find it"}</small></span><em>{on ? "Open" : "Bring it in"}</em></a>
          {/each}
        </div>
        {#if sources.length > FEW && !everyApp}<div class="pact"><button type="button" class="lk" onclick={() => (everyApp = true)}>{plural(sources.length - FEW, "more app")} ›</button></div>{/if}
      </Section>
    {/if}
    <AskBand title="Questions about what is shared?" placeholder="What do you want to know?" about="/knowledge" suggest={["How does the search find things?", "Who can read what I share?"]} />
  </div>
{/if}

{#if choosing && search}
  <Finding
    bind:search
    onclose={() => {
      choosing = false;
      version++;
      if (location.hash === "#/search") history.replaceState(history.state, "", location.pathname);
    }}
  />
{/if}
{#if form}
  <Share {me} {apps} {appsFailed} entry={form.entry} onclose={() => (form = null)} onsaved={saved} />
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
    box-shadow: inset 0 0 0 1px var(--edge);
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
  .space {
    margin-top: var(--s3);
  }
  .kgrid {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s3);
  }
  .kgrid.open {
    grid-template-columns: minmax(0, 1fr) minmax(0, 420px);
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
  .info.quiet {
    background: none;
    backdrop-filter: none;
    box-shadow: none;
    color: var(--mute);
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
    max-height: 620px;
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
  .of {
    padding-bottom: 0;
  }
  .src {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-top: var(--s3);
  }
  .src .cap2 {
    flex-basis: 100%;
    margin-bottom: 2px;
  }
  .src button {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    height: 32px;
    padding: 0 12px 0 6px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    white-space: nowrap;
    cursor: pointer;
  }
  .src button small {
    font-size: var(--t-cap);
    font-weight: 400;
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .src button:hover,
  .src button[aria-pressed="true"] {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .srcs {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
    gap: var(--s2);
    margin-top: var(--s4);
  }
  .src1 {
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  .src1:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .src1 b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .src1 small {
    display: block;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .src1 em {
    font-size: var(--t-sm);
    font-style: normal;
    color: var(--link);
  }
  .papers {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
    gap: var(--s3);
    margin-top: var(--s4);
  }
  .paper {
    display: flex;
    flex-direction: column;
    min-height: 124px;
    padding: 16px;
    border: 0;
    /* A sheet with one corner turned. */
    border-radius: var(--r-md) var(--r-md) var(--r-md) 0;
    background: linear-gradient(45deg, var(--surface) 13px, var(--bg-page) 13.5px);
    color: inherit;
    font: inherit;
    text-align: left;
    text-decoration: none;
    cursor: pointer;
    transition: translate var(--d2) var(--ease);
  }
  .paper:hover,
  .paper:focus-visible {
    translate: 0 -3px;
  }
  .paper b {
    margin: 12px 0 8px;
    font-size: var(--t-body);
    font-weight: 600;
    line-height: 1.3;
    letter-spacing: var(--tr-s);
    text-wrap: balance;
    overflow-wrap: anywhere;
  }
  .paper small {
    margin-top: auto;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .paper.new {
    border-radius: var(--r-md);
    background: none;
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .pf {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-cap);
    color: var(--t2);
  }
  @media (prefers-reduced-motion: no-preference) {
    .paper {
      animation: rise 0.4s calc(var(--i, 5) * 50ms) var(--ease) backwards;
    }
  }
  @container sheet (max-width: 900px) {
    .kgrid.open {
      grid-template-columns: minmax(0, 1fr);
    }
    /* Under each other, what was opened comes first. */
    .kgrid > .entry {
      order: -1;
    }
  }
  @media (max-width: 720px) {
    .info {
      position: static;
      max-width: none;
    }
    .src {
      flex-wrap: nowrap;
      overflow-x: auto;
      margin-right: calc(var(--s4) * -1);
      padding: 2px var(--s4) 2px 2px;
      scrollbar-width: none;
    }
    .src .cap2 {
      flex-basis: auto;
      white-space: nowrap;
    }
    .paper {
      min-height: 112px;
    }
    .paper:nth-child(n + 4):not(.new) {
      display: none;
    }
  }
</style>
