<script lang="ts">
  // Updates (E-552, E-577): the apps on their way to new versions along a
  // line of time, with what one can do about the one picked; who decides
  // about each app; when updates run. Admins decide and undo; auditors read.
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { headline, obj, safety, type Change } from "../../lib/change";
  import { Word } from "../../lib/layers";
  import { logoKeys, mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import { ago, day } from "../../lib/time";
  import { behind, isVersion, runsIn, stuck, timeline, versionOf, whenOf, type Item } from "../../lib/updates";
  import { clockIn, span } from "../../lib/zone";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Folk from "../../ds/viz/Folk.svelte";
  import NightDial from "../../ds/viz/NightDial.svelte";
  import UpdateFlow from "../../ds/viz/UpdateFlow.svelte";
  import UpdateRoad from "../../ds/viz/UpdateRoad.svelte";
  import { decided, waits as stillWaits } from "../backups/shared";
  import type { PageProps } from "../page";
  import UpdateWindow from "./UpdateWindow.svelte";
  import WhoDecides from "./WhoDecides.svelte";

  let { admin }: PageProps = $props();
  type S = components["schemas"];

  let changes = $state<Change[]>();
  let apps = $state<S["App"][]>();
  let catalog = $state<S["CatalogEntry"][]>();
  let win = $state<S["UpdateSettings"]>();
  let plans = $state<S["PendingUpdate"][]>();
  let lost = $state<Record<string, unknown>>({});
  let loaded = $state(false);

  async function part<T>(name: string, p: Promise<T>, set: (v: T | undefined) => void) {
    try {
      set(await p);
      delete lost[name];
    } catch (e) {
      set(undefined);
      if (e instanceof ApiError && e.problem.code === "forbidden") delete lost[name];
      else lost[name] = e;
    }
  }
  async function load() {
    await Promise.all([
      part("changes", api.GET("/v0/changes").then(must), (v) => (changes = v)),
      part("apps", api.GET("/v0/apps").then(must), (v) => (apps = v)),
      part("catalog", api.GET("/v0/catalog").then(must), (v) => (catalog = v)),
      part("window", api.GET("/v0/update-settings").then(must), (v) => (win = v)),
      part("plans", api.GET("/v0/updates").then(must), (v) => (plans = v)),
    ]);
    loaded = true;
  }
  $effect(() => {
    load();
    const t = setInterval(load, 30000);
    return () => clearInterval(t);
  });

  const title = (app: string) => apps?.find((a) => a.name === app)?.title || app;
  const logo = (app: string) => {
    const a = apps?.find((x) => x.name === app);
    return { title: title(app), mark: mark(a ? logoKeys(a) : [app]) };
  };

  // The window in words, in the company's time and the reader's.
  const shown = $derived(win ? span(win.start, win.hours, win.timeZone) : undefined);
  const when = $derived(shown ? (shown.night ? "tonight" : "in the update window") : "in the update window");

  const versions = $derived((changes ?? []).filter(isVersion));
  const running = $derived(versions.filter((c) => c.phase === "Running" || c.phase === "Pending"));
  const mine = $derived(versions.filter((c) => c.phase === "WaitingForApproval" && c.mayDecide));
  const held = $derived(apps && catalog && changes ? behind(apps, catalog, changes) : []);
  const due = $derived(held.filter((b) => b.auto && !b.tried));
  const holding = $derived(held.filter((b) => !b.auto || b.tried));
  const failedOnes = $derived(changes ? stuck(changes) : []);

  // The answer at the top.
  const hd = $derived.by(() => {
    const c = running[0];
    if (c) return { title: running.length === 1 ? "An update is running." : `${Word(running.length)} updates are running.`, sub: `${title(c.app)} gets version ${versionOf(c)}. You need not do anything.`, dot: "" as const, acting: true };
    if (mine.length)
      return { title: mine.length === 1 ? "An update waits for your OK." : `${Word(mine.length)} updates wait for your OK.`, sub: "Each takes a backup first and goes back by itself if the app is not healthy afterwards.", dot: "bad" as const, acting: false };
    const f = failedOnes[0];
    if (f) return { title: failedOnes.length === 1 ? `${title(f.app)} stayed on its version.` : `${Word(failedOnes.length)} updates did not work.`, sub: `The update to ${versionOf(f)} did not pass its check, so I put ${title(f.app)} back as it was. Nothing is lost.`, dot: "warn" as const, acting: false };
    if (due.length) return { title: "Everything is up to date.", sub: `${due.length === 1 ? "One update comes" : `${Word(due.length)} updates come`} ${when}${shown ? `, ${shown.there}` : ""}. You need not do anything.`, dot: "" as const, acting: false };
    if (holding.length) return { title: holding.length === 1 ? `${holding[0]!.title} holds its version.` : `${Word(holding.length)} apps hold their version.`, sub: holding.length === 1 ? `It runs ${holding[0]!.from}, the catalog has ${holding[0]!.to}. It waits until someone updates it.` : "The catalog has other versions of them. They wait until someone updates them.", dot: "" as const, acting: false };
    return { title: "Everything is up to date.", sub: `Every app runs the newest version. I look again ${when}.`, dot: "" as const, acting: false };
  });
  $effect(() => dots.set("/updates", mine.length ? "bad" : hd.acting ? "warn" : undefined));

  // The line of time: the last days, now, the nights ahead, and what stands.
  const slots = $derived(changes ? timeline(changes, held, shown?.night ? "Tonight" : "Next window", Date.now(), plans ?? []) : []);
  const items = $derived(slots.flatMap((s) => s.items));
  const road = $derived({
    past: items.filter((i) => i.kind === "done" || i.kind === "failed").slice(-5),
    running: items.filter((i) => i.kind === "run"),
    nights: slots.filter((s) => s.when === "next" || s.when === "later").map((s) => ({ key: s.key, label: s.label, note: s.when === "next" ? (shown?.there.replace(/ to .*/, "") ? `from ${shown.there.replace(/ to .*/, "")}` : "") : "moved by an admin", dark: !!shown?.night, items: s.items })),
    waits: items.filter((i) => i.kind === "wait" && i.change),
    held: items.filter((i) => i.kind === "wait" && i.behind),
  });
  let picked = $state<string>();
  const sel = $derived(items.find((i) => i.id === picked) ?? road.running[0] ?? items.find((i) => i.kind === "plan" || i.kind === "wait") ?? items.at(-1));

  // Actions right here, each with its outcome or failure.
  let busy = $state("");
  let done = $state<Record<string, string>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  async function act(key: string, run: () => Promise<string>) {
    busy = key;
    delete tried[key];
    try {
      done[key] = await run();
      load();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      busy = "";
    }
  }
  // What the person asks for here is theirs to decide: the tap is the yes.
  const patch = async (app: string, p: Record<string, unknown>, reason: string) => decided(must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: app } }, body: { patch: p, reason } })));
  const updateTo = (b: Item) =>
    act(b.id, async () => {
      const c = await patch(b.app, { version: b.version }, `update to ${b.version} from the console`);
      return stillWaits(c) ? "Asked for. It runs once someone says yes under Changes." : "On its way, with a backup first. It takes a minute or two.";
    });
  /** Sets who decides for these apps; answers how many wait for someone's yes. */
  async function setAuto(names: string[], auto: boolean): Promise<number> {
    let waiting = 0;
    for (const n of names) {
      const c = await patch(n, { autoUpdate: auto }, auto ? "takes the catalog's new versions by itself, set in the console" : "held at its version in the console: new versions wait for a yes");
      if (stillWaits(c)) waiting++;
    }
    await load();
    return waiting;
  }
  const hold = (b: Item) => act(b.id, async () => ((await setAuto([b.app], false)) ? "Asked for. It holds once someone says yes under Changes." : `${title(b.app)} holds its version. I ask you before the next one.`));

  // The apps the catalog updates: own apps, copies and charts follow their own source.
  const governed = $derived(
    (apps ?? [])
      .filter((a) => !a.owner && !a.copyOf && !a.adapted && catalog?.some((e) => e.name === a.name) && (!obj(obj(a.spec).source).helm || held.some((b) => b.app === a.name)))
      .map((a) => ({ app: a.name, ...logo(a.name), auto: obj(a.spec).autoUpdate === true })),
  );

  // Moving an update past the next windows, and taking that back.
  let postponing = $state<Item>();
  let windows = $state(1);
  let why = $state("");
  const postpone = (i: Item) =>
    act(i.id, async () => {
      const r = must(await api.PUT("/v0/updates/{name}/postponement", { params: { path: { name: i.app } }, body: { windows, reason: why.trim() || undefined } }));
      postponing = undefined;
      why = "";
      return `Moved. ${title(i.app)} takes ${r.to} ${r.runsAt ? runsIn(r.runsAt) : "later"}.`;
    });
  const resume = (i: Item) =>
    act(i.id, async () => {
      must(await api.DELETE("/v0/updates/{name}/postponement", { params: { path: { name: i.app } } }));
      return `Back on plan. ${title(i.app)} takes ${i.version} in the next window.`;
    });

  // What a version brings, as the project wrote it.
  let reading = $state<{ app: string; version: string }>();
  let notes = $state<S["UpdateNotes"]>();
  let noteFail = $state<unknown>();
  async function readNotes(app: string, version: string) {
    reading = { app, version };
    notes = noteFail = undefined;
    try {
      notes = must(await api.GET("/v0/updates/{name}/notes", { params: { path: { name: app }, query: { version } } }));
    } catch (e) {
      noteFail = e;
    }
  }
  const decide = (c: Change, yes: boolean) =>
    act(c.name, async () => {
      if (yes) must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
      else must(await api.POST("/v0/changes/{name}/reject", { params: { path: { name: c.name } } }));
      return yes ? `Yes. ${title(c.app)} takes ${versionOf(c)} now, with a backup first.` : `No. ${title(c.app)} stays on its version.`;
    });
  const undo = (c: Change) =>
    act(c.name, async () => {
      must(await api.POST("/v0/changes/{name}/undo", { params: { path: { name: c.name } } }));
      return `Taken back. ${title(c.app)} goes back to the version before, with a backup first.`;
    });
  let windowing = $state(false);

  const offers = $derived.by((): (Offer | false)[] => {
    if (!admin) return [];
    const idle = holding.filter((b) => !b.tried);
    const f = failedOnes[0];
    return [
      idle.length > 0 && {
        key: `auto:${idle.map((b) => b.app + b.to).join(",")}`,
        say: idle.length === 1 ? `${idle[0]!.title} has a newer version and waits for you.` : `${Word(idle.length)} apps have a newer version and wait for you.`,
        why: `I can take ${idle.length === 1 ? "it" : "them"} ${when}, with a backup first, and the next ones by myself. If an app is not healthy afterwards, I put it back.`,
        yes: shown?.night ? "Take them tonight" : "Take them in the next window",
        run: async () => {
          const names = idle.map((b) => b.app);
          const w = await setAuto(names, true);
          return { said: w ? "Asked for. It holds once someone says yes under Changes." : `Done. ${idle.length === 1 ? "It comes" : "They come"} ${when}.`, undo: () => setAuto(names, false) };
        },
      },
      !!f && {
        key: `stuck:${f.name}`,
        say: `${title(f.app)} could not take its last update.`,
        why: "It runs as before, and I do not try that version again by myself. I can find out what went wrong, so the next try works.",
        yes: "Find out why",
        open: () => ask.open(`The last update of ${title(f.app)} went back (change ${f.name}). Why, and what would make it work?`, "Updates", true),
      },
    ];
  });

  // Lately: the version updates of the last 30 days, a column a day.
  const lately = $derived(versions.filter((c) => c.phase === "Succeeded" || c.phase === "RolledBack" || c.phase === "Failed").filter((c) => Date.now() - Date.parse(whenOf(c)) < 30 * 86_400_000).sort((a, b) => whenOf(b).localeCompare(whenOf(a))));
  const back = $derived(lately.filter((c) => c.phase !== "Succeeded").length);
  const latest = $derived(lately[0]);
  const month = $derived(Array.from({ length: 30 }, (_, i) => lately.filter((c) => Math.floor((Date.now() - Date.parse(whenOf(c))) / 86_400_000) === 29 - i)));
  const ended = (c: Change) => (c.phase === "Succeeded" ? `updated to ${versionOf(c)}` : `could not take ${versionOf(c)}, back as it was`);
