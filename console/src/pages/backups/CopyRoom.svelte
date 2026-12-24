<script lang="ts">
  // Whether a copy of an app has room, said before anyone opens one (E-909):
  // the question it stands around, or the same message as in the catalog,
  // with the way to more room.
  import type { Snippet } from "svelte";
  import { api, must } from "../../lib/api/client";
  import { waiting, type RoomCheck } from "../../lib/fits";
  import { Grow } from "../storage/grow.svelte";
  import GrowSheet from "../storage/GrowSheet.svelte";
  import NoRoom from "../storage/NoRoom.svelte";

  let { app, title, busy, onwait, children }: { app: string; title: string; busy: boolean; /** Opens it once there is room. */ onwait: () => void; children: Snippet } = $props();
  let room = $state.raw<RoomCheck>();
  let looked = $state(false);
  const weigh = async () => void (room = must(await api.POST("/v0/room", { body: { apps: [{ copyOf: app }] } })));
  // No answer is no reason to hold anybody up: opening the copy asks again.
  const look = () => weigh().catch(() => (room = undefined)).finally(() => (looked = true));
  void look();
  const grow = new Grow(() => void look());
</script>

{#if grow.open}<GrowSheet {grow} />{/if}
{#if room && waiting(room).length}
  <div class="nr"><NoRoom {room} {grow} copy without="{title} itself runs on as it is." onfreed={look} {onwait} {busy} /></div>
{:else if looked}{@render children()}{/if}

<style>
  .nr {
    margin-top: var(--s4);
  }
</style>
