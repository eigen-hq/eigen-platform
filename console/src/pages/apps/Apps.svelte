<script lang="ts">
  // Your apps (E-552): does each app run, how much is it used, and the way
  // in. What waits on an app comes first; each card opens the app's own
  // page, the arrow opens the app itself. /apps/<name> is that page.
  import { untrack } from "svelte";
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { misfits, standing } from "../../lib/adapted";
  import MalwareLine from "./list/Malware.svelte";
  import { appsHead, hardlyUsed, outage, pausedLine, pauseMeans, perDay, purposeName, took, useLine, workOn } from "../../lib/apps";
  import { ended, headline, obj, open as isOpen, safety, type Change } from "../../lib/change";
  import { deployState, ended as deployEnded, given, type Deploy } from "../../lib/deploy";
  import { appState, isDown } from "../../lib/home";
  import { mb } from "../../lib/container";
  import { follow } from "../../lib/live";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Outages from "../../ds/viz/Outages.svelte";
  import People from "../../ds/viz/People.svelte";
  import Pulse from "../../ds/viz/Pulse.svelte";
  import OwnApps from "./list/Own.svelte";
  import { appBadge } from "../start";
  import type { PageProps } from "../page";
  import AddOwn from "./AddOwn.svelte";
  import AppDetail from "./AppDetail.svelte";

  type S = components["schemas"];
  type App = S["App"];
  type Use = S["MappedApp"]["use"];

  let props: PageProps = $props();
  const admin = $derived(props.admin);

  let apps = $state<App[] | null>(null);
  let changes = $state<Change[]>([]);
  let tasks = $state<S["Task"][]>([]);
  let map = $state<S["CapabilityMap"]>();
  let deploys = $state<Deploy[]>([]);
  let own = $state<S["OwnApps"]>();
  let failed = $state<unknown>(null);
  // Parts that could not be read for another reason than the person's rights.
  let missed = $state<string[]>([]);

  const absent = (e: unknown) => e instanceof ApiError && e.problem.code === "forbidden";
  async function load() {
    try {
      const [a, c] = await Promise.all([api.GET("/v0/apps").then(must), api.GET("/v0/changes").then(must)]);
      // Each part only for who may read it (the routes in server.go).
      const parts = [
        ["agents", admin, async () => (tasks = must(await api.GET("/v0/tasks")))],
        ["use", admin, async () => (map = must(await api.GET("/v0/capabilities")))],
        ["deploys", admin, async () => (deploys = must(await api.GET("/v0/deploys")))],
        ["people's own apps", admin, async () => (own = must(await api.GET("/v0/own-apps")))],
      ] as const;
      const got = await Promise.allSettled(parts.map(([, on, run]) => (on ? run() : Promise.resolve())));
      // Paused ones last, as they rest (E-569).
      apps = a.sort((x, y) => Number(x.phase === "Paused") - Number(y.phase === "Paused") || (x.title || x.name).localeCompare(y.title || y.name));
      changes = c.sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      missed = got.flatMap((r, i) => (r.status === "rejected" && !absent(r.reason) ? [parts[i]![0]] : []));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }

  // The last seven days of each app, read once: requests a day and how
  // long the checks from outside could not open it. Admins only (E-63).
  let week = $state<Record<string, { use: number[]; down: number[] }>>({});
  let weekMissed = $state(false);
  $effect(() => {
    if (!admin || !apps) return;
    const list = apps;
    const want = untrack(() => list.filter((a) => !(a.name in week)).map((a) => a.name));
    for (const name of want) {
      week[name] = { use: [], down: [] };
      api
        .GET("/v0/apps/{name}/usage", { params: { path: { name }, query: { range: "7d" } } })
        .then(must)
        .then(
          (u) => (week[name] = { use: perDay(u), down: outage(u) }),
          (e: unknown) => !absent(e) && (weekMissed = true),
        );
    }
  });

  $effect(() => {
    if (props.open) return;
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
      true,
    );
    return () => (clearInterval(t), clearTimeout(soon), reload.stop(), stop());
  });

  const title = (a: App) => a.title || a.name;
  const titleOf = (name: string) => apps?.find((a) => a.name === name)?.title || name;
  const markOf = (a: App) => mark(logoKeys(a));
  const host = (url?: string) => url?.replace(/^https?:\/\//, "").replace(/\/$/, "") ?? "";
  const useOf = $derived(new Map((map?.apps ?? []).map((m) => [m.app, m.use] as [string, Use])));
  const head = $derived(apps ? appsHead(apps, tasks, title, admin) : null);

  // Deploys on their way, and the ones that failed in the last day, while their app is not here.
  const arriving = $derived(
    deploys.filter((d) => {
      if (apps?.some((a) => a.uid && (a.uid === d.appUID || a.uid === d.start?.appUID))) return false;
      return !deployEnded(d) || (d.stage === "Failed" && Date.now() - Date.parse(d.history?.at(-1)?.at ?? d.createdAt) < 864e5);
    }),
  );

  // What waits on an app: what only a person decides, then what is broken.
  type Said = { word: string; error?: unknown };
  let said = $state<Record<string, Said>>({});
  let busy = $state("");
  const waiting = $derived(changes.filter((c) => c.app && c.phase === "WaitingForApproval" && c.mayDecide));
  const cut = $derived((apps ?? []).filter((a) => a.cutOff));
  const down = $derived((apps ?? []).filter((a) => !a.cutOff && isDown(a) && !workOn(tasks, a.name)));
  const adaptedApps = $derived((apps ?? []).filter((a) => a.adapted).sort((x, y) => Number(misfits(y.adapted!.state)) - Number(misfits(x.adapted!.state)) || y.adapted!.behind - x.adapted!.behind));
  const misfit = $derived(admin ? (apps ?? []).filter((a) => a.adapted && misfits(a.adapted.state)) : []);
  // Only what the reader can decide waits for them; the rest are facts.
  const needs = $derived(waiting.length + (admin ? cut.length + down.length + misfit.length : 0));
  async function decide(c: Change, yes: boolean) {
    busy = c.name;
    try {
      // An approval names the app as the decider saw it (E-247).
      if (yes) must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
      else must(await api.POST("/v0/changes/{name}/reject", { params: { path: { name: c.name } } }));
      said[c.name] = { word: yes ? "Approved" : "Declined" };
      load();
    } catch (e) {
      said[c.name] = { word: "", error: e };
    } finally {
      busy = "";
    }
  }

  $effect(() => void (!props.open && dots.set("/apps", cut.length || down.length || waiting.length ? "bad" : head?.acting ? "warn" : undefined)));

  // Cards or a list, as the person last chose.
  let view = $state<"cards" | "list">(localStorage.getItem("apps.view") === "list" ? "list" : "cards");
  $effect(() => localStorage.setItem("apps.view", view));

  // Use over 30 days, from most to fewest, for admins.
  const used = $derived(
    (apps ?? [])
      .flatMap((a) => {
        const u = useOf.get(a.name);
        return u?.signedIn === undefined ? [] : [{ a, u, n: u.signedIn }];
      })
      .sort((x, y) => y.n - x.n || title(x.a).localeCompare(title(y.a))),
  );
  const few = $derived(used.filter((x) => hardlyUsed(x.u) && x.a.phase !== "Paused"));
  const paused = $derived((apps ?? []).filter((a) => a.phase === "Paused"));
  const useSays = $derived(
    [paused.length && `${paused.length === 1 ? "One app is" : `${paused.length} apps are`} paused`, few.length && `${few.length === 1 ? "one" : few.length} hardly anyone uses`]
      .filter(Boolean)
      .join(", ")
      .replace(/^o/, "O") || "Every app is in use",
  );

  // Pause an app nobody needs, start it again (E-569): the admin's click
  // is the approval, as on the app's page.
  let asking = $state("");
  let pauseFailed = $state<Record<string, unknown>>({});
  async function setPaused(a: App, on: boolean) {
    asking = "";
    delete pauseFailed[a.name];
    try {
      const c = must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: a.name } }, body: { patch: { paused: on } } }));
      must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
      load();
    } catch (e) {
      pauseFailed[a.name] = e;
    }
  }
  const pauseOpen = (a: App) => changes.some((c) => c.app === a.name && c.action === "update" && isOpen(c) && "paused" in obj(c.patch));
  const overlaps = $derived(map?.overlaps.length ?? 0);

  // Outages in the last seven days, from the checks that open each app as people do.
  const known = $derived((apps ?? []).filter((a) => week[a.name]?.down.length));
  const outDays = $derived(
    Array.from({ length: 7 }, (_, i) => {
      const hit = known.filter((a) => week[a.name]!.down[i]! > 0);
      const when = i === 6 ? "Today" : i === 5 ? "Yesterday" : `${6 - i} days ago`;
      return { bad: hit.length > 0, title: `${when}: ${hit.length ? hit.map(title).join(", ") : "every app answered"}` };
    }),
  );
  const outApps = $derived(known.map((a) => ({ a, s: week[a.name]!.down.reduce((n, x) => n + x, 0), last: week[a.name]!.down.findLastIndex((x) => x > 0) })).filter((x) => x.s > 0).sort((x, y) => y.s - x.s));

  // The cards in the map's groups, by an app's first job (admins read the
  // map); in each, what needs someone or the agent works on first, paused last.
  const rank = (a: App) => {
    const b = appBadge(a, tasks);
    return b === "need" ? 0 : b === "work" || b === "new" ? 1 : a.phase === "Paused" ? 3 : 2;
  };
  const groups = $derived.by(() => {
    const sorted = [...(apps ?? [])].sort((x, y) => rank(x) - rank(y));
    if (!map) return [{ title: "", apps: sorted }];
    const of = new Map<string, string>(map.capabilities.map((c) => [c.id, c.group]));
    const groupOf = (a: App) => of.get(a.purpose?.capabilities[0]?.capability ?? "") ?? "";
    const named = map.groups.map((g) => ({ title: g.title, apps: sorted.filter((a) => groupOf(a) === g.id) }));
    const rest = sorted.filter((a) => !map!.groups.some((g) => g.id === groupOf(a)));
    const shown = [...named, { title: "More", apps: rest }].filter((g) => g.apps.length);
    return shown.length ? shown : [{ title: "", apps: [] }];
  });
  const groupSays = (l: App[]) => {
    const b = l.map((a) => appBadge(a, tasks));
    const need = b.filter((x) => x === "need").length;
    const sl = l.filter((a) => a.phase === "Paused").length;
    if (need) return `${need} ${need === 1 ? "needs" : "need"} you`;
    if (b.some((x) => x === "work" || x === "new")) return "The agent is at work";
    return sl ? `${l.length - sl} running, ${sl} paused` : "All running";
  };
  // A change in a few words: a command line stays under Details.
  const first = (t: string) => (/^(.{24,}?[.:;])\s/.exec(t)?.[1]!.replace(/[:;]$/, ".") ?? t).replace(/\s*\([^)]*\)/g, "");
  const short = (c: Change) => (c.action === "command" ? `Run a command in ${titleOf(c.app)}` : c.action === "direct" ? `Reach the data of ${titleOf(c.app)} directly` : headline(c, titleOf(c.app)));

  const newest = $derived(changes.find((c) => c.app));
  let adding = $state(false);
  let owning = $state(false);
