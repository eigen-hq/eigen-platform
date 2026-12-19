<script lang="ts">
  // "There is already an app for that" (E-464): before someone adds a
  // second app for a job, what is here for it. A hint with the way there;
  // it blocks nothing. ids are the jobs the new app does, text what the
  // person typed or the link it comes from; nothing shows without a match.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { alreadyHere } from "../../lib/capabilities";
  import { andList } from "../../lib/deploy";
  import { logoKeys, mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import AppIcon from "../../ds/AppIcon.svelte";

  type App = components["schemas"]["App"];
  let { ids = [], text = "", except = "" }: { ids?: string[]; text?: string; except?: string } = $props();
  let apps = $state<App[]>([]);
  const key = $derived(ids.length ? "" : text.trim());
  const any = $derived(ids.length > 0);
  $effect(() => {
    const q = key;
    if (!any && q.length < 3) {
      apps = [];
      return;
    }
    let gone = false;
    const t = setTimeout(
      () =>
        api
          .GET("/v0/apps", { params: { query: q ? { for: q } : {} } })
          .then((a) => !gone && (apps = must(a)))
          // Only a hint: adding the app works the same without it.
          .catch((e: unknown) => !gone && (console.error("the apps for the hint did not load", e), (apps = []))),
      q ? 350 : 0,
    );
    return () => {
      gone = true;
      clearTimeout(t);
    };
  });
  const found = $derived(any ? alreadyHere(apps, ids, except) : apps.filter((a) => a.name !== except).map((app) => ({ app, jobs: app.purpose?.capabilities ?? [] })));
  // An app of several jobs, some of them still without an app here.
  const part = $derived(any && ids.some((id) => !found.some((f) => f.jobs.some((j) => j.capability === id))));
</script>

<div aria-live="polite">
  {#if found.length}
    <div class="here">
      <b>You have {part ? "part of this" : "this"} already</b>
      {#each found.slice(0, 3) as { app, jobs } (app.name)}
        <a href={itemPath("/apps", app.name)}><AppIcon title={app.title || app.name} mark={mark(logoKeys(app))} size={36} /><span><b>{app.title || app.name}</b><small>{andList(jobs.map((j) => j.title))}</small></span></a>
      {/each}
    </div>
  {/if}
</div>

<style>
  .here {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 14px;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .here > b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  a {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 4px 12px 4px 4px;
    border-radius: var(--r-md);
    color: inherit;
    text-decoration: none;
  }
  a:hover {
    background: var(--tint2);
  }
  a b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  a small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
