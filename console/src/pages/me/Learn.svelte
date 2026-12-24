<script lang="ts">
  // One thing an agent learned from the admins' decisions (E-557): its
  // evidence as the marks of their answers, the question, and the answer. The agent never changes
  // what it may do; a taken offer can be taken back. Settings and the dock
  // show it.
  import { prefs } from "../../lib/prefs.svelte";
  import { offerWords } from "../../lib/soul";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import { learning, type Offer, type Said } from "./learning.svelte";

  let { offer, quiet = false }: { offer: Offer; /** In the dock: the question alone, no title. */ quiet?: boolean } = $props();
  const w = $derived(offerWords(offer));

  const said = $derived(learning.said(offer));
  let busy = $state(false);
  let failed = $state<{ error: unknown; again: () => void }>();

  async function decide(askFirst: boolean, then: Said) {
    busy = true;
    failed = undefined;
    try {
      await learning.decide(offer, askFirst, then);
    } catch (e) {
      failed = { error: e, again: () => decide(askFirst, then) };
    } finally {
      busy = false;
    }
  }
</script>

<div class="lrn" class:quiet>
  {#if !quiet}
    <div class="lrn-h" role="img" aria-label={offer.text}>
      <Mascot mood="ask" size={32} /><span class="lrn-d">{#each Array.from({ length: Math.min(offer.count, 12) }) as _, i (i)}<i class:n={offer.offer === "askFirst"}><Icon name={offer.offer === "askFirst" ? "undo" : "check"} size={12} /></i>{/each}</span>
    </div>
  {/if}
  {#if said}
    <p class="said">{said === "yes" ? w.taken : said === "no" ? "It stays as it is." : "Taken back."}</p>
    <div class="lrn-r">
      <Ok text={said === "yes" ? "Applies from now on" : "Stays as it is"} />
      {#if said === "yes"}<a class="lk" href="/agents">Agents ›</a><button type="button" class="b" disabled={busy} onclick={() => decide(w.keep, "back")}>Take back</button>{/if}
    </div>
  {:else}
    <p>{w.question}</p>
    <div class="pact">
      <button type="button" class="b" disabled={busy} onclick={() => decide(w.take, "yes")}>{w.yes}</button>
      <button type="button" class="b" disabled={busy} onclick={() => decide(w.keep, "no")}>{w.no}</button>
    </div>
  {/if}
  {#if failed}<Failure error={failed.error} doing="the answer to what {offer.agent} learned" onretry={failed.again} />{/if}
  {#if !quiet && prefs.tech}<Tech cells={[["Agent", offer.agent], ["Kind", offer.kind], ["Decisions", `${offer.count}, ${ago(offer.from)} to ${ago(offer.to)}`], ["Changes", offer.changes.join(", ") || "none named"]]} />{/if}
</div>

<style>
  .lrn {
    display: grid;
    gap: 4px;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .lrn.quiet {
    padding: 0;
    background: none;
  }
  .lrn-h {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  .lrn-d {
    display: inline-flex;
    flex-wrap: wrap;
    gap: 5px;
  }
  .lrn-d i {
    width: 22px;
    height: 22px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .lrn-d i.n {
    background: none;
    color: var(--ink);
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  p {
    margin: 8px 0 0;
    font-size: var(--t-body);
    font-weight: 600;
    line-height: 1.35;
    text-wrap: pretty;
  }
  .quiet p {
    margin: 0;
  }
  .pact {
    margin-top: 8px;
    flex-wrap: wrap;
  }
  .lrn-r {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
    margin-top: 8px;
  }
  .lrn-r .b {
    margin-left: auto;
  }
  .lrn .b:not(.p) {
    background: var(--surface);
  }
</style>
