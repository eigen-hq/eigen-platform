<script lang="ts">
  // What someone from outside sees in the apps picked for them, before and
  // after they are let in (E-1163): an app that says it says it here, and for
  // the others stands what holds in every app.
  import { andList } from "../../lib/deploy";
  import type { App } from "../../lib/team";

  let { apps, who = "" }: { /** The picked ones. */ apps: App[]; /** Their first name, once somebody typed it. */ who?: string } = $props();
  const title = (a: App) => a.title || a.name;
  const says = $derived(apps.filter((a) => a.guests));
  const silent = $derived(apps.filter((a) => !a.guests));
  const names = $derived(andList(silent.map(title)));
</script>

<div class="inside">
  {#each says as a (a.name)}<p><b>{title(a)}</b> {a.guests}</p>{/each}
  {#if !apps.length}<p>Tap an app, and I say what they see in it. The rest of your company stays closed.</p>
  {:else if silent.length}<p><b>{names}</b> {who || "The person"} sees what a new colleague would see there. Whether {who || "the person"} may only look or change things too, you set in the app, where it tells the two apart.</p>{/if}
</div>

<style>
  .inside {
    display: grid;
    gap: 6px;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--mute);
    text-align: left;
    text-wrap: pretty;
  }
  p {
    margin: 0;
  }
  b {
    font-weight: 600;
    color: var(--ink);
  }
  b::after {
    content: ":";
  }
</style>
