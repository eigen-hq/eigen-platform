<script lang="ts">
  // An app that runs the company's changed copy of its project (E-497), as a
  // section of the app's page: do the changes still fit? The two sources as
  // a picture, what the last run went through, the next step (take the new
  // version, or hand the task to the coding tool of whoever looks after the
  // changes). Collisions, commits, files, security holes and the log open
  // under their row; links and commits are for technicians.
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
  import Row from "../../../ds/page/Row.svelte";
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
  const WORD: Record<Adaptation["state"], [string, "ok" | "wait" | "bad" | "none"]> = {
    none: ["Original", "none"],
    current: ["Up to date", "ok"],
    new: ["New version", "none"],
    pushed: ["New commits", "none"],
    checking: ["Looking", "wait"],
    waits: ["They fit", "ok"],
    asks: ["Asks you", "wait"],
    collides: ["They do not fit", "bad"],
    unrelated: ["No shared history", "bad"],
    build: ["Does not build", "bad"],
    copy: ["Does not run", "bad"],
    failed: ["Ended early", "bad"],
    stopped: ["Stopped", "none"],
    back: ["Going back", "wait"],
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
  {@const [word, tone] = WORD[a.state]}
  <section class="dsec wide" class:need={misfits(a.state)} id="changes">
    <div class="ch">
      <span class="ct"><Icon name="wrench" /><span>Your changes</span></span>
      {#if admin && a.deploy}<a class="lk" href={itemPath("/deploys", a.deploy)}>The last run ›</a>{/if}
    </div>
    <div class="ds-b" role={misfits(a.state) ? "alert" : undefined}><b>{a.line}</b><span>{title} runs from a changed copy of its project.</span></div>

    <div class="ap-h">
      <div class="ap-s">
        <span class="ap-z"><span class="zs {tone}"><i></i>{word}</span>{#if a.behind > 1}<span>{a.behind} versions behind</span>{/if}</span>
      </div>
      {#if admin && a.deploy}
        <span class="ap-a">
          {#if a.state === "waits"}<a class="b p" href={itemPath("/deploys", a.deploy)}>See what it brings</a>
          {:else if a.state === "checking" || a.state === "asks" || a.state === "failed"}<a class="b" href={itemPath("/deploys", a.deploy)}>{a.state === "checking" ? "Follow it" : "See why"}</a>{/if}
          {#if a.state === "new"}<button class="b p" disabled={busy} onclick={look}>Look now whether they fit</button>
          {:else if a.state === "pushed"}<button class="b p" disabled={busy} onclick={look}>Take my new commits</button>
          {:else if !going && a.state !== "unrelated"}<button class="b" class:p={a.state === "failed" || a.state === "stopped"} disabled={busy} onclick={look}>Look again</button>{/if}
        </span>
      {/if}
    </div>

    <div class="ax-pic">
      <div class="fp {j?.tone}" class:runs={runsOk} role="img" aria-label="{title}: the project and your copy, {j?.says}">
        <div class="src">
          <span class="nd"><AppIcon title={projectName} mark={mark([projectName, ...logoKeys(app)])} size={30} /><span><b>The project</b><small>{newest ? `newest ${newest}` : `on ${hostName(project.host)}`}</small></span></span>
          <span class="nd"><AppIcon title={hostName(mine.host) || "Git"} mark={sourceMark("git", page(a.copy?.url))} size={30} /><span><b>Your copy</b><small>{yours}</small></span></span>
        </div>
        <svg class="jn" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
          <path d="M0 25 C 60 25, 50 50, 100 50" vector-effect="non-scaling-stroke" class:far={j?.tone !== "ok"} />
          <path d="M0 75 C 60 75, 50 50, 100 50" vector-effect="non-scaling-stroke" />
        </svg>
        <span class="dot">{#if j && ICON[j.icon]}<Icon name={ICON[j.icon]!} size={13} />{:else}<i></i>{/if}</span>
        <span class="l"><small>{j?.says}</small></span>
        <span class="hub"><AppIcon {title} mark={mark(logoKeys(app))} size={34} /><b>{title}</b><small>{a.on ? "with your changes" : "the original"}</small></span>
      </div>
      {#if fit && a.state !== "unrelated"}
        <ol class="run" aria-label="What the last run went through">
          {#each steps(fit, a.state) as s (s.key)}
            <li class={s.state}><i></i><span><b>{s.title}</b><small>{s.says}</small></span></li>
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

    <div class="ax-card gap">
      {#if a.task}
        <Row icon="robot" title="Hand it to your coding tool" note="Once the solution is in your copy, the cell goes on by itself within a few minutes">
          {#snippet trail()}<span class="ax-acts"><button class="b p" onclick={copy}><Icon name={copied ? "check" : "copy"} size={13} />{copied ? "Copied" : "Copy the task"}</button><button class="lk" aria-expanded={open === "task"} onclick={() => flip("task")}>{open === "task" ? "Less" : "Read it"}</button></span>{/snippet}
        </Row>
        {#if open === "task"}
          <div class="ax-open">
            <p class="ax-says"><b>{a.task.title}</b></p>
            <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
            <pre class="ax-mono" tabindex="0">{a.task.text}</pre>
            <p class="ax-note">Your own assistant reads the same task: ask it "Solve what does not fit in our changes to {title}". <a class="lk" href="/assistant">Connect an assistant ›</a></p>
          </div>
        {/if}
      {/if}
      {#if fit?.collisionCount}
        <Row icon="warn" title={plural(fit.collisionCount, "file collides", "files collide")} note="You and the project changed the same place">
          {#snippet trail()}<button class="lk" aria-expanded={open === "collisions"} onclick={() => flip("collisions")}>{open === "collisions" ? "Less" : "More"}</button>{/snippet}
        </Row>
        {#if open === "collisions"}
          <ul class="ax-open ls">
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
        {/if}
      {/if}
      {#if fit?.evidence}
        <Row icon="log" title="What it says" note={fit.trial?.message ?? "The end of its log"}>
          {#snippet trail()}<button class="lk" aria-expanded={open === "log"} onclick={() => flip("log")}>{open === "log" ? "Less" : "Show"}</button>{/snippet}
        </Row>
        {#if open === "log"}
          <div class="ax-open">
            <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
            <pre class="ax-mono" tabindex="0">{fit.evidence}</pre>
          </div>
        {/if}
      {/if}
      {#if fit?.security?.length}
        <Row icon="shield" title="{a.state === 'current' ? 'Closed' : 'Closes'} {plural(fit.security.length, 'security hole')}" note="As the project names them in its changes">
          {#snippet trail()}<button class="lk" aria-expanded={open === "security"} onclick={() => flip("security")}>{open === "security" ? "Less" : "Which"}</button>{/snippet}
        </Row>
        {#if open === "security"}
          <div class="ax-open ax-acts">{#each fit.security as id (id)}<a class="lk ax-mono" href={advisory(id)} target="_blank" rel="noopener noreferrer">{id} ↗</a>{/each}</div>
        {/if}
      {/if}
      {#if fit?.commitCount || fit?.fileCount}
        <Row icon="files" title="What you changed" note={yours}>
          {#snippet trail()}<button class="lk" aria-expanded={open === "changes"} onclick={() => flip("changes")}>{open === "changes" ? "Less" : "More"}</button>{/snippet}
        </Row>
        {#if open === "changes"}
          <div class="ax-open">
            <h3 class="ax-h">{plural(fit.commitCount ?? 0, "commit")}</h3>
            <ul class="ls">{#each fit.commits ?? [] as x (x.id)}<li>{x.subject}</li>{:else}<li><small>No commit of your own.</small></li>{/each}</ul>
            <h3 class="ax-h">{plural(fit.fileCount ?? 0, "file")}</h3>
            <ul class="ls">{#each fit.files ?? [] as f (f)}<li class="ax-mono">{f}</li>{/each}</ul>
            {#if (fit.fileCount ?? 0) > (fit.files?.length ?? 0)}<p class="ax-note">And {(fit.fileCount ?? 0) - (fit.files?.length ?? 0)} more.</p>{/if}
            {#if page(a.copy?.url)}<p class="ax-note"><a class="lk" href={page(a.copy?.url)} target="_blank" rel="noopener noreferrer">Open your copy ↗</a></p>{/if}
          </div>
        {/if}
      {/if}

      <Row icon="user" title={people ? "Who looks after the changes" : a.keeper ? `Looked after by ${a.keeper}` : "Nobody looks after them yet"} note="Hears by mail when the changes do not fit">
        {#snippet trail()}{#if admin && !people}<button class="lk" onclick={pickKeeper}>Change ›</button>{/if}{/snippet}
      </Row>
      {#if people}
        <form class="ax-open ax-form" onsubmit={(e) => (e.preventDefault(), saveKeeper())}>
          <label class="ax-fl">Who looks after the changes<select bind:value={keeper}>{#each people as p (p.username)}<option value={p.username}>{p.name || p.username}</option>{/each}</select></label>
          <div class="ax-acts"><button class="b p" type="submit" disabled={busy}>Save</button><button class="b" type="button" onclick={() => (people = null)}>Cancel</button></div>
        </form>
      {/if}

      {#if admin && a.deploy}
        <Row icon="reset" title="Looks at" note={a.updates?.follow === "commits" ? "Each version of the project, and each commit you push to your copy" : a.updates ? "Each version of the project; your commits when you say so" : "Nothing by itself"}>
          {#snippet trail()}<Seg bind:value={() => follow, (f) => f !== follow && setFollow(f)} options={FOLLOWS.map(([k, t]) => [k, t] as [Follow, string])} label="What of the project the app takes" />{/snippet}
        </Row>
        <Row icon="undo" title="The original" note={a.state === "back" ? "On its way back" : confirming ? `${title} runs its project's own version again, without your changes. Data and settings stay; your copy stays where it is.` : "Data and settings stay"}>
          {#snippet trail()}
            {#if a!.state !== "back"}
              {#if confirming}<span class="ax-acts"><button class="b p" disabled={busy} onclick={back}>Yes, go back</button><button class="b" onclick={() => (confirming = false)}>Cancel</button></span>
              {:else}<button class="lk" disabled={a!.state === "checking"} onclick={() => (confirming = true)}>Back to the original ›</button>{/if}
            {/if}
          {/snippet}
        </Row>
      {/if}
    </div>
    <span class="vh" role="status">{copied ? "The task is copied." : ""}</span>
    {#if failed}<Failure error={failed} doing="changing how {title} takes your changes" />{/if}
    <Tech
      cells={[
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
  /* What the last run went through. */
  .run {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 12px;
    margin: var(--s4) 0 0;
    padding: var(--s3) 0 0;
    border-top: 1px solid var(--line);
    list-style: none;
    font-size: var(--t-sm);
  }
  .run li {
    display: flex;
    gap: 8px;
    min-width: 0;
    color: var(--mute);
  }
  .run li > span {
    display: grid;
    min-width: 0;
  }
  .run small {
    font-size: var(--t-cap);
  }
  .run i {
    flex: none;
    width: 8px;
    height: 8px;
    margin-top: 5px;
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
  ul.ls:not(.ax-open) {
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
  .ax-says b {
    color: var(--ink);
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
    .run {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
