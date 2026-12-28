<script lang="ts">
  import AgentIcon from "phosphor-svelte/lib/RobotIcon";
  import OutsideIcon from "phosphor-svelte/lib/GlobeIcon";
  import ToolsIcon from "phosphor-svelte/lib/PlugsIcon";
  import type { Component } from "svelte";
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { appTitle } from "$lib/say";
  import { holds, many, upper, when } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Raw from "../parts/Raw.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";
  import Tool from "../parts/Tool.svelte";

  type S = components["schemas"];
  type Row = { key: string; name: string; does: string; icon: Component; stands: Standing; agent?: S["Agent"]; url?: string; for?: string[]; last?: string };
  const agents = read("/v0/agents"), remote = read("/v0/remote-agents"), servers = read("/v0/mcp-servers"), apps = read("/v0/apps");
  let find = $state("");
  const jobs: Record<string, string> = { diagnose: "finds what is wrong", ask: "answers questions", package: "gets apps ready to run", request: "looks into requests", alert: "sorts out alerts", round: "looks after everything" };
  const does = (a: S["Agent"]) => upper(a.kinds.map((k) => jobs[k] ?? k).join(", "));

  const own = $derived((agents.value ?? []).map((a): Row => ({ key: `agent-${a.name}`, name: upper(a.name), does: does(a), icon: AgentIcon, stands: { say: a.paused ? "Paused" : "Works" }, agent: a })));
  const outside = $derived((remote.value ?? []).map((r): Row => ({ key: `outside-${r.name}`, name: upper(r.name.replaceAll("-", " ")), does: r.description, icon: OutsideIcon, stands: { say: "Connected" }, url: r.url, for: r.agents })));
  const tools = $derived(
    (servers.value ?? []).map((s): Row => ({
      key: `tools-${s.name}`,
      name: upper(s.name),
      does: s.description,
      icon: ToolsIcon,
      stands: s.lastCall && !s.lastCall.ok ? { say: "Did not answer", tone: "look" } : { say: "Connected" },
      url: s.url,
      for: s.agents,
      last: s.lastCall?.at,
    })),
  );
  const found = (r: Row) => holds(find, r.name, r.does);
  const parts = $derived([
    { title: "Work here", items: own.filter(found) },
    { title: "Of other companies", items: outside.filter(found) },
    { title: "Tools they use", items: tools.filter(found) },
  ]);
  const open = $derived([...own, ...outside, ...tools].find((r) => r.key === router.open));
  const asks: Record<string, string> = { update: "updates", restart: "restarts", call: "calls inside apps" };
</script>

{#snippet mark(r: Row)}<r.icon class="size-5" />{/snippet}
{#snippet stand(r: Row)}<Stand {...r.stands} />{/snippet}

<Page of={[agents, remote, servers, apps]} bind:find findLabel="Search agents">
  <Rows
    label="Name"
    {parts}
    {mark}
    key={(r) => r.key}
    name={(r) => r.name}
    columns={[
      { label: "What it does", width: "w-[55%]", from: "md", text: (r) => r.does },
      { label: "State", width: "w-32", cell: stand },
    ]}
    empty="No agent found"
    emptyText="Try another name."
  />
  {#snippet panel()}
    {#if open}
      <Panel title={open.name}>
        {#snippet mark()}<open.icon class="size-5" />{/snippet}
        <Fact label="State">{@render stand(open)}</Fact>
        {#if open.agent}
          {@const a = open.agent}
          <Fact label="Looks after" text={a.apps.includes("*") ? "All apps and the cell" : a.apps.map((n) => appTitle(apps.value, n)).join(", ")} />
          <Fact label="Model" text={a.model ?? "The one set for everyone"} />
          <Fact label="At once" text={a.maxTasks ? many(a.maxTasks, "task") : undefined} />
          <Fact label="Asks before" text={a.askFirst?.map((k) => asks[k] ?? k).join(", ")} />
          <Fact label="May use" text={a.allTools ? many(a.allTools.length, "tool") : undefined} />
          <Raw text={a.allTools?.join("\n")} label="Which tools" />
        {:else}
          <Fact label="Used by" text={open.for?.map(upper).join(", ")} />
          <Fact label="Last used" text={when(open.last)} />
          <Fact label="Address" text={open.url} />
        {/if}
        {#if open.does}<Part title="What it does"><p class="px-1 py-1.5">{open.does}</p></Part>{/if}
        {#if open.agent?.instructions}<Part title="What it was told"><p class="px-1 py-1.5 whitespace-pre-wrap">{open.agent.instructions}</p></Part>{/if}
        {#snippet foot()}{#if open.url}<Tool label="Copy its address" copies={open.url} />{/if}{/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>
