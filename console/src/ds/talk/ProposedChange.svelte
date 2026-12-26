<script lang="ts">
  // A change the agent proposed, where it speaks of it: a yes or no right here
  // for whoever may decide it, else how it went. The details are on its page.
  import { api, must } from "../../lib/api/client";
  import { ended, exactly, goes, headline } from "../../lib/change";
  import { itemPath } from "../../lib/route";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Exactly from "./Exactly.svelte";
  import { onlyOwn, type Followed } from "./follow.svelte";

  let { f, name, closed = false }: {
    f: Followed;
    name: string;
    /** Nobody decides here: the conversation is somebody else's. */
    closed?: boolean;
  } = $props();

  const c = $derived(f.changes.find((x) => x.name === name));
  const e = $derived(c ? ended(c) : null);
  let busy = $state(false);
  let failed = $state<unknown>(null);
  async function decide(yes: boolean) {
    busy = true;
    failed = null;
    try {
      must(
        await (yes
          ? api.POST("/v0/changes/{name}/approve", { params: { path: { name } }, body: { revision: c?.revision ?? "" } })
          : api.POST("/v0/changes/{name}/reject", { params: { path: { name } } })),
      );
      await f.load();
    } catch (x) {
      failed = x;
    } finally {
      busy = false;
    }
  }
</script>

{#if c?.mayDecide && !closed}
  <div class="tk-card">
    <div class="tk-ch"><Icon name="todo" size={15} /><b>{headline(c, f.title(c.app))}</b></div>
    {#if c.removal}<p class="mn">{goes(c)}</p>{:else if c.command?.effect === "delete"}<p class="mn">It deletes something in {f.title(c.app)}.</p>{/if}
    <Exactly text={exactly(c)} />
    <div class="btns">
      <button type="button" class="b sm p" disabled={busy} onclick={() => decide(true)}>{busy ? "One moment" : "Yes, do it"}</button>
      <button type="button" class="b sm" disabled={busy} onclick={() => decide(false)}>No</button>
      {#if !onlyOwn()}<a class="b sm q" href={itemPath("/changes", name)}>Details</a>{/if}
    </div>
    {#if failed}<Failure error={failed} />{/if}
  </div>
{:else}
  <svelte:element this={onlyOwn() ? "div" : "a"} class="tk-row" href={onlyOwn() ? undefined : itemPath("/changes", name)}>
    <Icon name={e?.tone === "ok" ? "check" : e?.tone === "bad" ? "warn" : "log"} size={15} />
    <span>{c ? headline(c, f.title(c.app)) : name}</span>
    {#if e}<small>{e.label}</small>{:else if c?.phase === "WaitingForApproval"}<small>waits for an admin</small>{/if}
  </svelte:element>
{/if}
