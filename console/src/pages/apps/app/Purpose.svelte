<script lang="ts">
  // What an app is for (E-464): its jobs, who says so, and what no job of
  // the list covers. An admin corrects it right here by the fixed list; the
  // correction stays when a later version is read, and one press goes back
  // to the reading.
  import { distinct } from "./tech";
  import { api, must } from "../../../lib/api/client";
  import { basis, type CapabilityMap, type Purpose } from "../../../lib/capabilities";
  import { andList } from "../../../lib/deploy";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Glance from "../../../ds/page/Glance.svelte";
  import Tech from "../../../ds/page/Tech.svelte";

  let {
    purpose,
    app,
    title,
    onsaved,
    start = false,
  }: {
    purpose: Purpose;
    app: string;
    title: string;
    onsaved?: (p: Purpose) => void;
    /** Opens right in the picker, as on the page of what all apps do. */
    start?: boolean;
  } = $props();

  let editing = $state(false);
  let picked = $state<string[]>([]);
  let list = $state<CapabilityMap>();
  let listFailed = $state<unknown>(null);
  let tries = $state(0);
  let q = $state("");
  // The whole list, for whom the first guess is wrong.
  let other = $state(false);
  let busy = $state(false);
  let failed = $state<unknown>(null);

  const jobs = $derived(purpose.capabilities.length);
  const was = $derived(purpose.capabilities.map((j) => j.capability as string));
  const changed = $derived(picked.length !== was.length || picked.some((id) => !was.includes(id)));
  const titleOf = (id: string) => list?.capabilities.find((c) => c.id === id)?.title ?? purpose.capabilities.find((j) => j.capability === id)?.title ?? id;
  const shown = $derived.by(() => {
    const w = q.trim().toLowerCase().split(/\s+/).filter(Boolean);
    return (list?.groups ?? [])
      .map((g) => ({ ...g, jobs: list!.capabilities.filter((c) => c.group === g.id && w.every((x) => `${c.title} ${c.says} ${g.title}`.toLowerCase().includes(x))) }))
      .filter((g) => g.jobs.length);
  });
  const files = $derived([...purpose.capabilities.filter((j) => j.file).map((j) => [j.title, j.file!] as [string, string]), ...purpose.gaps.filter((g) => g.file).map((g) => [g.what, g.file!] as [string, string])]);

  // The list is read once the admin starts to change it.
  $effect(() => {
    if (!editing || list) return;
    void tries;
    let gone = false;
    listFailed = null;
    api
      .GET("/v0/capabilities")
      .then((r) => {
        if (!gone) list = must(r);
      })
      .catch((e) => {
        if (!gone) listFailed = e;
      });
    return () => {
      gone = true;
    };
  });

  function edit() {
    picked = [...was];
    q = "";
    other = false;
    failed = null;
    editing = true;
  }
  const toggle = (id: string) => (picked = picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id]);
  async function run(what: () => Promise<Purpose>) {
    busy = true;
    failed = null;
    try {
      const p = await what();
      editing = false;
      onsaved?.(p);
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  // svelte-ignore state_referenced_locally
  if (start) edit();
  const save = () => run(async () => must(await api.PUT("/v0/apps/{name}/capabilities", { params: { path: { name: app } }, body: { capabilities: picked as Purpose["capabilities"][number]["capability"][] } })));
  const reset = () => run(async () => must(await api.DELETE("/v0/apps/{name}/capabilities", { params: { path: { name: app } } })));
</script>

{#if !editing}
  <div class="ap-h">
    <span class="ap-n">{jobs || purpose.gaps.length ? basis(purpose) : `Nobody said yet what people open ${title} for`}</span>
    {#if onsaved}<span class="ap-a">{#if !start}<a class="b" href="/jobs">Compare all apps</a>{/if}<button class="b p" onclick={edit}>{jobs ? "Change" : "Say what it is for"}</button></span>{/if}
  </div>
  {#if jobs || purpose.gaps.length}
    <div class="jobs">
      {#each purpose.capabilities as j, i (j.capability)}<span class="jb" style:--j={i}><Icon name="check" size={14} />{j.title}</span>{/each}
      {#each purpose.gaps as g, i}<span class="jb gap" style:--j={jobs + i} title="No job of the list covers this">{g.what}</span>{/each}
    </div>
  {/if}
  {#if files.length}<Tech cells={distinct(files)} />{/if}
{:else}
  <Glance says={other && !picked.length ? `What do people open ${title} for?` : changed ? (picked.length ? `${title} is for ${andList(picked.map(titleOf))}.` : `${title} does none of these jobs.`) : was.length ? (purpose.basis === "person" ? `People open ${title} for ${andList(was.map(titleOf))}.` : `I think people open ${title} for ${andList(was.map(titleOf))}.`) : `What do people open ${title} for?`} acts={changed || was.length ? go : undefined}>
    {#if failed}<Failure error={failed} doing="saving what {title} is for" />{/if}
    {#if other || !was.length || changed}
    <label class="find"><Icon name="search" size={15} /><input type="search" bind:value={q} placeholder="tasks, invoices" aria-label="Find a job" autocomplete="off" /></label>
    {#if !q.trim() && !other && !changed}<button type="button" class="b lots" onclick={() => (other = true)}>All jobs</button>
    {:else if listFailed}
      <Failure error={listFailed} doing="loading the list of jobs" onretry={() => tries++} />
    {:else}
      <div class="all">
        {#each shown as g (g.id)}
          <div role="group" aria-label={g.title}><h3>{g.title}</h3><p>{#each g.jobs as c (c.id)}{@const on = picked.includes(c.id)}<button type="button" class:on aria-pressed={on} title={c.says} onclick={() => toggle(c.id)}>{#if on}<Icon name="check" size={13} />{/if}{c.title}</button>{/each}</p></div>
        {:else}{#if list}<p class="ax-note">No job matches.</p>{/if}{/each}
      </div>
    {/if}
    {/if}
  </Glance>
{/if}

{#snippet go()}
  {#if other && !picked.length}<button class="b" disabled={busy} onclick={save}>None of these</button>
  {:else if changed}<button class="b p" disabled={busy} onclick={save}>Save</button><button class="b" disabled={busy} onclick={() => ((picked = [...was]), (other = false))}>Undo</button>
  {:else if purpose.basis === "person"}<button class="b" disabled={busy} onclick={reset}>Let the agent decide</button>
  {:else}<button class="b p" disabled={busy} onclick={save}>That is right</button>{/if}
  {#if !changed && !other}<button class="b" onclick={() => ((other = true), (picked = []))}>Something else</button>{/if}
{/snippet}


<style>
  .jobs {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .jb {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    animation: popin 0.4s calc(var(--j) * 60ms) var(--ease) both;
  }
  .jb > :global(svg) {
    color: var(--ok);
    flex: none;
  }
  .jb.gap {
    background: none;
    box-shadow: inset 0 0 0 1px var(--hl);
    color: var(--mute);
  }
  .find {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 40px;
    padding: 0 14px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--hl);
    color: var(--mute);
  }
  .find:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .find input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: 0;
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    color: var(--ink);
  }
  .lots {
    justify-self: start;
  }
  .all {
    display: grid;
    gap: var(--s4);
  }
  .all h3 {
    margin: 0 0 8px;
    font-size: var(--t-cap);
    font-weight: 400;
    color: var(--mute);
  }
  .all p {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0;
  }
  .all button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 32px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--hl);
    font-size: var(--t-sm);
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .all button:hover {
    background: var(--tint2);
  }
  .all button.on {
    background: var(--ink);
    color: var(--surface);
  }
</style>
