<script lang="ts">
  // What AI costs this month, who spends it and where each stops; and what a model
  // costs, which all of it is counted by.
  import AllIcon from "phosphor-svelte/lib/WalletIcon";
  import AgentIcon from "phosphor-svelte/lib/RobotIcon";
  import DepartmentIcon from "phosphor-svelte/lib/UsersThreeIcon";
  import KeyIcon from "phosphor-svelte/lib/KeyIcon";
  import PeopleIcon from "phosphor-svelte/lib/UserIcon";
  import SearchIcon from "phosphor-svelte/lib/MagnifyingGlassIcon";
  import type { Component } from "svelte";
  import { read } from "$lib/api/read.svelte";
  import { modelName, named } from "$lib/agents";
  import { makerOf, money } from "$lib/models";
  import { admin } from "$lib/rights";
  import { appTitle } from "$lib/say";
  import { holds } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Logo from "../parts/Logo.svelte";
  import Meter from "../parts/Meter.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand, { type Standing } from "../parts/Stand.svelte";
  import Limit, { type Cap } from "./costs/Limit.svelte";
  import Price from "./costs/Price.svelte";

  type Row = { key: string; name: string; icon?: Component; logo?: string[]; cap?: Cap; model?: string; says?: string; stands?: Standing };
  const me = read("/v0/whoami"), budget = read("/v0/models/budget"), agents = read("/v0/agents"), apps = read("/v0/apps"), groups = read("/v0/groups"), models = read("/v0/models"), prices = read("/v0/models/prices");
  let find = $state("");
  const b = $derived(budget.value);
  const sets = $derived(admin(me.value));

  const stands = (stopped: boolean, nearly: boolean): Standing | undefined => (stopped ? { say: "Used up", tone: "bad" } : nearly ? { say: "Nearly used", tone: "look" } : undefined);
  type Many = "agents" | "departments" | "apps" | "keys";
  const lines = (of: Many, also: string[], title: (n: string) => string, icon: Component): Row[] => {
    if (!b) return [];
    const spent = b.spent[of], stop = b.spent[`${of}Reached`], near = b.spent[`${of}Nearly`];
    return [...new Set([...Object.keys(b[of]), ...Object.keys(spent), ...also])]
      .map((n) => ({ key: `${of}-${n}`, name: title(n), icon, cap: { of, name: n, spent: spent[n] ?? 0, most: b[of][n] ?? 0 }, stands: stands(stop.includes(n), near.includes(n)) }))
      .sort((x, y) => y.cap.spent - x.cap.spent || x.name.localeCompare(y.name));
  };
  const together = $derived<Row[]>(
    b
      ? [
          { key: "all", name: "All AI together", icon: AllIcon, cap: { of: "monthly", spent: b.spent.all, most: b.monthly }, stands: stands(b.spent.reached, b.spent.nearly) },
          { key: "people", name: "Each person's own apps", icon: PeopleIcon, cap: { of: "ownApps", most: b.ownApps }, stands: stands(b.spent.peopleReached.length > 0, b.spent.peopleNearly.length > 0) },
          { key: "search", name: "Search in what you know", icon: SearchIcon, cap: { of: "knowledge", spent: b.spent.knowledge, most: b.knowledge }, stands: stands(b.spent.knowledgeReached, b.spent.knowledgeNearly) },
        ]
      : [],
  );
  const byAgent = $derived(lines("agents", (agents.value ?? []).map((a) => a.name), named, AgentIcon));
  const byGroup = $derived(lines("departments", (groups.value ?? []).filter((g) => g.kind === "department").map((g) => g.name), (n) => groups.value?.find((g) => g.name === n)?.title ?? named(n), DepartmentIcon));
  const byApp = $derived(lines("apps", (apps.value ?? []).filter((a) => (a.spec as { needs?: { models?: unknown } }).needs?.models).map((a) => a.name), (n) => appTitle(apps.value, n), AllIcon).map((r) => ({ ...r, logo: [r.cap!.name!] })));
  const byKey = $derived(lines("keys", [], named, KeyIcon));

  /** Every model that may answer and costs something, by its name alone. */
  const names = $derived([...new Set([...(models.value?.providers ?? []).filter((p) => p.provider !== "cell").flatMap((p) => [p.model, p.fast ?? ""]), modelName(models.value?.longContext?.model), ...(agents.value ?? []).map((a) => (a.model === "fast" ? "" : modelName(a.model))), ...Object.keys(b?.prices ?? {}), ...(b?.spent.unpriced ?? [])])].filter((m) => m && !m.startsWith("cell-")).sort());
  const listed = (m: string) => Object.values(prices.value?.prices ?? {}).map((of) => of[m] ?? of[m.replace(/-(\d{4}-\d{2}-\d{2}|\d{8})$/, "")]).find(Boolean);
  const cost = $derived(names.map((m): Row => ({ key: `price-${m}`, name: m, logo: makerOf(m), model: m, says: b?.prices[m] ? "Set by you" : listed(m) ? "From the list" : "A guess", stands: b?.prices[m] || listed(m) ? undefined : { say: "A guess" } })));

  const found = (r: Row) => holds(find, r.name);
  const parts = $derived([
    { title: "This month", items: together.filter(found) },
    { title: "Agents", items: byAgent.filter(found) },
    { title: "The agents' work for a department", items: byGroup.filter(found) },
    { title: "Apps that ask by themselves", items: byApp.filter(found) },
    { title: "Programs elsewhere", items: byKey.filter(found) },
    { title: "What a model costs", items: cost.filter(found) },
  ].filter((p) => p.items.length || !find));
  const open = $derived([...together, ...byAgent, ...byGroup, ...byApp, ...byKey, ...cost].find((r) => r.key === router.open));
  const spent = (r: Row) => (r.cap?.spent === undefined ? r.says : money(r.cap.spent, b!.currency));
  const most = (r: Row) => (!r.cap ? undefined : r.cap.most ? money(r.cap.most, b!.currency) : r.cap.of === "ownApps" ? "Closed" : "No limit");
