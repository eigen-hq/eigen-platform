<script lang="ts">
  // When nobody needs an app any more (E-569, E-1340): pause it, remove it
  // with its data kept, or all of it. Seldom needed, so three quiet rows at
  // the end; what each brings with it stands there before anyone presses.
  import { hardlyUsed, unused } from "../../../lib/apps";
  import { mb } from "../../../lib/container";
  import { Word } from "../../../lib/soul";
  import Row from "../../../ds/page/Row.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import type { AppPage } from "./page.svelte";
  import Sure from "./Sure.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const only = $derived(!!app.owner || !!app.copyOf);
  const going = $derived(s.changes.some((c) => c.action === "remove" && (c.phase === "WaitingForApproval" || c.phase === "Running" || c.phase === "Pending")));
  const n = $derived(s.seen);
  const statement = $derived(
    s.paused ? "It sleeps until you need it" : app.copyOf ? "It is only a copy" : s.mine ? "Yours to keep or let go" : n === undefined ? "Somebody may still need it" : n === 0 ? unused(s.use) : s.use && hardlyUsed(s.use) && !s.bound?.signedIn ? `Only ${Word(n).toLowerCase()} of ${s.use.mayOpen} used it in 30 days` : `${Word(n)} ${n === 1 ? "person still uses" : "people still use"} it`,
  );
  const yes = $derived(s.admin || s.mine ? "" : " It runs once someone approves it.");
  // It counts as paused before a pause is done, and no longer while it still starts.
  const starts = $derived(s.pauseAsked ? s.startAsked : s.paused);
  // Its address tells it from another app with the same title (E-1496).
  const where = $derived(app.url ? new URL(app.url).host : "");
  const frees = $derived(s.use?.memory ? mb(s.use.memory) : "");
</script>

<Section icon="apps" title="When you no longer need it" wide {statement}>
  {#if s.pausable}
    <Row icon="moon" title={starts ? "Start it again" : "Pause it"} note={starts ? "Back in a minute or two." : `Nobody can open it until you start it again. Its data and settings stay${frees ? `, and ${frees} of memory get free` : ""}.`}>
      {#snippet trail()}{#if s.pauseAsked}<span class="okm">{s.startAsked ? "It starts in a moment" : "A pause is on its way"}</span>{:else if s.paused}<button class="b" onclick={() => s.setPaused(false)}>Start</button>{:else}<Sure {s} key="pause" label="Pause" run={() => s.setPaused(true)} />{/if}{/snippet}
    </Row>
  {/if}
  {#if going}<Row icon="out" title="Its removal is on its way" href="/changes" />
  {:else}
    {#if !only}
      <Row icon="out" title="Remove it, keep the data" note="Nobody can open it any more. An app of the same name finds the data again.{yes}">
        {#snippet trail()}<Sure {s} key="remove" label="Remove" run={() => s.remove(false)} />{/snippet}
      </Row>
    {/if}
    <Row icon="x" title="Remove it and delete the data" note="{where ? `Everything at ${where} goes for good.` : "Everything goes for good."} That cannot be undone.{yes}">
      {#snippet trail()}<Sure {s} key="purge" label="Remove and delete" run={() => s.remove(true)} />{/snippet}
    </Row>
  {/if}
</Section>
