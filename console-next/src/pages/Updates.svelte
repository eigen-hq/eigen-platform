<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import { stamp } from "$lib/words";
  import Fact from "../parts/Fact.svelte";
  import Page from "../parts/Page.svelte";
  import Settings from "../parts/Settings.svelte";

  const update = read("/v0/platform-update");
  const ended = { updated: "Runs", wentBack: "Did not start, the one before runs again", stuck: "Got stuck", notLoaded: "Did not load" };
</script>

<Page of={[update]}>
  {#if update.value}
    {@const u = update.value}
    <Settings title="The platform">
      <Fact label="Version" text={u.version} />
      <Fact label="Newest" text={u.latest ?? "You have it"} />
      <Fact label="What happens" text={u.says} />
      <Fact label="When" text={u.runsAt ? `From ${stamp(u.runsAt)}` : undefined} />
      <Fact label="Last looked" text={stamp(u.looked)} />
    </Settings>
    {#if u.history.length}
      <Settings title="Before">
        {#each u.history as h (h.version + h.at)}<Fact label={h.version} text={`${ended[h.state]}, since ${stamp(h.at)}`} />{/each}
      </Settings>
    {/if}
  {/if}
</Page>
