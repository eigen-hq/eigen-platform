<script lang="ts">
  // An app for company computers (E-830): found by what one calls it, given
  // to everyone or to some groups, with one tap. The same sheet shows one
  // that is given already: where it is, who gets it, and the way to take it
  // off again.
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { mark } from "../../lib/logos";
  import { ordered, type Group } from "../../lib/team";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import { moment } from "../../shell/moment.svelte";
  import { appKeys, titleOf, type Devices } from "./devices";

  let { d = $bindable(), id, groups, admin, onclose }: { d: Devices; /** The app to show, or "" to look for one. */ id: string; groups: Group[]; admin: boolean; onclose: () => void } = $props();
  type Found = { id: string; name: string; what: string };

  let picked = $state<Found | undefined>(untrack(() => d.settings.apps.filter((a) => a.id === id).map((a) => ({ ...a, what: "" }))[0]));
  const given = $derived(d.settings.apps.find((a) => a.id === picked?.id));
  let to = $state<string[]>(untrack(() => given?.groups ?? []));
  let some = $state(untrack(() => !!given?.groups.length));
  const teams = $derived(ordered(groups));
  const on = $derived(d.devices.flatMap((x) => x.apps.filter((a) => a.id === picked?.id).map((a) => ({ ...a, on: titleOf(x) }))));

  let q = $state("");
  let found = $state<Found[] | null>(null);
  let missed = $state<unknown>(null);
  let nth = 0;
  async function look() {
    const n = ++nth;
    missed = null;
    try {
      const got = must(await api.GET("/v0/device-apps", { params: { query: q.trim() ? { q: q.trim() } : {} } })).apps;
      if (n === nth) found = got;
    } catch (e) {
      if (n === nth) missed = e;
    }
  }
  $effect(() => {
    if (picked) return;
    const t = setTimeout(look, q ? 300 : 0);
    return () => clearTimeout(t);
  });

  let busy = $state(false);
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  async function run(work: () => Promise<components["schemas"]["Devices"]>, said: string) {
    busy = true;
    failed = null;
    try {
      d = await work();
      moment.show("happy", said);
      onclose();
    } catch (error) {
      failed = { error, again: () => run(work, said) };
    } finally {
      busy = false;
    }
  }
  const path = () => ({ params: { path: { app: picked!.id } } });
  const give = () => run(async () => must(await api.PUT("/v0/device-apps/{app}", { ...path(), body: { name: picked!.name, groups: some ? to : [] } })), given ? "Changed." : `${picked!.name} is on its way.`);
  const take = () => run(async () => must(await api.DELETE("/v0/device-apps/{app}", path())), `${picked!.name} goes again.`);
  const same = $derived(!!given && [...(some ? to : [])].sort().join() === [...given.groups].sort().join());
  function pick(a: Found) {
    picked = a;
    const g = d.settings.apps.find((x) => x.id === a.id)?.groups ?? [];
    to = [...g];
    some = !!g.length;
  }
</script>

