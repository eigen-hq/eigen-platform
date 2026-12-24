<script lang="ts">
  // Who can open an app: groups ticked, and from where it opens (E-528);
  // each is one change.
  import { untrack } from "svelte";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { andList } from "../../../lib/deploy";
  import { initials } from "../../../lib/team";
  import { reachLabel, reaches, type Reach } from "../../../lib/phase";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { groupName } from "../../../lib/groupname";
  import Icon from "../../../ds/Icon.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  let groups = $state<components["schemas"]["Group"][] | null>(null);
  let picked = $state<string[]>(untrack(() => [...new Set(s.app?.groups ?? [])]));
  let reach = $state(untrack(() => (s.app?.reach ?? "") as Reach | ""));
  let failed = $state<unknown>(null);
  const at = $derived({ params: { path: { name: s.name } } });
  async function read() {
    failed = null;
    try {
      groups = must(await api.GET("/v0/groups"));
    } catch (e) {
      failed = e;
    }
  }
  read();
  // Everyone whom the picked groups let in; nobody picked lets in every account.
  const may = $derived(picked.length ? [...new Set((groups ?? []).filter((g) => picked.includes(g.name)).flatMap((g) => g.members))] : Object.keys(s.names));
  const tick = (g: string) => (picked = picked.includes(g) ? picked.filter((x) => x !== g) : [...picked, g]);
  const same = $derived(picked.length === new Set(app.groups).size && picked.every((g) => app.groups.includes(g)));
  async function save(what: () => Promise<components["schemas"]["ChangeRequest"]>) {
    failed = null;
    try {
      await s.orThrow(async () => s.outcome(await what()));
      s.close();
    } catch (e) {
      failed = e;
    }
  }
  const saveGroups = () => save(async () => must(await api.PUT("/v0/apps/{name}/access", { ...at, body: { groups: picked, reason: "access changed in the console" } })));
  const saveReach = (r: Reach) => save(async () => must(await api.PUT("/v0/apps/{name}/reach", { ...at, body: { reach: r, reason: `${s.title}: ${reachLabel(r).toLowerCase()}, from the console` } })));
</script>

{#if failed}<Failure error={failed} doing="changing who can use {s.title}" onretry={groups ? undefined : read} />{/if}
{#if !app.open}
  <h3 class="ax-h">Who</h3>
  {#if groups}
    <div class="ax-pic"><span class="ax-chips"><button type="button" class:on={!picked.length} aria-pressed={!picked.length} onclick={() => (picked = [])}>{#if !picked.length}<Icon name="check" size={12} />{/if}Everyone with an account</button>{#each groups as g (g.name)}{@const on = picked.includes(g.name)}<button type="button" class:on aria-pressed={on} onclick={() => tick(g.name)}>{#if on}<Icon name="check" size={12} />{/if}{groupName(g.name)}<small>{g.members.length}</small></button>{/each}</span>
      <div class="who" role="img" aria-label="{picked.length ? `Only members of ${andList(picked.map(groupName))}` : 'Everyone with an account of the cell'}: {may.length}">{#each may.slice(0, 16) as m (m)}<span class="fa" title={s.names[m] ?? m} data-i={initials(s.names[m] ?? m)}></span>{/each}{#if may.length > 16}<small>+{may.length - 16}</small>{/if}{#if !may.length}<small>Nobody is in there yet</small>{/if}</div></div>
    {#if !same}<div class="ax-acts gap"><button class="b p" disabled={s.asking} onclick={saveGroups}>{s.verb}</button></div>{/if}
  {:else if !failed}<p class="ax-note">Reading the groups …</p>{/if}
{:else}<p class="ax-says">It has no sign-in of the cell: everyone who reaches it may open it.</p>{/if}
{#if app.reach}
  <h3 class="ax-h">From where it opens</h3>
  <div class="ax-lys" role="group" aria-label="From where it opens">
    {#each reaches as r, i (r.reach)}
      <button type="button" class="ax-ly" class:on={reach === r.reach} aria-pressed={reach === r.reach} title={r.hint} style:--j={i} onclick={() => (reach = r.reach)}>
        <i class="way" aria-hidden="true"><Icon name={r.reach === "network" ? "home" : "globe"} size={18} /><em class:shut={r.reach !== "anyone"}>{#if r.reach !== "anyone"}<Icon name={r.reach === "network" ? "lan" : "lock"} size={12} />{/if}</em><AppIcon title={s.title} mark={s.mark} size={22} /></i>
        <b>{r.label}</b>
      </button>
    {/each}
  </div>
  {#if reach}<p class="ax-note">{reaches.find((r) => r.reach === reach)?.hint}</p>{/if}
  <div class="ax-acts gap">
    {#if reach && reach !== app.reach}<button class="b p" disabled={s.asking} onclick={() => reach && saveReach(reach)}>{s.verb}</button>{/if}
    {#if s.sees && s.ruled && app.url}<button class="lk" onclick={() => s.show("door")}>Finer: countries, places, parts of it ›</button>{/if}
  </div>
{/if}

<style>
  /* The faces of whoever may go in with what is picked. */
  .who {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    min-height: 28px;
    margin-top: var(--s3);
  }
  .fa {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: 10px;
    font-weight: 600;
    animation: pop 0.3s var(--ease) both;
  }
  .who small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .way em {
    flex: 1;
    max-width: 56px;
    display: grid;
    place-items: center;
    height: 16px;
    background: linear-gradient(90deg, transparent, var(--ink), transparent) center / 100% 1.5px no-repeat;
  }
  .way em :global(svg) {
    box-sizing: content-box;
    padding: 3px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .gap {
    margin-top: var(--s3);
  }
</style>
