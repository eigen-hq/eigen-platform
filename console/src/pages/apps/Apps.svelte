<script lang="ts">
  // Your apps (E-552, E-577): does each app run, and the way in. The apps
  // lie there as on a phone, the most used first; what waits on one comes
  // before them, what could go or pause is a proposal. Each opens its own
  // page, /apps/<name>; the rest of the page answers how much they are
  // used, what failed this week and what people run for themselves.
  import { untrack } from "svelte";
  import { api, isForbidden, must, type Api } from "../../lib/api/client";
  import { each } from "../../lib/api/parts";
  import type { components } from "../../lib/api/schema";
  import { misfits } from "../../lib/adapted";
  import { ask } from "../../shell/ask.svelte";
  import { appsHead, appsWith, byUse, hardlyUsed, lastWeek, outage, perDay, workOn } from "../../lib/apps";
  import { ended, goes, headline, obj, open as isOpen, safety, type Change } from "../../lib/change";
  import { called } from "../deploy/words";
  import { andList, deployState, ended as deployEnded, type Deploy } from "../../lib/deploy";
  import { mb } from "../../lib/container";
  import { downSaid, isDown } from "../../lib/home";
  import { drawn, logoKeys, mark } from "../../lib/logos";
  import { upToDate } from "../../lib/visit.svelte";
  import { plural } from "../../lib/text";
  import { plain } from "../../lib/prose";
  import { ago } from "../../lib/time";
  import { lower } from "../../lib/weeklog";
  import Failure from "../../lib/ui/Failure.svelte";
  import { soon } from "../../shell/code.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import First from "../../ds/page/First.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import More from "../../ds/page/More.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import OwnApps from "./list/Own.svelte";
  import Table from "./list/Table.svelte";
  import UseCard from "./list/Use.svelte";
  import Wall from "./list/Wall.svelte";
  import Week from "./list/Week.svelte";
  import Yours from "./list/Yours.svelte";
  import type { PageProps } from "../page";
  import AddOwn, { FORM } from "./AddOwn.svelte";
  import Page from "../../shell/Page.svelte";
  import { ONE_APP } from "./one";
  import Fence from "../../ds/page/Fence.svelte";
  import { phone } from "../../ds/phone.svelte";
  import { FIRST_APPS } from "../../lib/firstapps";

  type S = components["schemas"];
  type App = S["App"];
  type Use = S["MappedApp"]["use"];

  let props: PageProps = $props();
  const admin = $derived(props.admin);

  let apps = $state<App[] | null>(null);
  let changes = $state<Change[]>([]);
  let given = $state<S["Task"][]>([]);
  const tasks = $derived(ask.atWork(given));
  let map = $state<S["CapabilityMap"]>();
  let deploys = $state<Deploy[]>([]);
  let own = $state<S["OwnApps"]>();
  let failed = $state<unknown>(null);
  // Parts that could not be read for another reason than the person's rights.
  let missed = $state<string[]>([]);

  async function load(from: Api = api) {
    try {
      // Each part only for who may read it (the routes in internal/api/routes.go); all start at once.
      const parts = [
        ["agents", admin, async () => (given = must(await from.GET("/v0/tasks")))],
        ["use", admin, async () => (map = must(await from.GET("/v0/capabilities")))],
        ["deploys", admin, async () => (deploys = must(await from.GET("/v0/deploys")))],
        ["people's own apps", admin, async () => (own = must(await from.GET("/v0/own-apps")))],
      ] as const;
      const rest = each(parts);
      const [a, c] = await Promise.all([from.GET("/v0/apps").then(must).then((a) => (void drawn(a.map(markOf)), a)), from.GET("/v0/changes").then(must)]);
      const lost = await rest;
      apps = a;
      changes = c.sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      missed = lost;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }

  // The last seven days of each app, read once: requests a day and how
  // long the checks from outside could not open it. What could not be read
  // is read again with the next load. Admins only (E-63).
  let week = $state<Record<string, { use: number[]; down: number[] }>>({});
  let weekMissed = $state(false);
  let weekWait = $state(untrack(() => props.admin));
  $effect(() => {
    if (!admin || !apps) return;
    const list = apps;
    const want = untrack(() => list.filter((a) => !(a.name in week)).map((a) => a.name));
    const shut = want.length ? api.GET("/v0/actions", { params: { query: { broke: true, since: lastWeek() } } }).then((r) => r.data?.actions, () => undefined) : undefined;
    const logos = drawn(untrack(() => list.map(markOf)));
    const read = want.map((name) => {
      week[name] = { use: [], down: [] };
      // The logos stand on the page at once, these figures one click deeper: they wait for the logos.
      return logos
        .then(() => api.GET("/v0/apps/{name}/usage", { params: { path: { name }, query: { range: "7d", figures: "requests,available" } } }))
        .then(must)
        .then(
          async (u) => {
            week[name] = { use: perDay(u), down: outage(u, Date.now(), await shut) };
          },
          (e: unknown) => void (!isForbidden(e) && delete week[name]),
        );
    });
    void Promise.all(read).then(() => {
      weekMissed = list.some((a) => !(a.name in week));
      weekWait = false;
    });
  });

  soon(() => apps, FORM);
  upToDate(load, { every: 15000, on: true, tasks: true, when: () => !props.open });

  const title = (a: App) => a.title || a.name;
  const titleOf = (name: string) => apps?.find((a) => a.name === name)?.title || name;
  const markOf = (a: App) => mark(logoKeys(a));
  const useOf = $derived(new Map((map?.apps ?? []).map((m) => [m.app, m.use] as [string, Use])));
  const lie = $derived(byUse(apps ?? [], useOf));
  const head = $derived(apps ? appsHead(apps, tasks, title, admin, ask.brain) : null);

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
  const hurt = $derived(cut.length + down.length);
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

  $effect(() => void (!props.open && dots.set("/apps", cut.length || down.length ? "bad" : waiting.length ? "wait" : head?.acting ? "warn" : undefined)));

  // Icons or a list, as the person last chose, and what they look for.
  let view = $state<"cards" | "list">(localStorage.getItem("apps.view") === "list" ? "list" : "cards");
  $effect(() => localStorage.setItem("apps.view", view));
  let find = $state("");
  const found = $derived(appsWith(lie, find));

  // Pause an app nobody needs, start it again (E-569).
  async function setPaused(a: App, on: boolean) {
    must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: a.name } }, body: { patch: { paused: on } } }));
    load();
  }
  const idle = $derived(lie.filter((a) => a.phase !== "Paused" && useOf.has(a.name) && hardlyUsed(useOf.get(a.name)!)).length);
  const pauseOpen = (a: App) => changes.some((c) => c.app === a.name && c.action === "update" && isOpen(c) && "paused" in obj(c.patch));

  // What could be less: the app hardly anyone opens that holds the most
  // memory, and two apps for one job.
  const offers = $derived.by((): (Offer | null | undefined | false)[] => {
    if (!admin || !apps) return [];
    const idle = apps
      .flatMap((a) => {
        const u = useOf.get(a.name);
        return u && hardlyUsed(u) && a.phase === "Ready" && !a.owner && !a.copyOf && !a.cutOff && !pauseOpen(a) ? [{ a, u }] : [];
      })
      .sort((x, y) => (y.u.memory ?? 0) - (x.u.memory ?? 0))[0];
    const twice = map?.overlaps[0];
    const job = twice && map?.capabilities.find((c) => c.id === twice.capabilities[0])?.title;
    return [
      idle && {
        key: `pause/${idle.a.name}`,
        say: `${idle.u.signedIn ? "Hardly anyone" : "Nobody"} uses ${title(idle.a)}.`,
        why: `${idle.u.memory ? `A pause frees ${mb(idle.u.memory)}.` : "It can rest."} Its data stays.`,
        yes: "Pause it",
        run: async () => {
          await setPaused(idle.a, true);
          return { said: `${title(idle.a)} goes to sleep. Nothing of it is lost.`, undo: () => setPaused(idle.a, false) };
        },
      },
      twice && {
        key: `twice/${twice.keep}/${twice.others.map((o) => o.app).join("+")}`,
        say: `I would keep ${titleOf(twice.keep)} for ${job?.toLowerCase() ?? "this job"}.`,
        why: `${andList(twice.others.map((o) => titleOf(o.app)))} ${twice.others.length === 1 ? "does" : "do"} the same.`,
        yes: "See why",
        href: "/jobs",
      },
    ];
  });

  // Outages in the last seven days, from the checks that open each app as people do.
  const known = $derived((apps ?? []).filter((a) => week[a.name]?.down.length));
  const outDays = $derived(
    Array.from({ length: 7 }, (_, i) => ({
      label: i === 6 ? "Today" : new Date(Date.now() - (6 - i) * 864e5).toLocaleDateString("en", { weekday: "short" }),
      out: known
        .filter((a) => week[a.name]!.down[i]! > 0)
        .map((a) => ({ title: title(a), mark: markOf(a), href: `/apps/${encodeURIComponent(a.name)}`, s: week[a.name]!.down[i]! }))
        .sort((x, y) => y.s - x.s),
    })),
  );
  // A quiet week is only said of one the cell was there for.
  const wholeWeek = $derived(known.some((a) => Date.now() - Date.parse(useOf.get(a.name)?.installedAt ?? "") > 7 * 864e5));
  const outApps = $derived(known.filter((a) => week[a.name]!.down.some((x) => x > 0)).length);

  // Whether the card on their use shows, so the last card fills its row.
  const used = $derived([...useOf.values()].some((u) => u.signedIn !== undefined));

  const first = (t: string) => (/^(.{24,}?[.:;])\s/.exec(t)?.[1]!.replace(/[:;]$/, ".") ?? t).replace(/\s*\([^)]*\)/g, "");

  const newest = $derived(changes.find((c) => c.app));
  // Three here; the rest wait one click away.
  let all = $state(false);
  let adding = $state(false);
  let owning = $state(false);
