<script lang="ts">
  // An admin says what an app is for, by the fixed list (E-464). It stays
  // when a later version is read; one press goes back to the reading.
  import Failure from "../lib/ui/Failure.svelte";
  import { api, must } from "../lib/api/client";
  import { basis, type CapabilityMap, type Purpose } from "../lib/capabilities";
  import { andList } from "../lib/deploy";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";

  let { app, title, purpose, map, onclose, onsaved }: { app: string; title: string; purpose: Purpose; map?: CapabilityMap; onclose: () => void; onsaved: (p: Purpose) => void } = $props();

  // svelte-ignore state_referenced_locally
  let picked = $state<string[]>(purpose.capabilities.map((j) => j.capability));
  // svelte-ignore state_referenced_locally
  let list = $state<CapabilityMap | undefined>(map);
  let q = $state("");
  let busy = $state(false);
  let failed = $state<unknown>("");
  const was = $derived(purpose.capabilities.map((j) => j.capability as string));
  const changed = $derived(picked.length !== was.length || picked.some((id) => !was.includes(id)));
  const shown = $derived.by(() => {
    const w = q.trim().toLowerCase().split(/\s+/).filter(Boolean);
    return (list?.groups ?? [])
      .map((g) => ({ ...g, jobs: list!.capabilities.filter((c) => c.group === g.id && w.every((x) => `${c.title} ${c.says} ${g.title}`.toLowerCase().includes(x))) }))
      .filter((g) => g.jobs.length);
  });

  $effect(() => {
    if (list) return;
    (async () => {
      try {
        list = must(await api.GET("/v0/capabilities"));
      } catch (e) {
        failed = e;
      }
    })();
  });

  const toggle = (id: string) => (picked = picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id]);
  async function run(what: () => Promise<Purpose>) {
    busy = true;
    failed = "";
    try {
      onsaved(await what());
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  const save = () => run(async () => must(await api.PUT("/v0/apps/{name}/capabilities", { params: { path: { name: app } }, body: { capabilities: picked as Purpose["capabilities"][number]["capability"][] } })));
  const reset = () => run(async () => must(await api.DELETE("/v0/apps/{name}/capabilities", { params: { path: { name: app } } })));
</script>

<Drawer title="What is {title} for?" subtitle="Pick what people open it for, not each thing it can also do. Most apps do one or two jobs." {onclose}>
  <div class="now">
    <Logo app={{ name: app }} {title} size={36} />
    <p><strong>{picked.length ? andList((list?.capabilities ?? []).filter((c) => picked.includes(c.id)).map((c) => c.title)) : "None of these jobs"}</strong><small>{changed ? "Not saved yet" : basis(purpose)}</small></p>
  </div>
  <label class="search"><Icon name="search" size={15} /><input type="search" bind:value={q} placeholder="Find a job, e.g. tasks, invoices" aria-label="Find a job" /></label>
  {#if list}
    {#each shown as g (g.id)}
      <fieldset>
        <legend>{g.title}</legend>
        {#each g.jobs as c (c.id)}
          <label class="job" class:on={picked.includes(c.id)}>
            <input type="checkbox" checked={picked.includes(c.id)} onchange={() => toggle(c.id)} />
            <span><strong>{c.title}</strong><small>{c.says}</small></span>
          </label>
        {/each}
      </fieldset>
    {:else}
      <p class="empty plain">No job matches. The list is the same in every cell, so apps can be compared.</p>
    {/each}
  {:else if !failed}
    <p class="empty plain">Reading the list</p>
  {/if}
  <div class="foot">
    {#if failed}<div class="failbox"><Failure error={failed} /></div>{/if}
    <Button disabled={busy || !changed} onclick={save}>Save</Button>
    <Button kind="plain" disabled={busy} onclick={onclose}>Cancel</Button>
    {#if purpose.basis === "person"}<Button kind="plain" disabled={busy} onclick={reset}>Back to what was read{purpose.read?.length ? `: ${andList(purpose.read.map((j) => j.title))}` : ""}</Button>{/if}
  </div>
</Drawer>

<style>
  .now {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .now p {
    margin: 0;
  }
  .now strong,
  .now small,
  .job strong,
  .job small {
    display: block;
  }
  .now strong {
    font-weight: 500;
  }
  small {
    margin-top: 1px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .search {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 40px;
    padding: 0 12px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
    color: var(--color-muted);
  }
  .search:focus-within {
    outline: 2px solid var(--color-agent);
    outline-offset: -1px;
  }
  .search input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: 0;
    background: none;
    color: var(--color-ink);
  }
  fieldset {
    margin: 0;
    padding: 0;
    border: 0;
  }
  legend {
    padding: 0 0 6px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .job {
    display: flex;
    gap: 12px;
    padding: 9px 12px;
    margin: 0 -12px;
    border-radius: var(--radius-control);
    cursor: pointer;
  }
  .job:hover {
    background: var(--color-hover);
  }
  .job input {
    flex: none;
    width: 16px;
    height: 16px;
    margin: 2px 0 0;
    accent-color: var(--color-agent);
  }
  .job strong {
    font-size: 14px;
    font-weight: 500;
  }
  .foot {
    position: sticky;
    bottom: -1px;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    padding: 14px 0;
    border-top: 1px solid var(--color-hairline);
    background: var(--color-surface);
  }
  .foot .failbox {
    flex: 1 1 100%;
    margin: 0;
  }
  .failbox :global(.failure) {
    margin: 0;
  }
</style>
