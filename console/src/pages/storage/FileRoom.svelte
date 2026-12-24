<script lang="ts">
  // The room for the files the apps keep in the shared storage (E-642): how
  // full it is, which app keeps how much, and for admins how large it may
  // get. It sizes itself; a size of one's own is the exception.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { sizeOf as big } from "../../lib/room";
  import { machineName } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Stepper from "../../ds/page/Stepper.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import { fileFill, fileSteps, nextStep } from "./storage";

  type S = components["schemas"];
  let { room, apps, admin, onchanged }: { room: S["FileRoom"]; apps: S["App"][]; admin: boolean; onchanged: () => Promise<void> } = $props();

  const fill = $derived(fileFill(room));
  const keeps = $derived(room.apps.filter((a) => a.bytes > 0));
  const byName = $derived(new Map(apps.map((a) => [a.name, a])));

  let editing = $state(false);
  let by = $state<"auto" | "own">("auto");
  let size = $state(0);
  let doing = $state(false);
  let error = $state<unknown>(null);
  const steps = $derived(fileSteps(room.max));
  function edit() {
    by = room.own ? "own" : "auto";
    size = room.limit;
    error = null;
    editing = true;
  }
  async function save() {
    doing = true;
    error = null;
    try {
      must(await api.PUT("/v0/storage/files", { body: { limit: by === "auto" ? 0 : Math.min(Math.round(size), room.max) } }));
      await onchanged();
      editing = false;
    } catch (e) {
      error = e;
    } finally {
      doing = false;
    }
  }
  const picked = $derived(by === "auto" ? room.auto : size);
</script>

<div class="ds-b first"><b>{big(room.used)} of {big(room.limit)}</b><span>{fill.text}</span></div>
<Bar pct={fill.pct} warn={fill.warn} label="{fill.pct} % of the room for files is used" />

<section class="blk">
  <h3 class="cap2">How large it may get</h3>
  <Row icon="files" title={big(room.limit)} note={room.own ? "set by an admin" : room.plan ? "included in your plan" : `sized by itself: half of the disk of ${machineName(room.machine)}`}>
    {#snippet trail()}{#if admin && !editing}<button class="b" onclick={edit}>Change</button>{/if}{/snippet}
  </Row>
  {#if editing}
    <div class="pline0">
      <span class="cap2">Size</span>
      <Seg bind:value={by} options={[["auto", "Automatic"], ["own", "My own"]]} label="Who sizes the room for files" />
    </div>
    {#if by === "own"}
      <div class="pline0">
        <span class="cap2">At most {big(room.max)}</span>
        <Stepper value={big(size)} label="Room for files" down={() => (size = nextStep(steps, size, -1))} up={() => (size = nextStep(steps, size, 1))} min={size <= steps[0]!} max={size >= steps.at(-1)!} />
      </div>
    {/if}
    <p class="hint">
      {#if picked < room.used}Your apps already keep {big(room.used)}. Nothing is deleted, but they save nothing new until it fits again.
      {:else if by === "auto"}I recommend this: {big(room.auto)}{room.plan ? ", what your plan includes" : ", and it grows when the disk does"}. The rest stays free for databases and the system.
      {:else}Leaves {big(Math.max(0, room.disk - size))} of the disk for databases and the system. It takes room only as files come in.{/if}
    </p>
    <div class="pact"><button class="b p" disabled={doing} onclick={save}>Save</button><button class="b" onclick={() => (editing = false)}>Cancel</button></div>
    {#if error}<Failure {error} doing="changing the room for files" onretry={save} />{/if}
  {/if}
</section>

{#if keeps.length}
  <section class="blk">
    <h3 class="cap2">Which apps keep files here</h3>
    {#each keeps as k (k.app)}
      {@const a = byName.get(k.app)}
      <Row title={a?.title || k.app} note={a ? "" : "removed, its files are still here"} href={a ? `/apps/${encodeURIComponent(k.app)}` : undefined}>
        {#snippet lead()}{#if a}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={32} />{:else}<span class="mt neu"><Icon name="files" /></span>{/if}{/snippet}
        {#snippet trail()}<b class="num">{big(k.bytes)}</b>{/snippet}
      </Row>
    {/each}
  </section>
{/if}

<style>
  .blk {
    margin-top: var(--s6);
  }
  .num {
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
  }
  .hint {
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--mute);
  }
</style>
