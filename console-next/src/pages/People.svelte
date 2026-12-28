<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import { appAt, appTitle, personName, type User } from "$lib/say";
  import type { Standing } from "../parts/Stand.svelte";
  import { holds, stamp, when } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Face from "../parts/Face.svelte";
  import Fact from "../parts/Fact.svelte";
  import Line from "../parts/Line.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";
  import MailIcon from "phosphor-svelte/lib/EnvelopeSimpleIcon";
  import Tool from "../parts/Tool.svelte";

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
    if (u.leave) return { say: `Leaves ${when(u.leave.at)}` };
    if (u.invite?.state === "pending") return { say: "Invited" };
    if (u.invite?.state === "expired") return { say: "Invitation ran out", tone: "look" };
    return { say: "Active" };
  }
</script>

{#snippet mark(u: User)}<Face name={u.name} own={u.username === me.value?.username} />{/snippet}
{#snippet stand(u: User)}<Stand {...stands(u)} />{/snippet}

<Page of={[me, users, groups, apps]} bind:find findLabel="Search people">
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
      <Panel title={open.name}>
        {#snippet mark()}<Face name={open.name} own={open.username === me.value?.username} />{/snippet}
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="Mail" text={open.email} />
        <Fact label="Signs in as" text={open.username} />
        <Fact label="Groups" text={inGroups(open)} />
        <Fact label="Last here" text={stamp(open.lastLogin) || "Never"} />
        <Fact label="Invited" text={open.invite ? `${stamp(open.invite.sentAt)}${open.invite.by ? ` by ${personName(users.value, open.invite.by)}` : ""}` : undefined} />
        {#if open.leave}
          <Fact label="Leaves" text={stamp(open.leave.at)} />
          <Fact label="Mailbox then" text={open.leave.mailbox === "shared" ? `Read by ${personName(users.value, open.leave.reader ?? "")}` : open.leave.mailbox === "goes" ? "Deleted" : "Stays"} />
        {/if}
        <Fact label="Deleted on" text={stamp(open.deleteAt)} />
        {#if open.apps?.length}
          <Part title="Was let in to" count={open.apps.length}>
            {#each open.apps as a}
              <Line text={appTitle(apps.value, a)} href={appAt(apps.value, a)}>{#snippet mark()}<Logo names={[a]} title={appTitle(apps.value, a)} />{/snippet}</Line>
            {/each}
          </Part>
        {/if}
        {#if open.ownApps?.length}
          <Part title="Apps of their own" count={open.ownApps.length}>
            {#each open.ownApps as a}
              <Line text={a.title ?? a.name} href={appAt(apps.value, a.name)}>{#snippet mark()}<Logo names={[a.name]} title={a.title ?? a.name} />{/snippet}</Line>
            {/each}
          </Part>
        {/if}
        {#snippet foot()}{#if open.email}<Tool label="Write a mail" icon={MailIcon} href="mailto:{open.email}" /><Tool label="Copy the address" copies={open.email} />{/if}{/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>
