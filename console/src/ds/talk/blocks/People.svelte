<script lang="ts">
  // Who is in a group (E-560, the design's Personen): its people as faces,
  // a department's teams with it. Each face opens the person under Team.
  import { api, must } from "../../../lib/api/client";
  import { itemPath } from "../../../lib/route";
  import { firstName, initials, nameOf, peopleOf } from "../../../lib/team";
  import { plural } from "../../../lib/text";
  import { groupName } from "../../../lib/groupname";
  import Frame from "./Frame.svelte";
  import { Reading, type Props } from "./read.svelte";

  let { b, onhide }: Props = $props();

  const r = new Reading(async () => {
    const [users, groups] = await Promise.all([api.GET("/v0/users").then(must), api.GET("/v0/groups").then(must)]);
    const g = groups.find((x) => x.name === b.subject);
    if (!g) return { found: false, people: [] };
    // A department's list leaves out its teams' people: they belong to it too.
    const names = new Set([...g.members, ...groups.filter((x) => x.parent === g.name).flatMap((x) => x.members)]);
    return { found: true, people: peopleOf(users).filter((u) => names.has(u.username)) };
  }, () => onhide());
</script>

<Frame {r} reading="reading who is in {groupName(b.subject ?? "")}" gone="The group {groupName(b.subject ?? "")} is gone.">
  {#snippet children(g)}
    {#if !g.found}
      <p class="none">The group {b.subject} is gone.</p>
    {:else}
      <p class="cap2">{groupName(b.subject ?? "")} · {g.people.length ? plural(g.people.length, "person", "people") : "nobody yet"}</p>
      {#if g.people.length}
        <div class="pchips">
          {#each g.people as u (u.username)}<a href={itemPath("/team", u.username)} title={nameOf(u)}><span class="fa" data-i={initials(nameOf(u))}></span>{firstName(u)}</a>{/each}
        </div>
      {/if}
    {/if}
  {/snippet}
</Frame>

<style>
  .none {
    margin: 0;
    padding: 8px 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .cap2 {
    margin: 0 0 8px;
    font-size: var(--t-cap);
  }
</style>
