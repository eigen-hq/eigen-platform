<script lang="ts">
  import SendIcon from "phosphor-svelte/lib/PaperPlaneTiltIcon";
  import SharedIcon from "phosphor-svelte/lib/TrayIcon";
  import { read } from "$lib/api/read.svelte";
  import { heldOf, sendOnly, type Box as B } from "$lib/mail";
  import { admin } from "$lib/rights";
  import { holds, size } from "$lib/words";
  import { opened, router } from "../shell/router.svelte";
  import Face from "../parts/Face.svelte";
  import Page from "../parts/Page.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand, { type Standing } from "../parts/Stand.svelte";
  import Add from "./mailboxes/Add.svelte";
  import Box from "./mailboxes/Box.svelte";
  import Out from "./mailboxes/Out.svelte";
  import Tool from "../parts/Tool.svelte";

  const me = read("/v0/whoami"), mail = read("/v0/mailboxes"), senders = read("/v0/mail/senders");
  let find = $state("");
  const own = $derived((mail.value?.mailboxes ?? []).map((m): B => ({ key: m.address, address: m.address, name: m.description, own: m })));
  const shared = $derived((mail.value?.shared ?? []).map((m): B => ({ key: m.address, address: m.address, name: m.description, shared: m })));
  const rest = $derived(sendOnly(senders.value, [...own, ...shared].map((b) => b.address)));
  const found = (b: B) => holds(find, b.address, b.name);
  const parts = $derived([
    { title: "Of one person", items: own.filter(found) },
    { title: "Shared", items: shared.filter(found) },
    { title: "Only send", items: rest.filter(found) },
  ]);
  const open = $derived([...own, ...shared, ...rest].find((b) => b.key === router.open));
  const readers = (b: B) => (b.shared ? b.shared.people.map((p) => p.name).join(", ") || "Nobody yet" : b.own ? b.name : "");
  function stands(b: B): Standing {
    if (heldOf(senders.value, b.address)) return { say: "Its mail waits", tone: "look" };
    if (b.own?.person === "removed") return { say: "Person gone", tone: "look" };
    if (b.own?.person === "locked") return { say: "Person locked" };
    return { say: "Active" };
  }
</script>

{#snippet mark(b: B)}{#if b.own}<Face name={b.name} own={b.own.name === me.value?.username} />{:else if b.shared}<SharedIcon class="size-5" />{:else}<SendIcon class="size-5" />{/if}{/snippet}
{#snippet stand(b: B)}<Stand {...stands(b)} />{/snippet}
{#snippet tools()}<Tool label="How mail goes out" icon={SendIcon} href={opened("out")} />{#if admin(me.value) && mail.value}<Add />{/if}{/snippet}

<Page of={[me, mail]} bind:find findLabel="Search mailboxes" {tools}>
  <Rows
    label="Address"
    {parts}
    {mark}
    key={(b) => b.key}
    name={(b) => b.address}
    columns={[
      { label: "Who reads it", width: "w-72", from: "md", text: readers },
      { label: "State", width: "w-32", from: "lg", cell: stand },
      { label: "Size", width: "w-20", end: true, text: (b) => (b.own ?? b.shared ? size((b.own ?? b.shared)!.used) : "") },
    ]}
    empty={find ? "No mailbox found" : "No mailboxes yet"}
    emptyText={find ? "Try another name." : undefined}
  />
  {#snippet panel()}{#if router.open === "out"}<Out />{:else if open}<Box b={open} stands={stands(open)} />{/if}{/snippet}
</Page>
