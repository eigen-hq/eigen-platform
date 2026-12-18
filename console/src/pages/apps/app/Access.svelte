<script lang="ts">
  // Who can open an app: groups ticked, and from where it opens (E-528);
  // each is one change.
  import { untrack } from "svelte";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { andList } from "../../../lib/deploy";
  import { reachLabel, reaches, type Reach } from "../../../lib/phase";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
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

<div class="ap-h">
  <div class="ap-s">
    <span class="ap-n">A new choice is a change: it applies once someone approves it.</span>
    <span class="ap-z"><span class="zs ok"><i></i>{s.who}</span></span>
  </div>
</div>
{#if failed}<Failure error={failed} doing="changing who can use {s.title}" onretry={groups ? undefined : read} />{/if}
{#if !app.open}
  <h3 class="ax-h">Which groups</h3>
  {#if groups}
    {#if groups.length}
      <span class="ax-chips">{#each groups as g (g.name)}{@const on = picked.includes(g.name)}<button type="button" class:on aria-pressed={on} onclick={() => tick(g.name)}>{#if on}<Icon name="check" size={12} />{/if}{g.name}<small>{g.members.length}</small></button>{/each}</span>
    {:else}<p class="ax-note">There is no group yet: everyone with an account can open it.</p>{/if}
    <p class="ax-note">{picked.length ? `Only members of ${andList(picked)}.` : "No group picked: everyone with an account of the cell."}</p>
    <div class="ax-acts gap"><button class="b p" disabled={s.asking || same} onclick={saveGroups}>Propose</button></div>
  {:else if !failed}<p class="ax-note">Reading the groups …</p>{/if}
{:else}<p class="ax-note">It has no sign-in of the cell, so it cannot be limited to groups.</p>{/if}
{#if app.reach}
  <h3 class="ax-h">From where it opens</h3>
  <div class="ax-card">
    {#each reaches as r (r.reach)}
      <Row icon={r.reach === "anyone" ? "globe" : r.reach === "network" ? "lan" : "lock"} title={r.label} note={r.hint}>
        {#snippet trail()}{#if reach === r.reach}<span class="okm"><Icon name="check" size={13} />{r.reach === app.reach ? "Now" : "Picked"}</span>{:else}<button class="lk" onclick={() => (reach = r.reach)}>Pick ›</button>{/if}{/snippet}
      </Row>
    {/each}
  </div>
  <div class="ax-acts gap">
    <button class="b p" disabled={s.asking || !reach || reach === app.reach} onclick={() => reach && saveReach(reach)}>Propose</button>
    {#if s.sees && s.ruled && app.url}<button class="lk" onclick={() => s.show("door")}>Finer: countries, places, parts of it ›</button>{/if}
  </div>
{/if}

<style>
  .gap {
    margin-top: var(--s3);
  }
</style>
