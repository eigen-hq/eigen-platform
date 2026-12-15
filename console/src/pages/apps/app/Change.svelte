<script lang="ts">
  // Changing an app that runs as its project makes it (E-498), in a sheet of
  // the app's page: first what needs no copy of the source, then the way in
  // three steps (copy it, change it, say where it is). The cell builds the
  // copy and replaces the image alone; the links are for technicians.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { hostName, page, repo, type Adaptation, type GitAccess } from "../../../lib/adapted";
  import { logoKeys, mark, sourceMark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import Git from "./Git.svelte";

  type App = components["schemas"]["App"];
  let { app, onnavigate, onclose }: { app: App; onnavigate: (href: string) => void; onclose: () => void } = $props();

  const title = $derived(app.title || app.name);
  const path = $derived({ params: { path: { name: app.name } } });
  let a = $state<Adaptation | null>(null);
  let loadFailed = $state<unknown>(null);
  let failed = $state<unknown>(null);
  async function load() {
    loadFailed = null;
    try {
      a = must(await api.GET("/v0/apps/{name}/adaptation", path));
    } catch (e) {
      loadFailed = e;
    }
  }
  $effect(() => {
    void path;
    load();
  });

  let url = $state("");
  let project = $state("");
  let seen = $state<GitAccess | null>(null);
  let looking = $state(false);
  let busy = $state(false);
  const typed = $derived(url.trim());
  const at = $derived(repo(typed));
  const from = $derived(a?.project || seen?.project || "");
  const theirs = $derived(repo(a?.project));
  const theirName = $derived(theirs.path.split("/").at(-1) || "");

  // Once a link stands still, the cell says whether it can read it.
  $effect(() => {
    const u = typed;
    seen = null;
    if (!at.path || !at.host) return;
    const t = setTimeout(async () => {
      looking = true;
      try {
        const r = must(await api.GET("/v0/git-access", { params: { query: { url: u } } }));
        if (u === typed) seen = r;
        failed = null;
      } catch (e) {
        if (u === typed) failed = e;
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
    failed = null;
    try {
      // With access given over the other way, the link is that way's.
      const same = /^https?:/i.test(typed) === /^https?:/i.test(seen.url);
      const body = { url: same ? typed : seen.url, ...(from ? {} : { project: project.trim() }) };
      const d = must(await api.PUT("/v0/apps/{name}/adaptation", { ...path, body }));
      if ("name" in d) {
        onclose();
        onnavigate(itemPath("/deploys", d.name));
      }
    } catch (x) {
      failed = x;
    } finally {
      busy = false;
    }
  }
</script>

<p class="ax-says">Run your own version of its source: with a department on every page, or without a button nobody uses.</p>
<div class="ax-card">
  <Row icon="sliders" title="A setting, a logo or a plugin?" note="That needs no copy of the source: look in the settings of {title} itself, or ask Ops below. A copy is for what the app cannot do at all, and somebody has to look after it.">
    {#snippet trail()}{#if app.url}<a class="lk" href={app.url} target="_blank" rel="noopener noreferrer">Open ↗</a>{/if}{/snippet}
  </Row>
</div>

{#if a && !a.builds}
  <h3 class="ax-h">A copy cannot run here</h3>
  <div class="ax-card">
    <Row icon="warn" title="The cell cannot build {title} from a copy" note={a.why ?? ""} />
    <Row icon="chat" title="Ask the project for the change" note="Or have somebody publish an image with your change, and install that with Add an app">
      {#snippet trail()}{#if a!.project && page(a!.project)}<a class="lk" href={page(a!.project)} target="_blank" rel="noopener noreferrer">On {hostName(theirs.host)} ↗</a>{/if}{/snippet}
    </Row>
  </div>
{:else if a}
  <form onsubmit={go}>
    <h3 class="ax-h">Three steps</h3>
    <ol class="ax-card way">
      <li>
        <Row title="Copy its source" note={a.project ? "Make a copy (a fork) in the Git host of your choice. Its history comes along, which later updates need." : "Find the project's repository (its website or its image names it) and make a copy (a fork) in the Git host of your choice."}>
          {#snippet lead()}{#if a!.project}<AppIcon title={theirName || title} mark={mark([theirName, ...logoKeys(app)])} size={32} />{:else}<span class="mt neu"><b>1</b></span>{/if}{/snippet}
          {#snippet trail()}{#if a!.project && page(a!.project)}<a class="lk" href={page(a!.project)} target="_blank" rel="noopener noreferrer">Open the project ↗</a>{/if}{/snippet}
        </Row>
      </li>
      <li>
        <Row title="Change it there" note="You, or whoever does this for you, with the tools they like. Nothing in the cell changes meanwhile. Some licences, such as the AGPL, ask you to publish your changes.">
          {#snippet lead()}<span class="mt neu"><b>2</b></span>{/snippet}
        </Row>
      </li>
      <li>
        <Row title="Say where it is" note="The link of your copy, as its host shows it">
          {#snippet lead()}{#if at.host && sourceMark("git", typed)}<AppIcon title={hostName(at.host)} mark={sourceMark("git", typed)} size={32} />{:else}<span class="mt neu"><b>3</b></span>{/if}{/snippet}
        </Row>
        <div class="ax-open ax-form">
          <label class="ax-fl">Your copy
            <input class="ax-mono" bind:value={url} autocomplete="off" spellcheck="false" placeholder="https://your-host/team/{theirName || app.name}" /></label>
          <p class="seen" role="status">
            {#if looking}Looking
            {:else if seen?.read === "yes"}<Icon name="check" size={13} />The cell can read it.{#if seen.project} A copy of {repo(seen.project).path.split("/").at(-1)}.{/if}
            {:else if seen?.read === "away"}{at.host} does not answer: {seen.why}{/if}
          </p>
          {#if seen?.read === "private"}<Git url={typed} why={seen.why} onread={(r) => (seen = r)} />{/if}
          {#if seen?.read === "yes" && !from}
            <label class="ax-fl">Which project is it a copy of?
              <input class="ax-mono" bind:value={project} autocomplete="off" spellcheck="false" placeholder="https://host/project/app" />
              <small>Its host does not say. The cell asks this once, and puts your changes on that project's new versions from then on.</small></label>
          {/if}
        </div>
      </li>
    </ol>
    <p class="ax-note">Then the cell builds your copy, tries it on a copy of {title} with the data of its last backup, and asks you before it replaces anything. Data, settings and the address stay, and the way back to the original is one press.</p>
    <div class="ax-acts gap"><button class="b p" type="submit" disabled={busy || seen?.read !== "yes" || (!from && !project.trim())}>{busy ? "Starting" : "Run my changed copy"}</button></div>
  </form>
  <Tech cells={[...(a.project ? [["The project", a.project] as [string, string]] : []), ...(seen ? [["Your copy, as the cell reads it", `${seen.url}, over ${seen.way === "key" ? "ssh" : "https"}`] as [string, string]] : [])]} />
{:else if !loadFailed}
  <p class="ax-note">Reading where its source is …</p>
{/if}
{#if loadFailed}<Failure error={loadFailed} doing="reading where the source of {title} is" onretry={load} />{/if}
{#if failed}<Failure error={failed} doing="starting the changed copy of {title}" />{/if}

<style>
  .way {
    margin: 0;
    list-style: none;
  }
  .way li + li {
    border-top: 1px solid var(--hl);
  }
  .way .mt b {
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .seen {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 18px;
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .gap {
    margin-top: var(--s3);
  }
</style>
