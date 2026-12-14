<script lang="ts">
  // Start (E-552): the one answer to "is everything fine?", what waits for
  // you as cards you answer right there, then a tile per area, each one
  // statement and one picture with the detail a click deeper.
  import { api, ApiError, must, signedIn } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { headline, safety, type Change } from "../lib/change";
  import { healthOf, heldBy, isDefaultWarning, plannedLine, type Health } from "../lib/health";
  import { hero, isDown } from "../lib/home";
  import { follow } from "../lib/live";
  import { logoKeys, mark } from "../lib/logos";
  import { coalesce } from "../lib/newest";
  import { task } from "../lib/task";
  import { machineName, plural } from "../lib/text";
  import { ago } from "../lib/time";
  import Failure from "../lib/ui/Failure.svelte";
  import type { Role } from "../shell/nav";
  import { ask } from "../shell/ask.svelte";
  import AppIcon from "../ds/AppIcon.svelte";
  import Icon from "../ds/Icon.svelte";
  import Mascot from "../ds/Mascot.svelte";
  import Sheet from "../ds/Sheet.svelte";
  import Tile from "../ds/Tile.svelte";
  import Address from "../ds/viz/Address.svelte";
  import Arcs from "../ds/viz/Arcs.svelte";
  import Bar from "../ds/viz/Bar.svelte";
  import Cylinders from "../ds/viz/Cylinders.svelte";
  import Door from "../ds/viz/Door.svelte";
  import Faces from "../ds/viz/Faces.svelte";
  import Nights from "../ds/viz/Nights.svelte";
  import Spark from "../ds/viz/Spark.svelte";
  import Week from "../ds/viz/Week.svelte";
  import { since, tiles, waits, type Data, type Row, type TileModel, type Wait } from "./start";

  let { admin, role, onnavigate }: { admin: boolean; cell: string; role: Role; onnavigate: (href: string) => void } = $props();
  const oversees = $derived(admin || role === "auditor");

  let d = $state<Data | null>(null);
  let health = $state<Health | null>(null);
  let failed = $state<unknown>(null);
  // Parts that could not be read for another reason than the person's rights.
  let missed = $state<string[]>([]);
  let open = $state<TileModel | null>(null);
  let all = $state(false);

  // Who is here, and when they were here last (E-552, the soul): the last
  // visit is pinned for the session, since Start remounts and reloads, and
  // every load marks this one for the next session.
  const user = signedIn()?.username ?? "";
  const SEEN = `cell.start.seen.${user}`;
  const before = sessionStorage.getItem(SEEN) ?? localStorage.getItem(SEEN) ?? "";
  sessionStorage.setItem(SEEN, before);
  let last = $state(before);
  // Once read, the line steps back for the usual one, as a colleague says it once.
  let happened = $state<ReturnType<typeof since>>(null);
  function tell() {
    happened = seen;
    last = new Date().toISOString();
    sessionStorage.setItem(SEEN, last);
  }

  type Part = [string, boolean, () => Promise<{ data?: unknown; error?: unknown; response: Response }>];
  async function load() {
    try {
      const [apps, changes, h] = await Promise.all([api.GET("/v0/apps").then(must), api.GET("/v0/changes").then(must), healthOf()]);
      // Each part only for who may read it (the API's routes in server.go).
      const parts: Part[] = [
        ["backups", true, () => api.GET("/v0/backups")],
        ["users", oversees, () => api.GET("/v0/users")],
        ["agents", admin, () => api.GET("/v0/agents")],
        ["databases", admin, () => api.GET("/v0/databases")],
        ["capacity", true, () => api.GET("/v0/capacity")],
        ["spend", admin, () => api.GET("/v0/models/spend")],
        ["budget", admin, () => api.GET("/v0/models/budget")],
        ["security", oversees, () => api.GET("/v0/security")],
        ["mail", admin, () => api.GET("/v0/mail")],
        ["graph", true, () => api.GET("/v0/context/graph")],
        ["tasks", admin, () => api.GET("/v0/tasks")],
        ["todos", admin, () => api.GET("/v0/todos")],
        ["requests", admin, () => api.GET("/v0/requests", { params: { query: { waits: "true" } } })],
        ["nodes", true, () => api.GET("/v0/nodes")],
        ["alerts", admin, () => api.GET("/v0/alerts")],
        ["quarantine", admin, () => api.GET("/v0/quarantine")],
      ];
      const got = await Promise.allSettled(parts.map(([, on, p]) => (on ? p().then(must) : Promise.resolve(undefined))));
      const next: Record<string, unknown> = { apps, changes };
      const lost: string[] = [];
      got.forEach((r, i) => {
        if (r.status === "fulfilled") next[parts[i]![0]] = r.value;
        // A part the person may not read is left out; any other failure is said.
        else if (!(r.reason instanceof ApiError && r.reason.problem.code === "forbidden")) lost.push(parts[i]![0]);
      });
      // The alerts come wrapped with the sensor's state.
      next.alerts = (next.alerts as { alerts?: Data["alerts"] } | undefined)?.alerts;
      health = h;
      const tasks = (next.tasks as Data["tasks"]) ?? [];
      const nodes = (next.nodes as components["schemas"]["Node"][] | undefined) ?? [];
      next.findings = {
        problems: h?.findings.filter((f) => f.confirmed) ?? [],
        // One an agent has shows in its task instead (E-460).
        warnings: h?.findings.filter((f) => !f.confirmed && isDefaultWarning(f) && !tasks.some((t) => t.name === f.task)) ?? [],
        all: h?.findings ?? [],
      };
      // Planned work an admin set, or any that holds a failure (E-421).
      next.planned = nodes.filter((n) => n.planned && (n.planned.kind === "window" || heldBy(h, n.name).length)).map((n) => ({ machine: machineName(n.name), line: plannedLine(n.planned!), apps: n.apps }));
      d = next as Data;
      localStorage.setItem(SEEN, new Date().toISOString());
      missed = lost;
      failed = null;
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
      (e) => {
        // A task that only reports a step it is already known in changes nothing here.
        if (e.kind === "Task" && e.type !== "DELETED" && d?.tasks?.some((x) => x.name === e.name && x.phase === e.phase)) return;
        clearTimeout(soon);
        soon = setTimeout(reload.run, 300);
      },
      () => {},
      true,
    );
    return () => (clearInterval(t), clearTimeout(soon), reload.stop(), stop());
  });

  const title = (app: string) => d?.apps.find((a) => a.name === app)?.title || app || "the cell";
  const model = $derived(d ? tiles(d, admin, (a) => mark(logoKeys(a))) : []);

  // The one answer and what the agent does right now.
  const others = $derived(d ? waits(d, admin) : []);
  const todos = $derived((d?.todos ?? []).filter((t) => t.state === "open"));
  const planned = $derived(d?.planned ?? []);
  const told = $derived(
    d ? hero(d.apps, d.changes, title, d.findings?.problems.length ?? 0, planned[0] && { machine: planned[0].machine, apps: planned[0].apps, line: planned[0].line }, todos.length + others.filter((w) => !w.key.startsWith("cut/")).length) : null,
  );
  const answer = $derived(told?.lines ?? null);
  // In a calm cell, what happened since the last visit comes first.
  const seen = $derived(d && told?.mood === "good" && last ? since(d.changes, last, title) : null);
  // By the clock of the person's device; the name as the team list has it, else from the username.
  const first = $derived.by(() => {
    const full = d?.users?.find((u) => u.username === user)?.name.trim();
    if (full) return full.split(/\s+/)[0]!;
    const part = user.split(/[._-]/)[0] ?? "";
    return part.length > 1 ? part[0]!.toUpperCase() + part.slice(1) : user;
  });
  const hey = $derived.by(() => {
    const h = new Date().getHours(), late = h < 5 || h >= 23;
    return `${late ? "Still up" : h < 11 ? "Good morning" : h < 17 ? "Hello" : "Good evening"}${first ? `, ${first}` : ""}${late ? "?" : "."}`;
  });
  // Where the answer leads: the cut-off app, the app that is down, or what the checks found.
  const forward = $derived.by(() => {
    if (!d) return undefined;
    if (admin && d.apps.some((a) => a.cutOff)) return { href: "/malware", label: "Show me" };
    const down = d.apps.find(isDown);
    if (down) return { href: `/apps/${encodeURIComponent(down.name)}`, label: `Open ${title(down.name)}` };
    if (d.findings?.problems.length) return { tile: "store", label: "Show me" };
    return undefined;
  });
  const working = $derived((d?.tasks ?? []).filter((t) => t.phase === "Running"));
  const bad = $derived(!!d && (d.apps.some(isDown) || !!d.findings?.problems.length));

  // What waits for you: changes and to-dos answered right here, the rest on their page.
  type Said = { word: "yes" | "no" | "done" | "declined"; undo?: boolean; note?: string };
  let said = $state<Record<string, Said>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let later = $state<string[]>([]);
  let busy = $state("");
  type Card = { key: string; c: Change } | { key: string; t: NonNullable<Data["todos"]>[number] } | { key: string; w: Wait };
  const cards = $derived<Card[]>([
    ...(d?.changes ?? [])
      .filter((c) => (c.phase === "WaitingForApproval" && c.mayDecide && !later.includes(c.name)) || said[c.name])
      .sort((x, y) => y.createdAt.localeCompare(x.createdAt))
      .map((c) => ({ key: c.name, c })),
    ...(d?.todos ?? []).filter((t) => (t.state === "open" && !later.includes(`${t.task}/${t.id}`)) || said[`${t.task}/${t.id}`]).map((t) => ({ key: `${t.task}/${t.id}`, t })),
    ...others.filter((w) => !later.includes(w.key)).map((w) => ({ key: w.key, w })),
  ]);
  const SHOWN = 2;
  // Every card as a row, for the sheet that lists all that waits.
  const rows = $derived<Row[]>(
    cards.map((k) =>
      "c" in k
        ? { lead: k.c.requester.kind === "Human" ? { face: initials(k.c.requester.name) } : { agent: true }, name: `${headline(k.c, title(k.c.app))}?`, note: k.c.reason || safety(k.c), trail: ago(k.c.createdAt), href: `/changes/${encodeURIComponent(k.c.name)}` }
        : "t" in k
          ? { lead: { agent: true }, name: k.t.title, note: k.t.why, trail: ago(k.t.createdAt), href: `/agents/${encodeURIComponent(k.t.task)}` }
          : { lead: k.w.lead, name: k.w.question, note: k.w.sub, trail: k.w.at ? ago(k.w.at) : undefined, href: k.w.href },
    ),
  );

  async function act(key: string, run: () => Promise<Said>) {
    busy = key;
    delete tried[key];
    try {
      said[key] = await run();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      busy = "";
    }
  }
  // An approval names the app as the decider saw it (E-247).
  const decide = (c: Change, yes: boolean) =>
    act(c.name, async () => {
      if (yes) must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
      else must(await api.POST("/v0/changes/{name}/reject", { params: { path: { name: c.name } } }));
      // Updates and restores keep a backup from before, so they go back.
      return { word: yes ? "yes" : "no", undo: yes && (c.action === "update" || c.action === "restore") };
    });
  const undo = (c: Change) =>
    act(c.name, async () => {
      must(await api.POST("/v0/changes/{name}/undo", { params: { path: { name: c.name } } }));
      return { word: "no", note: "Taken back. I am putting it the way it was." };
    });
  const answerTodo = (t: NonNullable<Data["todos"]>[number], done: boolean) =>
    act(`${t.task}/${t.id}`, async () => {
      must(await api.POST("/v0/tasks/{name}/todos/{id}/answer", { params: { path: { name: t.task, id: t.id } }, body: { outcome: done ? "done" : "declined" } }));
      return { word: done ? "done" : "declined" };
    });
  const forget = (key: string) => (delete said[key], delete tried[key]);
  const initials = (n: string) => n.split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?";

  function go(href: string) {
    open = null;
    all = false;
    onnavigate(href);
  }