</script>

{#snippet failure(key: string)}{#if tried[key]}<div class="tfail"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}{/snippet}
{#snippet said(key: string)}{#if done[key]}<p class="said" role="status"><Icon name="check" size={14} /><span>{done[key]}</span></p>{/if}{/snippet}

{#if !loaded}
  <Head title="Looking at your updates …" />
{:else}
  <Head title={hd.title} sub={hd.sub} dot={hd.dot} acting={hd.acting} about="Updates" />
{/if}

{#if mine.length}
  <Need>
    {#each mine as c (c.name)}
      <Row title="{headline(c, title(c.app))}?" note="{c.reason ? `${c.reason} · ` : ''}{safety(c)}. Asked by {c.requester.kind === 'Human' ? c.requester.name : 'an agent'}, {ago(c.createdAt)}." href="/changes/{encodeURIComponent(c.name)}">
        {#snippet lead()}<AppIcon title={title(c.app)} mark={logo(c.app).mark} state="need" size={32} />{/snippet}
      </Row>
      {#if done[c.name]}{@render said(c.name)}{:else}
        {@render failure(c.name)}
        <div class="pact in">
          <button type="button" class="b p" disabled={busy === c.name} onclick={() => decide(c, true)}>Yes</button>
          <button type="button" class="b" disabled={busy === c.name} onclick={() => decide(c, false)}>No</button>
          <button type="button" class="b q" onclick={() => readNotes(c.app, versionOf(c))}><Icon name="log" size={14} />What changes?</button>
          {#if ask.can}<button type="button" class="b q" onclick={() => ask.open(`About the update of ${title(c.app)} that waits (change ${c.name}): `, "Updates")}><Icon name="chat" size={14} />Ask first</button>{/if}
        </div>
      {/if}
    {/each}
  </Need>
{/if}

{#if loaded}
  <div class="dwrap top">
    <section class="dsec">
      <div class="ch"><span class="ct"><Icon name="up" /><span>This week</span></span></div>
      {#if lost.changes}
        <div class="ds-b"><b>I could not read the updates</b></div>
        <Failure error={lost.changes} onretry={load} />
      {:else}
        <UpdateRoad {...road} mine={admin} bind:selected={() => sel?.id, (v) => (picked = v)} app={logo} clock={clockIn(win?.timeZone ?? "")} when={(i) => (i.at ? day(i.at) : "")} />
        {#if sel}{#key sel.id}<div class="sel">{@render detail(sel)}</div>{/key}{/if}
      {/if}
      {#if lost.apps || lost.catalog || lost.plans}<Failure error={lost.apps ?? lost.catalog ?? lost.plans} doing="reading which apps are behind the catalog" onretry={load} />{/if}
    </section>
  </div>

  <div class="dgrid">
    <Offers {offers} about="Updates" />

    {#if governed.length}<WhoDecides apps={governed} {admin} set={setAuto} />{/if}

    {#if win && shown}
      <Section icon="log" title="Update window" statement={shown.night ? "While everyone sleeps" : "In the hours you chose"} caption="{shown.there}{shown.yours ? ` (${shown.yours})` : ''}. An app is away for a minute or two while it updates.">
        {#snippet link()}{#if admin}<button type="button" class="lk" onclick={() => (windowing = true)}>Change</button>{/if}{/snippet}
        <div class="dial"><NightDial start={win.start} hours={win.hours} now={Number(clockIn(win.timeZone).slice(0, 2)) + Number(clockIn(win.timeZone).slice(3)) / 60} label="Apps update {shown.there}" />
          <p>{win.sourceUpdates === "apply" ? "New builds of your own apps apply by themselves, any time of day." : "New builds of your own apps wait for an admin."}</p>
        </div>
      </Section>
    {:else if lost.window}
      <Section icon="log" title="Update window" statement="I could not read when updates run"><Failure error={lost.window} onretry={load} /></Section>
    {/if}

    <Section icon="sec" title="How it runs" statement="Back up first, then check" caption="If the check fails, I put the backup back by myself and the app runs as before. A version that went back is not tried again without you." wide>
      <UpdateFlow
        steps={[
          { icon: "backup", title: "Back up", note: "the app and its data, right before" },
          { icon: "up", title: "Update", note: shown ? `${shown.night ? "at night, " : ""}${shown.there}` : "in the update window" },
          { icon: "check", title: "Check", note: "its health check, then what it usually does" },
          { icon: "apps", title: "Runs on", note: "with the new version" },
        ]}
      />
    </Section>

    {#if lately.length}
      <Section icon="log" title="Lately" statement={back ? `${plural(back, "update")} went back, the rest went well` : "Every update went well"} caption="The last 30 days. Open one to see what it changed, or to take it back." wide>
        <div class="month" role="img" aria-label="{plural(lately.length, 'update')} in the last 30 days, {back} went back">{#each month as d, i (i)}<span title={d.length ? d.map((c) => `${title(c.app)} ${ended(c)}`).join("\n") : undefined}>{#each d.slice(0, 4) as c (c.name)}<i class:bk={c.phase !== "Succeeded"}></i>{/each}</span>{/each}</div>
        <Folk who={lately.slice(0, 8).map((c) => ({ key: c.name, name: title(c.app), note: c.phase === "Succeeded" ? `${versionOf(c)}, ${day(whenOf(c))}` : `went back, ${day(whenOf(c))}`, kind: "app" as const, mark: logo(c.app).mark, tone: c.phase === "Succeeded" ? undefined : ("warn" as const), href: `/changes/${encodeURIComponent(c.name)}` }))} />
        {#if lately.length > 8}<div class="pline0 end"><a class="lk" href="/changes">All {lately.length} in Changes ›</a></div>{/if}
      </Section>
    {/if}

    <AskBand title="Bad time for an update?" sub="Say when it does not suit you, or what is different since an update." placeholder="What is going on?" about="Updates" suggest={["No updates tonight, please", "An app is slow since its update", "What changes with the next update?"]} />

    {#if latest}<Last text="Last here: {title(latest.app)} {ended(latest)}, {ago(whenOf(latest))}" label="the apps" did={versions} />{/if}
  </div>
{/if}

{#snippet hop(from: string, to: string)}<span class="hop"><b>{from}</b><i aria-hidden="true"></i><b>{to}</b></span>{/snippet}

{#snippet detail(i: Item)}
  {@const a = logo(i.app)}
  {@const c = i.change}
  {@const b = i.behind}
  {@const post = i.plan?.state === "postponed" ? i.plan : undefined}
  <AppIcon title={a.title} mark={a.mark} state={i.kind === "run" ? "upd" : ""} size={48} />
  <div class="dt">
    <b>{c ? headline(c, a.title) : a.title}</b>
    {#if b}{@render hop(b.from, b.to)}{/if}
    <p>
      {#if c}
        {i.kind === "done" ? `Done ${ago(whenOf(c))}. The backup from right before is kept.` : i.kind === "failed" ? `${c.message?.split(". ")[0] ?? "It did not pass its check"}. It runs as before.` : i.kind === "run" ? "The backup is taken, the new version starts and gets checked." : `${c.reason || "Asked"} · ${safety(c)}`}
      {:else if b}
        {b.tried ? `${b.to} went back once, so I do not try it again without you.` : post?.runsAt ? `Moved to ${runsIn(post.runsAt)}${post.postponed?.by ? ` by ${post.postponed.by}` : ""}${post.postponed?.reason ? `: ${post.postponed.reason}` : ""}.` : b.auto ? `I take it ${i.plan?.runsAt ? runsIn(i.plan.runsAt) : when}, with a backup first.` : "It holds its version. The new one comes when you say so."}
      {/if}
    </p>
    {#if done[i.id]}{@render said(i.id)}{/if}
    {@render failure(i.id)}
    <div class="pact">
      {#if c}
        {#if admin && i.kind === "done" && !done[i.id]}<button type="button" class="b" disabled={busy === c.name} onclick={() => undo(c)}><Icon name="undo" size={14} />Take it back</button>
        {:else if i.kind === "wait" && c.mayDecide && !done[i.id]}<button type="button" class="b p" disabled={busy === c.name} onclick={() => decide(c, true)}>Yes</button><button type="button" class="b" disabled={busy === c.name} onclick={() => decide(c, false)}>No</button>{/if}
        <button type="button" class="b" onclick={() => readNotes(c.app, versionOf(c))}>What changes?</button>
        <a class="b q" href="/changes/{encodeURIComponent(c.name)}">Details ›</a>
      {:else if b}
        {#if admin}
          {#if b.auto && !b.tried}
            {#if post}<button type="button" class="b" disabled={busy === i.id} onclick={() => resume(i)}>Run it in the next window</button>
            {:else}<button type="button" class="b" disabled={busy === i.id} onclick={() => ((windows = 1), (postponing = i))}>Not now</button>{/if}
            <button type="button" class="b" disabled={busy === i.id} onclick={() => hold(i)}>Hold this version</button>
          {:else if !done[i.id]}<button type="button" class="b p" disabled={busy === i.id} onclick={() => updateTo(i)}>Update to {b.to}</button>{/if}
        {/if}
        <button type="button" class="b" onclick={() => readNotes(b.app, b.to)}>What changes?</button>
        <a class="b q" href="/apps/{encodeURIComponent(b.app)}">Open ›</a>
      {/if}
    </div>
  </div>
{/snippet}

{#if postponing}
  {@const p = postponing}
  <Sheet title="Not now for {title(p.app)}" icon="up" onclose={() => (postponing = undefined)}>
    <p class="says">{title(p.app)} stays on {p.behind?.from ?? "its version"} for now. After that the update window takes {p.version} as usual, with a backup first.</p>
    <div class="opts" role="group" aria-label="How long">
      {#each [[1, shown?.night ? "Skip tonight" : "Skip the next window"], [3, "Three windows"], [7, "A week"]] as const as [n, t] (n)}<button type="button" class="b" class:p={windows === n} aria-pressed={windows === n} onclick={() => (windows = n)}>{t}</button>{/each}
    </div>
    <input class="zq" type="text" bind:value={why} maxlength="200" placeholder="Why? For example: month-end close (optional)" aria-label="Why the update waits" autocomplete="off" />
    {@render failure(p.id)}
    <div class="pact"><button type="button" class="b p" disabled={busy === p.id} onclick={() => postpone(p)}>Move it</button><button type="button" class="b" onclick={() => (postponing = undefined)}>Never mind</button></div>
  </Sheet>
{/if}

{#if reading}
  {@const r = reading}
  <Sheet title="What the new {title(r.app)} brings" icon="log" onclose={() => (reading = undefined)}>
    {#if noteFail}<Failure error={noteFail} doing="reading the release notes" onretry={() => readNotes(r.app, r.version)} />
    {:else if !notes}<p class="says">Reading the project's release notes …</p>
    {:else if !notes.available}
      <p class="says">{notes.why || "The project has no release notes I can read."} I will not guess what changes. The backup and the check protect the update either way: it goes back by itself if the app is not healthy.</p>
    {:else}
      <p class="says">Version {r.version}, from the project's own release notes{notes.title ? `: ${notes.title}` : ""}. I show them as they are.</p>
      <ul class="rn">{#each notes.lines as l, n (n)}<li class:li={l.startsWith("- ")}>{l.replace(/^- /, "")}</li>{/each}</ul>
      <div class="pact">
        {#if ask.can}<button type="button" class="b" onclick={() => ((reading = undefined), ask.open(`What does the newer version of ${title(r.app)} change for us, in plain words?`, "Updates", true))}><Icon name="chat" size={14} />Say it in plain words</button>{/if}
        {#if notes.url}<a class="b q" href={notes.url} target="_blank" rel="noreferrer">All of it at the project ›</a>{/if}
      </div>
    {/if}
  </Sheet>
{/if}

{#if windowing && win}
  <Sheet title="When updates run" icon="log" mid onclose={() => (windowing = false)}>
    <UpdateWindow {win} onchanged={(w) => ((win = w), void load())} />
  </Sheet>
{/if}

<style>
  .top {
    margin-top: var(--s8);
  }
  .sel {
    display: grid;
    grid-template-columns: 48px minmax(0, 1fr);
    gap: 16px;
    align-items: start;
    padding: var(--s4) var(--s4) var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    animation: rise 0.3s var(--ease) both;
  }
  .dt > b {
    font-size: var(--t-lead);
  }
  .dt p:not(.said) {
    margin: 4px 0 0;
    max-width: 68ch;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .hop {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    margin-left: 12px;
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .hop b:first-child {
    font-weight: 400;
    color: var(--mute);
  }
  .hop i {
    position: relative;
    width: 34px;
    height: 1.5px;
    background: var(--ink);
    transform-origin: left;
    animation: growx 0.5s 0.15s var(--ease) both;
  }
  .hop i::after {
    content: "";
    position: absolute;
    right: -1px;
    top: -3.25px;
    border: 4px solid transparent;
    border-left: 6px solid var(--ink);
    border-right: 0;
  }
  .pact {
    flex-wrap: wrap;
  }
  .pact.in {
    margin: 4px 0 12px 44px;
  }
  .sel .pact .b:not(.p, .q) {
    background: var(--surface);
  }
  .said {
    display: flex;
    gap: 8px;
    align-items: center;
    margin: 8px 0 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .tfail {
    margin: 8px 0;
  }
  .b.q {
    background: transparent;
    color: var(--link);
  }
  .dial {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 24px;
    margin-top: var(--s3);
  }
  .dial p {
    flex: 1 1 140px;
    margin: 0;
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  .month {
    display: flex;
    align-items: flex-end;
    gap: 3px;
    height: 34px;
    margin: var(--s3) 0 var(--s4);
    border-bottom: 1px solid var(--hl);
  }
  .month span {
    flex: 1 1 0;
    display: grid;
    justify-items: center;
    align-content: end;
    gap: 3px;
    height: 100%;
    padding-bottom: 5px;
  }
  .month i {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--viz);
    animation: pop 0.4s 0.3s var(--ease) both;
  }
  .month i.bk {
    background: transparent;
    box-shadow: inset 0 0 0 2px var(--warn);
  }
  .opts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: var(--s3);
  }
  .rn {
    margin: 0 0 var(--s3);
    padding: 0;
    list-style: none;
    display: grid;
    gap: 6px;
    color: var(--t2);
  }
  .rn li.li {
    padding-left: 16px;
    position: relative;
  }
  .rn li.li::before {
    content: "";
    position: absolute;
    left: 4px;
    top: 0.6em;
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--mute);
  }
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .zq {
    width: 100%;
    height: 40px;
    padding: 0 14px;
    margin-bottom: var(--s2);
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
  }
  @container sec (max-width: 560px) {
    .hop {
      display: flex;
      margin: 4px 0 0;
    }
  }
  @container sheet (max-width: 750px) {
    .pact.in {
      margin-left: 0;
    }
  }
</style>
