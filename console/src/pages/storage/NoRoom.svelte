<script lang="ts">
  // What the machines have no room for, said before anyone presses anything:
  // how much is missing, the way out the platform recommends, and what
  // happens without it. The same in the setup, the catalog and after an
  // install, as a message like every other (Message).
  import { api, must } from "../../lib/api/client";
  import { Doing } from "../../lib/doing.svelte";
  import { machineFor, named, nowhere, roomless, takes, waiting, why, type RoomCheck, type Way } from "../../lib/fits";
  import { sizeOf } from "../../lib/room";
  import Failure from "../../lib/ui/Failure.svelte";
  import Message from "../../lib/ui/Message.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import type { Grow } from "./grow.svelte";

  let { room, grow, without, onfreed, onwait, ondrop, busy = false }: {
    room: RoomCheck;
    grow: Grow;
    /** What happens without any of the ways. */
    without: string;
    /** Something made room: weigh it again. */
    onfreed: () => unknown;
    /** Notes it, to start by itself once there is room. */
    onwait?: () => void;
    /** Takes back what is noted already. */
    ondrop?: () => void;
    /** One of the two is under way. */
    busy?: boolean;
  } = $props();
  const waits = $derived(waiting(room));
  const names = $derived(named(waits)), one = $derived(waits.length === 1);
  const size = $derived(room.size.memory);
  const used = $derived(Math.max(0, size - room.free.memory)), rest = $derived(takes(room));
  const pct = (n: number) => (size ? (100 * n) / size : 0);
  const more = $derived(room.ways.find((w) => w.kind === "book" || w.kind === "connect"));
  // At most two others, and no second way to a machine: a list of ways is a question, not an answer.
  const others = $derived(room.ways.filter((w) => w.kind !== "book" && w.kind !== "connect").slice(0, 2));
  // "Pause Wiki while nobody needs it. Its data stays …": the first sentence is what one presses.
  const parts = (w: Way) => {
    const [does = "", ...rest] = w.text.replace(/\.$/, "").split(/\. (?=[A-Z])/);
    return { does, then: rest.length ? `${rest.join(". ")}.` : w.memory ? `It frees ${sizeOf(w.memory)}.` : "" };
  };
  const page = (w: Way) => (w.kind === "clean" ? "/storage" : w.kind === "pause" ? `/apps/${encodeURIComponent(w.target ?? "")}` : "");
  const d = new Doing(() => onfreed());
  const off = (w: Way) => d.act(w.target!, async () => {
    if (w.target === "malware-scan") must(await api.PUT("/v0/malware/scanner", { body: { mode: "off" } }));
    else must(await api.PUT("/v0/extras/{name}", { params: { path: { name: w.target as "voice-input" } }, body: { mode: "off" } }));
    return "";
  });
</script>

{#snippet later()}
  {#if onwait && !waits.every(nowhere)}<button type="button" class="b" disabled={busy} onclick={onwait}>{grow.arriving ? "Install it then" : "Install it once there is room"}</button>{/if}
  {#if ondrop}<button type="button" class="b" disabled={busy} onclick={ondrop}>Go without {one ? "it" : "them"}</button>{/if}
{/snippet}

{#if grow.arriving}
  <Message title="One more machine is on its way." mood="listen" busy>
    {#snippet says()}<p>{onwait ? `${names} fits on it.` : `${names} ${one ? "starts" : "start"} by ${one ? "itself" : "themselves"} as soon as it is here.`} {grow.coming ? "That takes about ten minutes, and you need not wait for it." : "I look out for it."}</p>{/snippet}
    {#snippet way()}<div class="acts"><button type="button" class="b" onclick={() => grow.start()}>See how far it is</button>{@render later()}</div>{/snippet}
  </Message>
{:else}
  <Message title={roomless(waits)} mood="ask">
    {#snippet says()}
      <p>{why(room)} {without}</p>
      {#if size && waits.some((w) => w.code !== "disk" && !nowhere(w))}<div class="br"><Bar pct={pct(used + rest)} mark={rest ? pct(used) : undefined} label="{sizeOf(used + rest)} of {sizeOf(size)} memory in use" /></div>{/if}
    {/snippet}
    {#snippet way()}
      <div class="acts">
        {#if more}
          {#if grow.href}<a class="b p" href={grow.href} target="_blank" rel="noopener">Add a machine<Icon name="out" size={14} /></a>
          {:else}<button type="button" class="b p" onclick={() => grow.start(more)}>Add a machine</button>{/if}
        {/if}
        {@render later()}
      </div>
      {#if more}<p class="cost">{machineFor(more)}</p>{/if}
      {#each others as w (w.operation + w.target)}
        {@const p = parts(w)}
        <p class="cost">Or make room: {#if page(w)}<a class="lk" href={page(w)}>{p.does}</a>{:else}<button type="button" class="lk" disabled={d.busy === w.target} onclick={() => off(w)}>{p.does}</button>{/if}. {p.then}</p>
        {#if w.target && d.tried[w.target]}<Failure error={d.tried[w.target]!.error} doing="making room" onretry={d.tried[w.target]!.again} />{/if}
      {/each}
    {/snippet}
  </Message>
{/if}

<style>
  .br {
    margin: 6px 0 2px;
  }
  .b {
    gap: 6px;
  }
  .cost {
    font-size: var(--t-sm);
  }
</style>
