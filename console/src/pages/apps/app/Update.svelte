<script lang="ts">
  // The versions of an app: which it runs, the one it should run next, and
  // for one built from a repository what that brings by itself (E-363, E-385).
  import { untrack } from "svelte";
  import { api, must } from "../../../lib/api/client";
  import { again, given } from "../../../lib/deploy";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const git = $derived(s.gitSource);
  let next = $state(untrack(() => s.newer || (s.app?.version ?? "")));
  let failed = $state<unknown>(null);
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
    <span class="ap-n">An update backs up first and rolls back by itself if it fails.</span>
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
      <Row icon="log" title="Updates from its repository" note={s.following === "releases" ? "Takes each new release by itself" : s.following === "commits" ? `Takes each new commit of ${git.input.ref || "the default branch"} by itself` : "Holds this version: Update from source takes what is new"}>
        {#snippet trail()}<Seg bind:value={() => s.following, (f) => f !== s.following && s.setUpdates(f, git!.updates?.apply)} options={[["hold", "Hold this version"], ["releases", "Each new release"], ["commits", "Every new commit"]]} label="Updates from its repository" />{/snippet}
      </Row>
      {#if !app.owner && s.following !== "hold"}
        <Row icon="check" title="New builds" note={s.applies === "apply" ? "Backed up first and rolled back if unhealthy; anything more waits for an admin" : "Each waits for an admin's approval"}>
          {#snippet trail()}<Seg bind:value={() => s.applies, (a) => a !== s.applies && s.setUpdates(s.following, a)} options={[["wait", "Wait for an admin"], ["apply", "Apply by themselves"]]} label="New builds" />{/snippet}
        </Row>
      {/if}
    {/if}
  </div>
  <h3 class="ax-h">Another version</h3>
{/if}
<form class="ax-form" onsubmit={(e) => (e.preventDefault(), ask())}>
  <label class="ax-fl">The version it should run<input bind:value={next} autocomplete="off" spellcheck="false" /></label>
  {#if s.newer && next.trim() !== s.newer}<span class="ax-chips"><button type="button" onclick={() => (next = s.newer)}>{s.newer}, from the catalog</button></span>{/if}
  {#if s.updating}<p class="ax-note">An update of {s.title} is already on its way.</p>{/if}
  {#if failed}<Failure error={failed} doing="asking for version {next} of {s.title}" />{/if}
  <p class="ax-note">{s.imageApp ? "I read this version at its registry now; the change runs exactly that once someone approves it." : "The update is a change: it runs once someone approves it."}</p>
  <div class="ax-acts"><button class="b p" type="submit" disabled={!next.trim() || next.trim() === app.version || !!s.updating || s.asking}>Ask for the update</button></div>
</form>
{#if !app.adapted && !app.copyOf && !s.block}
  <h3 class="ax-h">When it should do something it cannot</h3>
  <div class="ax-card"><Row icon="wrench" title="Change what it can do" note="Run your own changed copy of its source">{#snippet trail()}<button class="lk" onclick={() => s.show("change")}>Start ›</button>{/snippet}</Row></div>
{/if}
