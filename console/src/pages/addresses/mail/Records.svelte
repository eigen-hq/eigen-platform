<script lang="ts">
  // The DNS records of mail, each with its exact value and whether DNS
  // answers with it, and the way to those that are missing.
  import type { components } from "../../../lib/api/schema";
  import Ok from "../../../ds/page/Ok.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import { provider } from "../../../shell/provider.svelte";

  let { records, domain }: { /** Whose they are. */ domain: string; records: NonNullable<components["schemas"]["Mail"]["ownServer"]>["records"] } = $props();
  const missing = $derived(records.filter((r) => !r.set && !r.unknown));
</script>

<div class="pcard">
  {#each records as r}
    <Row icon={r.set ? "check" : r.unknown ? "info" : "warn"} title="{r.type} {r.name}" note={r.value}>
      {#snippet trail()}{#if r.set}<Ok text="set" />{:else}<span class="zs {r.unknown ? 'off' : 'warn'}"><i></i>{r.unknown ? "not checked" : "missing"}</span>{/if}{/snippet}
    </Row>
  {/each}
</div>
{#if missing.length}
  <div class="ap-a">
    {#if missing.some((r) => r.type !== "PTR")}<button type="button" class="b p" onclick={() => provider.open("mail-records", domain)}>Show me how to enter them</button>{/if}
    {#if missing.some((r) => r.type === "PTR")}<button type="button" class="b" onclick={() => provider.open("reverse-dns")}>Name the server's address</button>{/if}
  </div>
{/if}
