<script lang="ts">
  // One domain: what it is used for, and whether the platform sets its records.
  import DeleteIcon from "phosphor-svelte/lib/TrashIcon";
  import DomainIcon from "phosphor-svelte/lib/GlobeIcon";
  import KeyIcon from "phosphor-svelte/lib/KeyIcon";
  import MailIcon from "phosphor-svelte/lib/EnvelopeSimpleIcon";
  import RecordIcon from "phosphor-svelte/lib/ListBulletsIcon";
  import { read } from "$lib/api/read.svelte";
  import { carry, send } from "$lib/api/write";
  import { mailKey, recordKey, stands, type Domain } from "$lib/domains";
  import { admin } from "$lib/rights";
  import { listed, stamp, upper } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Line from "../../parts/Line.svelte";
  import More, { type Deed } from "../../parts/More.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Panel from "../../parts/Panel.svelte";
  import Part from "../../parts/Part.svelte";
  import Tool from "../../parts/Tool.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { closed, go, opened, router } from "../../shell/router.svelte";
  import Connect from "./Connect.svelte";
  import MoveMail from "./MoveMail.svelte";

  let { d }: { d: Domain } = $props();
  const me = read("/v0/whoami"), dns = read("/v0/dns"), mail = read("/v0/mail");
  const sets = $derived(admin(me.value));
  const within = (name: string) => name === d.name || name.endsWith(`.${d.name}`);
  const records = $derived((dns.value?.records ?? []).filter((r) => r.zone === d.name || (r.type !== "PTR" && within(r.name))));
  const used = $derived(listed([...(d.apps ? ["the apps"] : []), ...(d.mail ? ["mail"] : [])]));
  let connect = $state<Connect>(), move = $state<MoveMail>();

  const forget = (el: HTMLElement) => {
    // It may be gone from here once the key is.
    const key = router.open, zone = d.name, stays = d.apps || d.mail;
    ask(el, { title: `Stop setting the records of ${d.name}?`, text: "The key is forgotten. What is set there stays, but nobody keeps it in line, and what is missing is set by hand from then on.", yes: "Stop", bad: true, does: async () => (await carry(() => send("delete", "/v0/dns/zones/{zone}", { at: { zone } })), !stays && router.open === key && go(closed())) });
  };
  const home = $derived(mail.value?.ownServer?.cellDomain);
  const deeds = $derived<Deed[]>([
    ...(d.mail ? [{ label: "Use another domain for mail", icon: MailIcon, does: (el: HTMLElement) => move?.begin(el) }] : mail.value?.ownServer ? [{ label: "Use it for mail", icon: MailIcon, does: () => go(opened(mailKey(d.name))) }] : []),
    ...(d.mail && home && home !== d.name ? [{ label: `Move mail back to ${home}`, icon: MailIcon, does: () => go(opened(mailKey(home))) }] : []),
    ...(d.zone ? [{ label: "Enter a new key", icon: KeyIcon, does: (el: HTMLElement) => connect?.begin(el, d) }, { label: "Stop setting its records", icon: DeleteIcon, bad: true, does: forget }] : []),
  ]);
</script>

<Connect bind:this={connect} />
<MoveMail bind:this={move} />
<Panel title={d.name}>
  {#snippet mark()}<DomainIcon class="size-5" />{/snippet}
  {#if !d.zone}
    <Notice title="Its records are set by hand" text="With a key from the company that keeps the domain, the platform sets them itself and keeps them right.">{#if sets}<Go does={(el) => connect?.begin(el, d)}>Connect it</Go>{/if}</Notice>
  {/if}
  <Fact label="Used for" text={used ? upper(used) : "Nothing yet"} />
  {#if d.mail}<Fact label="Addresses" text="…@{d.name}" />{/if}
  {#if d.zone}
    <Fact label="Records" text="The platform sets them" />
    <Fact label="Connected" text={stamp(d.zone.connected)} />
    <Fact label="Last looked at" text={stamp(dns.value?.lastRun?.at)} />
    <Fact label="Its server" text={d.zone.server} />
    <Fact label="Name of the key" text={d.zone.keyName} />
  {/if}
  {#if records.length}
    <Part title="Its records" count={records.length}>
      {#each records as r (recordKey(r))}<Line text={upper(r.for)} stands={stands[r.state]} href={opened(recordKey(r))}>{#snippet mark()}<RecordIcon class="size-5" />{/snippet}</Line>{/each}
    </Part>
  {/if}
  {#snippet foot()}
    <Tool label="Copy the domain" copies={d.name} />
    {#if sets && deeds.length}<span class="ml-auto"><More {deeds} /></span>{/if}
  {/snippet}
</Panel>
