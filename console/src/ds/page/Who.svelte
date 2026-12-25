<script lang="ts">
  // Who opens an app, to pick (E-1137): everyone who works here, or groups
  // and single people side by side, with the faces of whoever goes in then.
  // The platform's own groups are none to pick; one stands here only where
  // it is picked already, to take away.
  import Icon from "@cell/ui/Icon.svelte";
  import { toPick, whoOpens, type Opens } from "../../lib/access";
  import { adds } from "../../lib/adds";
  import { andList } from "../../lib/deploy";
  import { groupName } from "../../lib/groupname";
  import { initials, nameOf, staffOf, type Group, type User } from "../../lib/team";
  import { untrack } from "svelte";

  let { to = $bindable(), groups, users }: { to: Opens; groups: Group[]; users: User[] } = $props();
  const roles = untrack(() => to.groups);
  const called = (u: string) => users.find((x) => x.username === u)?.name || u;
  const may = $derived(whoOpens(to, groups, users));
  // Who gets in already needs no line of their own.
  const more = $derived(staffOf(users).filter((u) => u.active && (to.everyone || !may.includes(u))).sort((a, b) => nameOf(a).localeCompare(nameOf(b))));
  const pick = (x: Partial<Opens>) => (to = { ...to, everyone: false, ...x });
  const flip = (l: string[], x: string) => (l.includes(x) ? l.filter((y) => y !== x) : [...l, x]);
  const whom = $derived(to.everyone ? "Everyone who works here" : `Only ${andList([...to.groups.map(groupName), ...to.people.map(called)]) || "nobody"}`);
</script>

<div class="wh">
  <span class="picks" role="group" aria-label="Who may open it">
    <button type="button" class:on={to.everyone} aria-pressed={to.everyone} onclick={() => (to = { everyone: true, groups: [], people: [] })}>{#if to.everyone}<Icon name="check" size={12} />{/if}Everyone who works here</button>
    {#each toPick(groups, roles) as g (g.name)}
      {@const on = to.groups.includes(g.name)}
      <button type="button" class:on aria-pressed={on} onclick={() => pick({ groups: flip(to.groups, g.name) })}>{#if on}<Icon name="check" size={12} />{/if}{groupName(g.name)}<small>{g.members.length}<span class="vh"> {g.members.length === 1 ? "person" : "people"}</span></small></button>
    {/each}
    {#each to.people as u (u)}<button type="button" class="on" aria-label="{called(u)}, take away" onclick={() => pick({ people: flip(to.people, u) })}><Icon name="user" size={12} />{called(u)}<Icon name="x" size={10} /></button>{/each}
    {#if more.length}
      <select value="" aria-label="Add a person" use:adds={(u) => pick({ people: [...to.people, u] })}>
        <option value="">+ Person</option>
        {#each more as u (u.username)}<option value={u.username}>{nameOf(u)}</option>{/each}
      </select>
    {/if}
  </span>
  {#if may.length}
    <div class="faces" role="img" aria-label="{whom}: {may.length}">{#each may.slice(0, 16) as u (u.username)}<span class="fa" title={nameOf(u)} data-i={initials(nameOf(u))}></span>{/each}{#if may.length > 16}<small>+{may.length - 16}</small>{/if}</div>
  {:else}
    <p>{to.groups.length ? "Nobody is in there yet." : "Nobody opens it like this. Pick a group or a person, or everyone."}</p>
  {/if}
</div>

<style>
  .wh {
    display: grid;
    gap: var(--s3);
    min-width: 0;
  }
  .picks {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .picks :is(button, select) {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    max-width: 100%;
    padding: 4px 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 500;
    cursor: pointer;
  }
  .picks select {
    width: 8.4em;
  }
  .picks button.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .picks small {
    opacity: 0.6;
    font-variant-numeric: tabular-nums;
  }
  /* The faces of whoever may go in with what is picked. */
  .faces {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    min-height: 28px;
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
  .faces small,
  p {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  p {
    min-height: 28px;
    align-content: center;
  }
</style>
