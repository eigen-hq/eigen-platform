<script lang="ts">
  // What waits for a person: what cannot wait first, then what wants a yes,
  // an answer or a hand.
  import type { Component } from "svelte";
  import WarnIcon from "phosphor-svelte/lib/WarningCircleIcon";
  import YesIcon from "phosphor-svelte/lib/CheckCircleIcon";
  import AskIcon from "phosphor-svelte/lib/ChatCircleIcon";
  import DoIcon from "phosphor-svelte/lib/HandIcon";
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import { appTitle, byWhom, logoNames } from "$lib/say";
  import { holds, many, stamp, when } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Rows from "../parts/Rows.svelte";

  type Item = components["schemas"]["InboxItem"];
  const inbox = read("/v0/inbox"), apps = read("/v0/apps"), users = read("/v0/users"), catalog = read("/v0/catalog");
  let find = $state("");

  type Sort = { title: string; icon: Component; kinds: Item["kind"][] };
  const sorts: Sort[] = [
    { title: "Look at this first", icon: WarnIcon, kinds: ["alert", "attack", "breach", "hold"] },
    { title: "Wants your yes", icon: YesIcon, kinds: ["change", "proposal", "right", "request", "budget"] },
    { title: "Wants an answer", icon: AskIcon, kinds: ["question"] },
    { title: "Wants a hand", icon: DoIcon, kinds: ["todo", "app", "pause"] },
  ];
  const sortOf = (i: Item) => sorts.find((s) => s.kinds.includes(i.kind)) ?? sorts[3]!;
  const about = (i: Item) => i.appTitle ?? (i.app ? appTitle(apps.value?.some((a) => a.name === i.app) ? apps.value : catalog.value, i.app) : "The cell");
  const from = (i: Item) => (i.by.kind === "app" ? about(i) : byWhom(users.value, i.by));

  const items = $derived(inbox.value?.items ?? []);
  const shown = $derived(items.filter((i) => holds(find, i.title, about(i), i.why)));
  const parts = $derived(sorts.map((s) => ({ title: s.title, items: shown.filter((i) => sortOf(i) === s) })));
  const open = $derived(items.find((i) => i.id === router.open));
</script>

{#snippet mark(i: Item)}
  {@const a = apps.value?.find((x) => x.name === i.app)}
  {@const s = sortOf(i)}
  {#if a}<Logo names={logoNames(a)} title={a.title ?? a.name} />{:else if i.app}<Logo names={[i.app]} title={about(i)} />{:else}<s.icon class="size-5" />{/if}
{/snippet}

<Page of={[inbox, apps, users, catalog]} bind:find findLabel="Search what waits" note={inbox.value ? `${many(items.length, "thing")} to decide or do` : ""}>
  <Rows
    label="What it is about"
    {parts}
    {mark}
    key={(i) => i.id}
    name={(i) => i.title}
    columns={[
      { label: "App", width: "w-32", from: "lg", text: about },
      { label: "From", width: "w-32", from: "md", text: from },
      { label: "Since", width: "w-20", end: true, text: (i) => when(i.at) },
    ]}
    empty={find ? "Nothing found" : "Nothing needs you"}
    emptyText={find ? "Try another word." : "Your apps are looked after. What needs you shows up here."}
  />
  {#snippet panel()}
    {#if open}
      <Panel title={about(open)}>
        {#snippet mark()}{@render mark_(open)}{/snippet}
        <p class="px-1 py-1.5 font-medium text-balance">{open.title}</p>
        {#if open.why}<p class="px-1 pb-2 whitespace-pre-wrap text-muted-foreground">{open.why}</p>{/if}
        <Fact label="From" text={from(open)} />
        <Fact label="Since" text={stamp(open.at)} />
        <Fact label="Due" text={stamp(open.due)} />
        {#each open.with ?? [] as w}
          <Fact label={w.name} text={w.value === null || w.value === undefined ? "Nothing" : w.value === true ? "Yes" : w.value === false ? "No" : String(w.value)} />
        {/each}
        {#if open.means}
          <Part title="What a yes means"><p class="px-1 py-1.5">{open.means}</p></Part>
        {/if}
        {#if open.does?.length}
          <Part title="What a yes does" count={open.does.length}>
            <ol class="flex flex-col gap-1">
              {#each open.does as step, i (i)}
                <li class="flex min-h-8 gap-3 px-1 py-1.5">
                  <span class="w-6 shrink-0 text-center font-mono text-xs leading-5 text-muted-foreground">{i + 1}</span>
                  <span class="min-w-0 flex-1">{step.says}{#if step.means}<span class="block text-muted-foreground">{step.means}</span>{/if}</span>
                </li>
              {/each}
            </ol>
          </Part>
        {/if}
        {#if open.text}
          <Part title="Word for word"><p class="px-1 py-1.5 whitespace-pre-wrap">{open.text}</p></Part>
        {/if}
      </Panel>
    {/if}
  {/snippet}
</Page>

{#snippet mark_(i: Item)}{@render mark(i)}{/snippet}
