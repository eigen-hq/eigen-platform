<script lang="ts">
  import CertificateIcon from "phosphor-svelte/lib/CertificateIcon";
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import type { Standing } from "../parts/Stand.svelte";
  import { holds, stamp, when } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Raw from "../parts/Raw.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";
  import Part from "../parts/Part.svelte";

  type Certificate = components["schemas"]["Certificates"]["certificates"][number];
  const certificates = read("/v0/certificates");
  let find = $state("");
  const all = $derived(certificates.value?.certificates ?? []);
  const label = (c: Certificate) => c.names.map((n) => n.replace(/^\*\./, "All of ")).join(", ");
  const stands = (c: Certificate): Standing => (c.late ? { say: "Did not renew", tone: "bad" } : c.ready ? { say: "Valid" } : { say: "Not there yet", tone: "look" });
  const parts = $derived([{ items: all.filter((c) => holds(find, ...c.names)).sort((a, b) => Number(!!stands(b).tone) - Number(!!stands(a).tone)) }]);
  const open = $derived(all.find((c) => c.name === router.open));
</script>

{#snippet mark(_: Certificate)}<CertificateIcon class="size-5" />{/snippet}
{#snippet stand(c: Certificate)}<Stand {...stands(c)} />{/snippet}

<Page of={[certificates]} bind:find findLabel="Search addresses">
  <Rows
    label="Address"
    {parts}
    {mark}
    key={(c) => c.name}
    name={label}
    columns={[
      { label: "Renews itself", width: "w-28", from: "md", text: (c) => when(c.renews) },
      { label: "Valid until", width: "w-28", from: "md", text: (c) => when(c.notAfter) },
      { label: "State", width: "w-32", cell: stand },
    ]}
    empty={find ? "No address found" : "No certificates yet"}
  />
  {#snippet panel()}
    {#if open}
      <Panel title={label(open)}>
        {#snippet mark()}<CertificateIcon class="size-5" />{/snippet}
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="Valid since" text={stamp(open.notBefore)} />
        <Fact label="Valid until" text={stamp(open.notAfter)} />
        <Fact label="Renews itself" text={stamp(open.renews)} />
        <Part title="What it is for"><p class="px-1 py-1.5">It lets browsers open this address safely. The platform gets it and renews it by itself.</p></Part>
        <Raw text={open.why} />
      </Panel>
    {/if}
  {/snippet}
</Page>
