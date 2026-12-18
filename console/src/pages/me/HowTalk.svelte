<script lang="ts">
  // How the agents talk to the person (E-554): length and words, with the
  // same message beside them as each setting says it.
  import type { Preferences } from "../../lib/prefs.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Result from "./Result.svelte";

  let { draft, lost, result, save, onretry }: { draft: Preferences | null; lost: unknown; result: { saved?: boolean; failed?: unknown; again: () => void } | null; save: (change: Partial<Preferences>) => void; onretry: () => void } = $props();

  // The example beside the switches: one made-up outage, as each setting says it.
  const SAY: Record<Preferences["words"], Record<Preferences["length"], string>> = {
    plain: {
      short: "Passwords was down briefly. It runs again.",
      normal: "Passwords could not be reached for two minutes. I restarted it, and it runs again. You need not do anything.",
      long: "Passwords could not be reached today from 9:12 to 9:14: the app had run out of memory. I gave it more, restarted it and then checked that signing in works. You need not do anything.",
    },
    technical: {
      short: "Vaultwarden: OOM, limit raised to 512 MB, restarted.",
      normal: "Vaultwarden was killed twice (OOM at 256 MB). Limit set to 512 MB, restarted, sign-in checked.",
      long: "Vaultwarden was killed by the kernel at 9:12 and 9:13 (OOM, limit 256 MB). Since the update to 1.32.5 it holds more in memory. I set the limit to 512 MB, restarted the container and checked the sign-in.",
    },
  };
  const LENGTH: Record<Preferences["length"], string> = { short: "Short", normal: "Normal length", long: "In detail" };
</script>

{#if !draft}
  <div class="dsec"><Failure error={lost} doing="reading how I talk to you" {onretry} /></div>
{:else}
<div class="dsec st-top me-top">
  <div>
    <div class="ds-b first">
      <b>{LENGTH[draft.length]} and {draft.words === "technical" ? "with technical words" : "in plain words"}</b>
      <span>This is how the agents answer you, from your next conversation on. Beside it is the same message as you would get it.</span>
    </div>
    <div class="pline0"><span class="cap2">Length</span><Seg label="Length" options={[["short", "Short"], ["normal", "Normal"], ["long", "In detail"]]} bind:value={() => draft!.length, (v) => save({ length: v })} /></div>
    <div class="pline0"><span class="cap2">Words</span><Seg label="Words" options={[["plain", "Plain"], ["technical", "Technical"]]} bind:value={() => draft!.words, (v) => save({ words: v })} /></div>
    <p class="small me-n">{draft.words === "technical" ? "With technical words I show versions, limits and logs everywhere, and no longer explain terms." : "In plain words I explain technical terms: a word underlined with dots can be tapped."}</p>
    <Result {result} doing="saving how I talk to you" />
  </div>
  <div class="st-ch">
    <div class="sayb">
      <span class="cap2">Example: how I would tell you about a short outage</span>
      <div class="say-r"><Mascot mood="neutral" size={28} ring /><p>{SAY[draft.words][draft.length]}</p></div>
    </div>
  </div>
</div>
{/if}

<style>
  .small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
    margin: 0;
  }
  /* How I talk to you: the switches, and the same message beside them. */
  .me-top {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    align-items: center;
  }
  .me-top .pline0 {
    display: grid;
    justify-items: start;
    gap: 8px;
    padding: 0;
    margin-top: 16px;
  }
  .me-top .pline0 .cap2 {
    margin: 0;
  }
  .me-n {
    margin-top: 16px;
    max-width: 52ch;
  }
  .sayb {
    display: grid;
    gap: 12px;
    padding: 20px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .sayb .cap2 {
    font-size: var(--t-micro);
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
  }
  .say-r {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 12px;
    align-items: start;
  }
  .say-r p {
    margin: 0;
    font-size: var(--t-lead);
    font-weight: 500;
    line-height: var(--lh);
    letter-spacing: var(--tr-s);
    text-wrap: pretty;
  }

  @container sheet (max-width: 999px) {
    .me-top {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
