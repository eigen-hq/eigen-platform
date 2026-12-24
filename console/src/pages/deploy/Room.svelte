<script lang="ts">
  // A step of this install waits for memory on the first machine (E-912):
  // what it needs, what is there and what makes room. Nobody has to stay.
  import { untrack } from "svelte";
  import type { Deploy } from "../../lib/deploy";
  import { Grow } from "../storage/grow.svelte";
  import NoRoom from "../storage/NoRoom.svelte";

  let { d, title, onfreed }: { d: Deploy; title: string; onfreed: () => unknown } = $props();
  const grow = untrack(() => new Grow(() => onfreed()));
  const room = $derived({ ...d.room!, wishes: d.room!.wishes.map((w) => ({ ...w, title })) });
</script>

{#if room.wishes.some((w) => w.fits === "no")}
  <NoRoom {room} {grow} without="It goes on by itself as soon as there is room, and nothing done so far is lost.{room.ways.length ? '' : ' An admin can make some.'}" {onfreed} />
{/if}
