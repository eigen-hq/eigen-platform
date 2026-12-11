<script lang="ts">
  // Changing an app that runs as its project makes it (E-498): what does not
  // need a copy of the source, then the way in three steps (copy it, change
  // it, name it here). The cell builds the copy and replaces the image alone.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { hostName, page, repo, type Adaptation, type GitAccess } from "../lib/adapted";
  import { logoKeys, sourceMark } from "../lib/logos";
  import { itemPath } from "../lib/route";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Mark from "../lib/ui/Mark.svelte";
  import Access from "./GitAccess.svelte";

  type App = components["schemas"]["App"];
  let { app, onnavigate, onclose }: { app: App; onnavigate: (href: string) => void; onclose: () => void } = $props();

  const title = $derived(app.title || app.name);
  const path = $derived({ params: { path: { name: app.name } } });
  let a = $state<Adaptation | null>(null);
  let failed = $state("");
  const why = (e: unknown) => (e instanceof Error ? e.message : String(e));
  $effect(() => {
    api
      .GET("/v0/apps/{name}/adaptation", path)
      .then((r) => (a = must(r)))
      .catch((e) => (failed = why(e)));
  });

  let url = $state("");
  let project = $state("");
  let seen = $state<GitAccess | null>(null);
  let looking = $state(false);
  let busy = $state(false);
  const link = $derived(url.trim());
  const at = $derived(repo(link));
  const mark = $derived(at.host ? sourceMark("git", link) : undefined);
  const from = $derived(a?.project || seen?.project || "");

  // Once a link stands still, the cell says whether it can read it.
  $effect(() => {
    const u = link;
    seen = null;
    if (!at.path || !at.host) return;
    const t = setTimeout(async () => {
      looking = true;
      try {
        const r = must(await api.GET("/v0/git-access", { params: { query: { url: u } } }));
        if (u === link) seen = r;
        failed = "";
      } catch (e) {
        if (u === link) failed = why(e);
      } finally {
        looking = false;
      }
    }, 500);
    return () => clearTimeout(t);
  });

  async function go(e: SubmitEvent) {
    e.preventDefault();
    if (busy || seen?.read !== "yes") return;
    busy = true;
    failed = "";
    try {
      // With access given over the other way, the link is that way's.
      const same = /^https?:/i.test(link) === /^https?:/i.test(seen.url);
      const body = { url: same ? link : seen.url, ...(from ? {} : { project: project.trim() }) };
      const d = must(await api.PUT("/v0/apps/{name}/adaptation", { ...path, body }));
      if ("name" in d) onnavigate(itemPath("/deploys", d.name));
    } catch (x) {
      failed = why(x);
    } finally {
      busy = false;
    }
  }
</script>