</script>

{#if props.open}
  {#key props.open}<Page of={ONE_APP}>{#snippet children(P)}<P {...props} name={props.open!.split("/")[0]!} />{/snippet}</Page>{/key}
{:else if failed && !apps}
  <Unread what="your apps" error={failed} onretry={() => load()} />
{:else if !apps || !head}
  <Waiting title="Looking at your apps" />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} dot={head.dot} about="Apps" />
  {#if missed.length || weekMissed}<p class="missed">I could not read everything just now ({[...missed, ...(weekMissed ? ["the last seven days"] : [])].join(", ")}). <button class="lk" onclick={() => load()}>Try again</button></p>{/if}

  {#if !admin && hurt}<div class="dwrap dtop"><section class="dsec"><Fence>{@render broken(99)}</Fence></section></div>{/if}

  <Front>
    {#snippet side()}
      {#if needs}
        <Need>
          <!-- Three here, what is broken first; the rest one click away. -->
          {#if admin}{@render broken(all ? 99 : 3)}{/if}
          {#each waiting.slice(0, all ? 99 : Math.max(0, 3 - hurt)) as c (c.name)}
            {@const s = said[c.name]}
            <Row icon="todo" title={headline(c, titleOf(c.app))} note={goes(c) || first(plain(c.reason || safety(c)))} href={s?.word ? `/changes/${encodeURIComponent(c.name)}` : undefined}>
              {#snippet trail()}
                {#if s?.word}<span class="okm"><Icon name="check" size={14} />{s.word}</span>
                {:else}
                  <button class="b p" disabled={busy === c.name} onclick={() => decide(c, true)}>Approve</button>
                  <button class="b" disabled={busy === c.name} onclick={() => decide(c, false)}>Decline</button>
                  <a class="lk" href="/changes/{encodeURIComponent(c.name)}">Details</a>
                {/if}
              {/snippet}
            </Row>
            {#if s?.error}<Failure error={s.error} doing="deciding on {headline(c, titleOf(c.app)).toLowerCase()}" onretry={() => (delete said[c.name])} />{/if}
          {/each}
          {#each misfit.slice(0, all ? 99 : Math.max(0, 3 - hurt - waiting.length)) as a (a.name)}
            <Row title="Your changes to {title(a)} need a look" note={a.adapted!.line} href="/apps/{encodeURIComponent(a.name)}#changes">
              {#snippet lead()}<AppIcon title={title(a)} mark={markOf(a)} size={32} />{/snippet}
              {#snippet trail()}<span class="lk">See why ›</span>{/snippet}
            </Row>
          {/each}
          {#if needs > 3 && !all}<p class="small lg-m"><button type="button" class="lk" onclick={() => (all = true)}>{plural(needs - 3, "more thing waits", "more things wait")} ›</button></p>{/if}
        </Need>
      {/if}
        {#if !phone.current}<Offers {offers} about="Apps" />{/if}
    {/snippet}
    {#snippet asks()}{#if apps}
      {#if !apps.length && admin}<AskBand title="Not sure what you need?" placeholder="What does your company do?" about="Apps" suggest={["We need shared files and calendars", "Which app fits for invoices?"]} />
      {:else}<AskBand
          title="Something not working?"
          placeholder="What is not working, or what do you need?"
          about="Apps"
          deeds={admin ? [
            { icon: "plus", label: "New app", href: "/catalog" },
            { icon: "tools", label: "Your own app", go: () => (adding = true) },
            { icon: "backup", label: "Restore something", href: "/backups" },
          ] : []}
          suggest={["Why is an app slow today?", "Which app fits for invoices?"]}
        />{/if}{/if}
    {/snippet}
    {#if !apps.length && !arriving.length}
      <First
        stops={[
          { key: "pick", title: admin ? "You pick an app" : "An admin picks an app", note: "for files, invoices, chat, passwords", marks: FIRST_APPS.map((a) => ({ title: a.title, mark: mark([a.logo]) })) },
          { key: "set", title: "I set it up", note: "in a few minutes, in your cell", icon: "tools", empty: true },
          { key: "run", title: "Everyone signs in", note: "one account for all of them", icon: "team", empty: true },
          { key: "care", title: "I look after it", note: "updates, backups, repairs", icon: "shield", empty: true },
        ]}
        label="{admin ? "You pick" : "An admin picks"} an app, I set it up, everyone signs in with one account, and I look after it from then on."
        title={admin ? "What does your company need first?" : "Your apps will stand here"}
        why={admin ? "" : "An admin adds the first one."}
      >{#if admin}<div class="start"><a class="b p" href="/catalog">Find an app</a><button type="button" class="b" onclick={() => (adding = true)}>Bring your own</button></div>{/if}</First>
    {:else}
    <section class="dsec wide" class:open={phone.current}><Fence>
      {#if phone.current}{#if apps.length > 6}{@render search()}{/if}{:else}
      <div class="ch bar">
        <span class="ct"><Icon name="apps" /><h2>{plural(apps.length, "app")}{#if map && apps.length > 1}, most used first{/if}</h2></span>
        <span class="br">
          {#if apps.length > 6}{@render search()}{/if}
          {#if apps.length}<Seg bind:value={view} options={[["cards", "Icons"], ["list", "List"]]} label="Show as" />{/if}
        </span>
      </div>
      {/if}
      {#if view === "list" && !phone.current && apps.length}
        <Table apps={found} {tasks} use={useOf} {week} />
        {#if admin && arriving.length}<p class="more">{#each arriving as d (d.name)}<a class="lk" href="/deploys/{encodeURIComponent(d.name)}">{called(d)}: {lower(deployState(d).label)} ›</a>{/each}</p>{/if}
      {:else}
        <Wall apps={lie} {tasks} use={useOf} {week} {arriving} {find} {admin} />
      {/if}
    </Fence></section>
    {/if}
  </Front>
  <div class="dgrid">
    {#if phone.current}<Offers {offers} about="Apps" />{/if}

    {#snippet usePart()}
    {#if used}<UseCard apps={lie} use={useOf} {admin} changing={pauseOpen} onpause={setPaused} />{/if}
    {/snippet}

    {#if apps.length}
      <More
        title="More"
        wide
        lines={[
          used && { key: "use", icon: "team", name: "Who uses what", is: idle ? `${idle} hardly used` : "all in use", body: usePart, wide: true },
          (weekWait || (known.length > 0 && (outApps > 0 || wholeWeek))) && { key: "outages", icon: "sec", name: "Outages this week", is: weekWait ? "…" : outApps ? plural(outApps, "app") : "none", tone: outApps ? "warn" : undefined, body: weekWait ? undefined : outages },
          admin && { key: "jobs", icon: "todo", name: "What they do", is: map?.overlaps.length ? `${plural(map.overlaps.length, "job")} twice` : "each job once", href: "/jobs" },
          adaptedApps.length > 0 && { key: "yours", icon: "wrench", name: "With your changes", is: plural(adaptedApps.length, "app"), body: yours },
          !!own?.apps.length && { key: "own", icon: "user", name: "People's own apps", is: plural(own.apps.length, "app"), go: () => (owning = true) },
          admin && { key: "installs", icon: "clock", name: "Installs", is: arriving.length ? `${arriving.length} under way` : "none under way", href: "/deploys" },
        ]}
      />
    {/if}

    {#if newest}<Last text="Last here: {headline(newest, titleOf(newest.app))}, {ended(newest).label.toLowerCase()}, {ago(newest.createdAt)}" label="your apps" changes={changes.filter((c) => c.app)} title={titleOf} {admin} onundone={() => load()} />{/if}
  </div>
{/if}

{#snippet search()}<label class="find"><Icon name="search" size={14} /><input type="search" bind:value={find} placeholder="Find an app" aria-label="Find an app by its name or what it is for" autocomplete="off" spellcheck="false" onkeydown={(e) => e.key === "Enter" && found[0] && props.onnavigate(`/apps/${encodeURIComponent(found[0].name)}`)} /></label>{/snippet}
{#snippet outages()}<Week days={outDays} />{/snippet}
{#snippet yours()}<Yours apps={adaptedApps} />{/snippet}

{#snippet broken(n: number)}
  {#each cut.slice(0, n) as a (a.name)}
    <Row title="{title(a)} is disconnected from the network" note="Its data is untouched" href={admin ? "/malware" : `/apps/${encodeURIComponent(a.name)}`}>
      {#snippet lead()}<AppIcon title={title(a)} mark={markOf(a)} state="need" size={32} />{/snippet}
      {#snippet trail()}<span class="lk">{admin ? "See what to do" : "Open"} ›</span>{/snippet}
    </Row>
  {/each}
  {#each down.slice(0, Math.max(0, n - cut.length)) as a (a.name)}
    <Row title={downSaid(a, title(a)).slice(0, -1)} href="/apps/{encodeURIComponent(a.name)}">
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
  .start {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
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
  .bar,
  .br {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2) var(--s4);
  }
  .bar {
    justify-content: space-between;
    height: auto;
  }
  .find {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 200px;
    height: 32px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--mute);
    box-shadow: inset 0 0 0 1px var(--edge);
  }
  .find:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .find input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    outline: 0;
    font-size: var(--t-sm);
    color: var(--ink);
  }
  .find input::-webkit-search-cancel-button {
    display: none;
  }
  .more {
    display: flex;
    flex-wrap: wrap;
    gap: 4px var(--s5);
    margin: var(--s4) 0 0;
    font-size: var(--t-sm);
  }
  @media (max-width: 720px) {
    .find {
      width: 100%;
      height: 48px;
      background: var(--surface);
    }
    .find input {
      font-size: var(--t-body);
    }
    /* The apps lie on the page itself, as on the phone around it. */
    .dsec.open {
      padding: 0;
      background: none;
    }
  }
</style>