</script>

{#if props.open}
  {#key props.open}<AppDetail {...props} name={props.open.split("/")[0]!} />{/key}
{:else if failed && !apps}
  <Head title="Your apps" />
  <div class="dwrap dtop"><Failure error={failed} doing="reading your apps" onretry={load} /></div>
{:else if !apps || !head}
  <Head title="Looking at your apps …" />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} dot={head.dot} about="Apps" />
  {#if missed.length || weekMissed}<p class="missed">I could not read everything just now ({[...missed, ...(weekMissed ? ["the last seven days"] : [])].join(", ")}). <button class="lk" onclick={load}>Try again</button></p>{/if}

  {#if needs}
    <Need>
      <!-- Three here; the rest wait under Changes, one click away. -->
      {#each waiting.slice(0, 3) as c (c.name)}
        {@const s = said[c.name]}
        <Row icon="todo" title="{short(c)}?" note={first(c.reason || safety(c))} href={s?.word ? `/changes/${encodeURIComponent(c.name)}` : undefined}>
          {#snippet trail()}
            {#if s?.word}<span class="okm"><Icon name="check" size={14} />{s.word}</span>
            {:else}
              <button class="b p" disabled={busy === c.name} onclick={() => decide(c, true)}>Yes</button>
              <button class="b" disabled={busy === c.name} onclick={() => decide(c, false)}>No</button>
              <a class="lk" href="/changes/{encodeURIComponent(c.name)}">Details</a>
            {/if}
          {/snippet}
        </Row>
        {#if s?.error}<Failure error={s.error} doing="deciding on {headline(c, titleOf(c.app)).toLowerCase()}" onretry={() => (delete said[c.name])} />{/if}
      {/each}
      {#if waiting.length > 3}<p class="small lg-m"><a class="lk" href="/changes">{plural(waiting.length - 3, "more change waits", "more changes wait")} under Changes ›</a></p>{/if}
      {#if admin}{@render broken()}{/if}
      {#each misfit as a (a.name)}
        <Row title="Your changes to {title(a)} need a look" note={a.adapted!.line} href="/apps/{encodeURIComponent(a.name)}#changes">
          {#snippet lead()}<AppIcon title={title(a)} mark={markOf(a)} size={32} />{/snippet}
          {#snippet trail()}<span class="lk">See why ›</span>{/snippet}
        </Row>
      {/each}
    </Need>
  {/if}
  {#if !admin && cut.length + down.length}<section class="dsec">{@render broken()}</section>{/if}

  <div class="dh">
    <span class="ct"><Icon name="apps" /><span>{plural(apps.length, "app")}</span></span>
    <span class="dh-r">{#if props.admin && apps.length}<a class="lk" href="/jobs">What they do ›</a>{/if}{#if apps.length}<Seg bind:value={view} options={[["cards", "Cards"], ["list", "List"]]} label="Show as" />{/if}</span>
  </div>

  {#snippet go(a: App, hold = false)}
    {#if a.url && !a.cutOff && a.phase !== "Paused"}<a class="pa-o" href={a.url} target="_blank" rel="noopener noreferrer" aria-label="Open {title(a)}" title="Open {title(a)}"><Icon name="go" size={13} /></a>{:else if hold}<span></span>{/if}
  {/snippet}
  {#snippet state(a: App, badge: string)}
    {@const s = appState(a)}
    {#if badge === "work"}<span class="cflag warn"><i></i><span>The agent is repairing it</span></span>
    {:else if badge === "new"}<span class="cflag warn"><i></i><span>The agent is setting it up</span></span>
    {:else}<span class="zs {s.tone}"><i></i>{s.label}</span>{/if}
  {/snippet}

  {#snippet card(a: App, i: number)}
        {@const badge = appBadge(a, tasks)}
        {@const p = purposeName(a.purpose?.capabilities, a.usedFor)}
        {@const line = useLine(useOf.get(a.name))}
        <div class="cw pa" class:warn={badge === "work" || badge === "new"} class:bad={badge === "need"} style:--i={i}>
          <div class="pa-t">
            <AppIcon title={title(a)} mark={markOf(a)} state={badge} size={44} />
            <span class="pa-n"><a class="ov" href="/apps/{encodeURIComponent(a.name)}"><b>{p || title(a)}</b></a><small>{p ? title(a) : host(a.url) || a.version}{a.owner ? ` · ${a.owner}'s own` : ""}</small></span>
            {@render go(a)}
          </div>
          <div class="pa-b">
            {#if badge || appState(a).tone !== "ok" || !line}{@render state(a, badge)}{:else}<span class="pz">{line}</span>{/if}
            {#if week[a.name]?.use.length}<Pulse days={week[a.name]!.use} label="{title(a)}: requests on each of the last seven days" />{/if}
          </div>
        </div>
  {/snippet}

  {#if view === "cards" || !apps.length}
    {#each groups as g, gi (g.title)}
    {#if groups.length > 1}<div class="dh gp"><span class="ct"><span>{g.title}</span></span><span class="dh-n">{groupSays(g.apps)}</span></div>{/if}
    <div class="pgrid">
      {#each g.apps as a, i (a.name)}{@render card(a, i)}{/each}
      {#if gi === groups.length - 1}
      {#each arriving as d (d.name)}
        {@const s = deployState(d)}
        <div class="cw pa" class:warn={s.tone !== "bad"} class:bad={s.tone === "bad"}>
          <div class="pa-t">
            <span class="mt neu big"><Icon name="tools" /></span>
            <span class="pa-n"><a class="ov" href="/deploys/{encodeURIComponent(d.name)}"><b>{d.start?.name ?? d.proposedName ?? d.name}</b></a><small>{given(d)}</small></span>
          </div>
          <div class="pa-b"><span class="cflag {s.tone === 'bad' ? 'bad' : 'warn'}"><i></i><span>{s.label}</span></span><span class="pz">{ago(d.createdAt)}</span></div>
        </div>
      {/each}
      {#if admin}
        <Ghost title="New app" sub="Pick one from the catalog" href="/catalog" />
        <Ghost title="Your own app" sub="From a link, an image or its files" onclick={() => (adding = true)} />
      {/if}
      {/if}
    </div>
    {/each}
  {:else}
    <div class="dwrap">
      <div class="dsec ptab">
        <div class="th"><span></span><span>App</span><span>State</span><span class="q1">Address</span><span class="q2">Version</span><span class="q3">Memory</span><span class="q4">7 days</span><span></span></div>
        {#each groups.flatMap((g) => g.apps) as a (a.name)}
          {@const badge = appBadge(a, tasks)}
          {@const p = purposeName(a.purpose?.capabilities, a.usedFor)}
          {@const u = useOf.get(a.name)}
          <div class="r">
            <AppIcon title={title(a)} mark={markOf(a)} state={badge} size={32} />
            <span class="nm"><a class="ov" href="/apps/{encodeURIComponent(a.name)}"><b>{p || title(a)}</b></a><small>{p ? title(a) : a.name}</small></span>
            {@render state(a, badge)}
            <span class="q1 mu">{host(a.url) || "–"}</span>
            <span class="q2 num">{a.runningVersion || a.version}</span>
            <span class="q3 num">{u?.memory === undefined ? "–" : mb(u.memory)}</span>
            <span class="q4">{#if week[a.name]?.use.length}<Pulse days={week[a.name]!.use} label="{title(a)}: requests on each of the last seven days" />{/if}</span>
            {@render go(a, true)}
          </div>
        {/each}
      </div>
    </div>
    {#if admin}<div class="dwrap ghosts"><Ghost title="New app" sub="Pick one from the catalog" href="/catalog" /><Ghost title="Your own app" sub="From a link, an image or its files" onclick={() => (adding = true)} /></div>{/if}
  {/if}

  <div class="dgrid">
    <AskBand title="Something not working?" sub="Tell me what is stuck. I look into it and fix it if I can." placeholder="What is not working?" about="Apps" suggest={["Which apps does hardly anyone use?", "Why is an app slow today?", "Which app should we add for invoices?"]} />

    {#if used.length}
      <Section icon="team" title="Use" statement={useSays} caption="A paused app takes no memory and keeps its data.">
        <People label="People who signed in within 30 days, by app" apps={used.map((x) => ({ title: title(x.a), mark: markOf(x.a), n: x.n, low: hardlyUsed(x.u), href: `/apps/${encodeURIComponent(x.a.name)}`, note: useLine(x.u) }))} />
        {#each few as x (x.a.name)}
          <Row title={purposeName(x.a.purpose?.capabilities, x.a.usedFor) || title(x.a)} note={asking === x.a.name ? pauseMeans(title(x.a), x.u.memory) : `${title(x.a)} · ${x.u.mayOpen ? `${x.n} of ${plural(x.u.mayOpen, "person", "people")} who may open it` : useLine(x.u)}`} href="/apps/{encodeURIComponent(x.a.name)}">
            {#snippet lead()}<AppIcon title={title(x.a)} mark={markOf(x.a)} size={32} />{/snippet}
            {#snippet trail()}
              {#if asking === x.a.name}
                <button class="b p" onclick={(e) => (e.preventDefault(), setPaused(x.a, true))}>Yes, pause</button><button class="b" onclick={(e) => (e.preventDefault(), (asking = ""))}>Cancel</button>
              {:else if pauseOpen(x.a)}<span class="okm">Pausing</span>
              {:else}
                {#if admin && !x.a.owner && !x.a.copyOf && !x.a.cutOff}<button class="b" onclick={(e) => (e.preventDefault(), (asking = x.a.name))}>Pause</button>{/if}
                {#if ask.can}<button class="b" onclick={(e) => (e.preventDefault(), ask.open(`Hardly anyone uses ${title(x.a)}. Should we keep it?`, title(x.a)))}>Ask</button>{/if}
              {/if}
            {/snippet}
          </Row>
          {#if pauseFailed[x.a.name]}<Failure error={pauseFailed[x.a.name]} doing="pausing {title(x.a)}" onretry={() => setPaused(x.a, true)} />{/if}
        {/each}
        {#each paused as a (a.name)}
          <Row title={purposeName(a.purpose?.capabilities, a.usedFor) || title(a)} note="{title(a)} · {pausedLine(a.paused)}" href="/apps/{encodeURIComponent(a.name)}">
            {#snippet lead()}<AppIcon title={title(a)} mark={markOf(a)} state="sleep" size={32} />{/snippet}
            {#snippet trail()}{#if admin && !pauseOpen(a)}<button class="b p" onclick={(e) => (e.preventDefault(), setPaused(a, false))}>Start</button>{:else if pauseOpen(a)}<span class="okm">Starting</span>{/if}{/snippet}
          </Row>
          {#if pauseFailed[a.name]}<Failure error={pauseFailed[a.name]} doing="starting {title(a)}" onretry={() => setPaused(a, false)} />{/if}
        {/each}
        {#if overlaps}<Row icon="map" title="{plural(overlaps, 'job is', 'jobs are')} done by more than one app" note="The map shows which app to keep for each." href="/map" />{/if}
      </Section>
    {/if}

    {#if known.length}
      <Section icon="sec" title="Outages" statement={outApps.length ? `${outApps.length === 1 ? "One app" : `${outApps.length} apps`} had an outage this week` : "No outage in seven days"} caption="I usually notice an outage before you do and fix it myself.">
        <Outages days={outDays} label="The last seven days, today on the right: a hollow stroke is a day with an outage" />
        {#each outApps.slice(0, 4) as x (x.a.name)}
          <Row title="{title(x.a)} could not be opened" note="{took(x.s)} without answers in seven days, the last {x.last === 6 ? 'today' : x.last === 5 ? 'yesterday' : `${6 - x.last} days ago`}" href="/apps/{encodeURIComponent(x.a.name)}">
            {#snippet lead()}<AppIcon title={title(x.a)} mark={markOf(x.a)} state={appBadge(x.a, tasks)} size={32} />{/snippet}
          </Row>
        {/each}
      </Section>
    {/if}

    {#if adaptedApps.length}
      <Section icon="wrench" title="With your changes" statement="{plural(adaptedApps.length, 'app runs', 'apps run')} your own changes" caption="Each runs its project with the company's changes on top. I keep them on the project's newest version and say when the changes no longer fit.">
        {#each adaptedApps as a (a.name)}
          <Row title={title(a)} note="{standing(a.adapted!)} · {a.adapted!.line} · {a.adapted!.keeper ? `${a.adapted!.keeper} looks after them` : 'nobody looks after them yet'}" href="/apps/{encodeURIComponent(a.name)}#changes">
            {#snippet lead()}<AppIcon title={title(a)} mark={markOf(a)} state={misfits(a.adapted!.state) ? "need" : undefined} size={32} />{/snippet}
            {#snippet trail()}<span class="lk">Open ›</span>{/snippet}
          </Row>
        {/each}
      </Section>
    {/if}

    {#if admin && apps.length}
      <section class="dsec">
        <div class="ch"><span class="ct"><Icon name="shield" /><span>Checks for malware</span></span></div>
        <MalwareLine {apps} />
      </section>
    {/if}

    {#if own?.apps.length}
      <Section icon="user" title="People's own apps" statement="{plural(own.apps.length, 'app')} people run for themselves" caption="Each runs in its owner's name and reaches only what it was given.">
        {#snippet link()}<button class="lk" onclick={() => (owning = true)}>Open ›</button>{/snippet}
        {#each own.apps.slice(0, 3) as o (o.name)}
          <Row icon="user" title={o.title} note="{o.owner} · since {ago(o.since)}" href="/apps/{encodeURIComponent(o.name)}" />
        {/each}
      </Section>
    {/if}

    {#if newest}<Last text="Last here: {headline(newest, titleOf(newest.app))}, {ended(newest).label.toLowerCase()}, {ago(newest.createdAt)}" label="your apps" />{/if}
  </div>
{/if}

{#snippet broken()}
  {#each cut as a (a.name)}
    <Row title="{title(a)} is cut off from the network" note="It brought something malicious along. It reaches nothing until that is gone; its data is untouched." href={admin ? "/malware" : `/apps/${encodeURIComponent(a.name)}`}>
      {#snippet lead()}<AppIcon title={title(a)} mark={markOf(a)} state="need" size={32} />{/snippet}
      {#snippet trail()}<span class="lk">{admin ? "See what to do" : "Open"} ›</span>{/snippet}
    </Row>
  {/each}
  {#each down as a (a.name)}
    <Row title="{title(a)} is down" note={first(a.conditions.find((x) => x.type === "Ready")?.message || "It does not pass its health check.")} href="/apps/{encodeURIComponent(a.name)}">
      {#snippet lead()}<AppIcon title={title(a)} mark={markOf(a)} state="need" size={32} />{/snippet}
      {#snippet trail()}<span class="lk">Open ›</span>{/snippet}
    </Row>
  {/each}
{/snippet}

{#if adding}<AddOwn onnavigate={props.onnavigate} onclose={() => (adding = false)} />{/if}
{#if owning}
  <Sheet title="People's own apps" icon="user" wide onclose={() => (owning = false)}>
    <OwnApps />
  </Sheet>
{/if}

<style>
  .missed {
    margin: var(--s3) var(--pad) 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }

  /* An app as a card: its logo, what it is for, how it stands and its week. */
  :global(.dh.gp) + .pgrid {
    margin-top: var(--s2);
  }
  .pgrid {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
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
  .cw.bad {
    box-shadow: inset 0 0 0 1.5px var(--bad);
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
  .pa-n small,
  .nm small {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  /* The name is the card's link; it covers the whole card. */
  .ov {
    color: inherit;
    text-decoration: none;
    outline: 0;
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
  .pa-o {
    position: relative;
    z-index: 1;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    display: grid;
    place-items: center;
    color: var(--ink);
    flex: none;
    opacity: 0;
    transform: translate(-4px, 4px);
    transition: opacity var(--d2) var(--ease), transform var(--d2) var(--ease), background var(--d2) var(--ease), color var(--d2) var(--ease);
  }
  .cw:hover .pa-o,
  .r:hover .pa-o,
  .pa-o:focus-visible {
    opacity: 1;
    transform: none;
  }
  .pa-o:hover,
  .pa-o:focus-visible {
    background: var(--ink);
    color: var(--bg-page);
  }
  @media (hover: none) {
    .pa-o {
      opacity: 1;
      transform: none;
    }
  }
  .pa-b {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 12px;
    margin-top: auto;
    min-height: 20px;
  }
  .pz {
    font-size: var(--t-sm);
    color: var(--mute);
    white-space: nowrap;
    line-height: 1.35;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .mt.big {
    width: 44px;
    height: 44px;
    border-radius: var(--r-md);
    flex: none;
  }
  .zs {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
    white-space: nowrap;
    color: var(--ink);
  }
  .zs i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ok);
    flex: none;
  }
  .zs.wait i {
    background: var(--warn);
  }
  .zs.bad i {
    background: var(--bad);
  }
  .zs.none i {
    background: var(--mute);
  }
  .ghosts {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--s3);
    margin-top: var(--s3);
  }

  /* The same apps as a list, with the facts side by side. */
  .ptab {
    padding: var(--s3) var(--s5);
    --cols: 36px minmax(120px, 1.5fr) minmax(130px, 1fr) minmax(120px, 1fr) 84px 110px 52px 32px;
  }
  .th,
  .r {
    display: grid;
    grid-template-columns: var(--cols);
    gap: 16px;
    align-items: center;
  }
  .th {
    font-size: var(--t-micro);
    font-weight: 600;
    color: var(--mute);
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    height: 34px;
  }
  .r {
    position: relative;
    min-height: 54px;
    font-size: var(--t-cap);
    border-top: 1px solid var(--hl);
    margin: 0 calc(var(--s3) * -1);
    padding: 0 var(--s3);
    border-radius: var(--r-md);
    transition: background var(--d1) var(--ease);
  }
  .r:hover,
  .r:focus-within {
    background: var(--tint);
  }
  .r .ov::after {
    border-radius: var(--r-md);
  }
  .nm {
    min-width: 0;
    display: grid;
  }
  .nm b {
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    display: block;
  }
  .mu {
    color: var(--mute);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .num {
    font-variant-numeric: tabular-nums;
    color: var(--t2);
    white-space: nowrap;
  }

  @container sheet (max-width: 1249px) {
    .pgrid {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
    .ptab {
      --cols: 36px minmax(120px, 1.5fr) minmax(130px, 1fr) minmax(120px, 1fr) 84px 110px 32px;
    }
    .q4 {
      display: none;
    }
  }
  @container sheet (max-width: 999px) {
    .pgrid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .ptab {
      --cols: 36px minmax(120px, 1.5fr) minmax(130px, 1fr) 84px 32px;
    }
    .q1,
    .q3 {
      display: none;
    }
  }
  @container sheet (max-width: 859px) {
    .pgrid {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @container sheet (max-width: 560px) {
    .pgrid,
    .ghosts {
      grid-template-columns: minmax(0, 1fr);
    }
    .cw {
      flex-direction: row;
      align-items: center;
      gap: var(--s3);
    }
    .pa-t {
      flex: 1;
    }
    .pa-b {
      margin: 0;
      flex: none;
      flex-direction: column-reverse;
      align-items: flex-end;
      gap: 6px;
    }
    .pa-o {
      display: none;
    }
    .ptab {
      padding: var(--s2) var(--s4);
      --cols: 32px minmax(0, 1fr) auto;
    }
    .q2,
    .th {
      display: none;
    }
    .r .pa-o {
      display: none;
    }
  }
  @media (max-width: 720px) {
    .pgrid {
      padding: 0 var(--s4);
    }
  }
</style>
