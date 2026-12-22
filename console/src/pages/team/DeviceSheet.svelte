<script lang="ts">
  // One computer (E-623): its picture, what it needs with the way to do it,
  // what it told, and the way out of the list.
  import { api, must } from "../../lib/api/client";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Laptop from "../../ds/viz/Laptop.svelte";
  import { mailTo, makeOf, signs, systemOf, titleOf, type Device } from "./devices";

  let { d, mine, who, email, removeCommand, removable, onclose, onremoved }: { d: Device; /** Read as its own person, not as who oversees all. */ mine: boolean; who: string; email?: string; removeCommand: string; removable: boolean; onclose: () => void; onremoved: () => void } = $props();

  const says = $derived(
    d.state === "waiting" ? "It joined; its first report comes within a minute." :
    d.state === "quiet" ? `It has not reported since ${ago(d.seen)}. It may be switched off, or no longer in use.` :
    d.state === "unknown" ? "Nothing to do. It could not tell everything about itself." :
    d.issues.length ? "" : "All is well: encrypted, up to date and with room left.",
  );
  const facts = $derived(([["Person", who], ["Model", makeOf(d)], ["Serial number", d.serial], ["System", systemOf(d)], ["Last update", d.updated && ago(d.updated)], ["Last heard", d.state === "waiting" ? "" : ago(d.seen)], ["Joined", ago(d.joined)]] as [string, string | undefined][]).filter((f): f is [string, string] => !!f[1]));

  let sure = $state(false);
  let busy = $state(false);
  let failed = $state<unknown>(null);
  async function remove() {
    busy = true;
    failed = null;
    try {
      const at = { params: { path: { id: d.id } } };
      must(mine ? await api.DELETE("/v0/me/devices/{id}", at) : await api.DELETE("/v0/devices/{id}", at));
      onremoved();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
</script>

<Sheet title={titleOf(d)} icon="desktop" mid {onclose}>
  <div class="pic"><Laptop state={d.state} os={d.os} size={200} /></div>
  {#if says}<p class="says">{says}</p>{/if}
  {#each d.issues as i (i.key)}<Row title={i.say} note={i.do}>{#snippet lead()}<span class="mt" style="--c:var(--warn)"><Icon name="warn" /></span>{/snippet}</Row>{/each}
  {#if d.issues.length && email && !mine}
    <div class="act"><a class="b p" href={mailTo(d, email, who.split(/\s+/)[0]!)}><Icon name="mail" size={14} />Write to {who.split(/\s+/)[0]}</a></div>
  {/if}

  {#if d.state !== "waiting"}
    <ul class="signs">
      {#each signs(d) as s (s.key)}<li class={s.tone}><Icon name={s.icon} size={18} /><b>{s.label}</b><small>{s.say}</small></li>{/each}
    </ul>
  {/if}
  <Tech cells={facts} />

  {#if removable}
    <h3 class="sh">No longer in use?</h3>
    {#if sure}
      <p class="says">It leaves the list and what it told is deleted. To take the reporting off the computer too, run this on it:</p>
      <code>{removeCommand}</code>
      <div class="act"><button class="b warn" disabled={busy} onclick={remove}>Remove it</button><button class="b" onclick={() => (sure = false)}>Keep it</button></div>
      {#if failed}<div class="act"><Failure error={failed} doing="removing the computer" onretry={remove} /></div>{/if}
    {:else}
      <button class="b" onclick={() => (sure = true)}><Icon name="out" size={14} />Remove this computer</button>
    {/if}
  {/if}
</Sheet>

<style>
  .pic {
    display: grid;
    justify-items: center;
    margin-bottom: var(--s4);
    padding: var(--s5) var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: var(--s3);
  }
  .signs {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
    margin: var(--s4) 0;
    padding: 0;
    list-style: none;
  }
  .signs li {
    display: grid;
    align-content: start;
    gap: 2px;
    padding: 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--mute);
  }
  .signs b {
    margin-top: 6px;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--ink);
  }
  .signs small {
    font-size: var(--t-cap);
    line-height: 1.35;
  }
  .signs .ok :global(svg) {
    color: var(--ok);
  }
  .signs .warn :global(svg) {
    color: var(--warn);
  }
  .sh {
    margin: var(--s5) 0 var(--s2);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  code {
    display: block;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-family: var(--font-mono);
    font-size: var(--t-cap);
    overflow-wrap: anywhere;
  }
</style>
