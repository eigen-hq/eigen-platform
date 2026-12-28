<script lang="ts">
  // The models that think here: from providers, in the cell itself, and the keys with
  // which programs elsewhere use them.
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import CallsIcon from "phosphor-svelte/lib/SlidersHorizontalIcon";
  import CloudIcon from "phosphor-svelte/lib/CloudIcon";
  import DeleteIcon from "phosphor-svelte/lib/TrashIcon";
  import FirstIcon from "phosphor-svelte/lib/StarIcon";
  import KeyIcon from "phosphor-svelte/lib/KeyIcon";
  import ModelIcon from "phosphor-svelte/lib/BrainIcon";
  import { read, until } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { carry, make, send } from "$lib/api/write";
  import { named } from "$lib/agents";
  import { makerOf, providerName, serviceOf, thinkWith, type Here as Own, type Provider as From } from "$lib/models";
  import { admin } from "$lib/rights";
  import { personName } from "$lib/say";
  import { holds, when } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { ask } from "../shell/asked.svelte";
  import { closed, go, opened, router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import More from "../parts/More.svelte";
  import Once from "../parts/Once.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";
  import Tool from "../parts/Tool.svelte";
  import Add from "./models/Add.svelte";
  import Calls from "./models/Calls.svelte";
  import Here from "./models/Here.svelte";
  import Keys from "./models/Keys.svelte";
  import Provider from "./models/Provider.svelte";

  type Key = components["schemas"]["ModelKey"];
  type Row = { key: string; name: string; from: string; stands: Standing; provider?: From; here?: Own; program?: Key };
  const me = read("/v0/whoami"), models = read("/v0/models"), here = read("/v0/models/cell"), people = read("/v0/users");
  const sets = $derived(admin(me.value));
  let find = $state(""), keys = $state.raw<Key[]>([]);
  let add = $state<Add>();

  const providers = $derived(models.value?.providers ?? []);
  const turn = (p: From): Standing => (p.refused ? { say: "Does not answer", tone: "bad" } : models.value?.pending ? { say: "Being connected" } : p !== providers[0] ? { say: "Takes over" } : { say: "Answers first" });
  const outside = $derived(providers.filter((p) => p.provider !== "cell").map((p): Row => ({ key: `provider-${p.name}`, name: p.model, from: providerName(p), provider: p, stands: turn(p) })));
  const how = (m: Own): Standing =>
    !m.replicas ? { say: "Stopped" } : m.ready >= m.replicas ? { say: m.main ? (providers[0]?.provider === "cell" ? "Answers first" : "Takes over") : "Runs" } : m.problem ? { say: "Stopped by itself", tone: "bad" } : m.room || m.waiting ? { say: "Not enough room", tone: "look" } : { say: "Starting" };
  /** On its way without a reason to wait. */
  const starts = (m: Own) => m.ready < m.replicas && !m.problem && !m.room && !m.waiting;
  const cell = $derived((here.value ?? []).map((m): Row => ({ key: `here-${m.name}`, name: m.name, from: "This cell", here: m, stands: how(m) })));
  const programs = $derived(keys.map((k): Row => ({ key: `key-${k.name}`, name: named(k.name), from: "A key", program: k, stands: k.stopped ? { say: "Stopped at its limit", tone: "look" } : { say: "Works" } })));
  until(models, () => !!models.value?.pending);
  until(here, () => (here.value ?? []).some((m) => starts(m)));

  const found = (r: Row) => holds(find, r.name, r.from);
  const parts = $derived([
    { title: "From a provider", items: outside.filter(found) },
    { title: "In your own cell", items: cell.filter(found) },
    { title: "Used by programs elsewhere", items: programs.filter(found) },
  ]);
  const open = $derived([...outside, ...cell, ...programs].find((r) => r.key === router.open));

  const remove = (r: Row) => (at: HTMLElement) => {
    const next = r.provider && providers.find((p) => p !== r.provider);
    const users = r.here ? [...r.here.apps, ...r.here.agents] : [];
    ask(at, {
      title: r.provider ? `Remove ${r.from}?` : r.here ? `Remove ${r.name}?` : `Remove the key for ${r.name}?`,
      text: r.provider ? `${next ? `${next.model} answers then.` : "The agents and apps get no answers then."} Its key is forgotten here.` : r.here ? `${users.length ? `${users.map(named).join(", ")} ${users.length === 1 ? "gets" : "get"} no answers then.` : "Nobody uses it."} Its file goes too.` : "The program gets no more answers, within seconds.",
      yes: "Remove",
      bad: true,
      does: async () => {
        await carry((): Promise<unknown> => (r.provider ? send("delete", "/v0/models/providers/{name}", { at: { name: r.provider.name } }) : r.here ? send("delete", "/v0/models/cell/{name}", { at: { name: r.here.name } }) : send("delete", "/v0/models/keys/{name}", { at: { name: r.program!.name } })));
        go(closed());
      },
    });
  };
</script>

<Add bind:this={add} />
{#if sets}<Keys onread={(all) => void (keys = all)} />{/if}

{#snippet mark(r: Row)}{#if r.provider}<Logo names={[...makerOf(r.provider.model), serviceOf(r.provider)?.logo, r.provider.name]} title={r.from} />{:else if r.here}<Logo names={makerOf(r.here.name)} title={r.name} />{:else}<KeyIcon class="size-5" />{/if}{/snippet}
{#snippet stand(r: Row)}<Stand {...r.stands} />{/snippet}
{#snippet tools()}
  {#if models.value}<Tool label="How calls go" icon={CallsIcon} href={opened("calls")} />{/if}
  {#if sets}<More label="Add" icon={AddIcon} deeds={[{ label: "A provider", icon: CloudIcon, does: (at) => add!.provider(at) }, { label: "A model in your own cell", icon: ModelIcon, does: (at) => add!.here(at) }, { label: "A key for a program elsewhere", icon: KeyIcon, does: (at) => add!.outside(at) }]} />{/if}
{/snippet}

<Page of={[me, models, here]} bind:find findLabel="Search models" {tools}>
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
    emptyText={find ? "Try another name." : "The agents wait for one. Connect a provider, or run one here."}
  />
  {#snippet panel()}
    {#if router.open === "calls" && models.value}
      <Panel title="How calls go">
        {#snippet mark()}<CallsIcon class="size-5" />{/snippet}
        <Calls models={models.value} {sets} />
      </Panel>
    {:else if open}
      <Panel title={open.name}>
        {#snippet mark()}{@render modelMark(open)}{/snippet}
        {#key open.key}
          <Once about={open.key} />
          <Fact label="State">{@render stand(open)}</Fact>
          {#if open.provider && models.value}<Provider p={open.provider} models={models.value} {sets} newKey={(at) => add!.provider(at, open.provider)} />
          {:else if open.here}<Here m={open.here} models={models.value} {sets} />
          {:else if open.program}
            <Fact label="Made by" text={personName(people.value, open.program.by)} />
            <Fact label="Made" text={when(open.program.created)} />
          {/if}
        {/key}
        {#snippet foot()}
          {#if sets}
            {#if open.provider}<Tool label="A new key" icon={KeyIcon} does={(at) => add!.provider(at, open.provider)} />{/if}
            {#if open.here && !open.here.main && !open.here.search && !open.here.embeddings && open.here.ready}<Tool label="Let it answer everything" icon={FirstIcon} does={() => make(() => thinkWith(open.here!.model))} />{/if}
            {#if !open.here?.main && !open.here?.search}<span class="ml-auto"><Tool label="Remove" icon={DeleteIcon} bad does={remove(open)} /></span>{/if}
          {/if}
        {/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>

{#snippet modelMark(r: Row)}{@render mark(r)}{/snippet}
