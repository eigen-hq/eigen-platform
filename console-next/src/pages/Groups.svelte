<script lang="ts">
  import GroupIcon from "phosphor-svelte/lib/UsersThreeIcon";
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import { appAt, logoNames, personName } from "$lib/say";
  import { holds, many } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Face from "../parts/Face.svelte";
  import Fact from "../parts/Fact.svelte";
  import Line from "../parts/Line.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Rows from "../parts/Rows.svelte";

  type Group = components["schemas"]["Group"];
  const groups = read("/v0/groups"), users = read("/v0/users"), apps = read("/v0/apps");
  let find = $state("");
  // The people let in to one app are its access, not a group of the company.
  const all = $derived((groups.value ?? []).filter((g) => !g.app));
  const shown = $derived(all.filter((g) => holds(find, g.title)));
  const parts = $derived([
    { title: "Of the company", items: shown.filter((g) => !g.platform) },
    { title: "Who runs this", items: shown.filter((g) => g.platform) },
  ]);
  const open = $derived(all.find((g) => g.name === router.open));
  const opens = (g: Group) => (apps.value ?? []).filter((a) => a.groups.includes(g.name));
  const names = (g: Group) => g.members.map((m) => personName(users.value, m)).sort((a, b) => a.localeCompare(b));
</script>

{#snippet mark(_: Group)}<GroupIcon class="size-5" />{/snippet}

<Page of={[groups, users, apps]} bind:find findLabel="Search groups">
  <Rows
    label="Name"
    {parts}
    {mark}
    key={(g) => g.name}
    name={(g) => g.title}
    columns={[
      { label: "Who is in it", width: "w-[45%]", from: "md", text: (g) => names(g).join(", ") },
      { label: "People", width: "w-16", end: true, text: (g) => String(g.members.length) },
    ]}
    empty="No group found"
    emptyText="Try another name."
  />
  {#snippet panel()}
    {#if open}
      <Panel title={open.title}>
        {#snippet mark()}<GroupIcon class="size-5" />{/snippet}
        <Fact label="Kind" text={open.platform ? "Runs the platform" : open.kind === "department" ? "Department" : open.kind === "team" ? "Team" : "Group"} />
        <Fact label="People" text={many(open.members.length, "person", "people")} />
        <Part title="People" count={open.members.length}>
          {#each names(open) as n}<Line text={n}>{#snippet mark()}<Face name={n} />{/snippet}</Line>{/each}
        </Part>
        {#if opens(open).length}
          <Part title="Apps only they open" count={opens(open).length}>
            {#each opens(open) as a}<Line text={a.title ?? a.name} href={appAt(apps.value, a.name)}>{#snippet mark()}<Logo names={logoNames(a)} title={a.title ?? a.name} />{/snippet}</Line>{/each}
          </Part>
        {/if}
      </Panel>
    {/if}
  {/snippet}
</Page>
