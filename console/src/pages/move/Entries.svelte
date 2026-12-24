<script lang="ts">
  // The entries at the company's domain (E-960), as the form at its provider
  // asks for them, each with a copy button and whether the world sees it
  // yet. Who has never done this walks through it with the agent.
  import Icon from "../../ds/Icon.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { entryName, entryNote, type Entry, type Move } from "../../lib/switchover";
  import Copy from "../guide/Copy.svelte";

  let { m, entries }: { m: Move; entries: Entry[] } = $props();
  const open = $derived(entries.filter((e) => !e.set));
</script>

<ul>
  {#each entries as e (e.type + e.name)}
    <li class:set={e.set}>
      {#if e.set}
        <span class="ok"><Icon name="check" size={14} /></span><span class="t"><b>{e.type} {entryName(e.name, m.domain ?? "")}</b><small>is there</small></span>
      {:else}
        <div class="g">
          <div class="ty"><span class="cap2">Type</span><b>{e.type}</b></div>
          <Copy box label="Name" value={entryName(e.name, m.domain ?? "")} />
          <Copy box label={e.type === "MX" ? "Value, with priority 10" : "Value"} value={e.type === "MX" ? e.value.replace(/^\d+\s+/, "") : e.value} />
        </div>
        {#if entryNote(e, m.title)}<p class="small">{entryNote(e, m.title)}</p>{/if}
      {/if}
    </li>
  {/each}
</ul>
{#if open.length}
  <Notice kind="wait">I look every minute and see it by myself. It can take the internet up to an hour.</Notice>
  {#if ask.can && ask.brain}<div class="act"><button type="button" class="b" onclick={() => ask.open(`I have never changed the entries of a domain. Where do I do that for ${m.domain}, and what exactly do I enter?`, `the entries of ${m.domain} for the move from ${m.title}`, true)}><Icon name="chat" size={14} />I have never done this</button></div>{/if}
{/if}

<style>
  ul {
    display: grid;
    gap: var(--s3);
    margin: 0 0 var(--s4);
    padding: 0;
    list-style: none;
  }
  .g {
    display: grid;
    grid-template-columns: 76px minmax(0, 0.8fr) minmax(0, 1.4fr);
    gap: 8px;
  }
  .g :global(.box) {
    align-content: start;
  }
  .ty {
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .ty b {
    display: block;
    margin-top: 8px;
    font-weight: 600;
  }
  li .small {
    margin: 6px 4px 0;
  }
  .set {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: var(--t-sm);
  }
  .ok {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--ok);
  }
  .t b {
    margin-right: 6px;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .t small {
    color: var(--mute);
  }
  .act {
    margin-top: var(--s3);
  }
  @container sec (max-width: 620px) {
    .g {
      grid-template-columns: minmax(0, 1fr);
    }
    .ty {
      display: flex;
      gap: 8px;
    }
    .ty b {
      margin: 0;
    }
  }
</style>
