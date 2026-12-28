<script lang="ts">
  // What waits for a person: what cannot wait first, then what wants a yes,
  // an answer or a hand. Its tabs show one sort of it each, or what they put off.
  import type { Component } from "svelte";
  import WarnIcon from "phosphor-svelte/lib/WarningCircleIcon";
  import YesIcon from "phosphor-svelte/lib/CheckCircleIcon";
  import AskIcon from "phosphor-svelte/lib/ChatCircleIcon";
  import DoIcon from "phosphor-svelte/lib/HandIcon";
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import { appTitle, byWhom, logoNames, plain } from "$lib/say";
  import { day, holds, stamp, under, when } from "$lib/words";
  import { make, send } from "$lib/api/write";
  import LaterIcon from "phosphor-svelte/lib/ClockIcon";
  import OpenIcon from "phosphor-svelte/lib/ArrowSquareOutIcon";
  import Answers from "./needs/Answers.svelte";
  import More from "../parts/More.svelte";
  import ToApp from "../parts/ToApp.svelte";
  import Tool from "../parts/Tool.svelte";
  import { closed, go, router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Rows from "../parts/Rows.svelte";
  import SortBy from "../parts/SortBy.svelte";
  import { Choice } from "../shell/look.svelte";

  type Item = components["schemas"]["InboxItem"];
  const inbox = read("/v0/inbox"), apps = read("/v0/apps"), users = read("/v0/users"), catalog = read("/v0/catalog");
  let find = $state("");

  type Sort = { title: string; icon: Component; at: string; kinds: Item["kind"][] };
  const sorts: Sort[] = [
    { title: "Look at this first", icon: WarnIcon, at: "/urgent", kinds: ["alert", "attack", "breach", "hold"] },
    { title: "Wants your yes", icon: YesIcon, at: "/approvals", kinds: ["change", "proposal", "right", "request", "budget"] },
    { title: "Wants an answer", icon: AskIcon, at: "/to-do", kinds: ["question"] },
    { title: "Wants a hand", icon: DoIcon, at: "/to-do", kinds: ["todo", "app", "pause"] },
  ];
  const sortOf = (i: Item) => sorts.find((s) => s.kinds.includes(i.kind)) ?? sorts[3]!;
  const about = (i: Item) => i.appTitle ?? (i.app ? appTitle(apps.value?.some((a) => a.name === i.app) ? apps.value : catalog.value, i.app) : "The cell");
  const from = (i: Item) => (i.by.kind === "app" ? about(i) : byWhom(users.value, i.by));

  // The page is made anew for each tab.
  const tab = router.path, putOff = tab === "/later";
  const order = new Choice("needs-you-by", ["urgency", "app", "from", "day"] as const, "urgency");
  const orders = { urgency: "Urgency", app: "App", from: "From", day: "Newest" };

  const waiting = $derived(inbox.value?.items ?? []);
  const behind = (at: string) => waiting.filter((i) => at === "/" || sortOf(i).at === at);
  const counts = $derived({ ...Object.fromEntries(["/", "/urgent", "/approvals", "/to-do"].map((at) => [at, behind(at).length])), "/later": inbox.value?.later.length ?? 0 });
  const items = $derived(putOff ? (inbox.value?.later ?? []) : behind(tab));
  const shown = $derived(items.filter((i) => holds(find, i.title, about(i), i.why)));
  const parts = $derived.by(() => {
    if (order.value === "urgency") return sorts.map((s) => ({ title: s.title, items: shown.filter((i) => sortOf(i) === s) }));
    if (order.value === "day") return under([...shown].sort((a, b) => b.at.localeCompare(a.at)), (i) => day(i.at));
    return under(shown, order.value === "app" ? about : from).sort((a, b) => a.title.localeCompare(b.title));
  });
  const none = putOff
    ? { empty: "Nothing is put off", emptyText: "What you put off waits here until its time comes." }
    : tab === "/urgent"
      ? { empty: "Nothing is urgent", emptyText: "What cannot wait shows up here." }
      : tab === "/approvals"
        ? { empty: "Nothing waits for your yes", emptyText: "What people and agents ask you to allow shows up here." }
        : tab === "/to-do"
          ? { empty: "Nothing to do", emptyText: "Questions, and what only you can do, show up here." }
          : { empty: "Nothing needs you", emptyText: "Your apps are looked after. What needs you shows up here." };
  const open = $derived(items.find((i) => i.id === router.open));
  /** What was open is answered and gone: its panel goes with it. A change may take a while, and they may be somewhere else by then. */
  const leave = (id: string) => router.open === id && !items.some((i) => i.id === id) && go(closed());

  /** Until when one puts something off: the next mornings, and this evening while it is ahead. */
  function times() {
    const at = (days: number, hour: number) => { const d = new Date(); d.setDate(d.getDate() + days); d.setHours(hour, 0, 0, 0); return d; };
    const today = new Date(), monday = (8 - today.getDay()) % 7 || 7;
    return [
      ...(today.getHours() < 17 ? [{ label: "This evening", at: at(0, 18) }] : []),
      { label: "Tomorrow morning", at: at(1, 8) },
      ...(monday > 1 ? [{ label: "Monday morning", at: at(monday, 8) }] : []),
      { label: "In a month", at: at(30, 0) },
    ];
  }
  const putOffTill = async ({ id }: Item, until?: Date) => (await make(() => send("post", "/v0/inbox/snooze", { body: { item: id, until: until?.toISOString() } }))) && leave(id);
</script>

{#snippet mark(i: Item)}
  {@const a = apps.value?.find((x) => x.name === i.app)}
  {@const s = sortOf(i)}
  {#if a}<Logo names={logoNames(a)} title={a.title ?? a.name} />{:else if i.app}<Logo names={[i.app]} title={about(i)} />{:else}<s.icon class="size-5" />{/if}
{/snippet}

<Page of={[inbox, apps, users, catalog]} {counts} bind:find findLabel="Search what waits">
  {#snippet tools()}<SortBy {order} names={orders} />{/snippet}
  <Rows
    label="What it is about"
    {parts}
    {mark}
    key={(i) => i.id}
    name={(i) => plain(i.title)}
    columns={[
      { label: "App", width: "w-32", from: "lg", text: about },
      { label: "From", width: "w-32", from: "md", text: from },
      putOff ? { label: "Back", width: "w-20", end: true, text: (i) => when(i.later) } : { label: "Since", width: "w-20", end: true, text: (i) => when(i.at) },
    ]}
    {...find ? { empty: "Nothing found", emptyText: "Try another word." } : none}
  />
  {#snippet panel()}
    {#if open}
      <Panel title={plain(open.title)}>
        {#snippet mark()}{@render mark_(open)}{/snippet}
        <Fact label="About" text={about(open)} />
        <Fact label="From" text={from(open)} />
        <Fact label="Since" text={stamp(open.at)} />
        <Fact label="Put off until" text={stamp(open.later)} />
        <Fact label="Due" text={stamp(open.due)} />
        {#if open.why && open.kind !== "request"}
          <Part title="Why"><p class="px-1 py-1.5 whitespace-pre-wrap">{plain(open.why)}</p></Part>
        {/if}
        {#key open.id}<Answers item={open} ondone={leave} />{/key}
        {#snippet foot()}
          {#if open.url}<Tool label="Open it in the app" icon={OpenIcon} href={open.url} />{/if}
          <ToApp apps={apps.value} app={open.app} />
          {#if open.later}<Tool label="Bring it back now" icon={LaterIcon} on does={() => putOffTill(open)} />{:else}<More label="Put it off" icon={LaterIcon} deeds={times().map((t) => ({ label: t.label, icon: LaterIcon, does: () => putOffTill(open, t.at) }))} />{/if}
        {/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>

{#snippet mark_(i: Item)}{@render mark(i)}{/snippet}
