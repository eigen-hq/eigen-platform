<script lang="ts">
  // Updates (E-552, E-577): the apps on their way to new versions along a
  // line of time, with what one can do about the one picked; who decides
  // about each app; when updates run. Admins decide and undo; auditors read.
  import { byWhom, personName } from "../../lib/who";
  import { api, must } from "../../lib/api/client";
  import { joining } from "../../lib/api/parts";
  import type { components } from "../../lib/api/schema";
  import { headline, obj, type Change } from "../../lib/change";
  import { Word } from "../../lib/layers";
  import { logoKeys, mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import { ago, day, dayIn } from "../../lib/time";
  import { behind, dayUnder, isVersion, neverRan, runsIn, stuck, timeline, versionOf, whenOf, type Item } from "../../lib/updates";
  import { clockIn, span, zoneTime } from "../../lib/zone";
  import { upToDate } from "../../lib/visit.svelte";
  import { theme } from "@cell/ui/theme";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import More from "../../ds/page/More.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Folk from "../../ds/viz/Folk.svelte";
  import NightDial from "../../ds/viz/NightDial.svelte";
  import UpdateRoad from "../../ds/viz/UpdateRoad.svelte";
  import UpdateTrack, { type At } from "../../ds/viz/UpdateTrack.svelte";
  import { waits as stillWaits } from "../../lib/decide";
  import type { PageProps } from "../page";
  import NotNow from "./NotNow.svelte";
  import PlatformUpdate from "./PlatformUpdate.svelte";
  import ReleaseNotes from "./ReleaseNotes.svelte";
  import UpdateWindow from "./UpdateWindow.svelte";
  import WhoDecides from "./WhoDecides.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Fence from "../../ds/page/Fence.svelte";
  import { phone } from "../../ds/phone.svelte";

  let { admin }: PageProps = $props();
  type S = components["schemas"];

  let changes = $state<Change[]>();
  let apps = $state<S["App"][]>();
  let win = $state<S["UpdateSettings"]>();
  let plans = $state<S["PendingUpdate"][]>();
  let platform = $state<S["PlatformUpdate"]>();
  let lost = $state<Record<string, unknown>>({});
  let loaded = $state(false);

  const part = joining(lost);
  async function load(from = api) {
    await Promise.all([
      part("changes", from.GET("/v0/changes").then(must), (v) => (changes = v)),
      part("apps", from.GET("/v0/apps").then(must), (v) => (apps = v)),
      part("window", from.GET("/v0/update-settings").then(must), (v) => (win = v)),
      part("plans", from.GET("/v0/updates").then(must), (v) => (plans = v)),
      part("platform", from.GET("/v0/platform-update").then(must), (v) => (platform = v)),
    ]);
    loaded = true;
  }
  upToDate(load, { every: 30000 });

  const title = (app: string) => apps?.find((a) => a.name === app)?.title || app;
  const logo = (app: string) => {
    const a = apps?.find((x) => x.name === app);
    return { title: title(app), mark: mark(a ? logoKeys(a) : [app]) };
  };

  // The window in words, in the company's time and the reader's.
  const shown = $derived(win ? span(win.start, win.hours, win.timeZone) : undefined);
  const when = $derived(shown ? (shown.night ? "tonight" : shown.from ? "in the update window" : "in the next hours") : "in the update window");

  const versions = $derived((changes ?? []).filter(isVersion));
  const running = $derived(versions.filter((c) => c.phase === "Running" || c.phase === "Pending"));
  const mine = $derived(versions.filter((c) => c.phase === "WaitingForApproval" && c.mayDecide));
  const held = $derived(apps && changes ? behind(apps, changes) : []);
  const placeless = $derived(new Set((plans ?? []).filter((p) => p.state === "noBackup").map((p) => p.app)));
  const blocked = $derived(held.filter((b) => b.auto && !b.tried && placeless.has(b.app)));
  const due = $derived(held.filter((b) => b.auto && !b.tried && !placeless.has(b.app)));
  const holding = $derived(held.filter((b) => !b.auto || b.tried));
  const failedOnes = $derived(changes ? stuck(changes) : []);

  // The answer at the top.
  const hd = $derived.by(() => {
    if (platform?.state === "running") return { title: "The platform updates itself.", sub: "Your apps keep running. The console may be away for a moment.", dot: "" as const, acting: true };
    if (platform?.state === "stuck") return { title: "The platform's update got stuck.", sub: "The machine tries again every hour. Your apps and data are there.", dot: "wait" as const, acting: false };
    const c = running[0];
    if (c) return { title: running.length === 1 ? "An update is running." : `${Word(running.length)} updates are running.`, sub: `${title(c.app)} gets ${versionOf(c)}.`, dot: "" as const, acting: true };
    if (mine.length) return { title: mine.length === 1 ? "An update waits for your OK." : `${Word(mine.length)} updates wait for your OK.`, sub: mine.map((m) => title(m.app)).join(", "), dot: "wait" as const, acting: false };
    if (blocked.length) return { title: blocked.length === 1 ? `${blocked[0]!.title} waits with its update.` : `${Word(blocked.length)} updates wait.`, sub: "I copy an app before I update it, so that I can restore it. Tell me where the copies go, and I start.", dot: "warn" as const, acting: false };
    const f = failedOnes[0];
    if (f) return { title: failedOnes.length === 1 ? `${title(f.app)} stayed on its version.` : `${Word(failedOnes.length)} updates did not work.`, sub: neverRan(f) ? `The update to ${versionOf(f)} did not start. Nothing changed${held.some((b) => b.app === f.app && b.auto) ? `, and I try again ${when}` : ""}.` : `${versionOf(f)} did not pass its check. Nothing is lost.`, dot: "warn" as const, acting: false };
    if (lost.changes || lost.apps) return { title: "I could not check for updates.", sub: "Nothing is lost. What runs keeps running on its version.", dot: "warn" as const, acting: false };
    if (due.length) return { title: "Everything is up to date.", sub: `${due.length === 1 ? "One update comes" : `${Word(due.length)} updates come`} ${when}.`, dot: "" as const, acting: false };
    if (holding.length) return { title: holding.length === 1 ? `${holding[0]!.title} holds its version.` : `${Word(holding.length)} apps hold their version.`, sub: holding.length === 1 ? `${holding[0]!.to} is out.` : "Newer ones are out.", dot: "" as const, acting: false };
    return { title: "Everything is up to date.", sub: shown && !shown.from ? "New versions come by themselves, at any hour." : `I look again ${when}.`, dot: "" as const, acting: false };
  });
  $effect(() => dots.set("/updates", mine.length ? "wait" : hd.acting ? "warn" : undefined));

  // The line of time: the last days, now, the nights ahead, and what stands.
  const slots = $derived(changes ? timeline(changes, held, shown?.night ? "Tonight" : shown && !shown.from ? "Coming next" : "Next window", Date.now(), plans ?? []) : []);
  const items = $derived(slots.flatMap((s) => s.items));
  const road = $derived({
    past: items.filter((i) => i.kind === "done" || i.kind === "failed").slice(-5),
    running: items.filter((i) => i.kind === "run"),
    nights: slots.filter((s) => s.when === "next" || s.when === "later").map((s) => ({ key: s.key, label: s.label, note: s.when === "next" ? (shown?.from ? `from ${shown.from}` : "") : "moved", dark: !!shown?.night, items: s.items })),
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
  const patch = async (app: string, p: Record<string, unknown>, reason: string) => must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: app } }, body: { patch: p, reason } }));
  const updateTo = (b: Item) =>
    act(b.id, async () => {
      const c = await patch(b.app, { version: b.version }, `update to ${b.version} from the console`);
      return stillWaits(c) ? "Asked for. Someone approves it under Changes." : "On its way.";
    });
  /** Sets who decides for these apps; answers how many wait for someone's yes. */
  async function setAuto(names: string[], auto: boolean): Promise<number> {
    let waiting = 0;
    for (const n of names) {
      const c = await patch(n, { autoUpdate: auto }, auto ? "takes the catalog's new versions by itself, set in the console" : "held at its version in the console: new versions wait for approval");
      if (stillWaits(c)) waiting++;
    }
    await load();
    return waiting;
  }
  const hold = (b: Item) => act(b.id, async () => ((await setAuto([b.app], false)) ? "Asked for. Someone approves it under Changes." : `${title(b.app)} holds its version.`));

  // The apps the catalog updates: own apps, copies and charts follow their own source.
  const governed = $derived(
    (apps ?? [])
      .filter((a) => !a.owner && !a.copyOf && a.catalog && (!obj(obj(a.spec).source).helm || held.some((b) => b.app === a.name)))
      .map((a) => ({ app: a.name, ...logo(a.name), auto: obj(a.spec).autoUpdate === true })),
  );

  // Moving an update past the next windows, and taking that back.
  let postponing = $state<Item>();
  const postpone = (i: Item, windows: number, why: string) =>
    act(i.id, async () => {
      const r = must(await api.PUT("/v0/updates/{name}/postponement", { params: { path: { name: i.app } }, body: { windows, reason: why || undefined } }));
      postponing = undefined;
      return `${title(i.app)} takes ${r.to} ${r.runsAt ? runsIn(r.runsAt) : "later"}.`;
    });
  const resume = (i: Item) =>
    act(i.id, async () => {
      must(await api.DELETE("/v0/updates/{name}/postponement", { params: { path: { name: i.app } } }));
      return `${title(i.app)} takes ${i.version} in the next window.`;
    });

  // Whose release notes are open.
  let reading = $state<{ app: string; version: string }>();
  const readNotes = (app: string, version: string) => (reading = { app, version });
  const decide = (c: Change, yes: boolean) =>
    act(c.name, async () => {
      if (yes) must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
      else must(await api.POST("/v0/changes/{name}/reject", { params: { path: { name: c.name } } }));
      return yes ? `${title(c.app)} takes ${versionOf(c)} now.` : `${title(c.app)} stays on its version.`;
    });
  const undo = (c: Change) =>
    act(c.name, async () => {
      must(await api.POST("/v0/changes/{name}/undo", { params: { path: { name: c.name } } }));
      return `${title(c.app)} goes back to the version before.`;
    });
  let windowing = $state(false);
  // Where an app stands on its way: the controller notes the backup, then when the checks began.
  const stage = (i: Item): At => (i.kind === "done" ? "done" : i.kind === "failed" && i.change && neverRan(i.change) ? "before" : i.kind === "failed" || i.behind?.tried ? "back" : i.kind !== "run" ? "before" : i.change?.checkedFrom ? "check" : i.change?.backup ? "update" : "backup");

  const offers = $derived.by((): (Offer | false)[] => {
    if (!admin) return [];
    const idle = holding.filter((b) => !b.tried);
    return [
      idle.length > 0 && {
        key: `auto:${idle.map((b) => b.app + b.to).join(",")}`,
        say: idle.length === 1 ? `${idle[0]!.title} is behind.` : `${Word(idle.length)} apps are behind.`,
        why: `I take ${idle.length === 1 ? "it" : "them"} ${when}, and the next ones by myself.`,
        yes: shown?.night ? "Take them tonight" : shown && !shown.from ? "Update them" : "Take them in the next window",
        run: async () => {
          const names = idle.map((b) => b.app);
          const w = await setAuto(names, true);
          return { said: w ? "Asked for. Someone approves it under Changes." : `${idle.length === 1 ? "It comes" : "They come"} ${when}.`, undo: () => setAuto(names, false) };
        },
      },
    ];
  });

  // Lately: the version updates of the last 30 days, a column a day.
  const lately = $derived(versions.filter((c) => c.phase === "Succeeded" || c.phase === "RolledBack" || c.phase === "Failed").filter((c) => Date.now() - Date.parse(whenOf(c)) < 30 * 86_400_000).sort((a, b) => whenOf(b).localeCompare(whenOf(a))));
  const back = $derived(lately.filter((c) => c.phase !== "Succeeded").length);
  const latest = $derived(lately[0]);
  const month = $derived(Array.from({ length: 30 }, (_, i) => lately.filter((c) => Math.floor((Date.now() - Date.parse(whenOf(c))) / 86_400_000) === 29 - i)));
  const ended = (c: Change) => (c.phase === "Succeeded" ? `updated to ${versionOf(c)}` : neverRan(c) ? `did not start on ${versionOf(c)}, nothing changed` : `could not take ${versionOf(c)}, back as it was`);
