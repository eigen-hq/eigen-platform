<script lang="ts">
  // The keys an app reads (needs.credentials): another service's API key,
  // a license. Each says whether it is set and, for an optional one, what
  // people go without while it is not (E-444). Whoever may enters, replaces
  // or takes one away right here; a value goes straight into the cell and
  // no page or agent reads it back (E-199).
  import { distinct } from "./tech";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { plural } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";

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
  const missing = $derived(app.credentials.filter((k) => !isSet(k) && !k.optional).length);

  let editing = $state("");
  let value = $state("");
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let saved = $state("");

  // SMTP_PASSWORD, apiKey: a name as people read it, where nothing describes the key.
  const named = (k: Key) => k.description?.replace(/\.$/, "") || (k.name.replace(/([a-z])([A-Z])/g, "$1 $2").replace(/[_-]+/g, " ").toLowerCase().replace(/^./, (x) => x.toUpperCase()));
  function edit(k: Key) {
    editing = editing === k.name ? "" : k.name;
    value = "";
    failed = null;
    saved = "";
  }
  async function send(k: Key, v: string) {
    busy = true;
    failed = null;
    try {
      must(await api.PUT("/v0/apps/{name}/credentials", { params: { path: { name: app.name } }, body: { values: { [k.name]: v } } }));
      fresh[k.name] = v !== "";
      saved = v ? `Saved. ${title} restarts with it within a minute.` : `Taken away. ${title} restarts without it within a minute.`;
      editing = "";
      value = "";
      onsaved();
    } catch (e) {
      failed = e;
    }
    busy = false;
  }
</script>

<div class="ap-h">
  <div class="ap-s">
    <span class="ap-n">They go straight into the cell; no page and no agent reads them back.</span>
    <span class="ap-z"><span class="zs {missing ? 'bad' : setCount === app.credentials.length ? 'ok' : 'none'}"><i></i>{setCount} of {plural(app.credentials.length, "key")} set</span>{#if missing}<span>{title} waits for {missing === 1 ? "one" : missing}</span>{/if}</span>
  </div>
</div>
{#if saved}<p class="ax-note ok" role="status"><Icon name="check" size={13} />{saved}</p>{/if}
<div class="ax-card">
  {#each app.credentials as k (k.name)}
    {@const set = isSet(k)}
    <Row title={named(k)} note={set ? "Set" : k.optional ? (k.without ? `${k.without} until it is set` : `${title} runs without it until it is set`) : `Missing: ${title} cannot start without it`}>
      {#snippet lead()}<span class="mt neu" class:on={set} class:bad={!set && !k.optional}><Icon name="key" /></span>{/snippet}
      {#snippet trail()}{#if may}<button class="b" class:p={!set && !k.optional && editing !== k.name} aria-expanded={editing === k.name} onclick={() => edit(k)}>{editing === k.name ? "Cancel" : set ? "Replace" : "Enter key"}</button>{/if}{/snippet}
    </Row>
    {#if editing === k.name}
      <form class="ax-open ax-form" onsubmit={(e) => (e.preventDefault(), value.trim() && send(k, value.trim()))}>
        <label class="ax-fl">The new value
          <!-- svelte-ignore a11y_autofocus -->
          <textarea class="ax-secret" rows="1" autocomplete="off" spellcheck="false" autofocus bind:value></textarea>
        </label>
        {#if failed}<Failure error={failed} doing="saving the key of {title}" />{/if}
        <div class="ax-acts">
          <button class="b p" type="submit" disabled={busy || !value.trim()}>Save</button>
          {#if set && k.optional}<button class="b" type="button" disabled={busy} onclick={() => send(k, "")}>Take it away</button>{/if}
        </div>
      </form>
    {/if}
  {/each}
</div>
<Tech cells={distinct(app.credentials.map((k) => [named(k), `${k.name}${k.optional ? ", optional" : ""}`] as [string, string]))} />

<style>
  .mt.on {
    color: var(--ok);
  }
  .mt.bad {
    color: var(--bad);
  }
  .ok {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--t2);
    margin: 0 0 var(--s3);
  }
</style>
