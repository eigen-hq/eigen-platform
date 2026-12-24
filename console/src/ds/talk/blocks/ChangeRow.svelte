<script lang="ts">
  // One change as a row (E-560, the design's Aenderung): what it did, how it
  // ended and when, opening the change; Undo where an admin can take it back
  // as under Changes (E-221).
  import { api, must } from "../../../lib/api/client";
  import { ended, headline, type Change } from "../../../lib/change";
  import { initials } from "../../../lib/team";
  import { clock24, day } from "../../../lib/time";
  import { undoable } from "../../../lib/weeklog";
  import { personName } from "../../../lib/who";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Row from "../../page/Row.svelte";
  import type { Act } from "./read.svelte";

  let { c, title, act, admin }: { c: Change; title: string; act: Act; admin: boolean } = $props();

  const at = $derived(c.finishedAt ?? c.startedAt ?? c.createdAt);
  const undo = () =>
    act.run(`undo/${c.name}`, async () => {
      must(await api.POST("/v0/changes/{name}/undo", { params: { path: { name: c.name } } }));
      return `Taking it back: ${title} goes back to how it was before, with a backup first.`;
    });
</script>

<Row title={headline(c, title)} note="{ended(c).label} · {day(at)}, {clock24(at)}{c.requester.kind === 'Human' ? ` · ${personName(c.requester.name)}` : ''}">
  {#snippet lead()}
    {#if c.requester.kind === "Human"}<span class="fa" data-i={initials(personName(c.requester.name))}></span>{:else}<span class="ag"><Mascot mood={ended(c).tone === "bad" ? "sorry" : "happy"} size={28} /></span>{/if}
  {/snippet}
  {#snippet trail()}
    {#if admin && undoable(c)}
      <button type="button" class="b sm" disabled={!!act.busy} onclick={undo}>Undo</button>
    {:else}
      <a class="lk" href="/changes/{encodeURIComponent(c.name)}">Open</a>
    {/if}
  {/snippet}
</Row>

<style>
  .ag {
    display: grid;
    place-items: center;
  }
  .lk {
    font-size: var(--t-cap);
    text-decoration: none;
  }
</style>
