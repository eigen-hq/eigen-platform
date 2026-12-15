<script lang="ts">
  // Changes (E-552): what changed this week, who did it, what went wrong
  // (an agent's own mistakes in its voice), and taking it back. What waits
  // for an OK comes first; one change opens under /changes/<name>, what
  // staff asked for under /changes/requests/<id>.
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { checkLine, checkState, ended, headline, onFail, people, pinOf, reading, rollbackLine, safety, trail, type Change } from "../../lib/change";
  import { csv, download } from "../../lib/csv";
  import { follow } from "../../lib/live";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { names } from "../../lib/request";
  import { plural } from "../../lib/text";
  import { ago, byDay, clock24 } from "../../lib/time";
  import { isNote, marks, notesOf, planned, type Note, type Plan } from "../../lib/planned";
  import { AREAS, areas, atNight, byAgent, oops, sentence, thisWeek, undoable, week, type Area } from "../../lib/weeklog";
  import Failure from "../../lib/ui/Failure.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import WeekClock from "../../ds/viz/WeekClock.svelte";
  import RequestPage from "../team/Request.svelte";
  import Slip from "../../views/Slip.svelte";
  import type { PageProps } from "../page";
  import { named } from "../start";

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
  let nodes = $state<components["schemas"]["Node"][]>([]);
  let actions = $state<components["schemas"]["Action"][]>([]);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);
  // Counts the reloads; the page of one request reads it anew with each.
  let loads = $state(0);

  type Part = [string, boolean, () => Promise<{ data?: unknown; error?: unknown; response: Response }>];
  async function load() {
    try {
      const [c, a] = await Promise.all([api.GET("/v0/changes").then(must), api.GET("/v0/apps").then(must)]);
      // Receipts and what staff asked for are for admins (server.go).
      const parts: Part[] = [
        ["tasks", admin, () => api.GET("/v0/tasks")],
        ["requests", admin, () => api.GET("/v0/requests")],
        ["catalog", true, () => api.GET("/v0/catalog")],
        // What is planned (E-567): the update window, the machines, and who was locked out (admins and auditors read the action record).
        ["window", true, () => api.GET("/v0/update-settings")],
        ["nodes", true, () => api.GET("/v0/nodes")],
        ["actions", admin || role === "auditor", () => api.GET("/v0/actions", { params: { query: { since: new Date(Date.now() - 7 * 864e5).toISOString(), limit: 1000 } } })],
      ];
      const got = await Promise.allSettled(parts.map(([, on, p]) => (on ? p().then(must) : Promise.resolve(undefined))));
      const lost: string[] = [];
      const v: Record<string, unknown> = {};
      got.forEach((r, i) => {
        if (r.status === "fulfilled") v[parts[i]![0]] = r.value;
        else if (!(r.reason instanceof ApiError && r.reason.problem.code === "forbidden")) lost.push(parts[i]![0]);
      });
      catalog = (v.catalog as components["schemas"]["CatalogEntry"][] | undefined) ?? [];
      win = v.window as components["schemas"]["UpdateSettings"] | undefined;
      nodes = (v.nodes as components["schemas"]["Node"][] | undefined) ?? [];
      actions = (v.actions as { actions: components["schemas"]["Action"][] } | undefined)?.actions ?? [];
      // cell-mail is the own mail server, whose store a restore brings back (E-276).
      titles = new Map([["cell-mail", "Mailboxes"], ...catalog.map((e) => [e.name, e.title] as const), ...a.map((x) => [x.name, x.title || x.name] as const)]);
      changes = [...c].sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      apps = a;
      tasks = (v.tasks as Task[] | undefined) ?? [];
      requests = (v.requests as Req[] | undefined) ?? [];
      missed = lost;
      failed = null;
      loads++;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    const reload = coalesce(load);
    reload.run();
    const t = setInterval(reload.run, 30000);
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

  const title = (app: string) => titles.get(app) ?? app;
  const byName = $derived(new Map(apps.map((a) => [a.name, a])));
  const initials = (n: string) => n.split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?";
  const who = (c: Change) => (c.requester.kind === "Agent" ? `The ${c.requester.name} agent` : c.requester.kind === "Operator" ? "The platform" : c.requester.name);
  const full = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

  // What waits: the changes this person decides, and what staff asked for.
  const waiting = $derived((changes ?? []).filter((c) => c.phase === "WaitingForApproval"));
  const wanted = $derived(requests.filter((r) => r.waits));
  const theirs = $derived(waiting.filter((c) => !c.mayDecide).length);
  $effect(() => dots.set("/changes", waiting.some((c) => c.mayDecide) || wanted.length ? "bad" : undefined));

  // The week, as Start's tile counts it.
  const weekly = $derived(changes ? thisWeek(changes) : []);
  // Locks and unlocks of people stand in the week beside the changes (E-567).
  const notes = $derived(notesOf(actions));
  const entries = $derived<Entry[]>([...weekly, ...notes].sort((x, y) => y.createdAt.localeCompare(x.createdAt)));
  const plans = $derived(planned({ apps, catalog, changes: changes ?? [], window: win, nodes }));
  const agents = $derived(weekly.filter(byAgent).length);
  const wrong = $derived(weekly.filter((c) => c.phase === "Failed" || c.phase === "RolledBack").length);
  const back = $derived(admin ? weekly.filter(undoable).length : 0);
  const head = $derived.by(() => {
    if (!changes) return { title: "Reading the changes …", sub: "" };
    const n = weekly.length;
    const parts = [
      n ? `${agents} by agents, ${n - agents} by people.` : "Nothing new since a week ago.",
      wrong && "What went wrong is here too.",
      back && `${back === 1 ? "One" : back} can be taken back.`,
      theirs && `${theirs === 1 ? "One waits" : `${theirs} wait`} for an admin.`,
    ];
    return { title: n ? `${plural(n, "change")} this week.` : "Nothing changed this week.", sub: parts.filter(Boolean).join(" ") };
  });

  // Who and which area: the picture keeps every day and fades what the filter leaves out.
  let whoView = $state<"all" | "ag" | "pp">("all");
  let area = $state<Area | "">("");
  let picked = $state("");
  let whole = $state(false);
  let older = $state(false);
  let opened = $state<string[]>([]);
  const areasOf = (x: Entry) => (isNote(x) ? x.areas : areas(x));
  const hit = (c: Entry) => (whoView === "all" || byAgent(c) === (whoView === "ag")) && (!area || areasOf(c).includes(area));
  const planHit = (p: Plan) => (whoView === "all" || p.agent === (whoView === "ag")) && (!area || p.areas.includes(area));
  const shownPlans = $derived(plans.filter(planHit));
  /** Planned work shows its next few; the rest opens with a click. */
  const PLANS = 3;
  const when = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "short", hour: "2-digit", minute: "2-digit" });
  const days = $derived(week(entries, hit, (c) => `${clock24(c.createdAt)} · ${isNote(c) ? c.title : named(c, title(c.app))}`));
  const planMarks = $derived(marks(plans, planHit, (p) => `${when(p.at)} · ${p.title}`));
  const present = $derived(AREAS.filter(([k]) => !k || entries.some((c) => areasOf(c).includes(k)) || plans.some((p) => p.areas.includes(k))));
  const filtering = $derived(whoView !== "all" || !!area);
  const groups = $derived.by(() => {
    const all = byDay(entries.filter(hit), (c) => c.createdAt);
    if (picked === "plan") return [];
    if (picked) return all.filter((g) => g.key === picked);
    return whole || filtering ? all : all.slice(0, 2);
  });
  const old = $derived(older ? byDay((changes ?? []).filter((c) => !weekly.includes(c) && hit(c)), (c) => c.createdAt) : []);
  const night = $derived(atNight(weekly));
  const showPlan = $derived(picked === "" || picked === "plan");
  const lede = $derived.by(() => {
    const what = whoView === "ag" ? "What agents changed" : whoView === "pp" ? "What people changed" : "What changed";
    if (area) return `${AREAS.find(([k]) => k === area)![1]}: ${what.toLowerCase()}`;
    if (whoView === "all" && night.all && night.night * 2 > night.all) return "The agents work at night, you by day";
    return what;
  });
  const capline = $derived(
    filtering
      ? "The picture keeps the rest of the week, faded."
      : night.all
        ? `${night.night} of the agents' ${plural(night.all, "change")} ran before 6 in the morning.`
        : "Each change shows who made it and how it ended.",
  );
  // A day with many changes shows a few, then opens to all.
  const SHOWN = 6;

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
  // An approval names the app as the decider saw it (E-247).
  const decide = (c: Change, yes: boolean) =>
    act(c.name, async () => {
      decided = [...decided, c.name];
      if (yes) must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
      else must(await api.POST("/v0/changes/{name}/reject", { params: { path: { name: c.name } } }));
      return yes ? { text: "Approved, on its way", tone: "ok" } : { text: "Declined, nothing changes", tone: "mute" };
    });
  // Undo (E-221): a new change that puts back what this one replaced, with a backup first.
  const undo = (c: Change, go = false) =>
    act(c.name, async () => {
      const u = must(await api.POST("/v0/changes/{name}/undo", { params: { path: { name: c.name } } }));
      if (go) onnavigate(`/changes/${encodeURIComponent(u.name)}`);
      return { text: "Taking it back", tone: "ok" };
    });
  // What was just decided stays in its place with the answer, until the page is left.
  let decided = $state<string[]>([]);
  const mine = $derived((changes ?? []).filter((c) => (c.phase === "WaitingForApproval" && c.mayDecide) || decided.includes(c.name)));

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
  const current = $derived(open && !request ? changes?.find((c) => c.name === open) : undefined);
  const mistake = $derived(current ? oops(current, changes ?? [], tasks, title(current.app)) : null);
  const raw = $derived(current && (current.replace ?? current.patch));
  const status = (c: Change) => {
    if (c.phase === "WaitingForApproval") return { text: c.mayDecide ? "Waits for you" : "Waits for an admin", tone: "warn" };
    const e = ended(c);
    return e.tone === "ok" ? null : { text: e.label, tone: e.tone === "bad" ? "bad" : e.tone === "wait" ? "warn" : "mute" };
  };
