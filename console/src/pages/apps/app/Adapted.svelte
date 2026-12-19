<script lang="ts">
  // An app that runs the company's changed copy of its project (E-497), as a
  // section of the app's page: do the changes still fit? The two sources as
  // a picture, what the last run went through, the next step (take the new
  // version, or hand the task to the coding tool of whoever looks after the
  // changes). Collisions, commits, files, security holes and the log open
  // from their pill; links, commits and the run's sentence are for technicians.
  import { tick } from "svelte";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { collision, FOLLOWS, hostName, joint, misfits, page, repo, steps, type Adaptation } from "../../../lib/adapted";
  import { logoKeys, mark, sourceMark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import { plural } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";
  import Seg from "../../../ds/page/Seg.svelte";
  import Tech from "../../../ds/page/Tech.svelte";

  type App = components["schemas"]["App"];
  type Follow = (typeof FOLLOWS)[number][0];
  let { app, admin, me, onnavigate, onchange }: { app: App; admin: boolean; me: string; onnavigate: (href: string) => void; onchange: () => void } = $props();

  const title = $derived(app.title || app.name);
  const path = $derived({ params: { path: { name: app.name } } });
  let a = $state<Adaptation | null>(null);
  let loadFailed = $state<unknown>(null);
  let failed = $state<unknown>(null);
  let busy = $state(false);
  let copied = $state(false);
  let confirming = $state(false);
  let open = $state<"" | "collisions" | "log" | "security" | "changes" | "task">("");
  const flip = (k: typeof open) => (open = open === k ? "" : k);

  // Read again whenever the app's own summary moved, and while a run is on.
  const moved = $derived(JSON.stringify(app.adapted));
  async function load() {
    try {
      const first = !a;
      a = must(await api.GET("/v0/apps/{name}/adaptation", path));
      loadFailed = null;
      // A link to this section arrives before the section does.
      if (first && location.hash === "#changes") {
        await tick();
        document.getElementById("changes")?.scrollIntoView();
      }
    } catch (e) {
      loadFailed = e;
    }
  }
  $effect(() => {
    void moved;
    load();
  });

  async function act(what: () => Promise<unknown>) {
    if (busy) return;
    busy = true;
    failed = null;
    try {
      await what();
      await load();
      onchange();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
      confirming = false;
    }
  }
  // Looks at the project's newest version and what was pushed to the copy.
  const look = () =>
    act(async () => {
      const d = must(await api.POST("/v0/deploys/{name}/again", { params: { path: { name: a!.deploy! } }, body: {} }));
      onnavigate(itemPath("/deploys", d.name));
    });
  const setFollow = (f: Follow) =>
    act(async () => must(await api.PUT("/v0/deploys/{name}/updates", { params: { path: { name: a!.deploy! } }, body: { follow: f, apply: a!.updates?.apply } })));
  const back = () =>
    act(async () => {
      const r = await api.DELETE("/v0/apps/{name}/adaptation", path);
      if (r.response.status === 204) return;
      const x = must(r) as { name: string; stage?: string } | undefined;
      // The project's own source is built again: its deploy shows the way.
      if (x?.stage) onnavigate(itemPath("/deploys", x.name));
    });

  async function copy() {
    try {
      await navigator.clipboard.writeText(a!.task!.text);
      copied = true;
      setTimeout(() => (copied = false), 2400);
    } catch {
      open = "task"; // it stays selectable there
    }
  }

  // Who looks after it, and the version a copy without history started from.
  let people = $state<components["schemas"]["User"][] | null>(null);
  let keeper = $state("");
  async function pickKeeper() {
    try {
      people = must(await api.GET("/v0/users")).filter((u) => u.active);
      keeper = a?.keeper ?? me;
    } catch (e) {
      failed = e;
    }
  }
  const saveKeeper = () =>
    act(async () => {
      must(await api.PUT("/v0/apps/{name}/adaptation", { ...path, body: { keeper } }));
      people = null;
    });
  let base = $state("");
  let branch = $state("");
  const rerun = (body: components["schemas"]["AdaptationRequest"]) =>
    act(async () => {
      const r = must(await api.PUT("/v0/apps/{name}/adaptation", { ...path, body }));
      if ("name" in r) onnavigate(itemPath("/deploys", r.name));
    });

  const fit = $derived(a?.fit);
  const going = $derived(a?.state === "checking" || a?.state === "waits" || a?.state === "asks" || a?.state === "back");
  const SAYS: Record<Adaptation["state"], string> = {
    none: "The original",
    current: "Your changes fit",
    new: "A new version is out",
    pushed: "You pushed new commits",
    checking: "Looking whether they fit",
    waits: "They fit",
    asks: "Needs an answer from you",
    collides: "They do not fit",
    unrelated: "No shared history with the project",
    build: "They do not build with",
    copy: "They do not run with",
    failed: "The last run ended early",
    stopped: "Stopped",
    back: "Going back to the original",
  };
  // A project that names no versions is followed by a branch.
  const noVersions = $derived(!!a && a.state === "current" && !a.newest && !a.branch);

  // The picture: the project and the copy come together, or do not, and what runs of it.
  const j = $derived(a ? joint(a) : null);
  const ICON: Record<string, IconName> = { check: "check", x: "x", alert: "warn" };
  const project = $derived(repo(a?.project));
  const mine = $derived(repo(a?.copy?.url));
  const projectName = $derived(project.path.split("/").at(-1) || title);
  const newest = $derived(a?.newest || fit?.version);
  const yours = $derived([fit?.commitCount ? plural(fit.commitCount, "commit") : "", fit?.fileCount ? `${plural(fit.fileCount, "file")} changed` : ""].filter(Boolean).join(", ") || (fit && fit.result !== "Unrelated" ? "no changes yet" : "your changes"));
  const runsOk = $derived(a?.state === "current" || a?.state === "pushed");
  const follow = $derived<Follow>(a?.updates?.follow ?? "hold");
  const advisory = (id: string) => (id.startsWith("GHSA") ? `https://github.com/advisories/${id}` : `https://www.cve.org/CVERecord?id=${id}`);
</script>

{#if a && a.state !== "none"}
  <section class="dsec wide" class:need={misfits(a.state)} id="changes" aria-label="Your changes. {a.line}">
    <div class="ch">
      <span class="ct"><Icon name="wrench" /><span>Your changes</span></span>
      {#if admin && a.deploy}<a class="lk" href={itemPath("/deploys", a.deploy)}>{a.state === "checking" ? "Follow it ›" : a.state === "asks" || a.state === "failed" ? "See why ›" : "The last run ›"}</a>{/if}
    </div>
    <div class="ds-b hd" role={misfits(a.state) ? "alert" : undefined}>
      <b>{SAYS[a.state]}{#if newest && (misfits(a.state) || a.state === "waits") && a.state !== "unrelated"}&nbsp;{newest}{/if}</b>
      {#if admin && a.deploy}
        <span class="ax-acts">
          {#if a.task}<button class="b p" onclick={copy}><Icon name={copied ? "check" : "copy"} size={13} />{copied ? "Copied" : "Copy the task"}</button>
            <button class="b" aria-expanded={open === "task"} onclick={() => flip("task")}>{open === "task" ? "Less" : "Read it"}</button>{/if}
          {#if a.state === "waits"}<a class="b p" href={itemPath("/deploys", a.deploy)}>See what it brings</a>{/if}
          {#if a.state === "new"}<button class="b p" disabled={busy} onclick={look}>Look now whether they fit</button>
          {:else if a.state === "pushed"}<button class="b p" disabled={busy} onclick={look}>Take my new commits</button>
          {:else if !going && a.state !== "unrelated"}<button class="b" class:p={a.state === "failed" || a.state === "stopped"} disabled={busy} onclick={look}>Look again</button>{/if}
        </span>
      {/if}
    </div>

    {#if open === "task" && a.task}
      <div class="ax-pic pn">
        <b>{a.task.title}</b>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <pre class="ax-mono" tabindex="0">{a.task.text}</pre>
        <a class="lk" href="/assistant">Or let your own assistant solve it ›</a>
      </div>
    {/if}

    <div class="ax-pic">
      <div class="fp {j?.tone}" class:runs={runsOk} role="img" aria-label="{title}: the project and your copy, {j?.says}">
        <div class="src">
          <span class="nd"><AppIcon title={projectName} mark={mark([projectName, ...logoKeys(app)])} size={30} /><span><b>The project</b><small>{newest || `on ${hostName(project.host)}`}{#if a.behind > 1}, {a.behind} ahead{/if}</small></span></span>
          <span class="nd"><AppIcon title={hostName(mine.host) || "Git"} mark={sourceMark("git", page(a.copy?.url))} size={30} /><span><b>Your copy</b><small>{yours}</small></span></span>
        </div>
        <svg class="jn" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
          <path d="M0 25 C 60 25, 50 50, 100 50" vector-effect="non-scaling-stroke" class:far={j?.tone !== "ok"} />
          <path d="M0 75 C 60 75, 50 50, 100 50" vector-effect="non-scaling-stroke" />
        </svg>
        <span class="dot">{#if j && ICON[j.icon]}<Icon name={ICON[j.icon]!} size={13} />{:else}<i></i>{/if}</span>
        <span class="l"><small>{j?.says}</small></span>
        <span class="hub"><AppIcon {title} mark={mark(logoKeys(app))} size={34} /><b>{title}</b><small>{a.on ? (misfits(a.state) ? `stays on ${a.on}` : a.on) : "the original"}</small></span>
      </div>
      {#if fit && a.state !== "unrelated"}
        <ol class="run" aria-label="What the last run went through">
          {#each steps(fit, a.state) as s (s.key)}
            <li class={s.state} title="{s.title} {s.says}"><i></i><b>{s.title}</b>{#if s.state === "failed" || s.state === "skipped"}<small>{s.says}</small>{:else}<span class="vh">{s.says}</span>{/if}</li>
          {/each}
        </ol>
      {/if}
    </div>

    {#if a.state === "unrelated" && admin && !a.task}
      <form class="ax-form gap" onsubmit={(e) => (e.preventDefault(), rerun({ base: base.trim() }))}>
        <label class="ax-fl">Which version did your copy start from?
          <input class="ax-mono" bind:value={base} autocomplete="off" spellcheck="false" placeholder="such as v2.8.0, as the project names it" /></label>
        <div class="ax-acts"><button class="b p" type="submit" disabled={busy || !base.trim()}>Look again</button></div>
      </form>
    {:else if noVersions && admin && !a.task}
      <form class="ax-form gap" onsubmit={(e) => (e.preventDefault(), rerun({ branch: branch.trim() }))}>
        <label class="ax-fl">Which branch of the project do you want to follow?
          <input class="ax-mono" bind:value={branch} autocomplete="off" spellcheck="false" placeholder="such as main" /></label>
        <div class="ax-acts"><button class="b p" type="submit" disabled={busy || !branch.trim()}>Follow it</button></div>
      </form>
    {/if}

    <div class="ax-pills">
      {#if fit?.collisionCount}<button class="ax-pill bad" aria-expanded={open === "collisions"} onclick={() => flip("collisions")}><Icon name="warn" size={14} />{plural(fit.collisionCount, "file collides", "files collide")}</button>{/if}
      {#if fit?.evidence}<button class="ax-pill" aria-expanded={open === "log"} onclick={() => flip("log")}><Icon name="log" size={14} />What it says</button>{/if}
      {#if fit?.security?.length}<button class="ax-pill" aria-expanded={open === "security"} onclick={() => flip("security")}><Icon name="shield" size={14} />{a.state === "current" ? "Closed" : "Closes"} {plural(fit.security.length, "security hole")}</button>{/if}
      {#if fit?.commitCount || fit?.fileCount}<button class="ax-pill" aria-expanded={open === "changes"} onclick={() => flip("changes")}><Icon name="files" size={14} />What you changed</button>{/if}
      {#if admin}<button class="ax-pill" aria-expanded={!!people} title="Hears by mail when the changes do not fit" onclick={() => (people ? (people = null) : pickKeeper())}><Icon name="user" size={14} />{a.keeper ? `Looked after by ${a.keeper}` : "Nobody looks after them yet"}</button>
      {:else if a.keeper}<span class="ax-pill"><Icon name="user" size={14} />Looked after by {a.keeper}</span>{/if}
      {#if admin && a.deploy}<button class="ax-pill" disabled={a.state === "checking" || a.state === "back"} aria-expanded={confirming} onclick={() => (confirming = !confirming)}><Icon name="undo" size={14} />{a.state === "back" ? "On its way back" : "Back to the original"}</button>{/if}
    </div>

    {#if open === "collisions" && fit?.collisionCount}
      <ul class="ax-pic pn ls">
        {#each fit.collisions ?? [] as c (c.path)}
          <li>
            <span class="ax-mono">{c.path}</span>
            <small>{collision(c.kind)}{c.lines?.length ? `, lines ${c.lines.join(", ")}` : ""}</small>
            {#each [["You", c.ours], ["The project", c.theirs]] as const as [who, commits] (who)}
              {#if commits?.length}<small class="sd"><b>{who}</b>{commits.map((x) => x.subject).join("; ")}</small>{/if}
            {/each}
          </li>
        {/each}
        {#if fit.collisionCount > (fit.collisions?.length ?? 0)}<li><small>And {fit.collisionCount - (fit.collisions?.length ?? 0)} more.</small></li>{/if}
      </ul>
    {:else if open === "log" && fit?.evidence}
      <div class="ax-pic pn">
        {#if fit.trial?.message}<b>{fit.trial.message}</b>{/if}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <pre class="ax-mono" tabindex="0">{fit.evidence}</pre>
      </div>
    {:else if open === "security" && fit?.security?.length}
      <div class="ax-pic pn ax-acts">{#each fit.security as id (id)}<a class="lk ax-mono" href={advisory(id)} target="_blank" rel="noopener noreferrer">{id} ↗</a>{/each}</div>
    {:else if open === "changes" && fit}
      <div class="ax-pic pn">
        <h3 class="ax-h">{plural(fit.commitCount ?? 0, "commit")}</h3>
        <ul class="ls">{#each fit.commits ?? [] as x (x.id)}<li>{x.subject}</li>{:else}<li><small>No commit of your own.</small></li>{/each}</ul>
        <h3 class="ax-h">{plural(fit.fileCount ?? 0, "file")}</h3>
        <ul class="ls">{#each fit.files ?? [] as f (f)}<li class="ax-mono">{f}</li>{/each}</ul>
        {#if (fit.fileCount ?? 0) > (fit.files?.length ?? 0)}<p class="ax-note">And {(fit.fileCount ?? 0) - (fit.files?.length ?? 0)} more.</p>{/if}
        {#if page(a.copy?.url)}<a class="lk" href={page(a.copy?.url)} target="_blank" rel="noopener noreferrer">Open your copy ↗</a>{/if}
      </div>
    {/if}
    {#if people}
      <form class="ax-pic pn ax-form" onsubmit={(e) => (e.preventDefault(), saveKeeper())}>
        <label class="ax-fl">Who looks after the changes, and hears by mail when they do not fit<select bind:value={keeper}>{#each people as p (p.username)}<option value={p.username}>{p.name || p.username}</option>{/each}</select></label>
        <div class="ax-acts"><button class="b p" type="submit" disabled={busy}>Save</button><button class="b" type="button" onclick={() => (people = null)}>Cancel</button></div>
      </form>
    {/if}
    {#if confirming}
      <div class="ax-pic pn">
        <b>{title} without your changes. Data, settings and your copy stay.</b>
        <span class="ax-acts"><button class="b p" disabled={busy} onclick={back}>Yes, go back</button><button class="b" onclick={() => (confirming = false)}>Cancel</button></span>
      </div>
    {/if}
    {#if admin && a.deploy}
      <div class="fw"><span class="ax-cap">Takes by itself</span><Seg bind:value={() => follow, (f) => f !== follow && setFollow(f)} options={FOLLOWS.map(([k, t]) => [k, t] as [Follow, string])} label="What of the project the app takes by itself" /></div>
    {/if}
    <span class="vh" role="status">{copied ? "The task is copied." : ""}</span>
    {#if failed}<Failure error={failed} doing="changing how {title} takes your changes" />{/if}
    <Tech
      cells={[
        ["How it stands", a.line] as [string, string],
        ...(a.project ? [["The project", a.project] as [string, string]] : []),
        ...(a.copy?.url ? [["Your copy", `${a.copy.url}${a.copy.ref ? ` @ ${a.copy.ref}` : ""}${a.copy.path ? `, ${a.copy.path}` : ""}`] as [string, string]] : []),
        ...(a.branch ? [["Follows the branch", a.branch]] as [string, string][] : []),
        ...(a.on ? [["Runs", a.on] as [string, string]] : []),
        ...(newest ? [["Newest", newest] as [string, string]] : []),
        ...(fit?.baseVersion || fit?.base ? [["Started from", [fit.baseVersion, fit.base?.slice(0, 12)].filter(Boolean).join(", ")] as [string, string]] : []),
        ...(fit?.copy ? [["Copy's commit", fit.copy.slice(0, 12)] as [string, string]] : []),
        ...(fit?.commits?.length ? [["Your commits", fit.commits.map((x) => x.id).join(", ")] as [string, string]] : []),
        ...(a.original ? [["The way back leads to", a.original] as [string, string]] : []),
        ...(a.deploy ? [["Last run", a.deploy] as [string, string]] : []),
      ]}
    />
  </section>
{:else if loadFailed}
  <section class="dsec wide" id="changes">
    <div class="ch"><span class="ct"><Icon name="wrench" /><span>Your changes</span></span></div>
    <Failure error={loadFailed} doing="reading how the changes to {title} stand" onretry={load} />
  </section>
{/if}

<style>
  #changes {
    scroll-margin-top: 88px;
  }
  .gap {
    margin-top: var(--s3);
  }
  /* The project and the copy, joined, and what runs of them. */
  .fp {
    --tone: var(--ok);
    display: grid;
    grid-template-columns: minmax(0, auto) minmax(40px, 1fr) auto minmax(60px, 1fr) auto;
    align-items: center;
    gap: 0 6px;
  }
  .fp.warn {
    --tone: var(--bad);
  }
  .fp.wait {
    --tone: var(--line);
  }
  .src {
    display: grid;
    gap: 14px;
    min-width: 0;
  }
  .nd {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
    font-size: var(--t-sm);
  }
  .nd > span:last-child,
  .hub {
    display: grid;
    min-width: 0;
  }
  .nd small,
  .hub small {
    color: var(--mute);
    font-size: var(--t-cap);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .jn {
    width: 100%;
    height: 88px;
    overflow: visible;
  }
  .jn path {
    fill: none;
    stroke: var(--tone);
    stroke-width: 1.5;
  }
  .jn path.far {
    stroke-dasharray: 4 4;
  }
  .dot {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--tone);
    color: var(--bg-page);
  }
  .dot i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--surface);
  }
  .l {
    position: relative;
    display: grid;
    place-items: center;
    height: 36px;
  }
  .l::before {
    content: "";
    position: absolute;
    left: 0;
    right: 0;
    top: 50%;
    border-top: 1.5px dashed var(--line);
  }
  .runs .l::before {
    border-top-style: solid;
    border-top-color: var(--ok);
  }
  .l small {
    position: relative;
    padding: 0 6px;
    background: var(--bg-page);
    color: var(--mute);
    font-size: var(--t-cap);
    transform: translateY(-12px);
    white-space: nowrap;
  }
  .warn .l small {
    color: var(--bad);
  }
  .hub {
    justify-items: center;
    gap: 4px;
    padding: 10px 14px;
    border-radius: var(--r-md);
    background: var(--surface);
    font-size: var(--t-sm);
    text-align: center;
  }
  .hd {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 12px;
  }
  .pn {
    display: grid;
    justify-items: start;
    gap: 10px;
    margin-top: 8px;
    font-size: var(--t-sm);
  }
  .pn > :is(pre, ul, label) {
    width: 100%;
  }
  .hd + .pn {
    margin: 0 0 8px;
  }
  .fw {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    margin-top: var(--s4);
  }
  /* What the last run went through: three stops on a line. */
  .run {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 0;
    margin: var(--s4) 0 0;
    padding: var(--s3) 0 0;
    border-top: 1px solid var(--line);
    list-style: none;
    font-size: var(--t-sm);
  }
  .run li {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    color: var(--mute);
  }
  .run li + li::before {
    content: "";
    width: 28px;
    margin-left: 10px;
    border-top: 1.5px solid var(--line);
  }
  .run b {
    font-weight: 500;
  }
  .run small {
    font-size: var(--t-cap);
  }
  .run i {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--mute);
  }
  .run .done,
  .run .failed {
    color: var(--ink);
  }
  .run .done i {
    background: var(--ok);
    box-shadow: none;
  }
  .run .failed i {
    background: var(--bad);
    box-shadow: none;
  }
  .run .failed b {
    color: var(--bad);
  }
  .run .skipped i {
    box-shadow: inset 0 0 0 1.5px var(--ok);
  }
  .ls {
    display: grid;
    gap: 8px;
    margin: 0;
    list-style: none;
    font-size: var(--t-sm);
  }
  ul.ls:not(.pn) {
    padding: 0;
  }
  .ls li {
    display: grid;
    gap: 2px;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .ls small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .sd b {
    font-weight: 600;
    margin-right: 6px;
  }
  pre {
    margin: 0;
    max-height: 360px;
    overflow: auto;
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--surface);
    color: var(--ink);
    line-height: 1.55;
    white-space: pre-wrap;
  }
  .vh {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  @container sec (max-width: 560px) {
    .fp {
      grid-template-columns: minmax(0, 1fr);
      justify-items: center;
      gap: 8px;
    }
    .jn {
      display: none;
    }
    .l {
      width: 100%;
    }
  }
</style>
