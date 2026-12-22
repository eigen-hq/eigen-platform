<script lang="ts">
  // What the machines have no room for, said before anyone presses anything:
  // how much is missing, the way out the platform recommends, and what
  // happens without it. The same in the setup, the catalog and an install.
  import { api, must } from "../../lib/api/client";
  import { Doing } from "../../lib/doing.svelte";
  import { money } from "../../lib/deploy";
  import { roomless, takes, waiting, why, type Room, type Way } from "../../lib/fits";
  import { listed } from "../../lib/onboard";
  import { sizeOf } from "../../lib/room";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import type { Grow } from "./grow.svelte";

  let { room, size, grow, without, card = true, onfreed }: {
    room: Room;
    /** The memory of all machines. */
    size: number;
    grow: Grow;
    /** What happens without any of the ways. */
    without: string;
    /** On a card of its own; a sheet is one already. */
    card?: boolean;
    /** Something made room: weigh it again. */
    onfreed: () => unknown;
  } = $props();
  const waits = $derived(waiting(room));
  const names = $derived(listed(waits.map((w) => w.title)));
  const used = $derived(Math.max(0, size - room.free.memory)), rest = $derived(takes(room));
  const pct = (n: number) => (size ? (100 * n) / size : 0);
  const more = $derived(room.ways.find((w) => w.kind === "book" || w.kind === "connect"));
  // At most two others: a list of ways is a question, not an answer.
  const others = $derived(room.ways.filter((w) => w !== more).slice(0, 2));
  const d = new Doing(() => onfreed());
  const off = (w: Way) => d.act(w.target!, async () => {
    must(await api.PUT("/v0/extras/{name}", { params: { path: { name: w.target as "voice-input" } }, body: { mode: "off" } }));
    return "";
  });
</script>

<div class="nr" class:dsec={card} role="status">
  {#if grow.arriving}
    <b>One more machine is on its way.</b>
    <p>{names} {waits.length === 1 ? "starts" : "start"} as soon as it is here{grow.coming ? ", in about ten minutes" : ""}. You need not wait for it.</p>
    <div class="ac"><button type="button" class="b" onclick={() => grow.start()}>See how far it is</button></div>
  {:else}
    <b>{roomless(waits)}</b>
    <p>{why(room)} {without}</p>
    {#if size && waits.some((w) => w.code !== "disk" && w.code !== "placement")}<div class="br"><Bar pct={pct(used + rest)} mark={rest ? pct(used) : undefined} label="{sizeOf(used + rest)} of {sizeOf(size)} memory in use" /></div>{/if}
    {#if room.ways.length}
      <div class="ac">
        {#if more}
          {#if grow.href}<a class="b" href={grow.href} target="_blank" rel="noopener">Add a machine<Icon name="out" size={14} /></a>
          {:else}<button type="button" class="b" onclick={() => grow.start()}><Icon name="plus" size={14} />Add a machine</button>{/if}
          {#if more.price && more.currency}<small>{money(more.price, more.currency)} a month</small>{/if}
        {/if}
        {#each others as w (w.operation + w.target)}
          {#if w.kind === "remove"}<a class="lk" href="/apps/{encodeURIComponent(w.target ?? '')}">{w.text} ›</a>
          {:else if w.kind === "switchOff"}<button type="button" class="lk" disabled={d.busy === w.target} onclick={() => off(w)}>{w.text}</button>{/if}
        {/each}
      </div>
      {#each others as w (w.operation + w.target)}{#if w.target && d.tried[w.target]}<Failure error={d.tried[w.target]!.error} doing="making room" onretry={d.tried[w.target]!.again} />{/if}{/each}
    {/if}
  {/if}
</div>

<style>
  .nr:not(.dsec) {
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .nr > b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.3;
    text-wrap: balance;
  }
  p {
    margin: 4px 0 0;
    max-width: 56ch;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
    text-wrap: pretty;
  }
  .br {
    margin-top: var(--s4);
  }
  .ac {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    margin-top: var(--s4);
  }
  .ac .b {
    gap: 6px;
  }
  .ac .lk {
    font-size: var(--t-sm);
  }
  small {
    font-size: var(--t-sm);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
</style>
