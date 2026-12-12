<script lang="ts">
  // The keys an app reads (needs.credentials): another service's API key,
  // a license. Each says whether it is set and, for an optional one, what
  // people go without while it is not (E-444). Whoever may enters, replaces
  // or takes one away right here; a value goes straight into the cell and
  // no page or agent reads it back (E-199).
  import Failure from "../lib/ui/Failure.svelte";
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { plural } from "../lib/text";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Tag from "../lib/ui/Tag.svelte";

  type App = components["schemas"]["App"];
  type Key = App["credentials"][number];
  let { app, may, onsaved }: { app: App; may: boolean; onsaved: () => void } = $props();

  const title = $derived(app.title || app.name);
  // What was just saved, until the app's state shows it: the operator
  // takes it at its next pass, within a minute.
  let fresh = $state<Record<string, boolean>>({});
  $effect(() => {
    for (const k of app.credentials) if (fresh[k.name] === k.set) delete fresh[k.name];
  });
  const isSet = (k: Key) => fresh[k.name] ?? k.set;
  const setCount = $derived(app.credentials.filter(isSet).length);

  let editing = $state("");
  let value = $state("");
  let busy = $state(false);
  let failed = $state<unknown>("");
  let saved = $state("");

  function edit(k: Key) {
    editing = editing === k.name ? "" : k.name;
    value = "";
    failed = "";
    saved = "";
  }
  async function send(k: Key, v: string) {
    busy = true;
    failed = "";
    try {
      must(await api.PUT("/v0/apps/{name}/credentials", { params: { path: { name: app.name } }, body: { values: { [k.name]: v } } }));
      fresh[k.name] = v !== "";
      saved = v ? `${k.name} saved. ${title} restarts with it within a minute.` : `${k.name} taken away. ${title} restarts without it within a minute.`;
      editing = "";
      value = "";
      onsaved();
    } catch (e) {
      failed = e;
    }
    busy = false;
  }
  const submit = (e: SubmitEvent, k: Key) => {
    e.preventDefault();
    if (value.trim()) send(k, value.trim());
  };
</script>

{#if app.credentials.length}
  <section class="sec" aria-labelledby="h-keys">
    <div class="sec-head">
      <h2 id="h-keys">Keys</h2>
      <span>{setCount} of {plural(app.credentials.length, "key")} set. They go straight into the cell; no page and no agent reads them back</span>
    </div>
    {#if saved}<p class="saved" role="status"><Icon name="check" size={14} stroke={2.2} />{saved}</p>{/if}
    <ul class="list">
      {#each app.credentials as k (k.name)}
        {@const set = isSet(k)}
        <li class="key" class:open={editing === k.name}>
          <div class="row-main">
            <span class="plug" class:on={set}><Icon name="key" size={15} stroke={2} /></span>
            <span class="txt">
              <span class="mono name">{k.name}</span>
              {#if k.description}<small>{k.description}</small>{/if}
              {#if !set && k.optional}<small class="without">{k.without ? `${k.without} until it is set.` : `${title} runs without it until it is set.`}</small>{/if}
              {#if !set && !k.optional}<small class="without">{title} waits for it: it cannot start without it.</small>{/if}
            </span>
            <span class="where">
              {#if set}<Tag tone="ok">Set</Tag>{:else if k.optional}<Tag>Not set</Tag>{:else}<Tag tone="warn">Missing</Tag>{/if}
              {#if may}
                <Button kind="outline" size="sm" onclick={() => edit(k)} aria-expanded={editing === k.name} aria-controls="key-{k.name}">
                  {editing === k.name ? "Cancel" : set ? "Replace" : "Enter key"}
                </Button>
              {/if}
            </span>
          </div>
          {#if editing === k.name}
            <form class="entry" id="key-{k.name}" onsubmit={(e) => submit(e, k)}>
              <label class="field">
                <span>New value of <span class="mono">{k.name}</span></span>
                <!-- svelte-ignore a11y_autofocus -->
                <textarea class="value mono" rows="1" autocomplete="off" spellcheck="false" autofocus bind:value></textarea>
              </label>
              {#if failed}<Failure error={failed} />{/if}
              <div class="buttons">
                <Button type="submit" size="sm" disabled={busy || !value.trim()}>Save</Button>
                {#if set && k.optional}<Button kind="warn" size="sm" disabled={busy} onclick={() => send(k, "")}>Take it away</Button>{/if}
              </div>
            </form>
          {/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  .key {
    padding: 12px 18px;
  }
  .row-main {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
  }
  .plug {
    flex: none;
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: var(--radius-control);
    background: var(--color-tile);
    color: var(--color-muted);
  }
  .plug.on {
    color: var(--color-ok);
  }
  .txt {
    display: grid;
    gap: 2px;
    flex: 1 1 220px;
    min-width: 0;
  }
  .name {
    color: var(--color-ink);
    font-size: 13px;
    overflow-wrap: anywhere;
  }
  .txt small {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .without {
    color: var(--color-text);
  }
  .where {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-left: auto;
  }
  .entry {
    display: grid;
    gap: 10px;
    margin: 12px 0 2px 42px;
  }
  /* ponytail: masked by -webkit-text-security (Chromium, Safari, current Firefox), as on a deploy. */
  .value {
    -webkit-text-security: disc;
    resize: vertical;
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .saved {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0 0 10px;
    font-size: 13px;
    color: var(--color-text);
  }
  @media (max-width: 560px) {
    .entry {
      margin-left: 0;
    }
    .where {
      margin-left: 42px;
    }
  }
</style>
