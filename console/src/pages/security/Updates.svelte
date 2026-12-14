<script lang="ts">
  // Updates (E-552): what changes in the apps' versions this week, as a
  // line of days with each update an app's tile; what runs now, what comes
  // in the window and what waits for a person. Below it how every update
  // runs and when. Admins decide, hold and undo; auditors read.
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { headline, safety, type Change } from "../../lib/change";
  import { Word } from "../../lib/layers";
  import { logoKeys, mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import { behind, isVersion, runsIn, stuck, timeline, versionOf, whenOf, type Item } from "../../lib/updates";
  import { browserZone, clockIn, describe, find, isUTC, span, zones, zoneTime } from "../../lib/zone";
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
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Stepper from "../../ds/page/Stepper.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import UpdateFlow from "../../ds/viz/UpdateFlow.svelte";
  import UpdateLine from "../../ds/viz/UpdateLine.svelte";
  import type { PageProps } from "../page";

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
  const waiting = $derived(versions.filter((c) => c.phase === "WaitingForApproval"));
  const mine = $derived(waiting.filter((c) => c.mayDecide));
  const held = $derived(apps && catalog && changes ? behind(apps, catalog, changes) : []);
  const due = $derived(held.filter((b) => b.auto && !b.tried));
  const holding = $derived(held.filter((b) => !b.auto || b.tried));
  const failedOnes = $derived(changes ? stuck(changes) : []);
  const slots = $derived(changes ? timeline(changes, held, shown?.night ? "Tonight" : "Next window", Date.now(), plans ?? []) : []);
  const items = $derived(slots.flatMap((s) => s.items));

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
    return { title: "Everything is up to date.", sub: "Every app runs the catalog's newest version.", dot: "" as const, acting: false };
  });
  $effect(() => dots.set("/updates", mine.length ? "bad" : hd.acting ? "warn" : undefined));

  // The line of the week: what it holds, in one sentence.
  const statement = $derived.by(() => {
    const doneWeek = slots.filter((s) => s.when === "past" || s.when === "now").flatMap((s) => s.items).filter((i) => i.kind === "done").length;
    const parts = [
      running.length ? `${Word(running.length).toLowerCase()} running now` : "",
      due.length ? `${Word(due.length).toLowerCase()} ${when}` : "",
      waiting.length + holding.length ? `${Word(waiting.length + holding.length).toLowerCase()} waiting for a decision` : "",
    ].filter(Boolean);
    const s = parts.length ? parts.join(", ") : doneWeek ? `${plural(doneWeek, "update")} this week, all done` : "No updates this week";
    return s[0]!.toUpperCase() + s.slice(1);
  });

  // The update the detail under the line shows: the one picked, else the first that runs or waits.
  let picked = $state<string>();
  const sel = $derived(items.find((i) => i.id === picked) ?? items.find((i) => i.kind === "run") ?? items.find((i) => i.kind === "plan" || i.kind === "wait") ?? items.at(-1));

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
  const outcome = (c: Change) => (c.approval.required && !c.approval.decision ? "Sent for approval. It runs once someone says yes under Changes." : "On its way. It runs in a moment, with a backup first.");
  const patch = (app: string, p: Record<string, unknown>, reason: string) => api.PATCH("/v0/apps/{name}", { params: { path: { name: app } }, body: { patch: p, reason } });
  const updateTo = (b: Item) => act(b.id, async () => outcome(must(await patch(b.app, { version: b.version }, `update to ${b.version} from the console`))));
  const hold = (b: Item) => act(b.id, async () => outcome(must(await patch(b.app, { autoUpdate: false }, "held at its version in the console: no more updates from the catalog"))));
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

  // The window: an admin moves it right here.
  let start = $state<number>();
  let hours = $state<number>();
  const s0 = $derived(start ?? win?.start ?? 1);
  const h0 = $derived(hours ?? win?.hours ?? 4);
  const moved = $derived(!!win && (s0 !== win.start || h0 !== win.hours));
  const preview = $derived(win ? span(s0, h0, win.timeZone) : undefined);
  const hh = (h: number) => `${String(h).padStart(2, "0")}:00`;
  const saveWindow = () =>
    act("window", async () => {
      win = must(await api.PUT("/v0/update-settings", { body: { start: s0, hours: h0 } }));
      start = hours = undefined;
      return `Saved. Apps update ${span(win.start, win.hours, win.timeZone).there}.`;
    });
  const setSource = (v: "apply" | "wait") =>
    act("source", async () => {
      win = must(await api.PUT("/v0/update-settings", { body: { sourceUpdates: v } }));
      return v === "apply" ? "New builds of your own apps now apply by themselves." : "New builds of your own apps now wait for an admin.";
    });

  // Where the company is: the zone the window is counted in.
  let zoning = $state(false);
  let query = $state("");
  const zoneRows = $derived(query.trim() ? find(zones(), query).slice(0, 8) : [...new Set([win?.timeZone || "UTC", ...(isUTC(browserZone()) ? [] : [browserZone()])])].map((z) => describe(z)));
  const setZone = (timeZone: string) =>
    act("zone", async () => {
      win = must(await api.PUT("/v0/update-settings", { body: { timeZone } }));
      zoning = false;
      query = "";
      return `Saved. The window now counts in ${zoneTime(timeZone)}.`;
    });

  // Lately: the version updates of the last 30 days.
  const lately = $derived(versions.filter((c) => c.phase === "Succeeded" || c.phase === "RolledBack" || c.phase === "Failed").filter((c) => Date.now() - Date.parse(whenOf(c)) < 30 * 86_400_000).sort((a, b) => whenOf(b).localeCompare(whenOf(a))));
  const latest = $derived(lately[0]);
  const ended = (c: Change) => (c.phase === "Succeeded" ? `updated to ${versionOf(c)}` : `could not take ${versionOf(c)}, back as it was`);
