<script lang="ts">
  // The versions of an app: which it runs, the one it should run next, and
  // for one built from a repository what that brings by itself (E-363, E-385).
  import { untrack } from "svelte";
  import { api, must } from "../../../lib/api/client";
  import { again, given } from "../../../lib/deploy";
  import { releases } from "../../../lib/updates";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const git = $derived(s.gitSource);
  let next = $state(untrack(() => s.newer || (s.app?.version ?? "")));
  let failed = $state<unknown>(null);
  // What the cell found at the registry of its image (E-640).
  const from = $derived(!app.owner && !app.copyOf ? releases(app.catalog, s.autoUpdate, s.runs) : null);
  async function ask() {
    const v = next.trim();
    if (s.asking || !v) return;
    s.asking = true;
    failed = null;
    try {
      await s.patch({ version: v }, `version ${v} from the console`);
      s.close();
    } catch (e) {
      failed = e;
    }
    s.asking = false;
  }
</script>

<div class="ap-h">
  <div class="ap-s">
    <span class="ap-z"><span class="zs {s.updating ? 'wait' : 'ok'}"><i></i>Runs {s.runs}</span>{#if s.newer}<span>{s.newer} is out</span>{/if}</span>
  </div>
</div>
{#if s.source && !app.adapted && again(s.source) === "read"}
  <h3 class="ax-h">From its source</h3>
  <div class="ax-card">
    <Row icon="reset" title="Update from source" note="From {given(s.source)}">
      {#snippet trail()}<button class="b" onclick={() => s.toDeploy(async () => must(await api.POST("/v0/deploys/{name}/again", { params: { path: { name: s.source!.name } }, body: {} })))}>Update</button>{/snippet}
    </Row>
    {#if git}
      <Row icon="log" title="Updates from its repository" note={s.following === "commits" ? `On ${git.input.ref || "the default branch"}` : ""}>
        {#snippet trail()}<Seg bind:value={() => s.following, (f) => f !== s.following && s.setUpdates(f, git!.updates?.apply)} options={[["hold", "Hold this version"], ["releases", "Each new release"], ["commits", "Every new commit"]]} label="Updates from its repository" />{/snippet}
      </Row>
      {#if !app.owner && s.following !== "hold"}
        <Row icon="check" title="New builds">
          {#snippet trail()}<Seg bind:value={() => s.applies, (a) => a !== s.applies && s.setUpdates(s.following, a)} options={[["wait", "Wait for an admin"], ["apply", "Apply by themselves"]]} label="New builds" />{/snippet}
        </Row>
      {/if}
    {/if}
  </div>
{/if}
{#if from}
  <h3 class="ax-h">Where new versions come from</h3>
  <div class="ax-card">
    <Row icon="log" title={from.title} note={from.note} />
    {#if from.waiting}<Row icon="moon" title={from.waiting.title} note={from.waiting.note} />{/if}
    {#if from.beyond}<Row icon="lock" title={from.beyond.title} note={from.beyond.note} />{/if}
    {#if from.unread}<Row icon="log" title="Where it comes from did not answer" note={from.unread.note} /><details class="raw"><summary>Technical details</summary><p class="ax-note ax-mono">{from.unread.raw}</p></details>{/if}
  </div>
{/if}
{#if s.switchable}
  <div class="ax-card sw">
    <Row icon="files" title={git ? "Move to another repository" : "Follow its repository instead"} note={git ? "Its versions come from there from then on. Data and settings stay." : "For a program you make yourselves, or to get its versions straight from the source. Data and settings stay."}>
      {#snippet trail()}<button class="b" onclick={() => s.show("repo")}>Switch</button>{/snippet}
    </Row>
  </div>
{/if}
{#if from || s.switchable || (s.source && !app.adapted && again(s.source) === "read")}<h3 class="ax-h">Another version</h3>{/if}
<form class="ax-form" onsubmit={(e) => (e.preventDefault(), ask())}>
  <label class="ax-fl">The version it should run<input bind:value={next} autocomplete="off" spellcheck="false" /></label>
  {#if s.newer && next.trim() !== s.newer}<span class="ax-chips"><button type="button" onclick={() => (next = s.newer)}>{s.newer}, the newest</button></span>
  {:else if s.soon && next.trim() !== s.soon}<span class="ax-chips"><button type="button" onclick={() => (next = s.soon)}>{s.soon}, without the wait</button></span>{/if}
  {#if s.updating}<p class="ax-note">An update of {s.title} is already on its way.</p>{/if}
  {#if failed}<Failure error={failed} doing="asking for version {next} of {s.title}" />{/if}
  <div class="ax-acts"><button class="b p" type="submit" disabled={!next.trim() || next.trim() === app.version || !!s.updating || s.asking}>Update it</button><small class="ax-note in">Backed up first, rolled back if it fails</small></div>
</form>
{#if !app.adapted && !app.copyOf && !s.block}
  <div class="ax-pills"><button class="ax-pill" onclick={() => s.show("change")}><Icon name="wrench" size={14} />Change what it can do</button></div>
{/if}

<style>
  .sw {
    margin-top: var(--s3);
  }
  .in {
    margin: 0;
  }
</style>
