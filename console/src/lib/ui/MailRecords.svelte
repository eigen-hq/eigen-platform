<script lang="ts">
  // The DNS records of the own mail server, each Set once DNS answers with
  // it (E-84, E-340). Narrow puts the value under the name.
  import type { components } from "../api/schema";
  import Tag from "./Tag.svelte";
  let { records, narrow = false }: { records: components["schemas"]["MailServer"]["records"]; narrow?: boolean } = $props();
</script>

<ul class="records" class:narrow>
  {#each records as r (r.type + r.name)}
    <li>
      <Tag tone={r.unknown ? "neutral" : r.set ? "ok" : "warn"}>{r.unknown ? "Not checked" : r.set ? "Set" : "Missing"}</Tag>
      <code class="mono">{r.type}</code>
      <code class="mono name">{r.name}</code>
      <code class="mono value">{r.value}</code>
    </li>
  {/each}
</ul>

<style>
  .records {
    margin: 14px 0 0;
    padding: 0;
    list-style: none;
    border-top: 1px solid var(--color-hairline);
  }
  .records li {
    display: grid;
    grid-template-columns: 76px 56px minmax(0, 1fr) minmax(0, 2fr);
    align-items: center;
    gap: 12px;
    padding: 8px 0;
    border-bottom: 1px solid var(--color-hairline);
    font-size: 12.5px;
  }
  .records code {
    overflow-wrap: anywhere;
  }
  .records .value {
    color: var(--color-text);
  }
  .records.narrow li {
    grid-template-columns: 64px 40px minmax(0, 1fr);
    row-gap: 2px;
  }
  .records.narrow .value {
    grid-column: 3;
  }
  @media (max-width: 860px) {
    .records li {
      grid-template-columns: 76px 1fr;
    }
    .records .name,
    .records .value {
      grid-column: 1 / -1;
    }
  }
  @media (max-width: 720px) {
    .records li {
      grid-template-columns: auto minmax(0, 1fr);
      gap: 4px 12px;
    }
  }
</style>