</script>

{#snippet lead(c: Change, sorry: boolean)}
  <span class="ld">
    {#if byAgent(c)}<Mascot mood={sorry ? "sorry" : c.phase === "Succeeded" ? "happy" : "neutral"} size={28} />
    {:else}<span class="fa">{initials(c.requester.name)}</span>{/if}
  </span>
{/snippet}

{#snippet failure(key: string, inset: boolean)}
  {@const t = tried[key]}
  {#if t}<div class:tfail={inset}><Failure error={t.error} onretry={t.again} /></div>{/if}
{/snippet}

{#snippet row(c: Change)}
  {@const o = oops(c, changes ?? [], tasks, title(c.app))}
  {@const s = said[c.name]}
  {@const st = status(c)}
  <div class="prow" class:sorry={!!o}>
    {@render lead(c, !!o)}
    <a class="nm" href="/changes/{encodeURIComponent(c.name)}">
      {o ? o.says : named(c, title(c.app))}
      <small>{o ? o.note : [who(c), sentence(c.reason)].filter(Boolean).join(": ")}</small>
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
    <span class="ld"><span class="fa">{initials(n.requester.name)}</span></span>
    <span class="nm">{n.title}<small>{n.note}</small></span>
    <span class="tr"><time datetime={n.createdAt} title={full(n.createdAt)}>{clock24(n.createdAt)}</time></span>
  </div>
{/snippet}

{#snippet plan_(p: Plan)}
  {@const a = p.app ? byName.get(p.app) : undefined}
  <div class="prow plan">
    <span class="ld">{#if a}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={28} />{:else}<span class="pring"></span>{/if}</span>
    <a class="nm" href={p.href}>{p.title}<small>{p.note}</small></a>
    <span class="tr"><time datetime={p.at} title={full(p.at)}>{when(p.at)}</time></span>
  </div>
{/snippet}

{#snippet day_(g: { key: string; day: string; items: Entry[] })}
  {@const all = opened.includes(g.key) || g.items.length <= SHOWN + 1}
  <div class="lg-d">{g.day}</div>
  {#each all ? g.items : g.items.slice(0, SHOWN) as c (c.name)}{#if isNote(c)}{@render note(c)}{:else}{@render row(c)}{/if}{/each}
  {#if !all}
    {@const rest = g.items.slice(SHOWN)}
    <div class="pline0 more"><button class="lk" onclick={() => (opened = [...opened, g.key])}>{plural(rest.length, "more change")} this day{rest.filter(byAgent).length === rest.length ? ", all by agents" : ""}</button></div>
  {/if}
{/snippet}

{#if request}
  <Head title="A request" sub="What someone in your company asked for, and what became of it."><a class="lk up" href="/changes"><Icon name="back" size={14} />All changes</a></Head>
  <div class="dwrap deep"><div class="dsec">{#key request}<RequestPage id={request} apps={byName} seen={loads} onchange={load} />{/key}</div></div>
{:else if open}
  {#if current}
    {@const c = current}
    {@const e = ended(c)}
    <Head title={named(c, title(c.app))} sub="{people(c).replace(/^./, (x) => x.toUpperCase())}, {ago(c.createdAt)}." dot={e.tone === "bad" ? "bad" : e.tone === "wait" ? "warn" : ""}><a class="lk up" href="/changes"><Icon name="back" size={14} />All changes</a></Head>
    {#if mistake}
      <div class="dwrap dtop">
        <div class="dsec oops">
          <Mascot mood="sorry" size={40} />
          <div><b>{mistake.says}.</b><span>{mistake.note}</span>{#if mistake.follow}<a class="lk" href="/changes/{encodeURIComponent(mistake.follow.name)}">See what I proposed ›</a>{/if}</div>
        </div>
      </div>
    {/if}
    {#if c.phase === "WaitingForApproval"}
      <Need title={c.mayDecide ? "Waits for you" : "Waits for an admin"}>
        {#key c.name}<div class="slip"><Slip change={c} title={title(c.app)} app={byName.get(c.app)} {admin} ondecided={load} /></div>{/key}
      </Need>
    {/if}
    <div class="dh"><span class="ct"><Icon name="log" /><span>Where it stands</span></span><span class="dh-n">{c.finishedAt ? `ended ${ago(c.finishedAt)}` : c.startedAt ? `started ${ago(c.startedAt)}` : `asked ${ago(c.createdAt)}`}</span></div>
    <div class="dgrid">
      <Section icon="check" title="Steps" statement={e.label} caption={safety(c)}>
        {#if (c.phase === "Failed" || c.phase === "RolledBack") && c.message}<Failure error={c.message} doing="the {c.action} of {title(c.app)}, change {c.name}" />{/if}
        <div class="rail">
          {#each trail(c) as s, i (i)}
            <div class="prow">
              <span class="ld step {s.state}"><Icon name={s.state === "done" ? "check" : s.state === "failed" ? "x" : "dots"} size={14} /></span>
              <span class="nm">{s.step}{#if s.state === "skipped"}<small>Nothing to back up</small>{/if}</span>
            </div>
          {/each}
        </div>
      </Section>
      <Section icon="sec" title="If it goes wrong" statement={c.phase === "RolledBack" ? "It went back by itself" : rollbackLine(c) ? "It can go back by itself" : "Nothing to roll back"} caption={rollbackLine(c) || onFail(c)}>
        {#each c.checks as k, i (i)}
          {@const s = checkState(c, k)}
          <div class="prow">
            <span class="mt neu"><Icon name={s.tone === "ok" ? "check" : s.tone === "bad" ? "x" : "eye"} /></span>
            <span class="nm">{checkLine(k)}<small>{[reading(k), k.message].filter(Boolean).join(" · ")}</small></span>
            <span class="tr"><span class="st {s.tone === 'bad' ? 'bad' : s.tone === 'wait' ? 'warn' : s.tone === 'ok' ? 'ok' : 'mute'}">{s.label}</span></span>
          </div>
        {/each}
        {#if admin && undoable(c)}
          <div class="pact"><button class="b p" disabled={busy === c.name} onclick={() => undo(c, true)}><Icon name="undo" size={14} />Undo this change</button></div>
          <p class="small">Puts back what it replaced, with a backup first.</p>
          {@render failure(c.name, false)}
        {/if}
      </Section>
      <Section icon="info" title="Why" statement={c.reason ? sentence(c.reason) : "No reason given"} caption={c.approval.reason ? `Declined because: ${c.approval.reason}` : c.message && !mistake && e.tone !== "bad" ? sentence(c.message) : ""} wide>
        {#if c.task && admin}<div class="pline0 end"><a class="lk" href="/agents/{encodeURIComponent(c.task)}">How the agent got there ›</a></div>{/if}
        <Tech
          cells={[
            ["State", e.label],
            ["Risk", `${c.risk} risk`],
            ["Asked", full(c.createdAt)],
            ...(c.finishedAt ? [["Ended", full(c.finishedAt)] as [string, string]] : []),
            ...(c.backup ? [["Backup before", c.backup === "none" ? "nothing to back up" : c.backup] as [string, string]] : []),
            ...(c.restore ? [["Restore", c.restore] as [string, string]] : []),
            ...(c.action === "restore" ? [["Brings back", c.restores || "the newest backup"] as [string, string]] : []),
            ...(c.path ? [["File", c.path] as [string, string]] : []),
            ...(pinOf(c) ? [["Image", pinOf(c)] as [string, string]] : []),
            ...(c.action === "command" || c.action === "direct" ? [["Exactly", headline(c, title(c.app))] as [string, string]] : []),
            ["Reference", c.name],
          ]}
        />
        {#if raw && Object.keys(raw).length}<details class="raw"><summary>Show the exact change</summary><pre>{JSON.stringify(raw, null, 2)}</pre></details>{/if}
        {#if c.output}<details class="raw"><summary>Show what the command printed</summary><pre>{c.output}</pre></details>{/if}
      </Section>
      <AskBand title="Questions about this change?" sub="Ask why it ran, what it touched, or whether to take it back." placeholder="What do you want to know?" about="/changes/{c.name}: {named(c, title(c.app))}" suggest={["Why did this change run?", "What happens if I take it back?"]} />
    </div>
  {:else if failed}
    <div class="dwrap dtop"><Failure error={failed} onretry={load} /></div>
  {:else if changes}
    <Head title="I cannot find this change." sub="No change is called {open}. It may be older than the log keeps."><a class="lk up" href="/changes"><Icon name="back" size={14} />All changes</a></Head>
  {:else}
    <Head title="Reading the change …" />
  {/if}
{:else}
  <Head title={head.title} sub={head.sub} dot={waiting.some((c) => c.mayDecide) || wanted.length ? "bad" : ""} />
  {#if failed}<div class="dwrap dtop"><Failure error={failed} onretry={load} /></div>{/if}
  {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={load}>Try again</button></p>{/if}

  {#if mine.length || wanted.length}
    <Need>
      {#each mine as c (c.name)}
        {@const s = said[c.name]}
        <div class="prow">
          <span class="ld">{#if byAgent(c)}<Mascot mood="ask" size={28} />{:else}<span class="fa">{initials(c.requester.name)}</span>{/if}</span>
          <a class="nm" href="/changes/{encodeURIComponent(c.name)}">{named(c, title(c.app))}?<small>{sentence(c.reason) || safety(c)}. {who(c)} asked {ago(c.createdAt)}.</small></a>
          <span class="tr">
            {#if s}<Ok text={s.text} />
            {:else}
              <button class="b p" disabled={busy === c.name} onclick={() => decide(c, true)}>Yes</button>
              <button class="b" disabled={busy === c.name} onclick={() => decide(c, false)}>No</button>
            {/if}
          </span>
        </div>
        {@render failure(c.name, true)}
      {/each}
      {#each wanted as r (r.id)}
        <div class="prow">
          <span class="ld"><span class="fa">{initials(r.people[0]?.username ?? "?")}</span></span>
          <a class="nm" href="/changes/requests/{encodeURIComponent(r.id)}">{r.title}<small>Asked by {names(r)}</small></a>
          <span class="tr"><a class="b" href="/changes/requests/{encodeURIComponent(r.id)}">Look</a></span>
        </div>
      {/each}
      {#if mine.length}<p class="small hint">Yes runs it as proposed. Open one to read the plan, edit its checks or change it first.</p>{/if}
    </Need>
  {/if}

  {#if changes}
    <div class="dh">
      <span class="ct"><Icon name="log" /><span>This week</span></span>
      <span class="dh-r">
        <Seg bind:value={whoView} options={[["all", "All"], ["ag", "Agents"], ["pp", "People"]]} label="Who made it" />
        <button class="b" onclick={exportCsv}>Export as a record</button>
      </span>
    </div>
    <div class="dwrap">
      <div class="dsec">
        <div class="ds-b first"><b>{lede}</b><span>{capline}</span></div>
        <WeekClock {days} {picked} onpick={(k) => (picked = k)} plan={planMarks} />
        {#if present.length > 2}
          <div class="fchips" role="group" aria-label="Area">
            {#each present as [k, t] (k)}<button type="button" class:on={area === k} aria-pressed={area === k} onclick={() => (area = k)}>{t}</button>{/each}
          </div>
        {/if}
        <div class="rail">
          {#if showPlan && shownPlans.length}
            {@const few = picked === "plan" || whole || filtering ? shownPlans : shownPlans.slice(0, PLANS)}
            <div class="lg-d">Planned</div>
            {#each few as p (p.key)}{@render plan_(p)}{/each}
            {#if few.length < shownPlans.length}<div class="pline0 more"><button class="lk" onclick={() => (picked = "plan")}>{shownPlans.length - few.length} more planned</button></div>{/if}
          {/if}
          {#each groups as g (g.key)}{@render day_(g)}{/each}
          {#if !groups.length && !(showPlan && shownPlans.length)}<p class="small lg-m">{entries.length ? "Nothing here matches. The picture still shows the whole week." : "Nothing changed in the last seven days."}</p>{/if}
          {#if older}
            {#each old as g (g.key)}{@render day_(g)}{/each}
          {/if}
        </div>
        <p class="small lg-m">
          {#if picked}<button class="lk" onclick={() => (picked = "")}>Show every day</button>
          {:else if !whole && !filtering && byDay(weekly, (c) => c.createdAt).length > 2}<button class="lk" onclick={() => (whole = true)}>Show the whole week</button>
          {:else if !older && changes.length > weekly.length}<button class="lk" onclick={() => (older = true)}>Show older changes</button>{/if}
        </p>
      </div>
    </div>
    <div class="dgrid">
      <AskBand title="Want something taken back?" sub="Say what should go back. I show you first what that changes." placeholder="What should go back?" about="/changes" suggest={["What did you change last night?", "Take back the last change", "What went wrong this week?"]} />
    </div>
  {/if}
{/if}

<style>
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
  .dh-r .lk {
    font-size: var(--t-sm);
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
  .pring {
    width: 14px;
    height: 14px;
    border-radius: 50%;
    border: 1.5px dashed var(--t2);
  }
  .plan .nm small {
    color: var(--mute);
  }
  .rail .nm small {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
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
  .step {
    width: 24px;
    height: 24px;
    margin: 4px;
    background: var(--bg-page);
    color: var(--mute);
  }
  .step.done {
    background: var(--ok);
    color: var(--surface);
  }
  .step.failed {
    background: var(--bad);
    color: var(--surface);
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
    color: var(--warn);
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
  a.b {
    text-decoration: none;
    color: inherit;
    background: var(--bg-page);
  }
  .tfail {
    padding: 0 0 8px 44px;
  }
  .more {
    padding: 6px 0 4px 44px;
  }
  .hint {
    margin-top: var(--s3);
  }
  .oops {
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr);
    gap: var(--s4);
    align-items: start;
  }
  .oops b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.3;
  }
  .oops span {
    display: block;
    margin-top: 4px;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .oops .lk {
    display: inline-block;
    margin-top: var(--s2);
    font-size: var(--t-sm);
  }
  .slip {
    margin-top: var(--s2);
  }
  .raw {
    margin-top: var(--s3);
    font-size: var(--t-sm);
  }
  .raw summary {
    cursor: pointer;
    color: var(--link);
  }
  .raw pre {
    margin: var(--s2) 0 0;
    padding: var(--s3);
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-cap);
    overflow: auto;
    max-height: 360px;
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
    .prow .tr {
      flex-wrap: wrap;
      justify-content: flex-end;
    }
    .prow .tr time {
      display: none;
    }
  }
</style>
