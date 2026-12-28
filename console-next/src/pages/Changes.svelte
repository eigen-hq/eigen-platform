<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import { appTitle, byWhom, changeStands, changeTitle, logoNames, type Change } from "$lib/say";
  import { holds, stamp, upper, when } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Raw from "../parts/Raw.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";

  const changes = read("/v0/changes"), apps = read("/v0/apps"), users = read("/v0/users");
  let find = $state("");
  const all = $derived(changes.value ?? []);
  const app = (c: Change) => appTitle(apps.value, c.app);
  const title = (c: Change) => changeTitle(c, app(c));
  const shown = $derived(all.filter((c) => holds(find, title(c), app(c))));
  const waits = (c: Change) => c.phase === "WaitingForApproval";
  const parts = $derived([
    { title: "Waits for a yes", items: shown.filter(waits) },
    { title: "Before", items: shown.filter((c) => !waits(c)).sort((a, b) => b.createdAt.localeCompare(a.createdAt)) },
  ]);
  const open = $derived(all.find((c) => c.name === router.open));
  const risks = { low: "Low", medium: "Medium", high: "High" };
</script>

{#snippet mark(c: Change)}
  {@const a = apps.value?.find((x) => x.name === c.app)}
  <Logo names={a ? logoNames(a) : [c.app]} title={app(c)} />
{/snippet}
{#snippet stand(c: Change)}<Stand {...changeStands(c)} />{/snippet}

<Page of={[changes, apps, users]} bind:find findLabel="Search changes">
  <Rows
    label="What changed"
    {parts}
    {mark}
    key={(c) => c.name}
    name={title}
    columns={[
      { label: "By", width: "w-32", from: "lg", text: (c) => byWhom(users.value, c.requester) },
      { label: "When", width: "w-24", from: "md", text: (c) => when(c.createdAt) },
      { label: "State", width: "w-32", cell: stand },
    ]}
    empty={find ? "No change found" : "Nothing changed yet"}
  />
  {#snippet panel()}
    {#if open}
      <Panel title={app(open)}>
        {#snippet mark()}{@render changeMark(open)}{/snippet}
        <p class="px-1 pt-1.5 pb-2 font-medium">{title(open)}</p>
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="By" text={byWhom(users.value, open.requester)} />
        <Fact label="Asked for" text={open.askedFor} />
        <Fact label="Why it waits" text={open.whyYou && waits(open) ? upper(open.whyYou) : undefined} />
        <Fact label="Risk" text={risks[open.risk]} />
        <Fact label="Since" text={stamp(open.createdAt)} />
        <Fact label="Ended" text={stamp(open.finishedAt)} />
        <Raw text={[open.reason, open.message].filter(Boolean).join("\n\n")} />
      </Panel>
    {/if}
  {/snippet}
</Page>

{#snippet changeMark(c: Change)}{@render mark(c)}{/snippet}
