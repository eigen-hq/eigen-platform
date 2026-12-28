<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import { admin } from "$lib/rights";
  import type { User } from "$lib/say";
  import type { Standing } from "../parts/Stand.svelte";
  import { holds, when } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Face from "../parts/Face.svelte";
  import Page from "../parts/Page.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";
  import Add from "./people/Add.svelte";
  import Person from "./people/Person.svelte";

  const me = read("/v0/whoami"), users = read("/v0/users"), groups = read("/v0/groups"), apps = read("/v0/apps");
  let find = $state("");
  const all = $derived([...(users.value ?? [])].sort((a, b) => a.name.localeCompare(b.name)));
  const shown = $derived(all.filter((u) => holds(find, u.name, u.email, u.username)));
  const parts = $derived([
    { title: "Work here", items: shown.filter((u) => !u.guest && !u.machine) },
    { title: "From outside", items: shown.filter((u) => u.guest) },
    { title: "Programs", items: shown.filter((u) => u.machine) },
  ]);
  const open = $derived(all.find((u) => u.username === router.open));
  // A group the platform keeps for one app is no group people know.
  const inGroups = (u: User) => (groups.value ?? []).filter((g) => !g.app && u.groups.includes(g.name)).map((g) => g.title).join(", ");
  function stands(u: User): Standing {
    if (u.deleteAt) return { say: `Deleted ${when(u.deleteAt)}` };
    if (!u.active) return { say: "Locked" };
    if (u.leave) return { say: `${u.guest ? "Until" : "Leaves"} ${when(u.leave.at)}` };
    if (u.invite?.state === "pending") return { say: u.lastLogin ? "Chooses a new password" : "Invited" };
    if (u.invite?.state === "expired") return { say: u.lastLogin ? "New password ran out" : "Invitation ran out", tone: "look" };
    if (!u.lastLogin && !u.invite && !u.machine) return { say: "Not invited yet", tone: "look" };
    return { say: "Active" };
  }
</script>

{#snippet mark(u: User)}<Face name={u.name} own={u.username === me.value?.username} />{/snippet}
{#snippet stand(u: User)}<Stand {...stands(u)} />{/snippet}

{#snippet tools()}<Add />{/snippet}

<Page of={[me, users, groups, apps]} bind:find findLabel="Search people" tools={admin(me.value) ? tools : undefined}>
  <Rows
    label="Name"
    {parts}
    {mark}
    key={(u) => u.username}
    name={(u) => u.name}
    columns={[
      { label: "Mail", width: "w-52", from: "lg", text: (u) => u.email },
      { label: "Groups", width: "w-52", from: "xl", text: inGroups },
      { label: "Last here", width: "w-28", from: "md", text: (u) => when(u.lastLogin) || "Never" },
      { label: "State", width: "w-36", cell: stand },
    ]}
    empty="Nobody found"
    emptyText="Try another name."
  />
  {#snippet panel()}
    {#if open}
      <Person u={open} stands={stands(open)} />
    {/if}
  {/snippet}
</Page>
