<script lang="ts">
  // "There is already an app for that" (E-464): before someone adds a
  // second app for a job, what is here for it. A hint with the way there;
  // it blocks nothing. ids are the jobs the new app does, text what the
  // person typed or the link it comes from; nothing shows without a match.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { alreadyHere } from "../lib/capabilities";
  import { andList } from "../lib/deploy";
  import { itemPath } from "../lib/route";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";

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
          .catch(() => !gone && (apps = [])),
      q ? 350 : 0,
    );
    return () => {
      gone = true;
      clearTimeout(t);
    };
  });
  const found = $derived(
    any ? alreadyHere(apps, ids, except) : apps.filter((a) => a.name !== except).map((app) => ({ app, jobs: app.purpose?.capabilities ?? [] })),
  );
  // An app of several jobs, some of them still without an app here.
  const part = $derived(any && ids.some((id) => !found.some((f) => f.jobs.some((j) => j.capability === id))));
</script>

<div aria-live="polite">
  {#if found.length}
    <div class="here">
      <p><strong>You already have {found.length === 1 ? "an app" : `${found.length} apps`} for {part ? "part of this" : "that"}.</strong> Adding another works too, and leaves people two places to look.</p>
      <ul>
        {#each found.slice(0, 4) as { app, jobs } (app.name)}
          <li>
            <a href={itemPath("/apps", app.name)}>
              <Logo {app} title={app.title || app.name} size={30} />
              <span><strong>{app.title || app.name}</strong><small>{andList(jobs.map((j) => j.title))}</small></span>
              <Icon name="right" size={13} stroke={2} />
            </a>
          </li>
        {/each}
      </ul>
    </div>
  {/if}
</div>

<style>
  .here {
    margin-top: var(--above, 0);
    padding: 14px 16px 8px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
  }
  p {
    margin: 0 0 6px;
    font-size: 13px;
    color: var(--color-text);
  }
  p strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  ul {
    margin: 0 -8px;
    padding: 0;
    list-style: none;
  }
  a {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 7px 8px;
    border-radius: var(--radius-control);
    color: var(--color-muted);
  }
  a:hover {
    background: var(--color-hover);
  }
  a > span:nth-child(2) {
    flex: 1;
    min-width: 0;
  }
  li strong,
  li small {
    display: block;
  }
  li strong {
    font-size: 14px;
    font-weight: 500;
    color: var(--color-ink);
  }
  li small {
    font-size: 12.5px;
    color: var(--color-text);
  }
</style>
