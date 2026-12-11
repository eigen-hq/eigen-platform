<script lang="ts">
  // An app that runs the company's changed copy of its project (E-497): do
  // the changes still fit? The two sources as a picture, where the last look
  // stands, and the next step: take the new version, or hand the task to the
  // coding tool of whoever looks after the changes. Everything behind it
  // (collisions, commits, files, security holes) one click deeper.
  import { tick } from "svelte";
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { collision, FOLLOWS, misfits, page, repo, steps, type Adaptation } from "../lib/adapted";
  import { itemPath } from "../lib/route";
  import { plural } from "../lib/text";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import ForkPicture from "./ForkPicture.svelte";

  type App = components["schemas"]["App"];
  let { app, admin, me, onnavigate, onchange }: { app: App; admin: boolean; me: string; onnavigate: (href: string) => void; onchange: () => void } = $props();

  const title = $derived(app.title || app.name);
  const path = $derived({ params: { path: { name: app.name } } });
  let a = $state<Adaptation | null>(null);
  let failed = $state("");
  let busy = $state(false);
  let copied = $state(false);
  let confirming = $state(false);
  let shown = $state<"collisions" | "changes" | "security" | "task" | "log" | null>(null);

  const why = (e: unknown) => (e instanceof Error ? e.message : String(e));
  // Read again whenever the app's own summary moved, and while a run is on.
  const moved = $derived(JSON.stringify(app.adapted));
  async function load() {
    try {
      const first = !a;
      a = must(await api.GET("/v0/apps/{name}/adaptation", path));
      // A link to this section arrives before the section does.
      if (first && location.hash === "#changes") {
        await tick();
        document.getElementById("changes")?.scrollIntoView();
      }
    } catch (e) {
      if (!failed) failed = why(e);
    }
  }
  $effect(() => {
    void moved;
    load();
  });

  async function act(what: () => Promise<unknown>) {
    if (busy) return;
    busy = true;
    failed = "";
    try {
      await what();
      await load();
      onchange();
    } catch (e) {
      failed = why(e);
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
  const setFollow = (follow: "hold" | "releases" | "commits") =>
    act(async () => must(await api.PUT("/v0/deploys/{name}/updates", { params: { path: { name: a!.deploy! } }, body: { follow, apply: a!.updates?.apply } })));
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
      shown = "task"; // it stays selectable there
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
      failed = why(e);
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
  const WORD: Record<Adaptation["state"], [string, "ok" | "warn" | "neutral"]> = {
    none: ["Original", "neutral"],
    current: ["Up to date", "ok"],
    new: ["New version", "neutral"],
    pushed: ["New commits", "neutral"],
    checking: ["Looking", "neutral"],
    waits: ["They fit", "ok"],
    asks: ["Asks you", "warn"],
    collides: ["They do not fit", "warn"],
    unrelated: ["No shared history", "warn"],
    build: ["Does not build", "warn"],
    copy: ["Does not run", "warn"],
    failed: ["Ended early", "warn"],
    stopped: ["Stopped", "neutral"],
    back: ["Going back", "neutral"],
  };
  // A project that names no versions is followed by a branch.
  const noVersions = $derived(!!a && a.state === "current" && !a.newest && !a.branch);
</script>

{#if a && a.state !== "none"}
  {@const [word, tone] = WORD[a.state]}
  <section class="sec" id="changes" aria-labelledby="h-changes-own">
    <div class="sec-head">
      <h2 id="h-changes-own">Your changes</h2>
      <span>{title} runs from a changed copy of its project</span>
      {#if admin && a.deploy}<a class="end" href={itemPath("/deploys", a.deploy)}>The last run</a>{/if}
    </div>

    <div class="panel">
      <ForkPicture {a} {app} {title} />

      <div class="state" role={misfits(a.state) ? "alert" : undefined}>
        <p class="line"><Tag {tone}>{word}</Tag><strong>{a.line}</strong></p>

        {#if fit && a.state !== "unrelated"}
          <ol class="steps" aria-label="What the last run went through">
            {#each steps(fit, a.state) as s (s.key)}
              <li class={s.state}>
                <span class="mark" aria-hidden="true">{#if s.state === "done"}<Icon name="check" size={12} stroke={2.6} />{:else if s.state === "failed"}<Icon name="x" size={12} stroke={2.6} />{/if}</span>
                <span><b>{s.title}</b><small>{s.says}</small></span>
              </li>
            {/each}
          </ol>
        {/if}

        <div class="more">
          {#if fit?.collisionCount}<button type="button" class="chip warn" onclick={() => (shown = "collisions")}>{plural(fit.collisionCount, "file collides", "files collide")}<Icon name="right" size={12} stroke={2.2} /></button>{/if}
          {#if fit?.evidence}<button type="button" class="chip warn" onclick={() => (shown = "log")}>What it says<Icon name="right" size={12} stroke={2.2} /></button>{/if}
          {#if fit?.security?.length}<button type="button" class="chip" onclick={() => (shown = "security")}><Icon name="shield" size={13} stroke={2} />{a.state === "current" ? "Closed" : "Closes"} {plural(fit.security.length, "security hole")}<Icon name="right" size={12} stroke={2.2} /></button>{/if}
          {#if fit?.commitCount || fit?.fileCount}<button type="button" class="chip" onclick={() => (shown = "changes")}>What you changed<Icon name="right" size={12} stroke={2.2} /></button>{/if}
          {#if a.behind > 1}<span class="chip still">{a.behind} versions behind</span>{/if}
        </div>

        {#if a.task}
          <div class="hand">
            <div>
              <h3>Hand it to your coding tool</h3>
              <p>The task says what does not fit, between which versions, what your changes are for and when it is done. Once the solution is pushed to <span class="mono">{repo(a.copy?.url).path}</span>, the cell goes on by itself within a few minutes.</p>
              <p class="alt">Your own assistant reads the same task: ask it "Solve what does not fit in our changes to {title}". <a href="/assistant">Connect an assistant</a></p>
            </div>
            <div class="acts">
              <Button onclick={copy}><Icon name={copied ? "check" : "copy"} size={14} stroke={2} />{copied ? "Copied" : "Copy the task"}</Button>
              <Button kind="outline" onclick={() => (shown = "task")}>Read it</Button>
            </div>
            <span class="vh" role="status">{copied ? "The task is copied." : ""}</span>
          </div>
        {:else if a.state === "unrelated" && admin}
          <form class="ask" onsubmit={(e) => (e.preventDefault(), rerun({ base: base.trim() }))}>
            <label class="field">Which version did your copy start from?
              <input class="mono" bind:value={base} autocomplete="off" spellcheck="false" placeholder="such as v2.8.0, as the project names it" /></label>
            <Button type="submit" disabled={busy || !base.trim()}>Look again</Button>
          </form>
        {:else if noVersions && admin}
          <form class="ask" onsubmit={(e) => (e.preventDefault(), rerun({ branch: branch.trim() }))}>
            <label class="field">Which branch of the project do you want to follow?
              <input class="mono" bind:value={branch} autocomplete="off" spellcheck="false" placeholder="such as main" /></label>
            <Button type="submit" disabled={busy || !branch.trim()}>Follow it</Button>
          </form>
        {/if}

        {#if admin && a.deploy}
          <div class="acts">
            {#if a.state === "waits"}
              <Button href={itemPath("/deploys", a.deploy)}>See what it brings</Button>
            {:else if a.state === "checking" || a.state === "asks" || a.state === "failed"}
              <Button kind="outline" href={itemPath("/deploys", a.deploy)}>{a.state === "checking" ? "Follow it" : "See why"}</Button>
            {/if}
            {#if a.state === "new"}<Button disabled={busy} onclick={look}>Look now whether they fit</Button>
            {:else if a.state === "pushed"}<Button disabled={busy} onclick={look}>Take my new commits</Button>
            {:else if !going && a.state !== "unrelated"}<Button kind={a.state === "failed" || a.state === "stopped" ? "primary" : "plain"} disabled={busy} onclick={look}><Icon name="restart" size={13} stroke={2} />Look again</Button>{/if}
          </div>
        {/if}
        {#if failed}<p class="fail" role="alert">{failed}</p>{/if}
      </div>

      <dl class="set">
        <div>
          <dt>Looked after by</dt>
          <dd>
            {#if people}
              <form class="keep" onsubmit={(e) => (e.preventDefault(), saveKeeper())}>
                <select class="input" aria-label="Who looks after the changes" bind:value={keeper}>{#each people as p (p.username)}<option value={p.username}>{p.name || p.username}</option>{/each}</select>
                <Button type="submit" size="sm" disabled={busy}>Save</Button>
                <Button kind="plain" size="sm" onclick={() => (people = null)}>Cancel</Button>
              </form>
            {:else}
              <span class="who"><Icon name="user" size={14} stroke={2} />{a.keeper || "nobody yet"}</span>
              {#if admin}<button type="button" class="go" onclick={pickKeeper}>Change</button>{/if}
            {/if}
            <small>Hears by mail when the changes do not fit.</small>
          </dd>
        </div>
        {#if admin && a.deploy}
          <div>
            <dt>Looks at</dt>
            <dd>
              <Segmented label="What of the project the app takes" value={a.updates?.follow ?? "hold"} onpick={setFollow} options={FOLLOWS} />
              <small>{a.updates?.follow === "commits" ? "Each version of the project, and each commit you push to your copy." : a.updates ? "Each version of the project; what you push to your copy when you say so." : "Nothing by itself."}</small>
            </dd>
          </div>
          <div class="last">
            <dt>The original</dt>
            <dd>
              {#if a.state === "back"}
                <small>On its way back to <span class="mono">{a.original}</span>.</small>
              {:else if confirming}
                <span class="sure"><Button size="sm" disabled={busy} onclick={back}>Yes, go back</Button><Button kind="plain" size="sm" onclick={() => (confirming = false)}>Cancel</Button></span>
                <small>{title} runs <span class="mono">{repo(a.original).path}</span> again, without your changes. Data and settings stay; your copy stays where it is.</small>
              {:else}
                <button type="button" class="go" disabled={a.state === "checking"} onclick={() => (confirming = true)}>Back to the original<Icon name="arrow" size={13} stroke={2.2} /></button>
                <small>Data and settings stay.</small>
              {/if}
            </dd>
          </div>
        {/if}
      </dl>
    </div>
  </section>

  {#if shown}
    <Drawer
      wide={shown === "task" || shown === "log"}
      title={shown === "collisions" ? "What collides" : shown === "changes" ? "What you changed" : shown === "security" ? (a.state === "current" ? "Security holes it closed" : "Security holes it closes") : shown === "log" ? "What it says" : (a.task?.title ?? "The task")}
      subtitle={shown === "collisions" ? `${fit?.baseVersion || "Where you started"} to ${fit?.version}: the files both you and the project changed in one place.`
        : shown === "changes" ? `Against ${fit?.baseVersion || "the version your copy started from"} of the project.`
        : shown === "security" ? `The project names them in its changes up to ${fit?.version}.`
        : shown === "log" ? (fit?.trial?.message ?? "The end of the log.")
        : "What your coding tool or your assistant gets."}
      onclose={() => (shown = null)}
    >
      {#if shown === "collisions"}
        <ul class="list coll">
          {#each fit?.collisions ?? [] as c (c.path)}
            <li>
              <p class="file"><Icon name="file" size={14} stroke={2} /><span class="mono">{c.path}</span></p>
              <p class="kind">{collision(c.kind)}{#if c.lines?.length}<span class="mono">, lines {c.lines.join(", ")}</span>{/if}</p>
              {#each [["You", c.ours], ["The project", c.theirs]] as const as [who, commits] (who)}
                {#if commits?.length}
                  <div class="side"><b>{who}</b><ul>{#each commits as x (x.id)}<li>{x.subject}<span class="mono">{x.id}</span></li>{/each}</ul></div>
                {/if}
              {/each}
            </li>
          {/each}
        </ul>
        {#if (fit?.collisionCount ?? 0) > (fit?.collisions?.length ?? 0)}<p class="hint">And {(fit?.collisionCount ?? 0) - (fit?.collisions?.length ?? 0)} more.</p>{/if}
        {#if a.task}<div class="acts"><Button onclick={copy}><Icon name={copied ? "check" : "copy"} size={14} stroke={2} />{copied ? "Copied" : "Copy the task"}</Button></div>{/if}
      {:else if shown === "changes"}
        <div class="part">
          <h3>{plural(fit?.commitCount ?? 0, "commit")}</h3>
          <ul class="list commits">{#each fit?.commits ?? [] as x (x.id)}<li><span>{x.subject}</span><span class="mono">{x.id}</span></li>{:else}<li>No commit of your own.</li>{/each}</ul>
        </div>
        <div class="part">
          <h3>{plural(fit?.fileCount ?? 0, "file")}</h3>
          <ul class="list commits">{#each fit?.files ?? [] as f (f)}<li><span class="mono">{f}</span></li>{/each}</ul>
          {#if (fit?.fileCount ?? 0) > (fit?.files?.length ?? 0)}<p class="hint">And {(fit?.fileCount ?? 0) - (fit?.files?.length ?? 0)} more.</p>{/if}
        </div>
        <a class="go" href={page(a.copy?.url)} target="_blank" rel="noopener noreferrer">Open your copy<Icon name="external" size={13} stroke={2} /></a>
      {:else if shown === "security"}
        <ul class="list commits">
          {#each fit?.security ?? [] as id (id)}
            <li><a class="go mono" href={id.startsWith("GHSA") ? `https://github.com/advisories/${id}` : `https://www.cve.org/CVERecord?id=${id}`} target="_blank" rel="noopener noreferrer">{id}<Icon name="external" size={12} stroke={2} /></a></li>
          {/each}
        </ul>
        <p class="hint">Read from the project's own commits and change log. One it does not name there is not listed.</p>
      {:else}
        {#if shown === "task"}<div class="acts"><Button onclick={copy}><Icon name={copied ? "check" : "copy"} size={14} stroke={2} />{copied ? "Copied" : "Copy the task"}</Button></div>{/if}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <pre class="mono" tabindex="0">{shown === "task" ? a.task?.text : fit?.evidence}</pre>
      {/if}
    </Drawer>
  {/if}
{:else if failed}
  <p class="fail" role="alert">{failed}</p>
{/if}

<style>
  #changes {
    scroll-margin-top: 88px;
  }
  .panel {
    border: 1px solid var(--color-line);
    border-radius: var(--radius-panel);
    background: var(--color-surface);
  }
  .state {
    display: grid;
    gap: 16px;
    padding: 18px 24px 20px;
    border-top: 1px solid var(--color-line);
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
    margin: 0;
    font-size: 15px;
  }
  .line strong {
    flex: 1 1 300px;
    font-weight: 600;
    color: var(--color-ink);
  }
  .steps {
    display: flex;
    flex-wrap: wrap;
    gap: 10px 28px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .steps li {
    display: flex;
    gap: 8px;
    font-size: 13px;
    color: var(--color-ink);
  }
  .steps b {
    display: block;
    font-weight: 500;
  }
  .steps small {
    display: block;
    max-width: 30ch;
    font-size: 12px;
    color: var(--color-muted);
  }
  .mark {
    display: grid;
    place-items: center;
    flex: none;
    width: 18px;
    height: 18px;
    margin-top: 1px;
    border-radius: 50%;
    border: 1.5px dashed var(--color-line-strong);
    color: var(--color-on-ink);
  }
  .done .mark {
    border: 0;
    background: var(--color-ok);
    color: var(--color-surface);
  }
  .failed .mark {
    border: 0;
    background: var(--color-warn);
    color: var(--color-surface);
  }
  .failed b {
    color: var(--color-warn-ink);
  }
  .more {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .more:empty {
    display: none;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 30px;
    padding: 0 10px 0 12px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
    background: var(--color-surface);
    color: var(--color-ink);
    font-size: 13px;
  }
  button.chip:hover {
    background: var(--color-hover);
  }
  .chip.warn {
    border-color: var(--color-warn-edge);
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
  }
  .chip.still {
    border-color: transparent;
    padding-inline: 4px;
    background: none;
    color: var(--color-text);
  }
  .hand {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 16px 24px;
    padding: 16px 18px;
    border: 1px solid var(--color-line-strong);
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
  }
  .hand > div:first-child {
    flex: 1 1 360px;
    min-width: 0;
  }
  h3 {
    margin: 0 0 4px;
    font-size: 14.5px;
    font-weight: 600;
    color: var(--color-ink);
  }
  .hand p {
    margin: 0;
    max-width: 68ch;
    font-size: 13.5px;
    line-height: 1.5;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .hand .alt {
    margin-top: 6px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .alt a {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .acts,
  .sure {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .acts:empty {
    display: none;
  }
  .ask {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 10px;
  }
  .ask .field {
    flex: 1 1 260px;
    max-width: 420px;
  }
  .set {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), auto));
    gap: 16px 32px;
    margin: 0;
    padding: 16px 24px 18px;
    border-top: 1px solid var(--color-line);
  }
  dt {
    margin-bottom: 6px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  dd {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
    margin: 0;
    min-width: 0;
    font-size: 13.5px;
    color: var(--color-ink);
  }
  dd > small {
    flex-basis: 100%;
    font-size: 12px;
    color: var(--color-muted);
    overflow-wrap: anywhere;
  }
  .who {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .keep {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .go:disabled {
    text-decoration: none;
  }
  .fail {
    margin: 0;
  }
  .coll > li {
    display: grid;
    gap: 8px;
    padding: 16px 18px;
  }
  .coll p {
    margin: 0;
  }
  .file {
    display: flex;
    gap: 8px;
    font-size: 13.5px;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .kind {
    font-size: 13px;
    color: var(--color-text);
  }
  .side {
    display: grid;
    grid-template-columns: 90px minmax(0, 1fr);
    gap: 10px;
    font-size: 13px;
    color: var(--color-ink);
  }
  .side b {
    font-weight: 500;
    color: var(--color-muted);
  }
  .side ul {
    display: grid;
    gap: 4px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .side .mono,
  .commits li > .mono:last-child:not(:first-child) {
    margin-left: 8px;
    font-size: 12px;
    color: var(--color-muted);
  }
  .commits li {
    display: flex;
    justify-content: space-between;
    padding: 11px 16px;
    font-size: 13.5px;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .hint {
    margin: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  pre {
    margin: 0;
    padding: 18px 20px;
    border-radius: var(--radius-box);
    border: 1px solid var(--color-line);
    background: var(--color-surface-2);
    font-size: 12.5px;
    line-height: 1.6;
    color: var(--color-ink);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  @media (max-width: 760px) {
    .state,
    .set {
      padding-inline: 18px;
    }
    .side {
      grid-template-columns: minmax(0, 1fr);
      gap: 2px;
    }
  }
</style>