</script>

{#snippet failure(key: string)}{#if tried[key]}<div class="tfail"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}{/snippet}
{#snippet said(key: string)}{#if done[key]}<p class="said"><Icon name="check" size={14} />{done[key]}</p>{/if}{/snippet}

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
        <div class="pact">
          <button type="button" class="b p" disabled={busy === c.name} onclick={() => decide(c, true)}>Yes</button>
          <button type="button" class="b" disabled={busy === c.name} onclick={() => decide(c, false)}>No</button>
          <button type="button" class="b q" onclick={() => readNotes(c.app, versionOf(c))}><Icon name="log" size={14} />What changes?</button>
          {#if ask.can}<button type="button" class="b q" onclick={() => ask.open(`About "${headline(c, title(c.app))}": `, "Updates")}><Icon name="chat" size={14} />Ask first</button>{/if}
        </div>
      {/if}
    {/each}
  </Need>
{/if}

{#if loaded}
  <div class="dh"><span class="ct"><Icon name="up" /><span>This week</span></span><a class="lk" href="/apps">Each app's version is on its page ›</a></div>
  <div class="dwrap">
    <section class="dsec">
      {#if lost.changes}
        <div class="ds-b first"><b>I could not read the updates</b></div>
        <Failure error={lost.changes} onretry={load} />
      {:else}
        <div class="ds-b first"><b>{statement}</b><span>Updates run in the update window, each with a backup right before. Pick one to see what it is and what you can do with it.</span></div>
        <UpdateLine {slots} bind:selected={picked} app={logo} />
        {#if sel}
          <div class="nsr">
            {@render detail(sel)}
          </div>
        {/if}
      {/if}
      {#if lost.apps || lost.catalog || lost.plans}<Failure error={lost.apps ?? lost.catalog ?? lost.plans} doing="reading which apps are behind the catalog" onretry={load} />{/if}
    </section>
  </div>

  <div class="dgrid">
    <AskBand title="Bad time for an update?" sub="Say when it does not suit you, or what is different since an update." placeholder="What is going on?" about="Updates" suggest={["No updates tonight, please", "An app is slow since its update", "What changes with the next update?"]} />

    <Section icon="sec" title="How it runs" statement="Back up first, then check" caption="Every update runs like this. An app is away for a minute or two while it updates." wide>
      <UpdateFlow
        steps={[
          { icon: "backup", title: "Back up", note: "the app and its data, right before" },
          { icon: "up", title: "Update", note: shown ? `${shown.night ? "at night, " : ""}${shown.there}` : "in the update window" },
          { icon: "check", title: "Check", note: "its health check, then what it usually does" },
          { icon: "apps", title: "Runs on", note: "with the new version" },
        ]}
      />
      <p class="back"><Icon name="undo" size={14} />If the check fails, I put the backup back by myself and the app runs as before. Nothing is tried twice: a version that went back waits for you.</p>
      {#if win}
        <Row icon="log" title="Update window" note={preview ? `${preview.there}${preview.yours ? ` (${preview.yours})` : ""}` : ""}>
          {#snippet trail()}
            {#if admin}
              <Stepper label="Starts at" value={hh(s0)} down={() => (start = (s0 + 23) % 24)} up={() => (start = (s0 + 1) % 24)} />
              <Stepper label="For how many hours" value={plural(h0, "hour")} down={() => (hours = h0 - 1)} up={() => (hours = h0 + 1)} min={h0 <= 1} max={h0 >= 24} />
            {/if}
          {/snippet}
        </Row>
        {#if moved}
          {@render failure("window")}
          <div class="pact"><button type="button" class="b p" disabled={busy === "window"} onclick={saveWindow}>Save</button><button type="button" class="b" onclick={() => (start = hours = undefined)}>Discard</button></div>
        {:else}{@render said("window")}{/if}
        <Row icon="globe" title="Where your company is" note={win.timeZone ? `${zoneTime(win.timeZone)}, ${clockIn(win.timeZone)} there now` : "Not set yet: the window counts in UTC"}>
          {#snippet trail()}{#if admin}<button type="button" class="b" onclick={() => (zoning = true)}>Change</button>{/if}{/snippet}
        </Row>
        {@render said("zone")}
        <Row icon="tools" title="New builds of your own apps" note={win.sourceUpdates === "apply" ? "apply by themselves, any time of day, with a backup first" : "wait for an admin"}>
          {#snippet trail()}{#if admin}<span class="seg2" role="group" aria-label="New builds of your own apps">{#each [["wait", "Wait for an admin"], ["apply", "Apply by themselves"]] as const as [v, t] (v)}<button type="button" class:on={win?.sourceUpdates === v} aria-pressed={win?.sourceUpdates === v} disabled={busy === "source"} onclick={() => win?.sourceUpdates !== v && setSource(v)}>{t}</button>{/each}</span>{/if}{/snippet}
        </Row>
        {@render failure("source")}{@render said("source")}
        <Tech cells={[["Window opens", `${hh(win.start)} ${zoneTime(win.timeZone)}`], ["Open for", plural(win.hours, "hour")], ["Time zone", win.timeZone || "UTC"], ["New builds", win.sourceUpdates]]} />
      {:else if lost.window}
        <Failure error={lost.window} onretry={load} />
      {/if}
    </Section>

    {#if lately.length}
      <Section icon="log" title="Lately" statement={lately.every((c) => c.phase === "Succeeded") ? "Every update went well" : `${plural(lately.filter((c) => c.phase !== "Succeeded").length, "update")} went back`} caption="The version updates of the last 30 days. One that went well can be taken back on its page.">
        {#each lately.slice(0, 6) as c (c.name)}
          <Row title={title(c.app)} note="{ended(c)} · {ago(whenOf(c))}" href="/changes/{encodeURIComponent(c.name)}">
            {#snippet lead()}<AppIcon title={title(c.app)} mark={logo(c.app).mark} size={32} />{/snippet}
            {#snippet trail()}{#if c.phase === "Succeeded"}<Ok text="done" />{:else}<span class="zs"><i></i>went back</span>{/if}{/snippet}
          </Row>
        {/each}
        {#if lately.length > 6}<a class="lk more" href="/changes">All {lately.length} in Changes ›</a>{/if}
      </Section>
    {/if}

    {#if latest}<Last text="Latest here: {title(latest.app)} {ended(latest)}, {ago(whenOf(latest))}" label="the apps" />{/if}
  </div>
{/if}

{#snippet detail(i: Item)}
  {@const a = logo(i.app)}
  {#if i.change}
    {@const c = i.change}
    <Row title={headline(c, a.title)} note={i.kind === "done" ? `Done ${ago(whenOf(c))}. A backup from right before is kept.` : i.kind === "failed" ? (c.message?.split(". ")[0] ?? "It did not pass its check") + ". It runs as before." : i.kind === "run" ? "Running now: the backup is taken, the new version starts and gets checked." : `${c.reason || "Asked"} · ${safety(c)}`} href="/changes/{encodeURIComponent(c.name)}">
      {#snippet lead()}<AppIcon title={a.title} mark={a.mark} state={i.kind === "run" ? "upd" : i.kind === "wait" ? "need" : ""} size={32} />{/snippet}
      {#snippet trail()}<span class="lk">Details ›</span>{/snippet}
    </Row>
    {#if done[c.name]}{@render said(c.name)}{:else}
      {@render failure(c.name)}
      {#if admin && i.kind === "done"}
        <div class="pact"><button type="button" class="b" disabled={busy === c.name} onclick={() => undo(c)}><Icon name="undo" size={14} />Take it back</button></div>
      {:else if i.kind === "wait" && c.mayDecide}
        <div class="pact"><button type="button" class="b p" disabled={busy === c.name} onclick={() => decide(c, true)}>Yes</button><button type="button" class="b" disabled={busy === c.name} onclick={() => decide(c, false)}>No</button></div>
      {/if}
    {/if}
  {:else if i.behind}
    {@const b = i.behind}
    {@const pl = i.plan}
    {@const post = pl?.state === "postponed" ? pl : undefined}
    <Row title={a.title} note="{b.from} → {b.to} · {b.tried ? `${b.to} went back once, so it is not tried again by itself` : post?.runsAt ? `moved to ${runsIn(post.runsAt)}${post.postponed?.by ? ` by ${post.postponed.by}` : ''}${post.postponed?.reason ? `: ${post.postponed.reason}` : ''}` : b.auto ? `takes it by itself ${pl?.runsAt ? runsIn(pl.runsAt) : when}` : 'holds its version: updates from the catalog wait for you'}" href="/apps/{encodeURIComponent(b.app)}">
      {#snippet lead()}<AppIcon title={a.title} mark={a.mark} state={b.auto && !b.tried ? "" : "need"} size={32} />{/snippet}
      {#snippet trail()}<span class="lk">Open ›</span>{/snippet}
    </Row>
    {@render said(i.id)}
    {@render failure(i.id)}
    <div class="pact">
      {#if admin}
        {#if b.auto && !b.tried}
          {#if post}<button type="button" class="b" disabled={busy === i.id} onclick={() => resume(i)}>Run it in the next window</button>
          {:else}<button type="button" class="b" disabled={busy === i.id} onclick={() => ((windows = 1), (postponing = i))}>Not now</button>{/if}
          <button type="button" class="b" disabled={busy === i.id} onclick={() => hold(i)}>Hold this version</button>
        {:else}<button type="button" class="b p" disabled={busy === i.id} onclick={() => updateTo(i)}>Update to {b.to}</button>{/if}
      {/if}
      <button type="button" class="b q" onclick={() => readNotes(b.app, b.to)}><Icon name="log" size={14} />What changes?</button>
    </div>
  {/if}
{/snippet}

{#if postponing}
  {@const p = postponing}
  <Sheet title="Not now for {title(p.app)}" icon="up" onclose={() => (postponing = undefined)}>
    <p class="says">{title(p.app)} stays on {p.behind?.from ?? "its version"} for now. After that the update window takes {p.version} as usual, with a backup first.</p>
    <span class="seg2" role="group" aria-label="How long">
      {#each [[1, shown?.night ? "Skip tonight" : "Skip the next window"], [3, "Three windows"], [7, "A week"]] as const as [n, t] (n)}<button type="button" class:on={windows === n} aria-pressed={windows === n} onclick={() => (windows = n)}>{t}</button>{/each}
    </span>
    <input class="zq" type="text" bind:value={why} maxlength="200" placeholder="Why? For example: month-end close (optional)" aria-label="Why the update waits" autocomplete="off" />
    {@render failure(p.id)}
    <div class="pact"><button type="button" class="b p" disabled={busy === p.id} onclick={() => postpone(p)}>Move it</button><button type="button" class="b" onclick={() => (postponing = undefined)}>Never mind</button></div>
  </Sheet>
{/if}

{#if reading}
  <Sheet title="What {title(reading.app)} {reading.version} brings" icon="log" onclose={() => (reading = undefined)}>
    {#if noteFail}<Failure error={noteFail} doing="reading the release notes" onretry={() => reading && readNotes(reading.app, reading.version)} />
    {:else if !notes}<p class="says">Reading the project's release notes …</p>
    {:else if !notes.available}
      <p class="says">{notes.why || "The project has no release notes I can read."} I will not guess what changes. You can ask the project, or let the backup and the check protect the update: it goes back by itself if the app is not healthy.</p>
    {:else}
      <p class="says">From the project's own release notes{notes.title ? `: ${notes.title}` : ""}. I show them as they are.</p>
      <ul class="rn">{#each notes.lines as l, n (n)}<li class:li={l.startsWith("- ")}>{l.replace(/^- /, "")}</li>{/each}</ul>
      {#if notes.url}<a class="lk" href={notes.url} target="_blank" rel="noreferrer">All of it at the project ›</a>{/if}
    {/if}
  </Sheet>
{/if}

{#if zoning && win}
  <Sheet title="Where your company is" icon="globe" onclose={() => (zoning = false)}>
    <p class="says">The update window and the cell's nightly work count in this time zone. Type the nearest large city.</p>
    <input class="zq" type="search" bind:value={query} placeholder="A city, such as New York" aria-label="Search a city or time zone" autocomplete="off" spellcheck="false" />
    {#each zoneRows as z (z.id)}
      <button type="button" class="prow zr" class:on={z.id === win.timeZone} disabled={busy === "zone"} onclick={() => setZone(z.id)}>
        <span class="mt neu"><Icon name="globe" /></span>
        <span class="nm">{z.city}<small>{[z.region, z.name].filter(Boolean).join(" · ")}{z.id === browserZone() ? " · your browser" : ""}</small></span>
        <span class="tr">{clockIn(z.id)}</span>
      </button>
    {/each}
    {#if query.trim() && !zoneRows.length}<p class="says">No time zone is named so. Type the nearest large city in the same zone, such as Berlin for Munich.</p>{/if}
    {@render failure("zone")}
  </Sheet>
{/if}

<style>
  .nsr {
    border-top: 1px solid var(--hl);
    padding-top: var(--s3);
  }
  .said {
    display: flex;
    gap: 6px;
    align-items: flex-start;
    margin: 4px 0 8px 44px;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .pact {
    flex-wrap: wrap;
    margin: 4px 0 12px 44px;
  }
  .tfail {
    margin: 4px 0;
  }
  .back {
    display: flex;
    gap: 8px;
    align-items: flex-start;
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    color: var(--mute);
    line-height: 1.35;
  }
  .b.q {
    background: transparent;
    color: var(--link);
    gap: 6px;
  }
  .zs {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
    white-space: nowrap;
  }
  .zs i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--warn);
  }
  .more {
    display: inline-block;
    margin-top: var(--s2);
    font-size: var(--t-sm);
  }
  .seg2 button {
    border: 0;
    background: none;
    font: inherit;
    color: var(--mute);
    padding: 4px 12px;
    border-radius: var(--r-pill);
    cursor: pointer;
    white-space: nowrap;
  }
  .seg2 button.on {
    background: var(--surface);
    color: var(--ink);
    box-shadow: var(--shadow-sm);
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
    font: inherit;
    color: var(--ink);
  }
  .zr {
    width: 100%;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    font: inherit;
    color: inherit;
    text-align: left;
    cursor: pointer;
    padding: 8px;
  }
  .zr:hover,
  .zr.on {
    background: var(--tint);
  }
  @container sheet (max-width: 750px) {
    .said,
    .pact {
      margin-left: 0;
    }
  }
</style>
