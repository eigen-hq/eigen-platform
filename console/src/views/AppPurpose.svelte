<script lang="ts">
  // What an app is for (E-464), on its page and on the page of the deploy
  // that brings it: the jobs, what they were read from, what no job of the
  // list covers. An admin corrects it on the app's page.
  import { basis, type Purpose } from "../lib/capabilities";
  import Button from "../lib/ui/Button.svelte";
  import PurposeEditor from "./PurposeEditor.svelte";

  let { purpose, app = "", title, onfile, onsaved }: { purpose: Purpose; app?: string; title: string; onfile?: (path: string) => void; onsaved?: (p: Purpose) => void } = $props();
  let editing = $state(false);
</script>

<div class="purpose">
  <div>
    {#if purpose.capabilities.length}
      <ul>
        {#each purpose.capabilities as j (j.capability)}
          <li>
            <strong>{j.title}</strong>
            {#if j.file}{#if onfile}<button type="button" class="mono" onclick={() => onfile(j.file!)}>{j.file}</button>{:else}<small class="mono">{j.file}</small>{/if}{/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#each purpose.gaps as g (g.what)}
      <p class="gap">No job of the list covers this: {g.what}{#if g.file}{" "}{#if onfile}<button type="button" class="mono" onclick={() => onfile(g.file!)}>{g.file}</button>{:else}<small class="mono">{g.file}</small>{/if}{/if}</p>
    {/each}
    <p class="basis">{basis(purpose)}</p>
  </div>
  {#if onsaved}
    <span class="act">
      <Button kind="plain" size="sm" href="/map">Compare all apps</Button>
      <Button kind="outline" size="sm" onclick={() => (editing = true)}>{purpose.capabilities.length ? "Change" : "Say what it is for"}</Button>
    </span>
  {/if}
</div>
{#if editing}
  <PurposeEditor {app} {title} {purpose} onclose={() => (editing = false)} onsaved={(p) => ((editing = false), onsaved?.(p))} />
{/if}

<style>
  .purpose {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 14px 24px;
    padding: 16px 20px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-panel);
    background: var(--color-surface-2);
  }
  .purpose > div {
    flex: 1 1 300px;
    min-width: 0;
  }
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 22px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 2px 8px;
  }
  strong {
    font-size: 15px;
    font-weight: 500;
    color: var(--color-ink);
  }
  .mono {
    font-size: 12px;
    color: var(--color-muted);
    overflow-wrap: anywhere;
  }
  button.mono {
    padding: 0;
    border: 0;
    background: none;
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  button.mono:hover {
    color: var(--color-ink);
  }
  p {
    margin: 6px 0 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .basis {
    margin-top: 4px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
