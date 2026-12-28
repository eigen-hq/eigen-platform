<script lang="ts">
  import SharedIcon from "phosphor-svelte/lib/TrayIcon";
  import type { components } from "$lib/api/schema";
  import { appAt } from "$lib/say";
  import { read } from "$lib/api/read.svelte";
  import { holds, size, stamp } from "$lib/words";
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

  type S = components["schemas"];
  type Own = S["Mailbox"];
  type Shared = S["Mailboxes"]["shared"][number];
  type Box = { key: string; address: string; name: string; used: number; own?: Own; shared?: Shared };
  const mail = read("/v0/mailboxes"), apps = read("/v0/apps");
  let find = $state("");
  const own = $derived((mail.value?.mailboxes ?? []).map((m): Box => ({ key: m.address, address: m.address, name: m.description, used: m.used, own: m })));
  const shared = $derived((mail.value?.shared ?? []).map((m): Box => ({ key: m.address, address: m.address, name: m.description, used: m.used, shared: m })));
  const found = (b: Box) => holds(find, b.address, b.name);
  const parts = $derived([
    { title: "Of one person", items: own.filter(found) },
    { title: "Shared", items: shared.filter(found) },
  ]);
  const open = $derived([...own, ...shared].find((b) => b.key === router.open));
  const readers = (b: Box) => (b.shared ? b.shared.people.map((p) => p.name).join(", ") : b.name);
</script>

{#snippet mark(b: Box)}{#if b.own}<Face name={b.name} />{:else}<SharedIcon class="size-5" />{/if}{/snippet}
{#snippet stand(b: Box)}
  {#if b.own?.person === "locked"}<Stand say="Person locked" />{:else if b.own?.person === "removed"}<Stand say="Person gone" tone="look" />{:else}<Stand say="Active" />{/if}
{/snippet}

<Page of={[mail]} bind:find findLabel="Search mailboxes">
  <Rows
    label="Address"
    {parts}
    {mark}
    key={(b) => b.key}
    name={(b) => b.address}
    columns={[
      { label: "Who reads it", width: "w-72", from: "md", text: readers },
      { label: "State", width: "w-32", from: "lg", cell: stand },
      { label: "Size", width: "w-20", end: true, text: (b) => size(b.used) },
    ]}
    empty={find ? "No mailbox found" : "No mailboxes yet"}
    emptyText={find ? "Try another name." : undefined}
  />
  {#snippet panel()}
    {#if open}
      {@const box = open.own ?? open.shared!}
      <Panel title={open.name}>
        {#snippet mark()}{@render boxMark(open)}{/snippet}
        <Fact label="Address" text={open.address} />
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="Size" text={size(open.used)} />
        <Fact label="Since" text={stamp(box.created)} />
        {#if open.shared}
          <Part title="Who reads it" count={open.shared.people.length}>
            {#each open.shared.people as p}<Line text={p.name} more={p.sends ? "Also sends" : "Only reads"}>{#snippet mark()}<Face name={p.name} />{/snippet}</Line>{/each}
          </Part>
        {/if}
        {#if open.own?.passwords.length}
          <Part title="Mail programs set up" count={open.own.passwords.length}>
            {#each open.own.passwords as p}<Line text={p.description} more={stamp(p.created)} />{/each}
          </Part>
        {/if}
        {#if box.apps.length}
          <Part title="Apps that read along" count={box.apps.length}>
            {#each box.apps as a}<Line text={a.title} href={appAt(apps.value, a.name)}>{#snippet mark()}<Logo names={[a.name]} title={a.title} />{/snippet}</Line>{/each}
          </Part>
        {/if}
        {#snippet foot()}<Tool label="Write a mail" icon={MailIcon} href="mailto:{open.address}" /><Tool label="Copy the address" copies={open.address} />{/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>

{#snippet boxMark(b: Box)}{@render mark(b)}{/snippet}