<Drawer title="Change {title}" subtitle="Run your own version of its source: with a department on every page, or without a button nobody uses." {onclose}>
  <section class="first" aria-labelledby="h-no-copy">
    <span class="badge" aria-hidden="true"><Icon name="wrench" size={16} stroke={2} /></span>
    <div>
      <h3 id="h-no-copy">A setting, a logo or a plugin?</h3>
      <p>That needs no copy of the source. {#if app.url}Look in the settings of <a href={app.url} target="_blank" rel="noopener noreferrer">{title} itself</a>, or ask Ops on this page: it changes what the app is set up with.{:else}Ask Ops on this page: it changes what the app is set up with.{/if} A copy of the source is for what the app cannot do at all, and somebody has to look after it.</p>
    </div>
  </section>

  {#if a && !a.builds}
    <section class="no" aria-labelledby="h-not">
      <h3 id="h-not">The cell cannot build {title} from a copy</h3>
      <p>{a.why}</p>
      <p>What you can do: ask the project for the change{#if a.project}, <a href={page(a.project)} target="_blank" rel="noopener noreferrer">on {hostName(repo(a.project).host)}</a>{/if}. Or have somebody publish an image with your change, and install that with Add an app.</p>
    </section>
  {:else if a}
    <form onsubmit={go}>
      <ol class="way">
        <li>
          <h3>Copy its source</h3>
          {#if a.project}
            <p>Open the project and make a copy (a fork) in the Git host of your choice. Its history comes along, which is what later updates need.</p>
            <a class="repo" href={page(a.project)} target="_blank" rel="noopener noreferrer"><Logo keys={[repo(a.project).path.split("/").at(-1) ?? "", ...logoKeys(app)]} {title} size={28} /><span><strong class="mono">{repo(a.project).path}</strong><small>on {hostName(repo(a.project).host)}</small></span><Icon name="external" size={14} stroke={2} /></a>
          {:else}
            <p>Find the project's repository (its website or its image names it) and make a copy (a fork) in the Git host of your choice. Its history comes along, which is what later updates need.</p>
          {/if}
        </li>
        <li>
          <h3>Change it there</h3>
          <p>You, or whoever does this for you, with the tools they like. Nothing in the cell changes meanwhile. Some licences, such as the AGPL, ask you to publish your changes: look at the project's licence.</p>
        </li>
        <li>
          <h3>Say where it is</h3>
          <label class="field">Your copy
            <span class="smart"><span class="lead" aria-hidden="true">{#if mark}<Mark {mark} size={16} />{:else}<Icon name="branch" size={15} stroke={2} />{/if}</span>
              <input class="mono" bind:value={url} autocomplete="off" spellcheck="false" placeholder="https://your-host/team/{repo(a.project).path.split('/').at(-1) || app.name}" /></span></label>
          <p class="seen" role="status">
            {#if looking}Looking
            {:else if seen?.read === "yes"}<Icon name="check" size={13} stroke={2.4} />The cell can read it.{#if seen.project} A copy of <span class="mono">{repo(seen.project).path}</span>.{/if}
            {:else if seen?.read === "away"}{at.host} does not answer: {seen.why}{/if}
          </p>
          {#if seen?.read === "private"}<Access url={link} why={seen.why} onread={(r) => (seen = r)} />{/if}
          {#if seen?.read === "yes" && !from}
            <label class="field">Which project is it a copy of?
              <input class="mono" bind:value={project} autocomplete="off" spellcheck="false" placeholder="https://host/project/app" />
              <small>Its host does not say. The cell asks this once, and puts your changes on that project's new versions from then on.</small></label>
          {/if}
        </li>
      </ol>
      <div class="then">
        <p><strong>Then the cell</strong> builds your copy, tries it on a copy of {title} with the data of its last backup, and asks you before it replaces anything. Data, settings and the address stay, and the way back to the original is one press.</p>
        <Button type="submit" size="lg" disabled={busy || seen?.read !== "yes" || (!from && !project.trim())}>{busy ? "Starting" : "Run my changed copy"}</Button>
      </div>
    </form>
  {:else if !failed}
    <p class="hint">Reading where its source is</p>
  {/if}
  {#if failed}<p class="fail" role="alert">{failed}</p>{/if}
</Drawer>

<style>
  .first {
    display: flex;
    gap: 14px;
    padding: 16px 18px;
    border-radius: var(--radius-box);
    border: 1px solid var(--color-line);
    background: var(--color-surface-2);
  }
  .badge {
    display: grid;
    place-items: center;
    flex: none;
    width: 34px;
    height: 34px;
    border-radius: 11px;
    background: var(--color-tile);
    color: var(--color-ink);
  }
  h3 {
    margin: 0 0 4px;
    font-size: 14.5px;
    font-weight: 600;
    color: var(--color-ink);
  }
  p {
    margin: 0;
    font-size: 13.5px;
    line-height: 1.5;
    color: var(--color-text);
  }
  p a {
    color: var(--color-ink);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .no {
    display: grid;
    gap: 8px;
  }
  form {
    display: grid;
    gap: 22px;
  }
  /* Three steps on one line. */
  .way {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
    counter-reset: step;
  }
  .way > li {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
    padding: 0 0 26px 42px;
    counter-increment: step;
  }
  .way > li::before {
    content: counter(step);
    position: absolute;
    left: 0;
    top: -3px;
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    border: 1.5px solid var(--color-line-strong);
    font-size: 12.5px;
    font-weight: 600;
    color: var(--color-ink);
  }
  .way > li:not(:last-child)::after {
    content: "";
    position: absolute;
    left: 12.25px;
    top: 28px;
    bottom: 6px;
    width: 1.5px;
    background: var(--color-line-strong);
  }
  .way > li:last-child {
    padding-bottom: 0;
  }
  .way h3 {
    margin: 0;
  }
  .repo {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 14px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
    color: var(--color-ink);
  }
  .repo:hover {
    background: var(--color-hover);
  }
  .repo span {
    flex: 1;
    min-width: 0;
  }
  .repo > :global(.logo) {
    flex: none;
  }
  .repo strong,
  .repo small {
    display: block;
    font-weight: 500;
    font-size: 13px;
    overflow-wrap: anywhere;
  }
  .repo small,
  .field small {
    font-size: 12px;
    font-weight: 400;
    color: var(--color-muted);
  }
  .smart {
    position: relative;
    display: block;
  }
  .smart input {
    width: 100%;
    padding-left: 36px;
  }
  .lead {
    position: absolute;
    left: 12px;
    top: 50%;
    display: grid;
    place-items: center;
    width: 16px;
    height: 16px;
    margin-top: -8px;
    color: var(--color-muted);
    pointer-events: none;
  }
  .seen {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    min-height: 18px;
    font-size: 12.5px;
  }
  .seen :global(svg) {
    color: var(--color-ok);
  }
  .then {
    display: grid;
    gap: 16px;
    justify-items: start;
    padding-top: 20px;
    border-top: 1px solid var(--color-line);
  }
  .then strong {
    font-weight: 600;
    color: var(--color-ink);
  }
  .hint {
    color: var(--color-muted);
  }
  .fail {
    margin: 0;
  }
</style>
