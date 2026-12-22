<script lang="ts">
  // A page whose reads failed: the head says what could not be read, so a
  // failure never stands alone and never beside a title that says all is
  // well. What was read before stays on the page (stale), with a line that
  // says so: one missed answer never wipes what a person is looking at.
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Head from "./Head.svelte";

  let {
    what,
    error,
    doing = `reading ${what}`,
    stale = false,
    onretry,
  }: {
    /** After "I could not read": "your backups". */
    what: string;
    error: unknown;
    /** What failed, for the agent. */
    doing?: string;
    /** The page still shows what it read before. */
    stale?: boolean;
    onretry: () => void;
  } = $props();
</script>

{#if stale}
  <div class="dwrap st"><Notice kind="note">This is from a moment ago: I could not read {what} again just now. <button type="button" class="lk" onclick={onretry}>Try again</button></Notice></div>
{:else}
  <Head title="I could not read {what}." sub="Nothing is lost. Only this page has nothing to show yet." dot="warn" />
  <div class="dwrap un"><Failure {error} {doing} {onretry} /></div>
{/if}

<style>
  .un {
    margin-top: var(--s6);
  }
  .st {
    margin-top: var(--s4);
  }
</style>
