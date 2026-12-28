<script lang="ts">
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import DomainIcon from "phosphor-svelte/lib/GlobeIcon";
  import MailIcon from "phosphor-svelte/lib/EnvelopeSimpleIcon";
  import RecordIcon from "phosphor-svelte/lib/ListBulletsIcon";
  import { read } from "$lib/api/read.svelte";
  import { domainKey, domains, recordKey, stands, type Domain as D, type Rec } from "$lib/domains";
  import { admin } from "$lib/rights";
  import { holds, listed, upper } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import More from "../parts/More.svelte";
  import Page from "../parts/Page.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand, { type Standing } from "../parts/Stand.svelte";
  import Connect from "./domains/Connect.svelte";
  import Domain from "./domains/Domain.svelte";
  import Mail from "./domains/Mail.svelte";
  import MoveMail from "./domains/MoveMail.svelte";
  import Record from "./domains/Record.svelte";

  type Row = { key: string; name: string; of: string; type: string; stands: Standing; d?: D; r?: Rec };
  const me = read("/v0/whoami"), dns = read("/v0/dns"), mail = read("/v0/mail");
  let find = $state(""), connect = $state<Connect>(), move = $state<MoveMail>();
  const own = $derived(domains(dns.value, mail.value?.ownServer));
  const rows = $derived(own.map((d): Row => ({ key: domainKey(d.name), name: d.name, of: upper(listed([...(d.apps ? ["the apps"] : []), ...(d.mail ? ["mail"] : [])])), type: "", stands: { say: d.zone ? "Connected" : "Set by hand" }, d })));
  const records = $derived((dns.value?.records ?? []).map((r): Row => ({ key: recordKey(r), name: upper(r.for), of: r.name, type: r.type, stands: stands[r.state], r })));
  const found = (r: Row) => holds(find, r.name, r.of, r.r?.value);
  const parts = $derived([
    { title: "Domains", items: rows.filter(found) },
    { title: "Records still to do", items: records.filter((r) => found(r) && r.stands.tone) },
    { title: "Records in place", items: records.filter((r) => found(r) && !r.stands.tone) },
  ]);
  const open = $derived([...rows, ...records].find((r) => r.key === router.open));
  const next = $derived(router.open?.startsWith("mail:") ? router.open.slice(5) : undefined);
</script>

<Connect bind:this={connect} />
<MoveMail bind:this={move} />
{#snippet mark(r: Row)}{#if r.d}<DomainIcon class="size-5" />{:else}<RecordIcon class="size-5" />{/if}{/snippet}
{#snippet stand(r: Row)}<Stand {...r.stands} />{/snippet}
{#snippet tools()}
  <More label="Add" icon={AddIcon} deeds={[{ label: "Connect a domain", icon: DomainIcon, does: (el) => connect?.begin(el) }, ...(mail.value?.ownServer ? [{ label: "Use another domain for mail", icon: MailIcon, does: (el: HTMLElement) => move?.begin(el) }] : [])]} />
{/snippet}

<Page of={[me, dns]} bind:find findLabel="Search domains" tools={admin(me.value) ? tools : undefined}>
  <Rows
    label="Name"
    {parts}
    {mark}
    key={(r) => r.key}
    name={(r) => r.name}
    columns={[
      { label: "Where", width: "w-60", from: "md", text: (r) => r.of },
      { label: "Type", width: "w-14", from: "lg", text: (r) => r.type },
      { label: "State", width: "w-44", cell: stand },
    ]}
    empty={find ? "Nothing found" : "No domains yet"}
  />
  {#snippet panel()}
    {#if next}{#key next}<Mail name={next} />{/key}{:else if open?.d}<Domain d={open.d} />{:else if open?.r}<Record r={open.r} />{/if}
  {/snippet}
</Page>
