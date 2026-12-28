<script lang="ts">
  import GroupIcon from "phosphor-svelte/lib/UsersThreeIcon";
  import { read } from "$lib/api/read.svelte";
  import { kindOf, kinds, type Group as G } from "$lib/people";
  import { admin } from "$lib/rights";
  import { personName } from "$lib/say";
  import { holds } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Page from "../parts/Page.svelte";
  import Rows from "../parts/Rows.svelte";
  import Add from "./groups/Add.svelte";
  import Group from "./groups/Group.svelte";

  const me = read("/v0/whoami"), groups = read("/v0/groups"), users = read("/v0/users"), apps = read("/v0/apps");
  let find = $state("");
  // The people let in to one app are its access, not a group of the company.
  const all = $derived((groups.value ?? []).filter((g) => !g.app));
  const shown = $derived(all.filter((g) => holds(find, g.title)));
  const parts = $derived([
    { title: "Of the company", items: shown.filter((g) => !g.platform) },
    { title: "Who runs this", items: shown.filter((g) => g.platform) },
  ]);
  const open = $derived(all.find((g) => g.name === router.open));
  const names = (g: G) => g.members.map((m) => personName(users.value, m)).sort((a, b) => a.localeCompare(b));
</script>

{#snippet mark(_: G)}<GroupIcon class="size-5" />{/snippet}

{#snippet tools()}<Add />{/snippet}

<Page of={[me, groups, users, apps]} bind:find findLabel="Search groups" tools={admin(me.value) ? tools : undefined}>
  <Rows
    label="Name"
    {parts}
    {mark}
    key={(g) => g.name}
    name={(g) => g.title}
    columns={[
      { label: "Kind", width: "w-48", from: "lg", text: (g) => (g.platform ? "" : (kinds(groups.value, g).find((k) => k.value === kindOf(g))?.label ?? "")) },
      { label: "Who is in it", width: "w-[35%]", from: "md", text: (g) => names(g).join(", ") },
      { label: "People", width: "w-16", end: true, text: (g) => String(g.members.length) },
    ]}
    empty="No group found"
    emptyText="Try another name."
  />
  {#snippet panel()}
    {#if open}<Group g={open} />{/if}
  {/snippet}
</Page>
