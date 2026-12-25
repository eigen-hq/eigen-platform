<script lang="ts">
  // Team one click deeper (E-552): everyone with access, whether each has a
  // second factor, then what stands out, each with what to do about it.
  import { api, ApiError, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { initials, staffOf } from "../../../lib/team";
  import { plural } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Data } from "../../start";

  let { d, say }: { d: Data; say?: (text: string) => void } = $props();

  let groups = $state<components["schemas"]["Group"][] | null>(null);
  let failed = $state<unknown>(null);
  async function load() {
    try {
      groups = must(await api.GET("/v0/groups"));
      failed = null;
    } catch (e) {
      // Who may not read the groups sees the rest.
      if (!(e instanceof ApiError && e.problem.code === "forbidden")) failed = e;
    }
  }
  $effect(() => void load());

  const DAY = 864e5;
  const people = $derived(staffOf(d.users ?? []));
  const agents = $derived((d.agents ?? []).filter((a) => !a.paused));
  const no2 = $derived(new Set(d.security?.noSecondFactor ?? []));
  const away = $derived(people.filter((u) => u.active && (d.security?.dormant ?? []).includes(u.username)));
  const invited = $derived(people.filter((u) => u.invite?.state === "pending").length);
  const first = (u: { name: string; username: string }) => (u.name.trim() || u.username).split(/\s+/)[0]!;
  const face = (u: { name: string; username: string }) => initials(u.name || u.username);
  const names = (xs: string[]) => (xs.length > 1 ? `${xs.slice(0, -1).join(", ")} and ${xs.at(-1)}` : (xs[0] ?? ""));
  const without = $derived(people.filter((u) => no2.has(u.username)).map(first));
  const days = (u: components["schemas"]["User"]) => (u.lastLogin ? Math.floor((Date.now() - Date.parse(u.lastLogin)) / DAY) : 0);
</script>

<div class="ppl">
  <span class="faces" role="img" aria-label={names(people.map((u) => u.name || u.username))}>
    {#each people.slice(0, 12) as u (u.username)}
      <span class="face" title="{u.name || u.username}{no2.has(u.username) ? ' · no second factor' : ''}" data-i={face(u)}><span class="sh" class:no={no2.has(u.username)}></span></span>
    {/each}
    {#if people.length > 12}<span class="face more">+{people.length - 12}</span>{/if}
  </span>
  {#if agents.length}<span class="agts">{#each agents.slice(0, 3) as a (a.name)}<span title="Agent {a.name}"><Mascot mood="neutral" size={26} ring /></span>{/each}</span>{/if}
</div>
<span class="cap2">{plural(people.length, "person", "people")}{agents.length ? ` and ${plural(agents.length, "agent")}` : ""} {people.length + agents.length === 1 ? "has" : "have"} access</span>

{#if without.length || away.length}
  <div class="att">
    {#if without.length}
      <div>
        <span class="ai bad"><Icon name="sec" size={14} /></span>
        <span>{without.length === 1 ? `${without[0]} has no second factor` : `${without.length} without a second factor`}<small>{without.length > 1 ? `${names(without)} · ` : ""}{#if d.policy?.secondFactorRequired}{without.length === 1 ? "sets" : "set"} one up at the next sign-in{:else if d.policy}<a class="lk2" href="/security">ask for one</a>{:else}their sign-in is less safe{/if}</small></span>
      </div>
    {/if}
    {#each away.slice(0, 2) as u (u.username)}
      <div>
        <span class="ai"><Icon name="log" size={14} /></span>
        <span>{first(u)} {days(u) ? `away for ${plural(days(u), "day")}` : "has not signed in for a while"}<small>Access still active{#if say} · <button class="lk2" onclick={() => say(`Lock ${u.name || u.username}'s access`)}>lock it</button>{/if}</small></span>
      </div>
    {/each}
  </div>
{/if}
{#if failed}<Failure error={failed} doing="reading the groups" onretry={load} />{/if}
<div class="wf">
  {#if groups}<div class="st"><span>Groups</span><b>{groups.filter((g) => !g.name.startsWith("cell-")).length}</b></div>{/if}
  <div class="st"><span>Invitations</span><b>{invited ? `${invited} open` : "none open"}</b></div>
  {#if d.security}<div class="st"><span>Admins</span><b>{d.security.admins.length}</b></div>{/if}
</div>

<style>
  .ppl {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
    row-gap: var(--s2);
  }
  .faces {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }
  .face {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 700;
    position: relative;
    background: var(--bg-page);
  }
  .face.more {
    color: var(--mute);
  }
  .sh {
    position: absolute;
    right: -3px;
    bottom: -3px;
    width: 13px;
    height: 13px;
    border-radius: 50%;
    background: var(--surface);
    display: grid;
    place-items: center;
  }
  .sh::after {
    content: "";
    width: 7px;
    height: 8px;
    background: var(--ok);
    clip-path: polygon(50% 0, 100% 18%, 100% 55%, 50% 100%, 0 55%, 0 18%);
  }
  .sh.no::after {
    background: var(--warn);
  }
  .agts {
    display: flex;
    gap: 2px;
    padding-left: 8px;
    border-left: 1px solid var(--hl);
  }
</style>
