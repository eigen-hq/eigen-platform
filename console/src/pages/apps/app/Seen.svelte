<script lang="ts">
  // What the app asks its AI, call by call, in the apps that show it
  // (Langfuse, say; E-777). An admin turns it on for a company app, knowing
  // who reads along then.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { obj } from "../../../lib/change";
  import { logoKeys, mark } from "../../../lib/logos";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Sure from "./Sure.svelte";
  import type { AppPage } from "./page.svelte";

  type App = components["schemas"]["App"];
  let { s }: { s: AppPage } = $props();
  let shows = $state<App[]>();
  let failed = $state<unknown>(null);
  let tries = $state(0);
  $effect(() => {
    void tries;
    let gone = false;
    (async () => {
      try {
        const all = must(await api.GET("/v0/apps"));
        if (!gone) [shows, failed] = [all.filter((a) => obj(obj(a.spec).needs).traces && !a.owner && !a.copyOf && a.name !== s.name), null];
      } catch (e) {
        if (!gone) failed = e;
      }
    })();
    return () => (gone = true);
  });
  const names = $derived((shows ?? []).map((a) => a.title || a.name).join(" and "));
  const on = $derived(s.spec.traceModels === true);
</script>

{#if failed}<Failure error={failed} doing="looking for an app that shows it" onretry={() => tries++} />
{:else if shows}
  <h3 class="ax-h">See what it is asked</h3>
  <div class="ax-card">
    {#if shows.length}
      <Row
        title={on ? `You see every question and answer in ${names}` : `See every question and answer in ${names}`}
        note={on ? "Each one is there a few seconds after it, with its model, its length and how long it took." : `Good for finding out why ${s.title} answers as it does, and what it costs.`}
      >
        {#snippet lead()}<AppIcon title={names} mark={mark(logoKeys(shows![0]!))} size={32} />{/snippet}
        {#snippet trail()}{#if on && shows![0]!.url}<a class="lk" href={shows![0]!.url} target="_blank" rel="noreferrer">Open ›</a>{/if}{/snippet}
      </Row>
    {:else}
      <Row icon="search" title="Every question and answer, to look into" note={on ? "It is on, but the app that showed it is gone. Langfuse from the catalog does." : "Needs an app that shows them, such as Langfuse from the catalog. It stays in your cell."} >
        {#snippet trail()}<a class="lk" href="/catalog">Open the catalog ›</a>{/snippet}
      </Row>
    {/if}
  </div>
  {#if on || shows.length}
    <div class="ax-acts end">
      {#if s.tracedAsked}<small>A change of this is on its way</small>
      {:else}<Sure {s} key="traced" label={on ? "Stop showing them" : "Show them"} means={on ? "What is there already stays there until someone deletes it." : `Whoever may open ${names} can then read what people write to the AI in ${s.title}. Let those people know first.`} run={() => s.setTraced(!on)} />{/if}
    </div>
  {/if}
{/if}

<style>
  .end {
    margin-top: var(--s3);
  }
</style>
