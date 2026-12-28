<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import { beside, stamp } from "$lib/words";
  import Fact from "../parts/Fact.svelte";
  import Part from "../parts/Part.svelte";
  import There from "../parts/There.svelte";

  const update = read("/v0/platform-update");
  const ended = { updated: "Installed", wentBack: "Did not start, the one before runs again", stuck: "Got stuck", notLoaded: "Did not load" };
</script>

<There of={[update]}>
  {#if update.value}
    {@const u = update.value}
    <Fact label="Version" text={u.version} />
    <Fact label="Newest" text={u.latest ?? "You have it"} />
    <Fact label="What happens" text={u.says} />
    <Fact label="When" text={u.runsAt ? `From ${stamp(u.runsAt)}` : undefined} />
    <Fact label="Last looked" text={stamp(u.looked)} />
    {#if u.history.length}
      <Part title="Before">
        {#each u.history as h (h.version + h.at)}<Fact label={h.version} text={beside(ended[h.state], stamp(h.at))} />{/each}
      </Part>
    {/if}
  {/if}
</There>
