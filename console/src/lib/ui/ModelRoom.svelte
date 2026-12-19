<script lang="ts">
  // What memory each machine has for copies of a model the cell runs
  // (E-281): a bar of what its pods ask for against what it offers, what is
  // free, and with a size how many copies of it fit there now.
  import type { components } from "../api/schema";
  import { bytes } from "../change";
  import Bar from "../../ds/viz/Bar.svelte";
  import Tag from "./Tag.svelte";
  let { room, asked }: { room: components["schemas"]["ModelRoom"]; asked?: number } = $props();
  const pct = (m: { memory: number; free: number }) => (m.memory ? Math.min(100, Math.max(0, ((m.memory - m.free) / m.memory) * 100)) : 0);
</script>

<ul class="room">
  {#each room.machines as m (m.name)}
    <li class:closed={!m.open}>
      <span class="name mono">{m.name}</span>
      <span class="track"><Bar pct={pct(m)} label="{Math.round(pct(m))}% of the memory of {m.name} is taken" /></span>
      <span class="free mono">{bytes(m.free)} free of {bytes(m.memory)}</span>
      {#if !m.open}
        <Tag>takes no new copies</Tag>
      {:else if m.copies !== undefined}
        <Tag tone={m.copies ? "ok" : "warn"}>{m.copies ? `fits ${m.copies === 1 ? "1 copy" : `${m.copies} copies`}` : "no room"}</Tag>
      {/if}
    </li>
  {:else}
    <li class="empty">The machines' memory shows once the operator has read it.</li>
  {/each}
</ul>
{#if asked !== undefined && room.copies !== undefined && room.machines.length}
  <p class="sum" class:short={room.copies < asked}>
    {room.copies === 0
      ? "No machine has room for a copy now: every copy waits until one has."
      : room.copies < asked
        ? `${room.copies} of ${asked} copies fit now; the others wait until a machine has room.`
        : `${asked === 1 ? "The copy fits" : `All ${asked} copies fit`} now.`}
  </p>
{/if}

<style>
  .room {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 8px;
  }
  li {
    display: grid;
    grid-template-columns: minmax(80px, 140px) minmax(80px, 1fr) auto auto;
    align-items: center;
    gap: 10px;
    font-size: var(--t-cap);
    color: var(--t2);
  }
  li.empty {
    display: block;
    color: var(--mute);
  }
  .closed .name,
  .closed .free {
    color: var(--mute);
  }
  .name {
    color: var(--ink);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .free {
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .track {
    min-width: 0;
  }
  .sum {
    margin: 10px 0 0;
    font-size: var(--t-cap);
    color: var(--t2);
  }
  .sum.short {
    color: var(--warn-ink);
  }
  @media (max-width: 560px) {
    li {
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 4px 10px;
    }
    li + li {
      margin-top: 8px;
    }
    .track {
      grid-column: 1 / -1;
      order: 3;
    }
    .free {
      order: 4;
    }
  }
</style>
