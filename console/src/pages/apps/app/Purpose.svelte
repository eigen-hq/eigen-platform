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
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";

  let {
    purpose,
    app,
    title,
    onsaved,
    start = false,
    oncancel,
  }: {
    purpose: Purpose;
    app: string;
    title: string;
    onsaved?: (p: Purpose) => void;
    /** Opens right in the picker, as on the page of what all apps do. */
    start?: boolean;
    /** Cancel leaves instead of showing what it says now. */
    oncancel?: () => void;
  } = $props();

  let editing = $state(false);
  let picked = $state<string[]>([]);
  let list = $state<CapabilityMap>();
  let listFailed = $state<unknown>(null);
  let tries = $state(0);
  let q = $state("");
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
      {#each purpose.gaps as g, i (g.what)}<span class="jb gap" style:--j={jobs + i} title="No job of the list covers this">{g.what}</span>{/each}
    </div>
  {/if}
  {#if files.length}<Tech cells={distinct(files)} />{/if}
{:else}
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">What do people open {title} for? Most apps do one or two jobs.</span>
      <span class="ap-z"><span class="zs wrap {changed ? 'wait' : 'ok'}"><i></i>{picked.length ? andList(picked.map(titleOf)) : "None of these jobs"}</span>{#if changed}<span>Not saved yet</span>{/if}</span>
    </div>
  </div>
  <label class="ax-fl">Find a job<input type="search" bind:value={q} placeholder="tasks, invoices" autocomplete="off" /></label>
  {#if listFailed}
    <Failure error={listFailed} doing="reading the list of jobs" onretry={() => tries++} />
  {:else if list}
    {#each shown as g (g.id)}
      <h3 class="ax-h">{g.title}</h3>
      <div class="ax-card">
        {#each g.jobs as c (c.id)}
          {@const on = picked.includes(c.id)}
          <Row title={c.title} note={c.says}>
            {#snippet lead()}<span class="mt neu" class:on><Icon name={on ? "check" : "spark"} /></span>{/snippet}
            {#snippet trail()}<button class="b" class:p={on} aria-pressed={on} onclick={() => toggle(c.id)}>{on ? "Picked" : "Pick"}</button>{/snippet}
          </Row>
        {/each}
      </div>
    {:else}
      <p class="ax-note">No job matches.</p>
    {/each}
  {:else}
    <p class="ax-note">Reading the list …</p>
  {/if}
  <div class="foot">
    {#if failed}<Failure error={failed} doing="saving what {title} is for" />{/if}
    <div class="ax-acts">
      <button class="b p" disabled={busy || !changed} onclick={save}>Save</button>
      <button class="b" disabled={busy} onclick={() => (oncancel ? oncancel() : (editing = false))}>Cancel</button>
      {#if purpose.basis === "person"}<button class="b" disabled={busy} onclick={reset}>Back to what was read{purpose.read?.length ? `: ${andList(purpose.read.map((j) => j.title))}` : ""}</button>{/if}
    </div>
  </div>
{/if}

<style>
  .wrap {
    white-space: normal;
  }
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
  .ax-fl {
    margin-bottom: var(--s2);
  }
  .mt.on {
    color: var(--ok);
  }
  /* Save stays in reach while the list scrolls. */
  .foot {
    position: sticky;
    bottom: 0;
    display: grid;
    gap: 8px;
    margin-top: var(--s4);
    padding: 12px 0;
    background: var(--surface);
  }
</style>