</script>

{#snippet mark(r: Row)}{#if r.logo}<Logo names={r.logo} title={r.name} />{:else if r.icon}<r.icon class="size-5" />{/if}{/snippet}
{#snippet full(r: Row)}{#if r.cap?.most && r.cap.spent !== undefined}<Meter of={r.cap.spent / r.cap.most} label={r.name} />{/if}{/snippet}
{#snippet stand(r: Row)}{#if r.stands}<Stand {...r.stands} />{/if}{/snippet}

<Page of={[me, budget]} bind:find findLabel="Search costs">
  <Rows
    label="Who"
    {parts}
    {mark}
    key={(r) => r.key}
    name={(r) => r.name}
    columns={[
      { label: "State", width: "w-28", from: "lg", cell: stand },
      { label: "Of its limit", width: "w-32", from: "lg", cell: full },
      { label: "At most", width: "w-24", from: "md", end: true, text: most },
      { label: "So far", width: "w-28", end: true, text: spent },
    ]}
    empty="Nothing found"
    emptyText="Try another name."
  />
  {#snippet panel()}
    {#if open && b}
      <Panel title={open.name}>
        {#snippet mark()}{@render rowMark(open)}{/snippet}
        {#key open.key}
          {#if open.stands?.tone}<div class="px-1">{@render stand(open)}</div>{/if}
          {#if open.cap}<Limit cap={open.cap} {b} {sets} rates={prices.value?.rates} />
          {:else}<Price model={open.model!} {b} {sets} says={open.says!} listed={listed(open.model!)} rate={prices.value?.rates[b.currency]} />{/if}
        {/key}
      </Panel>
    {/if}
  {/snippet}
</Page>

{#snippet rowMark(r: Row)}{@render mark(r)}{/snippet}
