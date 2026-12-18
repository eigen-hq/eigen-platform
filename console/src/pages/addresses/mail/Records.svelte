<script lang="ts">
  // The DNS records of mail, each with its exact value and whether DNS
  // answers with it.
  import type { components } from "../../../lib/api/schema";
  import Ok from "../../../ds/page/Ok.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import "../../../ds/page/sheet.css";

  let { records }: { records: NonNullable<components["schemas"]["Mail"]["ownServer"]>["records"] } = $props();
</script>

<div class="pcard">
  {#each records as r (r.type + r.name)}
    <Row icon={r.set ? "check" : r.unknown ? "info" : "warn"} title="{r.type} {r.name}" note={r.value}>
      {#snippet trail()}{#if r.set}<Ok text="set" />{:else}<span class="zs {r.unknown ? 'off' : 'warn'}"><i></i>{r.unknown ? "not checked" : "missing"}</span>{/if}{/snippet}
    </Row>
  {/each}
</div>
