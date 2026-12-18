<script lang="ts">
  // Mailboxes for the people who have none yet.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { Doing } from "../../../lib/doing.svelte";
  import { initials } from "../../../lib/mailview";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Sheet from "../../../ds/Sheet.svelte";
  import Ok from "../../../ds/page/Ok.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import "../../../ds/page/sheet.css";

  let { people, domain, onchanged, onclose }: { people: components["schemas"]["User"][]; domain: string; onchanged: () => unknown; onclose: () => void } = $props();
  const doing = new Doing(() => onchanged());
  let added = $state<string[]>([]);
  const add = (name: string) =>
    doing.act(name, async () => {
      added = [...added, must(await api.POST("/v0/users/{name}/mailbox", { params: { path: { name } } })).address];
      return "";
    });
</script>

<Sheet title="New mailboxes" icon="team" {onclose}>
  <p class="sh-p">Mail to the person's address lands in their mailbox from then on. They read it in the mail app of their choice, with a mail password you make for them.</p>
  <div class="pcard">
    {#each added as a (a)}<Row icon="check" title={a} note="ready: open it for a mail password">{#snippet trail()}<Ok text="added" />{/snippet}</Row>{/each}
    {#each people as u (u.username)}
      <Row title={u.name || u.username} note="{u.username}@{domain}">
        {#snippet lead()}<span class="fa">{initials(u.name || u.username)}</span>{/snippet}
        {#snippet trail()}<button class="b p" disabled={doing.busy === u.username} onclick={() => add(u.username)}>Add one</button>{/snippet}
      </Row>
      {@const failed = doing.tried[u.username]}
      {#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}
    {:else}
      <Row icon="check" title="Everyone has one" note="Close this, or open a mailbox for its passwords." />
    {/each}
  </div>
</Sheet>

<style>
  .fa {
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--surface);
    font-weight: 600;
  }
</style>
