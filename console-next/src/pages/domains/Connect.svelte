<script lang="ts">
  // Lets the platform set the records of a domain by itself: asked once, with the key
  // the domain's provider gives. The platform tries it before it keeps it.
  import { Input } from "$lib/components/ui/input";
  import type { components } from "$lib/api/schema";
  import { carry, send } from "$lib/api/write";
  import { domainKey, isDomain, typed, type Zone } from "$lib/domains";
  import Fact from "../../parts/Fact.svelte";
  import Pick from "../../parts/Pick.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { go, opened } from "../../shell/router.svelte";

  type Kind = NonNullable<components["schemas"]["DNSZoneRequest"]["algorithm"]>;
  const KINDS: Kind[] = ["hmac-sha256", "hmac-sha512", "hmac-sha384", "hmac-sha224", "hmac-sha1"];
  let fixed = $state(false), zone = $state(""), server = $state(""), keyName = $state(""), kind = $state<Kind>("hmac-sha256"), secret = $state("");
  /** A name one server alone knows, such as localhost, is one the platform is at already. */
  const known = $derived(fixed || isDomain(typed(zone)));

  export function begin(at: HTMLElement, of: { name?: string; zone?: Zone } = {}) {
    [fixed, zone, server, keyName, kind, secret] = [!!of.name, of.name ?? "", of.zone?.server ?? "", of.zone?.keyName ?? "", (of.zone?.algorithm as Kind) ?? "hmac-sha256", ""];
    ask(at, {
      title: of.zone ? `A new key for ${of.name}` : of.name ? `Connect ${of.name}` : "Connect a domain",
      text: "The platform then sets its records by itself. The company that keeps the domain gives you this key, often under dynamic updates (RFC 2136).",
      yes: "Try it and connect",
      fields,
      ready: () => known && !!server.trim() && !!keyName.trim() && !!secret,
      does,
    });
  }
  async function does() {
    const name = fixed ? zone : typed(zone);
    await carry(() => send("put", "/v0/dns/zones/{zone}", { at: { zone: name }, body: { server: server.trim(), keyName: keyName.trim(), algorithm: kind, secret } }));
    secret = "";
    go(opened(domainKey(name)));
  }
</script>

{#snippet fields()}
  {#if !fixed}<Fact label="Domain">{#snippet control()}<Input aria-label="Domain" placeholder="example.com" bind:value={zone} maxlength={253} autocomplete="off" autocapitalize="none" spellcheck={false} class="pointer-coarse:h-9" />{/snippet}</Fact>{/if}
  <Fact label="Its server">{#snippet control()}<Input aria-label="Its server" placeholder="ns1.example.net" bind:value={server} maxlength={253} autocomplete="off" autocapitalize="none" spellcheck={false} class="pointer-coarse:h-9" />{/snippet}</Fact>
  <Fact label="Name of the key">{#snippet control()}<Input aria-label="Name of the key" bind:value={keyName} maxlength={253} autocomplete="off" autocapitalize="none" spellcheck={false} class="pointer-coarse:h-9" />{/snippet}</Fact>
  <Fact label="Kind of key">{#snippet control()}<Pick label="Kind of key" value={kind} options={KINDS.map((k) => ({ value: k, label: k, hint: k === "hmac-sha256" ? "The usual one." : undefined }))} onpick={(v) => void (kind = v)} />{/snippet}</Fact>
  <Fact label="Key">{#snippet control()}<Input type="password" aria-label="Key" bind:value={secret} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>
{/snippet}
