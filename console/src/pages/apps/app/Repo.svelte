<script lang="ts">
  // An app that runs takes its versions from its own repository from now on
  // (E-641): the link, which versions, and what stays. The cell reads and
  // builds it, then asks for a yes on the deploy's page.
  import { api, must } from "../../../lib/api/client";
  import { hostName, repo, type GitAccess } from "../../../lib/adapted";
  import { sourceMark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import Git from "./Git.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  let url = $state("");
  let touched = $state(false);
  let follow = $state<"releases" | "commits">("releases");
  let branch = $state("");
  let apply = $state<"wait" | "apply">("wait");
  let seen = $state<GitAccess | null>(null);
  let looking = $state(false);
  let busy = $state(false);
  let failed = $state<unknown>(null);
  const typed = $derived(url.trim());
  const at = $derived(repo(typed));

  // Its image often names the repository: then the link is there already.
  $effect(() => {
    api.GET("/v0/apps/{name}/adaptation", { params: { path: { name: s.name } } }).then(
      (r) => {
        if (!touched && r.data?.project) url = r.data.project;
      },
      () => {}, // the person types the link
    );
  });

  // Once a link stands still, the cell says whether it can read it.
  $effect(() => {
    const u = typed;
    seen = null;
    failed = null;
    if (!at.path || !at.host) return;
    const t = setTimeout(async () => {
      looking = true;
      try {
        const r = must(await api.GET("/v0/git-access", { params: { query: { url: u } } }));
        if (u === typed) seen = r;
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
      const body = { url: same ? typed : seen.url, follow, ...(follow === "commits" && branch.trim() ? { ref: branch.trim() } : {}), ...(app.owner ? {} : { apply }) };
      const d = must(await api.PUT("/v0/apps/{name}/source", { params: { path: { name: s.name } }, body }));
      if ("name" in d) {
        s.close();
        s.onnavigate(itemPath("/deploys", d.name));
      }
    } catch (x) {
      failed = x;
    } finally {
      busy = false;
    }
  }
</script>

<p class="ax-says">Take new versions of {s.title} straight from the repository it is made in.</p>
<form onsubmit={go}>
  <div class="ax-card">
    <Row title="Its repository" note="The link as its host shows it">
      {#snippet lead()}{#if at.host && sourceMark("git", typed)}<AppIcon title={hostName(at.host)} mark={sourceMark("git", typed)} size={32} />{:else}<span class="mt neu"><Icon name="files" /></span>{/if}{/snippet}
    </Row>
    <div class="ax-open ax-form">
      <label class="ax-fl">Repository
        <input class="ax-mono" bind:value={url} oninput={() => (touched = true)} autocomplete="off" spellcheck="false" placeholder="https://your-host/team/{app.name}" /></label>
      <p class="seen" role="status">
        {#if looking}Looking
        {:else if seen?.read === "yes"}<Icon name="check" size={13} />The cell can read it.
        {:else if seen?.read === "away"}{at.host} does not answer: {seen.why}{/if}
      </p>
      {#if seen?.read === "private"}<Git url={typed} why={seen.why} onread={(r) => (seen = r)} />{/if}
    </div>
    <Row icon="log" title="Which versions" note={follow === "releases" ? "The newest release now, then each new one" : "The newest commit now, then every new one"}>
      {#snippet trail()}<Seg bind:value={follow} options={[["releases", "Each new release"], ["commits", "Every new commit"]]} label="Which versions" />{/snippet}
    </Row>
    {#if follow === "commits"}
      <div class="ax-open ax-form"><label class="ax-fl">Branch<input class="ax-mono" bind:value={branch} autocomplete="off" spellcheck="false" placeholder="the default branch" /></label></div>
    {/if}
    {#if !app.owner}
      <Row icon="check" title="Later versions" note={apply === "wait" ? "Each one waits for an admin's yes" : "Each one runs once it is built, backed up first"}>
        {#snippet trail()}<Seg bind:value={apply} options={[["wait", "Wait for an admin"], ["apply", "Apply by themselves"]]} label="Later versions" />{/snippet}
      </Row>
    {/if}
  </div>
  <h3 class="ax-h">What happens to {s.title}</h3>
  <div class="ax-card">
    <Row icon="lock" title="Stays as it is" note="Its data, its settings, its address and who may use it" />
    <Row icon="reset" title="Comes from the repository" note="The program, and the settings nobody here changed" />
    <Row icon="backup" title="Backed up first" note="You see what changes and say yes before anything does. If the new one does not start, {s.title} goes back by itself." />
  </div>
  {#if failed}<Failure error={failed} doing="switching {s.title} to its repository" />{/if}
  <div class="ax-acts gap"><button class="b p" type="submit" disabled={busy || seen?.read !== "yes"}>{busy ? "Starting" : "Prepare the switch"}</button></div>
</form>

<style>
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