</script>

{#snippet lead(r: Row)}
  {#if "app" in r.lead}<AppIcon title={r.lead.app.title} mark={r.lead.app.mark} state={r.lead.app.state} size={32} />
  {:else if "face" in r.lead}<span class="fa">{r.lead.face}</span>
  {:else if "icon" in r.lead}<span class="mt"><Icon name={r.lead.icon} size={17} /></span>
  {:else}<Mascot mood={r.lead.sorry ? "sorry" : "neutral"} size={28} />{/if}
{/snippet}

{#snippet picture(t: TileModel)}
  {@const v = t.visual}
  {#if v.kind === "apps"}
    <div class="capps">
      {#each v.apps as a, i (i)}
        <a class="ca" href={a.href} style:--j={i} onclick={(e) => e.stopPropagation()} title={a.title}><AppIcon title={a.title} mark={a.mark} state={a.state} /><span>{a.title}</span></a>
      {/each}
    </div>
  {:else if v.kind === "nights"}<Nights nights={v.nights} />
  {:else if v.kind === "arcs"}<Arcs layers={v.layers} />
  {:else if v.kind === "faces"}<Faces people={v.people} agents={v.agents} />
  {:else if v.kind === "bar"}<Bar pct={v.pct} bad={v.bad} label={v.label} />
  {:else if v.kind === "spark"}<Spark sofar={v.sofar} days={v.days} budget={v.budget} label={v.label} />
  {:else if v.kind === "addr"}<Address first={v.first} more={v.more} />
  {:else if v.kind === "cyl"}<Cylinders items={v.items} label={v.label} />
  {:else if v.kind === "week"}<Week days={v.days} label={v.label} />
  {:else if v.kind === "map"}<Door map={v} />
  {:else if v.kind === "graph"}<Door graph={v} />{/if}
{/snippet}

<div class="head">
  {#if failed}
    <Failure error={failed} onretry={load} />
  {:else if !answer}
    <h1 class="h1 wait" aria-busy="true">Looking at your cell …</h1>
  {:else}
    <p class="hey">{hey}</p>
    <h1 class="h1">{answer[0]}</h1>
    <div class="sub">
      <span class="sdot" class:bad></span>
      <span class="hst">{seen ? seen.line : answer[1]}
        {#if seen}<button class="lk" onclick={tell}>What happened? ›</button>
        {:else if forward?.href}<a class="lk" href={forward.href}>{forward.label} ›</a>
        {:else if forward?.tile}<button class="lk" onclick={() => (open = model.find((t) => t.key === forward.tile) ?? null)}>{forward.label} ›</button>{/if}
      </span>
    </div>
    {#if working.length}
      <div class="sub">
        <Mascot mood="think" size={28} ring />
        <span class="hst"><span class="agentv">{task(working[0]!, title(working[0]!.app))}</span>{#if working.length > 1}<span class="more">{`, and ${plural(working.length - 1, "more thing", "more things")}`}</span>{/if}</span>
      </div>
    {/if}
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}); the tiles for it come back on their own. <button class="lk" onclick={load}>Try again</button></p>{/if}
  {/if}
</div>

{#snippet failure(key: string)}
  {#if tried[key]}<div class="tfail"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}
{/snippet}

{#if cards.length}
  <div class="ctodos">
    {#each cards.slice(0, SHOWN) as card (card.key)}
      {@const s = said[card.key]}
      {#if "c" in card}
        {@const c = card.c}
        {@const q = headline(c, title(c.app))}
        <div class="todo" class:done={!!s}>
          <div class="th"><span class="ct"><Icon name={s ? "check" : "todo"} /><span>{s ? (s.word === "yes" ? "Done" : "Declined") : "Waits for your OK"}</span></span><span class="tm">{s ? "just now" : ago(c.createdAt)}</span></div>
          <div class="tq">
            {#if s}<Mascot mood={s.word === "yes" ? "happy" : "neutral"} size={28} />
            {:else if c.requester.kind === "Human"}<span class="fa">{initials(c.requester.name)}</span>
            {:else}<Mascot mood="ask" size={28} ring />{/if}
            <div>
              <b>{s ? (s.note ?? (s.word === "no" ? "Declined. Nothing changes." : c.phase === "Succeeded" ? `${q}: done.` : c.phase === "Failed" || c.phase === "RolledBack" ? `${q} did not work, so it stays as it was.` : `${q}: on its way.`)) : `${q}?`}</b>
              {#if !s && c.reason}<small>{c.reason}</small>{/if}
              {#if !s}<small>{safety(c)}. Asked by {c.requester.kind === "Human" ? c.requester.name : "an agent"}. <a class="lk" href="/changes/{encodeURIComponent(c.name)}">Details</a></small>{/if}
            </div>
          </div>
          {@render failure(card.key)}
          <div class="btns">
            {#if s}
              {#if s.undo && !s.note && admin && c.phase === "Succeeded"}<button class="b q" disabled={busy === c.name} onclick={() => undo(c)}><Icon name="undo" size={14} />Undo</button>{/if}
              <button class="b q" onclick={() => forget(c.name)}>Close</button>
            {:else}
              <button class="b p" disabled={busy === c.name} onclick={() => decide(c, true)}>Yes</button>
              <button class="b" disabled={busy === c.name} onclick={() => decide(c, false)}>No</button>
              <button class="b" onclick={() => (later = [...later, c.name])}>Later</button>
              {#if ask.can}<button class="b q" onclick={() => ask.open(`About "${q}": `, "Changes")}><Icon name="chat" size={14} />Ask first</button>{/if}
            {/if}
          </div>
        </div>
      {:else if "t" in card}
        {@const t = card.t}
        <div class="todo" class:done={!!s}>
          <div class="th"><span class="ct"><Icon name="todo" /><span>{s ? "Thanks" : "To-do for you"}</span></span><span class="tm">{s ? "just now" : ago(t.createdAt)}</span></div>
          <div class="tq">
            <Mascot mood={s ? "happy" : "ask"} size={28} ring={!s} />
            <div>
              <b>{s ? (s.word === "done" ? "Thanks. I will check that it took and tell you." : "All right. I will look for another way.") : t.title}</b>
              {#if !s}<small>{t.why}{t.who ? ` For ${t.who}.` : ""}</small>{/if}
            </div>
          </div>
          {@render failure(card.key)}
          <div class="btns">
            {#if s}
              <button class="b q" onclick={() => forget(card.key)}>Close</button>
            {:else}
              <button class="b p" disabled={busy === card.key} onclick={() => answerTodo(t, true)}>It's done</button>
              {#if t.page}<button class="b" onclick={() => go(t.page!)}>Show me how</button>{/if}
              <button class="b" onclick={() => (later = [...later, card.key])}>Later</button>
              {#if ask.can}<button class="b q" onclick={() => ask.open(`About "${t.title}": `, title(t.app))}><Icon name="chat" size={14} />Ask</button>{/if}
            {/if}
          </div>
        </div>
      {:else}
        {@const w = card.w}
        <div class="todo">
          <div class="th"><span class="ct"><Icon name="todo" /><span>{w.head}</span></span>{#if w.at}<span class="tm">{ago(w.at)}</span>{/if}</div>
          <div class="tq">
            {#if "face" in w.lead}<span class="fa">{w.lead.face}</span>{:else if "icon" in w.lead}<span class="mt sm"><Icon name={w.lead.icon} size={15} /></span>{:else}<Mascot mood="ask" size={28} ring />{/if}
            <div><b>{w.question}</b>{#if w.sub}<small>{w.sub}</small>{/if}</div>
          </div>
          <div class="btns">
            <button class="b p" onclick={() => go(w.href)}>{w.go}</button>
            <button class="b" onclick={() => (later = [...later, w.key])}>Later</button>
            {#if ask.can}<button class="b q" onclick={() => ask.open(`About "${w.question}": `, w.head)}><Icon name="chat" size={14} />Ask</button>{/if}
          </div>
        </div>
      {/if}
    {/each}
  </div>
  {#if cards.length > SHOWN}<p class="morewait"><button class="lk" onclick={() => (all = true)}>{plural(cards.length - SHOWN, "more thing waits", "more things wait")} for you</button></p>{/if}
{/if}

{#if d}
  <div class="cgrid">
    {#each model as t, i (t.key)}
      <Tile
        title={t.title}
        icon={t.icon}
        hero={t.hero}
        unit={t.unit}
        sentence={t.sentence}
        caption={t.caption}
        tone={t.tone}
        state={t.state}
        flag={t.flag}
        kind={t.kind}
        index={i}
        onopen={() => (t.sheet ? (open = t) : t.page && go(t.page))}
      >
        {#snippet visual()}{@render picture(t)}{/snippet}
        {#snippet corner()}{#if t.key === "apps" && admin}<a class="cadd" href="/catalog" aria-label="Add an app" title="Add an app" onclick={(e) => e.stopPropagation()}><Icon name="plus" size={14} /></a>{/if}{/snippet}
      </Tile>
    {/each}
  </div>
{/if}

{#snippet prow(r: Row, close: () => void)}
  {#if r.href}
    <a class="prow go" href={r.href} onclick={close}>
      {@render lead(r)}<span class="nm">{r.name}<small>{r.note}</small></span>{#if r.trail}<span class="tr {r.tone ?? ''}">{r.trail}</span>{/if}
    </a>
  {:else}
    <div class="prow">
      {@render lead(r)}<span class="nm">{r.name}<small>{r.note}</small></span>{#if r.trail}<span class="tr {r.tone ?? ''}">{r.trail}</span>{/if}
    </div>
  {/if}
{/snippet}

{#if open?.sheet}
  {@const t = open}
  {@const sheet = open.sheet}
  <Sheet title={t.title} icon={t.icon} page={t.page} wide={sheet.wide} onclose={() => (open = null)}>
    <p class="says">{sheet.says}</p>
    {#each sheet.rows as r, i (i)}
      {#if r.section && r.section !== sheet.rows[i - 1]?.section}<h3 class="sec">{r.section}</h3>{/if}
      {@render prow(r, () => (open = null))}
    {/each}
  </Sheet>
{/if}

{#if happened}
  {@const h = happened}
  <Sheet title="Since you were last here" icon="log" page="/changes" onclose={() => (happened = null)}>
    <p class="says">{h.says}</p>
    {#each h.rows as r, i (i)}
      {#if r.section && r.section !== h.rows[i - 1]?.section}<h3 class="sec">{r.section}</h3>{/if}
      {@render prow(r, () => (happened = null))}
    {/each}
  </Sheet>
{/if}

{#if all}
  <Sheet title="What waits for you" icon="todo" onclose={() => (all = false)}>
    <p class="says">{plural(cards.length, "thing waits", "things wait")} for you. Each opens where you answer it.</p>
    {#each rows as r, i (i)}{@render prow(r, () => (all = false))}{/each}
  </Sheet>
{/if}

<style>
  .head {
    padding: calc(var(--s8) + var(--s4)) var(--pad) 0;
    position: relative;
  }
  .h1 {
    font-size: var(--t-hero);
    font-weight: 700;
    letter-spacing: var(--tr-d);
    line-height: 1.05;
    text-wrap: balance;
    margin: 0;
  }
  .h1.wait {
    color: var(--mute);
  }
  .hey {
    margin: 0 0 8px;
    font-size: var(--t-lead);
    font-weight: 500;
    color: var(--mute);
    letter-spacing: var(--tr-s);
    line-height: 1.2;
  }
  .sub + .sub {
    margin-top: var(--s2);
  }
  .sub {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    margin-top: var(--s3);
    font-size: var(--t-lead);
    color: var(--mute);
    min-height: 28px;
    line-height: var(--lh);
  }
  .hst {
    flex: 1 1 0;
    min-width: 0;
    padding-top: calc((28px - 1.45em) / 2);
    text-wrap: pretty;
  }
  .sdot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--ok);
    flex: none;
    position: relative;
    margin: 12px 2px 0;
  }
  .sdot::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: 50%;
    background: inherit;
    animation: ping 2.8s var(--ease, ease) infinite;
  }
  .sdot.bad {
    background: var(--bad);
  }

  .ctodos,
  .cgrid {
    display: grid;
    gap: var(--s3);
    padding: 0 var(--pad);
  }
  .ctodos {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    margin-top: var(--s8);
  }
  .cgrid {
    grid-template-columns: repeat(4, minmax(0, 1fr));
    grid-auto-rows: minmax(calc(var(--s1) * 49), auto);
    grid-auto-flow: row dense;
    margin-top: var(--s8);
    padding-bottom: calc(var(--s8) + 72px);
  }
  .ctodos + .cgrid,
  .morewait + .cgrid {
    margin-top: var(--s3);
  }
  .missed {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .hst .lk {
    margin-left: 6px;
    white-space: nowrap;
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  .tfail {
    padding-left: calc(28px + var(--s3));
  }
  .tq small .lk {
    font-size: inherit;
  }
  .mt.sm {
    width: 28px;
    height: 28px;
  }
  .sec {
    margin: var(--s4) 0 var(--s1);
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--mute);
    text-transform: none;
  }
  .morewait {
    margin: var(--s3) var(--pad) 0;
    font-size: var(--t-sm);
  }

  /* A to-do: the question, then the answers right in the card. */
  .todo {
    background: var(--surface);
    border-radius: var(--r-lg);
    padding: var(--s5);
    display: flex;
    flex-direction: column;
    gap: var(--s4);
    animation: rise 0.3s var(--ease) both;
  }
  :global(:root[data-lv]) .todo {
    background: var(--shade);
  }
  .th {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .ct {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--t2);
  }
  .tm {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .tq {
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr);
    gap: var(--s3);
    align-items: start;
  }
  .tq b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.35;
    text-wrap: balance;
  }
  .done .tq b {
    font-weight: 500;
    font-size: var(--t-body);
    letter-spacing: 0;
    line-height: var(--lh);
  }
  .tq small {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    overflow: hidden;
    color: var(--mute);
    font-size: var(--t-sm);
    margin-top: 4px;
  }
  .btns {
    display: flex;
    flex-wrap: wrap;
    margin: auto 0 0;
    padding-left: calc(28px + var(--s3));
    gap: 6px;
    align-items: center;
  }
  .btns .b {
    height: 32px;
    padding: 0 16px;
    font-size: var(--t-sm);
    font-weight: 500;
    gap: 6px;
  }
  .btns .b.q {
    background: transparent;
    color: var(--link);
    margin-left: auto;
    padding: 0 4px;
  }
  .done .btns .b.q {
    margin-left: -4px;
  }
  .done .btns .b.q + .b.q {
    margin-left: var(--s3);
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
    flex: none;
  }
  .tq .fa {
    width: 28px;
    height: 28px;
  }
  .mt {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    background: var(--bg-page);
    display: grid;
    place-items: center;
    color: var(--ink);
  }

  /* The apps tile: icons as on a phone. */
  .capps {
    width: 100%;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(64px, 1fr));
    gap: var(--s4) var(--s2);
    padding-top: var(--s5);
  }
  .ca {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    min-width: 0;
    color: inherit;
    text-decoration: none;
    animation: rise 0.3s var(--ease) both;
    animation-delay: calc(var(--j) * 24ms);
  }
  .ca span {
    font-size: var(--t-cap);
    color: var(--t2);
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .cadd {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    color: var(--ink);
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .cadd:hover {
    background: var(--ink);
    color: var(--bg-page);
  }

  /* In the sheet. */
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .prow {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) auto;
    gap: 12px;
    align-items: center;
    padding: 8px 0;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: inherit;
    text-decoration: none;
  }
  .prow + .prow {
    border-top: 1px solid var(--hl);
  }
  .prow.go:hover .nm {
    color: var(--link);
  }
  .nm {
    font-weight: 600;
    min-width: 0;
    overflow-wrap: anywhere;
    font-size: var(--t-sm);
  }
  .nm small {
    display: block;
    font-weight: 400;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .tr {
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .tr.ok {
    color: var(--ok);
  }
  .tr.warn {
    color: var(--warn);
  }
  .tr.bad {
    color: var(--bad);
  }

  @container sheet (max-width: 1001px) and (min-width: 752px) {
    .cgrid {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
  }
  @container sheet (max-width: 751px) and (min-width: 612px) {
    .cgrid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @container sheet (max-width: 611px) {
    .ctodos,
    .cgrid {
      grid-template-columns: minmax(0, 1fr);
    }
    .cgrid {
      grid-auto-rows: auto;
    }
    .btns {
      padding-left: 0;
    }
    .head {
      padding-top: var(--s6);
    }
  }
</style>
