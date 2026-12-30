<script module lang="ts">
  import { Code } from "../../shell/code.svelte";
  // One click deeper: its code comes once the page stands.
  const REQUEST = new Code(() => import("../team/Request.svelte"));
  const CHANGE = new Code(() => import("./OneChange.svelte"));
</script>

<script lang="ts">
  // Changes (E-552): what changed this week, who did it, what went wrong
  // (an agent's own mistakes in its voice), and undoing it. What waits
  // for an OK comes first; one change opens under /changes/<name>, what
  // staff asked for under /changes/requests/<id>.
  import { Whom, personName } from "../../lib/who";
  import { api, must } from "../../lib/api/client";
  import { calls } from "../../lib/apps";
  import { parts } from "../../lib/api/parts";
  import type { components } from "../../lib/api/schema";
  import { ended, headline, isUpdate, named, titled, type Change } from "../../lib/change";
  import { csv, download } from "../../lib/csv";
  import { logoKeys, mark } from "../../lib/logos";
  import { olderChanges } from "../../lib/older.svelte";
  import { upToDate } from "../../lib/visit.svelte";
  import { wholeChange } from "../../lib/wholechange.svelte";
  import { initials } from "../../lib/team";
  import { plural } from "../../lib/text";
  import { byDay, clock24 } from "../../lib/time";
  import { isNote, notesOf, planned, type Note, type Plan } from "../../lib/planned";
  import { word, Word } from "../../lib/soul";
  import { AREAS, areas, atNight, byAgent, lower, oops, thisWeek, undoable, week, type Area } from "../../lib/weeklog";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { soon } from "../../shell/code.svelte";
  import { dots } from "../../shell/dots.svelte";
  import { inbox, whole } from "../../shell/inbox.svelte";
  import Part from "../../shell/Part.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Tracks, { type TrackDay, type Piece } from "../../ds/viz/Tracks.svelte";
  import type { PageProps } from "../page";
  import Waiting from "./Waiting.svelte";
  import Reading from "../../ds/page/Waiting.svelte";

  type App = components["schemas"]["App"];
  type Task = components["schemas"]["Task"];
  type Req = components["schemas"]["Request"];
  type Entry = Change | Note;

  let { admin, role, open, onnavigate }: PageProps = $props();

  let changes = $state<Change[] | null>(null);
  let apps = $state<App[]>([]);
  let titles = $state<Map<string, string>>(new Map());
  let tasks = $state<Task[]>([]);
  let requests = $state<Req[]>([]);
  let catalog = $state<components["schemas"]["CatalogEntry"][]>([]);
  let win = $state<components["schemas"]["UpdateSettings"]>();
  let pending = $state<components["schemas"]["PendingUpdate"][]>([]);
  let nodes = $state<components["schemas"]["Node"][]>([]);
  let actions = $state<components["schemas"]["Action"][]>([]);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);
  // Counts the reloads; the page of one request reads it anew with each.
  let loads = $state(0);

  // cell-mail is the own mail server, whose store a restore brings back (E-276).
  const MAIL: readonly [string, string] = ["cell-mail", "Mailboxes"];
  // What a person misses when it did not load.
  const PART = { tasks: "what the agents worked on", asked: "what staff asked for", catalog: "the catalog", window: "when updates run", updates: "the next updates", nodes: "the machines", locked: "who was locked out" };
  async function load(from = api) {
    try {
      // Everything starts at once; the list shows as soon as it and the apps are in, the rest joins.
      const cp = from.GET("/v0/changes").then(must), ap = from.GET("/v0/apps").then(must);
      // Receipts and what staff asked for are for admins (internal/api/routes.go).
      const held = inbox.load().then(() => true, () => false);
      const asking = admin ? from.GET("/v0/requests") : undefined;
      const rest = parts({
        tasks: admin ? from.GET("/v0/tasks").then(must) : undefined,
        asked: asking?.then(must),
        catalog: from.GET("/v0/catalog").then(must),
        // What is planned (E-567): the update window, the machines, and who was locked out (admins and auditors read the action record).
        window: from.GET("/v0/update-settings").then(must),
        updates: from.GET("/v0/updates").then(must),
        nodes: from.GET("/v0/nodes").then(must),
        locked: admin || role === "auditor" ? from.GET("/v0/actions", { params: { query: { since: new Date(Date.now() - 7 * 864e5).toISOString(), limit: 1000 } } }).then(must) : undefined,
      });
      // The head counts what staff asked for too, and not what is put off: it waits for both rather than say a number it takes back.
      const [c, a, r] = await Promise.all([cp, ap, asking?.catch(() => undefined), inbox.read ? undefined : held]);
      requests = r?.data ?? requests;
      titles = new Map([MAIL, ...apart(a)]);
      changes = [...c].sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      apps = a;
      failed = null;
      const { got, missed: lost } = await rest;
      catalog = got.catalog ?? [];
      win = got.window;
      pending = got.updates ?? [];
      nodes = got.nodes ?? [];
      actions = got.locked?.actions ?? [];
      titles = new Map([MAIL, ...catalog.map((e) => [e.name, e.title] as const), ...apart(a)]);
      tasks = got.tasks ?? [];
      requests = got.asked ?? [];
      missed = [...lost.map((k) => PART[k]), ...((await held) ? [] : ["what is put off"])];
      failed = null;
      loads++;
    } catch (e) {
      failed = e;
    }
  }
  // Two of the same product: each by what it is for, or nobody can tell them apart.
  const apart = (a: App[]) => {
    const c = calls(a), twice = (x: App) => a.some((y) => y !== x && (y.title || y.name) === (x.title || x.name));
    return a.map((x) => [x.name, twice(x) ? c.short(x.name) : x.title || x.name] as const);
  };
  soon(() => changes, REQUEST, CHANGE);
  $effect.pre(() => {
    if (open) void (open.startsWith("requests/") ? REQUEST : CHANGE).bring();
  });
  upToDate(load, { every: 30000, on: true });

  const title = (app: string) => titles.get(app) ?? app;
  const byName = $derived(new Map(apps.map((a) => [a.name, a])));
  const who = (c: Change) => Whom(c.requester.name, c.requester.kind);
  const full = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

  // What waits: the changes this person decides, and what staff asked for.
  const waiting = $derived((changes ?? []).filter((c) => c.phase === "WaitingForApproval"));
  const mine = $derived(waiting.filter((c) => c.mayDecide));
  const wanted = $derived(requests.filter((r) => r.waits));
  const theirs = $derived(waiting.filter((c) => !c.mayDecide).length);
  $effect(() => dots.set("/changes", asks ? "wait" : undefined));

  // The week, as Start's tile counts it.
  const weekly = $derived(changes ? thisWeek(changes) : []);
  // Locks and unlocks of people stand in the week beside the changes (E-567).
  const notes = $derived(notesOf(actions));
  const entries = $derived<Entry[]>([...weekly, ...notes].sort((x, y) => y.createdAt.localeCompare(x.createdAt)));
  const plans = $derived(planned({ apps, changes: changes ?? [], window: win, nodes, updates: pending }));
  const wrong = $derived(weekly.filter((c) => c.phase === "Failed" || c.phase === "RolledBack").length);
  const back = $derived(admin ? weekly.filter(undoable).length : 0);
  // The newest one that goes back; its page says what that means before it does.
  const lastUndo = $derived(admin ? weekly.find(undoable) : undefined);
  const off = $derived(new Set(inbox.later.map((i) => i.id)));
  const asks = $derived(mine.filter((c) => !off.has(`change:${c.name}`)).length + wanted.filter((r) => !off.has(`request:${r.id}`)).length);
  const head = $derived.by(() => {
    if (!changes) return { title: "Reading the changes …", sub: "" };
    const n = weekly.length;
    const did = n ? `${[`${plural(n, "change")} this week`, wrong && `${word(wrong)} did not work out`, back && `${back} can be undone`].filter(Boolean).join(", ")}.` : "";
    const more = [theirs && `${theirs === 1 ? "One waits" : `${theirs} wait`} for an admin.`];
    return {
      title: asks ? `${Word(asks)} ${asks === 1 ? "thing waits" : "things wait"} for your approval.` : !n ? "Nothing changed this week." : wrong ? (wrong * 3 <= n ? "Most of it went well." : wrong === n ? (n === 1 ? "The change did not work out." : "No change worked out.") : wrong === 1 ? "One change did not work out." : `${Word(wrong)} changes did not work out.`) : "Every change went well.",
      sub: [did, ...more].filter(Boolean).join(" "),
    };
  });
  // Planned updates and the like that all do the same harmless thing: one yes for all (each names its app as seen, E-247).
  const bulk = $derived(mine.filter((c) => !off.has(`change:${c.name}`) && c.risk !== "high" && isUpdate(c)));
  const offers = $derived.by((): (Offer | null | undefined | false)[] => {
    return [
      bulk.length > 1 && {
        key: `bulk/${bulk.map((c) => c.name).join()}`,
        say: `${Word(bulk.length)} updates wait for the same approval.`,
        why: `${new Intl.ListFormat("en").format(bulk.map((c) => title(c.app)))}. Each backs up first and goes back by itself if the app does not come up.`,
        yes: bulk.length === 2 ? "Approve both" : `Approve all ${word(bulk.length)}`,
        run: async () => {
          const list = [...bulk];
          try {
            for (const c of list) must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
          } finally {
            await load(); // a retry asks only for what is left
          }
          return { said: `Good. I take ${list.length === 2 ? "both" : `all ${word(list.length)}`} one after the other.` };
        },
      },
    ];
  });

  // Who, which area and which day: the week's table is the filter, and fades what it leaves out.
  let whoView = $state<"all" | "ag" | "pp">("all");
  let area = $state<Area | "">("");
  let picked = $state("");
  /** The one app picked in the week. */
  let only = $state("");
  let full7 = $state(false);
  let opened = $state<string[]>([]);
  const areasOf = (x: Entry) => (isNote(x) ? x.areas : areas(x));
  const hit = (c: Entry) => (whoView === "all" || byAgent(c) === (whoView === "ag")) && (!area || areasOf(c).includes(area)) && (!only || pieceOf(c) === only);
  const planHit = (p: Plan) => (whoView === "all" || p.agent === (whoView === "ag")) && (!area || p.areas.includes(area)) && (!only || pieceOf(p) === only);
  const shownPlans = $derived(plans.filter(planHit));
  /** Planned work shows its next few; the rest opens with a click. */
  const PLANS = 3;
  const PLAN_ICON: Record<Plan["kind"], IconName> = { update: "up", backup: "backup", test: "shield", machine: "server" };
  const when = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "short", hour: "2-digit", minute: "2-digit" });
  const AREA_ICON: Record<Area, IconName> = { apps: "apps", access: "key", backup: "backup", sec: "shield", store: "server" };
  const ofWho = (agent: boolean) => whoView === "all" || agent === (whoView === "ag");
  const failedOne = (x: Entry) => !isNote(x) && (x.phase === "Failed" || x.phase === "RolledBack");
  // The app a change is about, or the area where it is about none.
  const pieceOf = (x: Entry | Plan) => ("kind" in x ? (x.app ?? `area/${x.areas[0] ?? "apps"}`) : isNote(x) ? `area/${x.areas[0] ?? "access"}` : x.app);
  function pieces(list: (Entry | Plan)[]): Piece[] {
    const by = new Map<string, Piece>();
    for (const x of list) {
      const key = pieceOf(x), a = byName.get(key), k = key.startsWith("area/") ? (key.slice(5) as Area) : undefined;
      const p = by.get(key) ?? { key, title: k ? AREAS.find(([v]) => v === k)![1] : "kind" in x || isNote(x) ? title(key) : titled(x, title(key)), ...("assistantOf" in x && x.assistantOf ? { face: true } : k ? { icon: AREA_ICON[k] } : key === "cell-mail" ? { icon: "mail" as const } : { mark: mark(logoKeys(a ?? { name: key })) }), n: 0, bad: 0 };
      p.n++;
      if (!("kind" in x) && failedOne(x)) p.bad++;
      by.set(key, p);
    }
    return [...by.values()].sort((x, y) => y.n - x.n);
  }
  const pile = $derived.by((): TrackDay[] => {
    const days = week(entries.filter((c) => !area || areasOf(c).includes(area))), ahead = plans.filter((p) => !area || p.areas.includes(area));
    return [
      ...days.map((d) => ({ key: d.key, label: d.label, title: d.title, today: d.today, agents: pieces(d.items.filter(byAgent)), people: pieces(d.items.filter((x) => !byAgent(x))) })),
      ...(ahead.length ? [{ key: "plan", label: "Planned", title: "Planned", plan: true, agents: pieces(ahead.filter((p) => p.agent)), people: pieces(ahead.filter((p) => !p.agent)) }] : []),
    ];
  });
  // Without the locks of people, as the headline counts.
  const counted = $derived(weekly.filter((c) => !area || areasOf(c).includes(area)));
  const sums = $derived({ agents: counted.filter(byAgent).length, people: counted.filter((c) => !byAgent(c)).length, bad: counted.filter((c) => failedOne(c) && ofWho(byAgent(c))).length });
  const present = $derived(AREAS.filter(([k]) => !k || entries.some((c) => areasOf(c).includes(k)) || plans.some((p) => p.areas.includes(k))));
  const filtering = $derived(whoView !== "all" || !!area);
  const groups = $derived.by(() => {
    // What waits for this person stands at the top already.
    const all = byDay(entries.filter((c) => hit(c) && !(!isNote(c) && c.phase === "WaitingForApproval" && c.mayDecide)), (c) => c.createdAt);
    if (picked === "plan") return [];
    if (picked) return all.filter((g) => g.key === picked);
    return full7 || filtering ? all : all.slice(0, 2);
  });
  const past = olderChanges(7 * 864e5);
  const now = $derived(new Map((changes ?? []).map((c) => [c.name, c])));
  const old = $derived(byDay(past.rows.map((c) => now.get(c.name) ?? c).filter((c) => !weekly.includes(c) && hit(c)), (c) => c.createdAt));
  const night = $derived(atNight(weekly));
  const showPlan = $derived(picked === "" || picked === "plan");
  const lede = $derived.by(() => {
    const what = whoView === "ag" ? "What agents changed" : whoView === "pp" ? "What people changed" : "What changed";
    if (area) return `${AREAS.find(([k]) => k === area)![1]}: ${lower(what)}`;
    if (whoView === "all" && night.all && night.night * 2 > night.all) return "The agents work at night, you by day";
    return what;
  });
  // A day with many changes shows a few, then opens to all.
  const SHOWN = 4;

  // Deciding and taking back right here; the plan and its edits on the change's page.
  type Said = { text: string; tone: "ok" | "mute" };
  let said = $state<Record<string, Said>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let busy = $state("");
  async function act(key: string, run: () => Promise<Said>) {
    busy = key;
    delete tried[key];
    try {
      said[key] = await run();
      await load();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      busy = "";
    }
  }
  // What this person put off, here and on Start: it comes back by itself, or now.
  const put = $derived(inbox.later.filter((i) => i.kind === "change" || i.kind === "request"));
  async function bring(id: string) {
    busy = id;
    delete tried[id];
    try {
      await inbox.putOff(id);
    } catch (e) {
      tried[id] = { error: e, again: () => bring(id) };
    } finally {
      busy = "";
    }
  }
  // Undo (E-221): a new change that puts back what this one replaced, with a backup first.
  const undo = (c: Change, go = false) =>
    act(c.name, async () => {
      const u = must(await api.POST("/v0/changes/{name}/undo", { params: { path: { name: c.name } } }));
      if (go) onnavigate(`/changes/${encodeURIComponent(u.name)}`);
      return { text: "Undoing it", tone: "ok" };
    });
  function exportCsv() {
    const rows = [...weekly.filter(hit), ...old.flatMap((g) => g.items)];
    download(
      `changes-${new Date().toISOString().slice(0, 10)}.csv`,
      csv([
        ["change", "app", "action", "what", "requester", "decided by", "decision", "risk", "asked", "finished", "ended", "reason"],
        ...rows.map((c) => [c.name, c.app, c.action, headline(c, title(c.app)), `${c.requester.kind}:${c.requester.name}`, c.approval.by ?? "", c.approval.decision ?? "", c.risk, c.createdAt, c.finishedAt ?? "", ended(c).label, c.reason]),
      ]),
    );
  }

  // One change, or one request.
  const request = $derived(open?.startsWith("requests/") ? open.slice("requests/".length) : undefined);
  const shown = wholeChange(() => (request ? undefined : open), () => changes && (changes.find((c) => c.name === open) ?? null));
  const current = $derived(shown.change);
  const status = (c: Change) => {
    if (c.phase === "WaitingForApproval") return { text: c.mayDecide ? "Waits for you" : "Waits for an admin", tone: "warn" };
    const e = ended(c);
    return e.tone === "ok" ? null : { text: e.label, tone: e.tone === "none" ? "mute" : "warn" };
  };
