<script lang="ts">
  // One group, one click deeper (E-552): its room with the people in it and
  // who could join beside it, the apps it opens, and what kind it is. A tap
  // on a face lets that person in or out; it counts from their next
  // sign-in. Also how a new group is made.
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import { logoKeys, mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { firstName, initials, nameOf, peopleOf, reach, ROLES, swayed, swayWords, teamsOf, type Group } from "../../lib/team";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { TeamData } from "./data";
  import RemoveGroup from "./RemoveGroup.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { groupName, nameFor } from "../../lib/groupname";

  let { g, d, admin, me, onchanged, oncreated, onopen, onremoved }: { g?: Group; d: TeamData; admin: boolean; me?: string; onchanged: () => Promise<void>; oncreated?: (name: string) => void; onopen?: (name: string) => void; onremoved?: (said: string) => void } = $props();

  const KINDS = [
    ["department", "Department", "holds teams"],
    ["team", "Team", "in a department"],
    ["group", "Group", "on its own"],
  ] as const;
  const role = $derived(g ? ROLES.find((r) => r.group === g!.name) : undefined);
  const people = $derived(peopleOf(d.users).filter((u) => !u.deleteAt));
  const inside = $derived(g ? people.filter((u) => g!.members.includes(u.username)) : []);
  const outside = $derived(g ? people.filter((u) => !u.guest && !g!.members.includes(u.username)) : []);
  const departments = $derived(teamsOf(d.groups).filter((x) => x.kind === "department" && x.name !== g?.name));
  const teams = $derived(g ? d.groups.filter((x) => x.parent === g!.name) : []);
  const opens = $derived(g ? d.apps.filter((a) => !a.owner && ["direct", "parent"].includes(String(reach(a, g)))) : []);

  let busy = $state("");
  let removing = $state(false);
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  let said = $state("");
  let kind = $state<Group["kind"]>("group");
  let parent = $state("");
  let name = $state(untrack(() => g?.title ?? ""));
  // The saved kind, as text: a reload with the same kind keeps a pick under way.
  const saved = $derived(`${g?.kind ?? "group"}/${g?.parent ?? ""}`);
  $effect.pre(() => {
    const [k, p] = saved.split("/");
    kind = k as Group["kind"];
    parent = p ?? "";
  });

  async function act(key: string, run: () => Promise<string>) {
    busy = key;
    failed = null;
    try {
      said = await run();
      await onchanged();
    } catch (e) {
      failed = { error: e, again: () => act(key, run) };
    } finally {
      busy = "";
    }
  }
  const toggle = (username: string, on: boolean) =>
    act(`m/${username}`, async () => {
      must(await api.PATCH("/v0/groups/{name}/members", { params: { path: { name: g!.name } }, body: on ? { add: [username] } : { remove: [username] } }));
      const u = d.users.find((u) => u.username === username)!;
      return `${firstName(u)} is ${on ? "in" : "out"}${swayWords(swayed(u, g!.name, d.apps, d.groups), on)}, from the next sign-in.`;
    });
  const setKind = () =>
    act("kind", async () => {
      const x = must(await api.PATCH("/v0/groups/{name}", { params: { path: { name: g!.name } }, body: { kind, ...(kind === "team" ? { parent } : {}) } }));
      return x.kind === "team" ? `${x.title} is a team of ${groupName(x.parent ?? "")} now and gets its apps.` : x.kind === "department" ? `${x.title} is a department now.` : `${x.title} stands on its own now.`;
    });
  const rename = (e: SubmitEvent) => {
    e.preventDefault();
    return act("name", async () => {
      const before = g!.title;
      const x = must(await api.PATCH("/v0/groups/{name}", { params: { path: { name: g!.name } }, body: { title: name.trim() } }));
      name = x.title;
      return `${before} is called ${x.title} now. Its people and apps stay.`;
    });
  };
  const create = (e: SubmitEvent) => {
    e.preventDefault();
    return act("new", async () => {
      const x = must(await api.POST("/v0/groups", { body: { name: nameFor(name, d.groups.map((x) => x.name)), title: name.trim(), kind, ...(kind === "team" ? { parent } : {}) } }));
      oncreated?.(x.name);
      return `${x.title} is there.`;
    });
  };
  const taken = $derived(d.groups.find((x) => x.name !== g?.name && x.title.toLowerCase() === name.trim().toLowerCase()));
  const changed = $derived(!!g && (kind !== g.kind || (kind === "team" && parent !== (g.parent ?? ""))));
</script>

{#if said}<Notice>{said}</Notice>{/if}
{#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}

{#if !g}
  <form class="f" onsubmit={create}>
    <label>Name<input bind:value={name} required maxlength="60" autocomplete="off" placeholder="Sales" />{#if taken}<small>There is a {taken.title} already.</small>{/if}</label>
    {@render kinds()}
    <span><button class="b p" disabled={!!busy || !name.trim() || !!taken || (kind === "team" && !parent)}>Create the group</button></span>
  </form>
{:else if removing}
  <RemoveGroup {g} {d} onback={() => (removing = false)} onopen={(name) => onopen?.(name)} onremoved={(said) => onremoved?.(said)} />
{:else}
  <div class="room" role="group" aria-label="Who is in {g.title}">
    {#each inside as u (u.username)}
      {@const self = !!role && u.username === me}
      <button type="button" class="one" aria-pressed="true" disabled={!admin || !!busy || self} title={self ? "Your own role: another admin changes it" : undefined} aria-label={admin && !self ? `Take ${nameOf(u)} out` : nameOf(u)} onclick={() => toggle(u.username, false)}>
        <span class="fa" data-i={initials(nameOf(u))}>{#if admin && !self}<i><Icon name="x" size={10} /></i>{/if}</span><span>{firstName(u)}</span>
      </button>
    {:else}<span class="none">Nobody yet</span>{/each}
    {#if opens.length}<span class="doors">{#each opens as a (a.name)}<a href={itemPath("/apps", a.name)} aria-label="Opens {a.title || a.name}"><AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={32} /></a>{/each}</span>{/if}
  </div>
  {#if role}<p class="says"><b>{role.label}</b> {role.role === "admin" ? "runs the cell" : role.says}.</p>{/if}
  {#if admin && outside.length}
    <div class="outs" role="group" aria-label="Who could join {g.title}">
      {#each outside as u (u.username)}
        <button type="button" class="one" aria-pressed="false" disabled={!!busy} aria-label="Let {nameOf(u)} in" onclick={() => toggle(u.username, true)}><span class="fa">{initials(nameOf(u))}<i><Icon name="plus" size={10} /></i></span><span>{firstName(u)}</span></button>
      {/each}
    </div>
  {/if}
  {#if !role && admin}
    <form class="nm" onsubmit={rename}>
      <label>What people call it<input bind:value={name} required maxlength="60" autocomplete="off" />{#if taken}<small>There is a {taken.title} already.</small>{/if}</label>
      {#if name.trim() && name.trim() !== g.title}<button class="b p" disabled={!!busy || !!taken}>Rename</button>{/if}
    </form>
    <span class="cap2">What it is</span>
    {@render kinds()}
    {#if changed}<span class="acts"><button class="b p" disabled={!!busy || (kind === "team" && !parent)} onclick={setKind}>Make it a {kind}</button></span>{/if}
    <span class="acts end"><button class="b sm" disabled={!!busy} onclick={() => (removing = true)}><Icon name="x" size={14} />Remove {g.title} …</button></span>
  {/if}
{/if}

{#snippet kinds()}
  <div class="kinds" role="group" aria-label="Kind of group">
    {#each KINDS as [k, l, n] (k)}
      <button type="button" aria-pressed={kind === k} class:on={kind === k} disabled={k !== "department" && !!g && teams.length > 0} onclick={() => (kind = k)}>
        <span class="kp {k}" aria-hidden="true"><i></i>{#if k !== "group"}<i></i>{/if}</span><b>{l}</b><small>{n}</small>
      </button>
    {/each}
  </div>
  {#if kind === "team"}
    <div class="chips" role="group" aria-label="Its department">
      {#each departments as x (x.name)}<button type="button" class:on={parent === x.name} aria-pressed={parent === x.name} onclick={() => (parent = x.name)}>{x.title}</button>{:else}<span class="none">Create a department first.</span>{/each}
    </div>
  {/if}
{/snippet}

<style>
  .said {
    display: flex;
    gap: 8px;
    align-items: center;
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
  }
  .says {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .says b {
    color: var(--ink);
  }
  .cap2 {
    margin: var(--s5) 0 8px;
  }
  .room {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    gap: 12px 8px;
    min-height: 100px;
    padding: var(--s4) var(--s4) var(--s5);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .room:has(.doors) {
    margin-bottom: 28px;
  }
  /* Its apps stand in the wall: the doors it opens. */
  .doors {
    position: absolute;
    left: var(--s4);
    right: var(--s4);
    bottom: -20px;
    display: flex;
    gap: 6px;
    height: 36px;
    overflow: hidden;
  }
  .doors a {
    padding: 2px 4px;
    background: var(--surface);
    border-radius: var(--r-sm);
  }
  .outs {
    display: flex;
    flex-wrap: wrap;
    gap: 12px 8px;
    margin-top: var(--s4);
    padding: 0 var(--s4);
  }
  .one {
    display: grid;
    justify-items: center;
    gap: 6px;
    width: 62px;
    height: fit-content;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 500;
    cursor: pointer;
  }
  .one > span:last-child {
    max-width: 100%;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  .one:disabled {
    color: var(--ink);
    cursor: default;
  }
  .fa {
    position: relative;
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 12%, var(--bg-page));
    font-size: var(--t-cap);
    font-weight: 600;
    transition: transform var(--d1) var(--ease);
  }
  .outs .fa {
    background: color-mix(in oklch, var(--ink) 5%, transparent);
    color: var(--mute);
  }
  .fa i {
    position: absolute;
    right: -4px;
    bottom: -2px;
    display: grid;
    place-items: center;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    background: var(--surface);
    color: var(--mute);
    box-shadow: inset 0 0 0 1px var(--line);
  }
  .one:hover:not(:disabled) .fa,
  .one:focus-visible .fa {
    transform: translateY(-2px);
  }
  .one:hover:not(:disabled) i,
  .one:focus-visible i {
    background: var(--ink);
    color: var(--bg-page);
  }
  .none {
    align-self: center;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .kinds {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
  }
  .kinds button {
    display: grid;
    align-content: start;
    justify-items: center;
    gap: 2px;
    padding: 14px 8px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    cursor: pointer;
  }
  .kinds button.on {
    box-shadow: inset 0 0 0 2px var(--ink);
  }
  .kinds button:disabled {
    opacity: 0.45;
    cursor: default;
  }
  .kinds b {
    font-size: var(--t-sm);
  }
  .kinds small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  /* A department holds teams, a team stands in one, a group stands alone. */
  .kp {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 4px;
    width: 64px;
    height: 40px;
    margin-bottom: 6px;
    border-radius: 9px;
    border: 1.5px solid var(--mute);
  }
  .kp i {
    width: 18px;
    height: 18px;
    border-radius: 5px;
    border: 1.5px solid var(--mute);
  }
  .kp.team {
    border-color: var(--hl3);
  }
  .kp.team i:first-child {
    border: 0;
    background: var(--ink);
  }
  .kp.group i {
    border: 0;
    border-radius: 50%;
    background: var(--ink);
    width: 10px;
    height: 10px;
  }
  .f {
    display: grid;
    gap: var(--s4);
  }
  .nm {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: end;
    margin-top: var(--s5);
  }
  .nm label {
    flex: 1 1 200px;
  }
  label {
    display: grid;
    gap: 4px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  label small {
    font-size: var(--t-cap);
  }
  input {
    height: 44px;
    padding: 0 14px;
    border-radius: var(--r-md);
    border: 1px solid var(--edge);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: 8px;
  }
  .chips button {
    height: 32px;
    padding: 0 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    cursor: pointer;
  }
  .chips .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .acts {
    display: block;
    margin-top: var(--s3);
  }
  .acts.end {
    margin-top: var(--s5);
  }
</style>
