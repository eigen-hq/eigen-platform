<script lang="ts">
  // What was really done in one go (E-1033): read from the platform's record
  // and not from the agent's words, each thing once, with one Undo for all of
  // it, however many calls it took (E-1040). Once taken back it stays, crossed
  // out, as far as anybody still knows the names in it.
  import { tick } from "svelte";
  import { say } from "@cell/ui/keyboard";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { targetWord } from "../../lib/auditview";
  import { deed, deedLine, things } from "../../lib/deed";
  import { groupName } from "../../lib/groupname";
  import { list } from "../../lib/text";
  import { lookAgain } from "../../lib/visit";
  import { personName } from "../../lib/who";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { go, title, says = "What I changed", may = true, onback }: {
    /** The actions of it, the first first. */
    go: components["schemas"]["Action"][];
    says?: string;
    /** Who only reads the record takes nothing back. */
    may?: boolean;
    /** What an app is called. */
    title: (app: string) => string;
    /** Reads the record again. */
    onback: () => Promise<void>;
  } = $props();

  const CALLED: Record<string, (name: string) => string> = { app: (x) => title(x), user: personName, group: groupName };
  const word = (t: string) => targetWord(t, (kind, name) => CALLED[kind]?.(name));
  const known = (t: string) => !/^(user|group)\//.test(t) || word(t) !== t.slice(t.indexOf("/") + 1);
  // Any of its actions takes all of it back.
  const a = $derived(go[0]!);
  const back = $derived(a.undo === "done");
  // One thing alone is told by itself.
  const parts = $derived(go.flatMap((x) => x.parts ?? [{ action: x.action, targets: x.targets, stays: false }]));
  const did = $derived(things(back ? parts.filter((p) => !p.stays && p.targets.every(known)) : parts));
  const stays = $derived(a.undo ? things(parts.filter((p) => p.stays)) : []);

  let busy = $state(false);
  let failed = $state<unknown>(null);
  let head = $state<HTMLElement>();
  async function undo() {
    busy = true;
    failed = null;
    try {
      must(await api.POST("/v0/actions/{id}/undo", { params: { path: { id: a.id } } }));
      await onback();
      lookAgain();
      say("Taken back. Everything is as it was before.");
      await tick();
      head?.focus();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
</script>

<section class="tk-card did" class:back aria-label={back ? "Taken back" : says}>
  <div class="tk-ch">
    <Icon name={back ? "undo" : "check"} size={15} /><b bind:this={head} tabindex="-1">{back ? "Taken back" : says}</b>
    {#if may && a.undo === "open"}<button type="button" class="b sm" disabled={busy} onclick={undo}>{#if busy}Taking it back{:else}<Icon name="undo" size={14} />Undo{/if}</button>{/if}
  </div>
  {#if did.length}<ul>{#each did as x, i (i)}<li>{deedLine(x, word)}</li>{/each}</ul>{/if}
  {#if back}<p class="cap">Everything is as it was before.{#if parts.some((p) => p.action === "inviteUser" && !p.stays)}{" "}The link in the invitation opens nothing any more.{/if}</p>{/if}
  {#if stays.length}<p class="cap">{back ? "This stays" : "Undo cannot reach this"}: {list(stays.map((x) => deed(x, word, true)))}.</p>{/if}
  {#if failed}<Failure error={failed} doing="taking it back" onretry={undo} />{/if}
</section>

<style>
  .tk-ch {
    width: 100%;
  }
  b {
    flex: 1;
    outline: 0;
  }
  ul {
    display: grid;
    gap: 4px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  ul,
  .cap {
    padding-left: 23px;
  }
  .back b,
  .back li {
    color: var(--mute);
  }
  .back li {
    text-decoration: line-through;
  }
</style>