{#snippet tile(size: number)}<AppIcon title={picked!.name} mark={mark(appKeys(picked!))} {size} />{/snippet}

{#if !picked}
  <Sheet title="Add an app" icon="apps" mid asks={false} {onclose}>
    <label class="find"><Icon name="search" size={16} /><!-- svelte-ignore a11y_autofocus --><input bind:value={q} autofocus maxlength="100" placeholder="Name it, or say what it should do" aria-label="Look for an app" /></label>
    {#if !q.trim()}<p class="hint">Most offices start with these</p>{/if}
    {#if missed}<Failure error={missed} doing="looking for apps" onretry={look} />
    {:else if found && !found.length}<p class="none">Nothing goes by “{q.trim()}”. Try another word for what it should do.</p>
    {:else if found}
      <ul class="res">
        {#each found as a (a.id)}
          {@const has = d.settings.apps.some((x) => x.id === a.id)}
          <li><button type="button" onclick={() => pick(a)}><AppIcon title={a.name} mark={mark(appKeys(a))} size={40} /><span><b>{a.name}</b><small>{a.what}</small></span>{#if has}<em>There</em>{:else}<Icon name="plus" size={16} />{/if}</button></li>
        {/each}
      </ul>
    {/if}
  </Sheet>
{:else}
  <Sheet title={picked.name} icon="apps" mid asks={!!given} about="{picked.name} on company computers" {onclose}>
    {#snippet lead()}{@render tile(40)}{/snippet}
    {#if picked.what}<p class="what">{picked.what}</p>{/if}
    {#if given && on.length}
      <div class="where">{#each on as x, i (i)}<Row icon={x.state === "failed" ? "warn" : x.state === "there" ? "check" : "clock"} title={x.on} note={x.state === "there" ? "Is there" : x.state === "coming" ? "Comes as soon as the computer is on" : "Did not install. It tries again within the hour."} />{/each}</div>
      {#if on.some((x) => x.raw)}<details class="raw"><summary>What the computer said</summary><pre>{on.map((x) => x.raw).filter(Boolean).join("\n")}</pre></details>{/if}
    {/if}
    {#if admin}
      <h3 class="sh">Who gets it?</h3>
      <div class="who" role="group" aria-label="Who gets {picked.name}">
        <button type="button" class:on={!some} aria-pressed={!some} onclick={() => ((some = false), (to = []))}>Everyone</button>
        {#each teams as g (g.name)}{@const yes = some && to.includes(g.name)}<button type="button" class:on={yes} aria-pressed={yes} onclick={() => ((to = yes ? to.filter((x) => x !== g.name) : [...to, g.name]), (some = to.length > 0))}>{g.title}</button>{/each}
      </div>
      {#if failed}<Failure error={failed.error} doing="giving computers this app" onretry={failed.again} />{/if}
      <div class="acts">
        {#if !same}<button class="b p" disabled={busy} onclick={give}>{busy ? "One moment …" : given ? "Save" : some ? "Put it on their computers" : "Put it on every computer"}</button>{/if}
        {#if given}<button class="b" disabled={busy} onclick={take}><Icon name="out" size={14} />Take it off again</button>{:else if !id}<button class="b" disabled={busy} onclick={() => (picked = undefined)}>Another one</button>{/if}
      </div>
      <p class="small">{given ? "Taken off, it goes from the computers it was put on. Files people made with it stay." : "It comes from Flathub, the app store of Linux. Computers that are on have it within minutes."}</p>
    {/if}
  </Sheet>
{/if}

<style>
  .find {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 44px;
    padding: 0 14px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--mute);
    box-shadow: inset 0 0 0 1px var(--edge);
  }
  .find:focus-within {
    outline: 2px solid var(--focus);
  }
  .find input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: 0;
    background: none;
    color: var(--ink);
    font: inherit;
  }
  .hint,
  .none,
  .what,
  .small {
    margin: var(--s4) 0 var(--s2);
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .what {
    margin: 0 0 var(--s4);
    color: var(--t2);
  }
  .small {
    font-size: var(--t-cap);
    line-height: 1.4;
  }
  .res {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 240px), 1fr));
    gap: 4px;
    margin: var(--s3) 0 0;
    padding: 0;
    list-style: none;
  }
  .res button {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    width: 100%;
    padding: 10px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--mute);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .res button:hover {
    background: var(--tint-ink);
  }
  .res b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--ink);
  }
  .res small {
    display: block;
    font-size: var(--t-cap);
    line-height: 1.35;
  }
  .res em {
    font-size: var(--t-cap);
    font-style: normal;
  }
  .sh {
    margin: var(--s5) 0 var(--s3);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .who,
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .who button {
    height: var(--h-b);
    padding: 0 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .who .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .acts {
    margin-top: var(--s5);
  }
  .raw {
    margin-top: var(--s3);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .raw summary {
    cursor: pointer;
  }
  .raw pre {
    margin: 8px 0 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    font-family: var(--font-mono);
  }
</style>
