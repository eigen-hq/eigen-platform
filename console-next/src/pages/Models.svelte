<script lang="ts">
  import ModelIcon from "phosphor-svelte/lib/BrainIcon";
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { appTitle } from "$lib/say";
  import { beside, holds, money, room, upper } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Raw from "../parts/Raw.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";

  type S = components["schemas"];
  type Here = S["CellModel"];
  type Row = { key: string; name: string; from: string; stands: Standing; provider?: string; here?: Here; url?: string };
  const models = read("/v0/models"), here = read("/v0/models/cell"), spend = read("/v0/models/spend"), apps = read("/v0/apps");
  let find = $state("");
  const outside = $derived(
    (models.value?.providers ?? []).map((p): Row => ({ key: `provider-${p.name}`, name: p.model ?? p.name, from: upper(p.name), provider: p.name, stands: { say: models.value?.model === `${p.name}/${p.model}` ? "Used for everything" : "Ready" }, url: p.baseUrl })),
  );
  const cell = $derived(
    (here.value ?? []).map((m): Row => ({ key: `here-${m.name}`, name: m.name, from: "This cell", here: m, stands: m.ready ? { say: m.main ? "Used for everything" : "Runs" } : m.waiting ? { say: "Not enough room", tone: "look" } : { say: "Starting" } })),
  );
  const found = (r: Row) => holds(find, r.name, r.from);
  const parts = $derived([
    { title: "From a provider", items: outside.filter(found) },
    { title: "In your own cell", items: cell.filter(found) },
  ]);
  const open = $derived([...outside, ...cell].find((r) => r.key === router.open));
  const spent = $derived(spend.value?.thisMonth.reduce((n, d) => n + d.all, 0) ?? 0);
</script>

{#snippet mark(r: Row)}{#if r.provider}<Logo names={[r.provider]} title={r.provider} />{:else}<ModelIcon class="size-5" />{/if}{/snippet}
{#snippet stand(r: Row)}<Stand {...r.stands} />{/snippet}

<Page
  of={[models, here, spend, apps]}
  bind:find
  findLabel="Search models"
  note={spend.value ? `${money(spent, spend.value.currency)} spent this month${spend.value.monthly ? ` of ${money(spend.value.monthly, spend.value.currency)}` : ""}` : ""}
>
  <Rows
    label="Model"
    {parts}
    {mark}
    key={(r) => r.key}
    name={(r) => r.name}
    columns={[
      { label: "From", width: "w-32", from: "md", text: (r) => r.from },
      { label: "State", width: "w-44", cell: stand },
    ]}
    empty={find ? "No model found" : "No model yet"}
  />
  {#snippet panel()}
    {#if open}
      <Panel title={open.name}>
        {#snippet mark()}{@render modelMark(open)}{/snippet}
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="From" text={open.from} />
        <Fact label="Address" text={open.url} />
        {#if open.here}
          {@const m = open.here}
          <Fact label="Used for" text={beside(m.search && "Search", m.embeddings && "Knowledge") || undefined} />
          <Fact label="Memory" text={room(m.memory)} />
          <Fact label="Disk" text={room(m.storage)} />
          <Fact label="Used by" text={m.apps.map((a) => appTitle(apps.value, a)).join(", ")} />
          <Raw text={beside(m.room, m.waiting)} />
        {/if}
      </Panel>
    {/if}
  {/snippet}
</Page>

{#snippet modelMark(r: Row)}{@render mark(r)}{/snippet}