</script>

{#snippet up()}<a class="lk up" href="/changes"><Icon name="back" size={14} />All changes</a>{/snippet}

<!-- What it touched, and who did it on its corner; a mistake is the agent speaking. -->
{#snippet lead(c: Change, sorry: boolean)}
  {#if sorry}<span class="ld"><Mascot mood="sorry" size={28} /></span>
  {:else}
    <span class="ld app">
      {#if c.app === "cell-mail"}<span class="mt neu"><Icon name="mail" /></span>{:else}<AppIcon title={titled(c, title(c.app))} face={!!c.assistantOf} mark={mark(logoKeys(byName.get(c.app) ?? { name: c.app }))} size={32} />{/if}
      <span class="by" role="img" aria-label={who(c)} title={who(c)}>{#if byAgent(c)}<Mascot mood="neutral" size={16} />{:else}<i data-i={initials(personName(c.requester.name))}></i>{/if}</span>
    </span>
  {/if}
{/snippet}

{#snippet failure(key: string, inset: boolean)}
  {@const t = tried[key]}
  {#if t}<div class:tfail={inset}><Failure error={t.error} onretry={t.again} /></div>{/if}
{/snippet}

{#snippet row(c: Change)}
  {@const o = oops(c, changes ?? [], tasks, title(c.app))}
  {@const s = said[c.name]}
  {@const st = status(c)}
  <div class="prow" class:sorry={!!o} role="group" aria-label={o ? o.says : named(c, title(c.app))}>
    {@render lead(c, !!o)}
    <a class="nm" href="/changes/{encodeURIComponent(c.name)}">
      {o ? o.says : named(c, title(c.app))}
      {#if o}<small>{o.note}</small>{:else if !byAgent(c)}<small>{who(c)}</small>{/if}
    </a>
    <span class="tr">
      {#if s}<Ok text={s.text} />
      {:else}
        {#if st}<span class="st {st.tone}">{st.text}</span>{/if}
        {#if admin && undoable(c)}<button class="b" disabled={busy === c.name} onclick={() => undo(c)}><Icon name="undo" size={14} />Undo</button>{/if}
      {/if}
      <time datetime={c.createdAt} title={full(c.createdAt)}>{clock24(c.createdAt)}</time>
    </span>
  </div>
  {@render failure(c.name, true)}
{/snippet}

{#snippet note(n: Note)}
  <div class="prow">
    <span class="ld"><span class="fa" data-i={initials(personName(n.requester.name))}></span></span>
    <span class="nm" title={n.note}>{n.title}</span>
    <span class="tr"><time datetime={n.createdAt} title={full(n.createdAt)}>{clock24(n.createdAt)}</time></span>
  </div>
{/snippet}

{#snippet plan_(p: Plan)}
  {@const a = p.app ? byName.get(p.app) : undefined}
  <div class="prow plan">
    <span class="ld app">{#if a}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={32} />{:else}<span class="mt neu"><Icon name={PLAN_ICON[p.kind]} /></span>{/if}</span>
    <a class="nm" href={p.href} title={p.note}>{p.title}</a>
    <span class="tr"><time datetime={p.at} title={full(p.at)}>{when(p.at)}</time></span>
  </div>
{/snippet}

{#snippet day_(g: { key: string; day: string; items: Entry[] })}
  {@const all = opened.includes(g.key) || g.items.length <= SHOWN + 1}
  <h3 class="lg-d">{g.day}</h3>
  {#each all ? g.items : g.items.slice(0, SHOWN) as c (c.name)}{#if isNote(c)}{@render note(c)}{:else}{@render row(c)}{/if}{/each}
  {#if !all}
    {@const rest = g.items.slice(SHOWN)}
    <div class="pline0 more"><button class="lk" onclick={() => (opened = [...opened, g.key])}>{plural(rest.length, "more change")} this day{rest.filter(byAgent).length === rest.length ? ", all by agents" : ""}</button></div>
  {/if}
{/snippet}

{#if request}
  <Head title="A request">{@render up()}</Head>
  <div class="dwrap deep"><div class="dsec">{#key request}<Part of={REQUEST}>{#snippet children(P)}<P id={request} apps={byName} seen={loads} {admin} onchange={() => load()} />{/snippet}</Part>{/key}</div></div>
{:else if open}
  {#if current}
    {@const c = current}
    <Part of={CHANGE}>{#snippet children(P)}<P change={c} changes={changes ?? []} {tasks} app={byName.get(c.app)} {title} {admin} busy={busy === c.name} tried={tried[c.name]} {up} onundo={() => undo(c, true)} ondecided={() => load()} />{/snippet}</Part>
  {:else if failed}
    <Unread what="this change" error={failed} onretry={() => load()} />
  {:else if shown.none}
    <Head title="I cannot find this change." sub="The link is old, or it was never made.">{@render up()}</Head>
  {:else}
    <Reading title="Looking at this change" />
  {/if}
{:else}
  {#if changes}
    <Head title={head.title} sub={head.sub} dot={asks ? "wait" : wrong ? "warn" : ""} about="Changes" />
  {:else if !failed}
    <Reading title="Looking at your changes" />
  {/if}
  {#if failed}<Unread what="your changes" error={failed} stale={!!changes} onretry={() => load()} />{/if}
  {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={() => load()}>Try again</button></p>{/if}

  {#if changes}
    <Front>
      {#snippet side()}
        <Waiting changes={mine} requests={wanted} {title} onload={() => load()} />
            <Offers {offers} about="Changes" />
      {/snippet}
      {#snippet asks()}
        <AskBand
          title="Want something undone?"
          placeholder="What should go back?"
          about="/changes"
          deeds={[
            !!lastUndo && { icon: "undo", label: "Undo the last change", href: `/changes/${encodeURIComponent(lastUndo.name)}` },
            { icon: "clock", label: "When updates run", href: "/updates" },
            { icon: "files", label: "Export as a record", go: exportCsv },
          ]}
          suggest={["What did you change last night?", "What went wrong this week?"]}
        />
      {/snippet}
      {#if !phone.current}
        <section class="dsec week">
          <div class="ch"><span class="ct"><Icon name="log" /><h2>{lede}</h2></span><Seg bind:value={whoView} options={[["all", "All"], ["ag", "Agents"], ["pp", "People"]]} label="Who made it" /></div>
          <Tracks days={pile} {sums} day={picked} piece={only} who={whoView} onpick={(d, p) => ((picked = d), (only = p))} label="What was changed, by day and by whom" />
        </section>
      {/if}
    </Front>
    <div class="dwrap list">
        <div class="dsec">
          {#if phone.current}<div class="ds-b first"><b role="heading" aria-level="2">{lede}</b></div><Seg bind:value={whoView} options={[["all", "All"], ["ag", "Agents"], ["pp", "People"]]} label="Who made it" />{/if}
          {#if present.length > 2}
            <div class="fchips" role="group" aria-label="Area">
              {#each present as [k, t] (k)}<button type="button" class:on={area === k} aria-pressed={area === k} onclick={() => (area = k)}>{t}</button>{/each}
            </div>
          {/if}
          <div class="rail">
            {#if showPlan && shownPlans.length}
              {@const few = picked === "plan" || full7 || filtering ? shownPlans : shownPlans.slice(0, PLANS)}
              <h3 class="lg-d">Planned</h3>
              {#each few as p (p.key)}{@render plan_(p)}{/each}
              {#if few.length < shownPlans.length}<div class="pline0 more"><button class="lk" onclick={() => (picked = "plan")}>{shownPlans.length - few.length} more planned</button></div>{/if}
            {/if}
            {#each groups as g (g.key)}{@render day_(g)}{/each}
            {#if !groups.length && !(showPlan && shownPlans.length)}<p class="small lg-m">{entries.length ? "Nothing here matches." : "Nothing changed in the last seven days."}</p>{/if}
            {#each old as g (g.key)}{@render day_(g)}{/each}
          </div>
          <p class="small lg-m">
            {#if picked || only || (area && !phone.current)}<button class="lk" onclick={() => ((picked = ""), (only = ""), (area = ""))}>Show everything</button>
            {:else if !full7 && !filtering && byDay(weekly, (c) => c.createdAt).length > 2}<button class="lk" onclick={() => (full7 = true)}>Show the whole week</button>
            {:else if past.end}That is everything.
            {:else}<button class="lk" disabled={past.busy} onclick={past.more}>{past.busy ? "Loading …" : "Show older changes"}</button>{/if}
          </p>
          {#if past.failed}<Failure error={past.failed} doing="loading older changes" onretry={past.more} />{/if}
        </div>
    </div>
    <div class="dgrid">
      {#if put.length}
        <Section wide icon="log" title="Put off" statement="{Word(put.length)} {put.length === 1 ? 'waits' : 'wait'} for later">
          {#each put as i (i.id)}
            <div class="prow">
              <span class="ld">{#if i.by.kind === "agent"}<Mascot mood="neutral" size={28} />{:else}<span class="fa" data-i={initials(i.by.name)}></span>{/if}</span>
              <a class="nm" href={whole(i)}>{i.title}<small>Comes back {i.later ? when(i.later) : "soon"}</small></a>
              <span class="tr"><button class="b" disabled={busy === i.id} onclick={() => bring(i.id)}>Show it now</button></span>
            </div>
            {@render failure(i.id, true)}
          {/each}
        </Section>
      {/if}
    </div>
  {/if}
{/if}

<style>
  .week {
    display: flex;
    flex-direction: column;
  }
  .list {
    margin-top: var(--s3);
  }
  .of {
    padding-bottom: 0;
    margin-bottom: 0;
  }
  .up {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin-top: var(--s3);
    font-size: var(--t-sm);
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
  .deep .dsec {
    padding: var(--s5);
  }
  .prow a.nm {
    color: inherit;
    text-decoration: none;
  }
  .prow a.nm:hover {
    color: var(--link);
  }
  .ld {
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--surface);
  }
  .rail .ld {
    box-shadow: 0 0 0 4px var(--surface);
  }
  .ld.app {
    position: relative;
    border-radius: 9px;
  }
  .by {
    position: absolute;
    right: -6px;
    bottom: -6px;
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    background: var(--bg-page);
    box-shadow: 0 0 0 2px var(--surface);
    font-size: 9px;
    font-weight: 600;
    color: var(--ink);
  }
  .rail .nm small {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--ink);
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .sorry .nm {
    color: var(--ink);
  }
  .st {
    font-size: var(--t-cap);
    font-weight: 500;
    white-space: nowrap;
  }
  .st.ok {
    color: var(--ok);
  }
  .st.warn {
    color: var(--warn-ink);
  }
  .st.bad {
    color: var(--bad);
  }
  .st.mute {
    color: var(--mute);
  }
  .tr .b {
    gap: 6px;
  }
  .tfail {
    padding: 0 0 8px 44px;
  }
  .more {
    padding: 6px 0 4px 44px;
  }
  .more .lk {
    white-space: normal;
    text-align: start;
  }
  .fchips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: var(--s4) 0 var(--s1);
  }
  .fchips button {
    height: 28px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    display: inline-flex;
    align-items: center;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--t2);
    background: var(--bg-page);
    white-space: nowrap;
    transition:
      background var(--d1) var(--ease),
      color var(--d1) var(--ease);
  }
  .fchips button:hover {
    color: var(--ink);
  }
  .fchips button.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  @container sec (max-width: 520px) {
    .prow .tr time,
    .prow .tr:not(:has(:not(time))) {
      display: none;
    }
  }
  @media (max-width: 720px) {
    .fchips {
      flex-wrap: nowrap;
      margin-inline: calc(-1 * var(--s4));
      padding-inline: var(--s4);
      overflow-x: auto;
      scrollbar-width: none;
    }
    .fchips > * {
      flex: none;
    }
  }
</style>
