<script lang="ts">
  import AgentIcon from "phosphor-svelte/lib/RobotIcon";
  import OutsideIcon from "phosphor-svelte/lib/GlobeIcon";
  import ToolsIcon from "phosphor-svelte/lib/PlugsIcon";
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import DeleteIcon from "phosphor-svelte/lib/TrashIcon";
  import KeyIcon from "phosphor-svelte/lib/KeyIcon";
  import WebIcon from "phosphor-svelte/lib/BinocularsIcon";
  import type { Component } from "svelte";
  import { read } from "$lib/api/read.svelte";
  import { carry, make, send } from "$lib/api/write";
  import { named, type Agent as Of } from "$lib/agents";
  import { admin } from "$lib/rights";
  import { holds, upper } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { ask } from "../shell/asked.svelte";
  import { closed, go, router } from "../shell/router.svelte";
  import Agent from "./agents/Agent.svelte";
  import Connect from "./agents/Connect.svelte";
  import Outside from "./agents/Outside.svelte";
  import type { Outside as Other, What } from "./agents/outside";
  import Fact from "../parts/Fact.svelte";
  import Flip from "../parts/Flip.svelte";
  import More from "../parts/More.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";
  import Tool from "../parts/Tool.svelte";

  type Row = { key: string; name: string; does: string; icon: Component; stands: Standing; agent?: Of; other?: Other; what?: What; web?: true };
  const me = read("/v0/whoami"), agents = read("/v0/agents"), remote = read("/v0/remote-agents"), servers = read("/v0/mcp-servers"), web = read("/v0/web-access");
  let find = $state("");
  const jobs: Record<string, string> = { diagnose: "finds what is wrong", ask: "answers questions", package: "gets apps ready to run", request: "looks into requests", alert: "sorts out alerts", round: "looks after everything" };
  const does = (a: Of) => upper(a.kinds.map((k) => jobs[k] ?? k).join(", "));

  const own = $derived((agents.value ?? []).map((a): Row => ({ key: `agent-${a.name}`, name: named(a.name), does: does(a), icon: AgentIcon, stands: { say: a.paused ? "Paused" : "Works" }, agent: a })));
  const outside = $derived((remote.value ?? []).map((r): Row => ({ key: `outside-${r.name}`, name: named(r.name), does: r.description, icon: OutsideIcon, stands: { say: "Connected" }, other: r, what: "outside" })));
  const tools = $derived([
    ...(web.value ? [{ key: "web", name: "The web", does: "Searches it and reads pages", icon: WebIcon, stands: { say: web.value.enabled ? "On" : "Off" }, web: true } as Row] : []),
    ...(servers.value ?? []).map((s): Row => ({ key: `tools-${s.name}`, name: named(s.name), does: s.description, icon: ToolsIcon, stands: s.lastCall && !s.lastCall.ok ? { say: "Did not answer", tone: "look" } : { say: "Connected" }, other: s, what: "tools" })),
  ]);
  const found = (r: Row) => holds(find, r.name, r.does);
  const parts = $derived([
    { title: "Work here", items: own.filter(found) },
    { title: "Of other companies", items: outside.filter(found) },
    { title: "What they use", items: tools.filter(found) },
  ]);
  const open = $derived([...own, ...outside, ...tools].find((r) => r.key === router.open));
  const sets = $derived(admin(me.value));
  let connect = $state<Connect>();
  const part = (r: Row) => (at: HTMLElement) =>
    ask(at, {
      title: `Remove ${r.name}?`,
      text: r.what === "outside" ? "Your agents can no longer ask it, and its token is forgotten here." : "The agents can no longer use it, and its token is forgotten here. Nothing changes there.",
      yes: "Remove",
      bad: true,
      does: async () => {
        await carry(() => send("delete", r.what === "outside" ? "/v0/remote-agents/{name}" : "/v0/mcp-servers/{name}", { at: { name: r.other!.name } }));
        go(closed());
      },
    });
</script>

<Connect bind:this={connect} />
{#snippet add()}<More label="Connect" icon={AddIcon} deeds={[{ label: "An agent of another company", icon: OutsideIcon, does: (at) => connect!.begin(at, "outside") }, { label: "A system for the agents", icon: ToolsIcon, does: (at) => connect!.begin(at, "tools") }]} />{/snippet}
{#snippet mark(r: Row)}<r.icon class="size-5" />{/snippet}
{#snippet stand(r: Row)}<Stand {...r.stands} />{/snippet}

<Page tools={sets ? add : undefined} of={[me, agents, remote, servers, web]} bind:find findLabel="Search agents">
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
        {#key open.key}
          {#if open.agent}<Agent a={open.agent} {sets} />
          {:else if open.other}<Outside of={open.other} what={open.what!} agents={agents.value ?? []} {sets} />
          {:else}
            <Fact label="Agents may use it">{#snippet control()}<Flip label="Agents may use it" off={!sets} on={!!web.value?.enabled} onflip={(enabled) => make(() => send("put", "/v0/web-access", { body: { enabled } }))} />{/snippet}</Fact>
            <p class="px-1 py-1.5 text-muted-foreground">They search through a search engine of your own, without an account anywhere. What they search for leaves the platform.</p>
          {/if}
        {/key}
        {#snippet foot()}
          {#if open.agent?.card}<Tool label="Copy its address for other agents" copies={open.agent.card} />{/if}
          {#if open.other?.url}<Tool label="Copy its address" copies={open.other.url} />{/if}
          {#if open.other && sets}
            <Tool label="Address and token" icon={KeyIcon} does={(at) => connect!.begin(at, open.what!, open.other)} />
            <span class="ml-auto"><Tool label="Remove" icon={DeleteIcon} bad does={part(open)} /></span>
          {/if}
        {/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>
