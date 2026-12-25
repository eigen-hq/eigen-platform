<script lang="ts">
  // Who can open an app: groups and single people (E-1137), and from where
  // it opens (E-528); each is one change.
  import { untrack } from "svelte";
  import { api, must } from "../../../lib/api/client";
  import { accessCall, cameWords, opensTo, type Opens } from "../../../lib/access";
  import { setAccess } from "../../../lib/setaccess";
  import type { Group, User } from "../../../lib/team";
  import { reachLabel, reaches, type Reach } from "../../../lib/phase";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Who from "../../../ds/page/Who.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  let groups = $state<Group[]>([]);
  let users = $state<User[]>([]);
  let to = $state<Opens | null>(null);
  let reach = $state(untrack(() => (s.app?.reach ?? "") as Reach | ""));
  let failed = $state<unknown>(null);
  async function read() {
    failed = null;
    try {
      [groups, users] = await Promise.all([api.GET("/v0/groups").then(must), api.GET("/v0/users").then(must)]);
      to = opensTo(app, groups);
    } catch (e) {
      failed = e;
    }
  }
  read();
  const call = $derived(to && accessCall(app, groups, to));
  async function save(what: () => Promise<{ text: string }>) {
    failed = null;
    try {
      await s.orThrow(what);
      s.close();
    } catch (e) {
      failed = e;
    }
  }
  const saveWho = () =>
    save(async () => {
      const change = await setAccess(s.name, call!, "access changed in the console");
      if (change) return s.outcome(change);
      s.recount();
      return { text: cameWords(s.title, call!.people!, users) };
    });
  const saveReach = (r: Reach) =>
    save(async () => s.outcome(must(await api.PUT("/v0/apps/{name}/reach", { params: { path: { name: s.name } }, body: { reach: r, reason: `${s.title}: ${reachLabel(r).toLowerCase()}, from the console` } }))));
</script>

{#if failed}<Failure error={failed} doing="changing who can use {s.title}" onretry={to ? undefined : read} />{/if}
{#if !app.open}
  <h3 class="ax-h">Who</h3>
  {#if to}
    <div class="ax-pic"><Who bind:to {groups} {users} /></div>
    {#if call}<div class="ax-acts gap"><button class="b p" disabled={s.asking} onclick={saveWho}>{s.verb}</button></div>{/if}
  {:else if !failed}<p class="ax-note">Reading who is here …</p>{/if}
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