</script>

{#snippet decides()}
  {#if governed.length}<WhoDecides apps={governed} {admin} set={setAuto} />{/if}
{/snippet}
{#snippet hours()}
  {#if win && shown}
    <Section icon="moon" title="Update window" statement={shown.night ? "While everyone sleeps" : shown.from ? "In the hours you chose" : "At any hour"}>
      {#snippet link()}{#if admin}<button type="button" class="lk" onclick={() => (windowing = true)}>Change</button>{/if}{/snippet}
      <div class="dial">
        <NightDial start={win.start} hours={win.hours} now={Number(clockIn(win.timeZone).slice(0, 2)) + Number(clockIn(win.timeZone).slice(3)) / 60} label="Apps update {shown.there}" />
        <div class="by">
          <span><Icon name="globe" size={16} />{zoneTime(win.timeZone)}{#if shown.yours}<small>{shown.yours}</small>{/if}</span>
          <span><Icon name="tools" size={16} />Own builds<small>{win.sourceUpdates === "apply" ? "by themselves" : "ask first"}</small></span>
        </div>
      </div>
    </Section>
  {:else if lost.window}
    <Section icon="log" title="Update window" statement="I could not read when updates run"><Failure error={lost.window} onretry={() => load()} /></Section>
  {/if}
{/snippet}
{#snippet month30()}
  {#if lately.length}
    <Section icon="log" title="Lately" statement={back ? `${back === 1 ? "One update" : `${Word(back)} updates`} did not work` : "Every update went well"} wide>
      <div class="month" role="img" aria-label="{plural(lately.length, 'update')} in the last 30 days, {back} did not work">{#each month as d, i (i)}<span title={d.length ? d.map((c) => `${title(c.app)} ${ended(c)}`).join("\n") : undefined}>{#each d.slice(0, 4) as c (c.name)}<i class:bk={c.phase !== "Succeeded"} style:--c={theme.level ? theme.ramp((0.45 * i) / (month.length - 1)) : undefined}></i>{/each}</span>{/each}</div>
      <div class="ax" aria-hidden="true"><span>30 days ago</span><span>today</span></div>
      <Folk who={lately.slice(0, 8).map((c) => ({ key: c.name, name: title(c.app), note: c.phase === "Succeeded" ? `${versionOf(c)}, ${dayUnder(whenOf(c), dayIn(whenOf(c)))}` : `${neverRan(c) ? "did not start" : "went back"}, ${dayUnder(whenOf(c), dayIn(whenOf(c)))}`, kind: "app" as const, mark: logo(c.app).mark, tone: c.phase === "Succeeded" ? undefined : ("warn" as const), href: `/changes/${encodeURIComponent(c.name)}` }))} />
      {#if lately.length > 8}<div class="pline0 end"><a class="lk" href="/changes">All {lately.length} in Changes ›</a></div>{/if}
    </Section>
  {/if}
{/snippet}

{#snippet failure(key: string)}{#if tried[key]}<div class="tfail"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}{/snippet}
{#snippet said(key: string)}{#if done[key]}<Notice>{done[key]}</Notice>{/if}{/snippet}

{#if !loaded}
  <Waiting title="Looking at your updates" />
{:else}
  <Head title={hd.title} sub={hd.sub} dot={hd.dot} acting={hd.acting} about="Updates" />
{/if}

{#if loaded}
  <Front>
    {#snippet side()}
      {#if loaded && mine.length}
        <Need>
          {#each mine as c (c.name)}
            <Row title={headline(c, title(c.app))} note="Asked by {c.requester.kind === 'Human' ? personName(c.requester.name) : 'an agent'}, {ago(c.createdAt)}" href="/changes/{encodeURIComponent(c.name)}">
              {#snippet lead()}<AppIcon title={title(c.app)} mark={logo(c.app).mark} state="ask" size={32} />{/snippet}
            </Row>
            {#if done[c.name]}{@render said(c.name)}{:else}
              {@render failure(c.name)}
              <div class="pact in" role="group" aria-label={headline(c, title(c.app))}>
                <button type="button" class="b p" disabled={busy === c.name} onclick={() => decide(c, true)}>Approve</button>
                <button type="button" class="b" disabled={busy === c.name} onclick={() => decide(c, false)}>Decline</button>
                <button type="button" class="b q" onclick={() => readNotes(c.app, versionOf(c))}><Icon name="log" size={14} />What changes?</button>
                {#if ask.can}<button type="button" class="b q askq" aria-label="Ask first" onclick={() => ask.open("", `the update of the app ${c.app} that waits, change ${c.name}`, false, `What do you want to know about this update?`)}><Icon name="chat" size={14} /><span>Ask first</span></button>{/if}
              </div>
            {/if}
          {/each}
        </Need>
      {/if}
          <Offers {offers} about="Updates" />
    {/snippet}
    {#snippet asks()}
      <AskBand
        title="Bad time for an update?"
        placeholder="No updates tonight, please"
        about="Updates"
        deeds={[
          admin && !!win && { icon: "clock", label: "When updates run", go: () => (windowing = true) },
          admin && governed.length > 0 && { icon: "check", label: "Which ask first", href: "#decides" },
        ]}
        suggest={["An app is slow since its update", "What changes with the next update?"]}
      />
    {/snippet}
    <section class="dsec"><Fence>
      <div class="ch"><span class="ct"><Icon name="up" /><h2>This week</h2></span></div>
      {#if lost.changes}
        <div class="ds-b"><b>I could not read the updates</b></div>
        <Failure error={lost.changes} onretry={() => load()} />
      {:else}
        <UpdateRoad {...road} mine={admin} bind:selected={() => sel?.id, (v) => (picked = v)} app={logo} clock={clockIn(win?.timeZone ?? "")} when={(i) => (i.at ? dayUnder(i.at, day(i.at)) : "")} />
        {#if sel}{#key sel.id}<div class="sel">{@render detail(sel)}</div>{/key}{/if}
      {/if}
      {#if !lost.changes && (lost.apps || lost.plans)}<Failure error={lost.apps ?? lost.plans} doing="reading which apps are behind the catalog" onretry={() => load()} />{/if}
    </Fence></section>
  </Front>

  <div class="dgrid">
    {#snippet platformPart()}
    {#if platform}<PlatformUpdate it={platform} {admin} night={!!shown?.night} onchanged={(v) => (platform = v)} />
    {:else if lost.platform}<Section icon="cloud" title="The platform itself" statement="I could not read which version runs"><Failure error={lost.platform} onretry={() => load()} /></Section>{/if}

    {/snippet}
    {#if !phone.current}{@render platformPart()}{/if}

    <More
      title="More"
      wide
      lines={[
        phone.current && (!!platform || !!lost.platform) && { key: "platform", icon: "cloud", name: "The platform itself", is: platform ? platform.version.replace(/^v/, "") : "could not be read", body: platformPart, wide: true },
        governed.length > 0 && { key: "decides", icon: "check", name: "Who decides", is: governed.every((a) => a.auto) ? "all by themselves" : `${governed.filter((a) => !a.auto).length} ask first`, body: decides },
        (!!shown || !!lost.window) && { key: "window", icon: "moon", name: "Update window", is: win && shown ? (shown.from ? `from ${shown.there}` : shown.there) : "could not be read", body: hours },
        lately.length > 0 && { key: "lately", icon: "log", name: "The last 30 days", is: back ? `${back} did not work` : plural(lately.length, "update"), tone: back ? "warn" : undefined, body: month30, wide: true },
      ]}
    />

    {#if latest}<Last text="Last here: {title(latest.app)} {ended(latest)}, {ago(whenOf(latest))}" label="the apps" changes={versions} {title} {admin} onundone={() => load()} />{/if}
  </div>
{/if}

{#snippet detail(i: Item)}
  {@const a = logo(i.app)}
  {@const c = i.change}
  {@const b = i.behind}
  {@const post = i.plan?.state === "postponed" ? i.plan : undefined}
  <div class="top1">
    <b>{a.title}</b>
    <span>
      {#if c}{i.kind === "done" ? ago(whenOf(c)) : i.kind === "failed" ? (c.message?.split(". ")[0] ?? "It did not pass its check") : i.kind === "run" ? "now" : `asked by ${c.requester.kind === "Human" ? c.requester.name : "an agent"}, ${ago(c.createdAt)}`}
      {:else if b}{b.tried ? "went back once" : i.plan?.state === "noBackup" ? "waits for a place for its copy" : post?.runsAt ? `${runsIn(post.runsAt)}${post.postponed?.by ? `, moved by ${byWhom(post.postponed.by)}` : ""}${post.postponed?.reason ? `: ${post.postponed.reason}` : ""}` : b.auto ? (i.plan?.runsAt ? runsIn(i.plan.runsAt) : when) : "holds its version"}{/if}
    </span>
  </div>
  <UpdateTrack app={a} from={b?.from ?? (i.kind === "done" ? undefined : apps?.find((x) => x.name === i.app)?.runningVersion)} to={i.version} at={stage(i)} />
  {#if done[i.id]}{@render said(i.id)}{/if}
  {@render failure(i.id)}
  <div class="pact" role="group" aria-label={a.title}>
    {#if c}
      {#if admin && i.kind === "done" && !done[i.id]}<button type="button" class="b" disabled={busy === c.name} onclick={() => undo(c)}><Icon name="undo" size={14} />Undo</button>
      {:else if i.kind === "wait" && c.mayDecide && !done[i.id]}<button type="button" class="b p" disabled={busy === c.name} onclick={() => decide(c, true)}>Approve</button><button type="button" class="b" disabled={busy === c.name} onclick={() => decide(c, false)}>Decline</button>{/if}
      <button type="button" class="b" onclick={() => readNotes(c.app, versionOf(c))}>What changes?</button>
      <a class="b q" href="/changes/{encodeURIComponent(c.name)}">Details ›</a>
    {:else if b}
      {#if admin}
        {#if i.plan?.state === "noBackup"}
          <a class="b p" href="/backups">Choose where copies go</a>
          <button type="button" class="b" disabled={busy === i.id} onclick={() => hold(i)}>Hold this version</button>
        {:else if b.auto && !b.tried}
          {#if post}<button type="button" class="b" disabled={busy === i.id} onclick={() => resume(i)}>Run it in the next window</button>
          {:else}<button type="button" class="b" disabled={busy === i.id} onclick={() => (postponing = i)}>Not now</button>{/if}
          <button type="button" class="b" disabled={busy === i.id} onclick={() => hold(i)}>Hold this version</button>
        {:else if !done[i.id]}<button type="button" class="b p" disabled={busy === i.id} onclick={() => updateTo(i)}>Update to {b.to}</button>{/if}
      {/if}
      <button type="button" class="b" onclick={() => readNotes(b.app, b.to)}>What changes?</button>
      <a class="b q" href="/apps/{encodeURIComponent(b.app)}">Open ›</a>
    {/if}
  </div>
{/snippet}

{#if postponing}
  {@const p = postponing}
  {#snippet moveFailure()}{@render failure(p.id)}{/snippet}
  <NotNow title={title(p.app)} night={!!shown?.night} busy={busy === p.id} failure={moveFailure} onmove={(windows, why) => postpone(p, windows, why)} onclose={() => (postponing = undefined)} />
{/if}

{#if reading}{@const r = reading}<ReleaseNotes app={r.app} title={title(r.app)} version={r.version} onclose={() => (reading = undefined)} />{/if}

{#if windowing && win}
  <Sheet title="When updates run" icon="log" mid onclose={() => (windowing = false)}>
    <UpdateWindow {win} onchanged={(w) => ((win = w), void load())} />
  </Sheet>
{/if}

<style>
  .sel {
    --under: var(--bg-page);
    display: grid;
    gap: var(--s3);
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    animation: rise 0.3s var(--ease) both;
  }
  .top1 {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 2px 10px;
  }
  .top1 b {
    font-size: var(--t-lead);
  }
  .top1 span {
    font-size: var(--t-sm);
    color: var(--mute);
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
  .by {
    display: grid;
    gap: var(--s3);
    font-size: var(--t-sm);
  }
  .by span {
    display: grid;
    grid-template-columns: 16px auto;
    align-items: center;
    gap: 0 10px;
  }
  .by small {
    grid-column: 2;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ax {
    display: flex;
    justify-content: space-between;
    margin: calc(-1 * var(--s3)) 0 var(--s4);
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .month {
    display: flex;
    align-items: flex-end;
    gap: 3px;
    height: 34px;
    margin: var(--s3) 0 var(--s4);
    border-bottom: 1px solid;
    border-image: linear-gradient(90deg, transparent, var(--hl3) 12%, var(--hl3)) 1;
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
    background: var(--c, var(--ink));
    box-shadow: 0 0 10px 2px color-mix(in oklch, var(--c, transparent) 55%, transparent);
    animation: pop 0.4s 0.3s var(--ease) both;
  }
  .month i.bk {
    background: transparent;
    box-shadow: inset 0 0 0 2px var(--warn), 0 0 12px color-mix(in oklch, var(--warn) 45%, transparent);
  }
  @container sheet (max-width: 750px) {
    .pact.in {
      margin-left: 0;
    }
  }
</style>
