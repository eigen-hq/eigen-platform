<script lang="ts">
  // "From now on, let calls like this run by themselves" on a call or tool
  // step of a plan (E-608), as a command's on its change (E-531): the call
  // part by part, each part that may differ a press away, and what the rule
  // then allows, what it never allows and that each run is backed up first
  // (E-618, E-614). Pinned by default: only what the admin opens may differ;
  // alike steps of the plan come with the parts they differ in open.
  import Icon from "@cell/ui/Icon.svelte";
  import { callParts, type PlanStep } from "./proposal";

  let { st, title, on = $bindable(false), open = $bindable([]), busy = false }: { st: PlanStep; title: string; on?: boolean; open?: string[]; busy?: boolean } = $props();

  const parts = $derived(callParts(st));
  const openable = $derived(st.offer?.openable ?? []);
  const covers = $derived(st.offer?.covers ?? []);
  const toggle = (place: string) => (open = open.includes(place) ? open.filter((p) => p !== place) : [...open, place]);
  const list = (ws: string[]) => new Intl.ListFormat("en", { type: "conjunction" }).format(ws);
  const allows = $derived(
    open.length
      ? `Any name or number in place of ${list(parts.filter((p) => open.includes(p.place)).map((p) => p.value))}; the rest exactly as here.`
      : "Exactly this call again. Press a part to let it differ.",
  );
</script>

<div class="cr">
  <label class="tick"
    ><input type="checkbox" bind:checked={on} disabled={busy} /><span>{covers.length ? "From now on, let calls like these run in" : "From now on, let calls like this run in"} {title} without asking{#if covers.length}
        <span class="n">this step and {covers.length > 1 ? "steps" : "step"} {list(covers.map(String))}</span>{/if}</span
    ></label
  >
  {#if on}
    <div class="parts" role="group" aria-label="Parts that may differ">
      {#each parts as p (p.place)}
        {#if p.pre}<span class="k">{p.pre}</span>{/if}
        {#if openable.includes(p.place)}
          <button type="button" class="part" class:open={open.includes(p.place)} aria-pressed={open.includes(p.place)} aria-label={open.includes(p.place) ? `any value in place of ${p.value}` : `${p.value}, stays`} disabled={busy} onclick={() => toggle(p.place)}>{open.includes(p.place) ? "any" : p.value}</button>
        {:else}
          <code>{p.value}</code>
        {/if}
      {/each}
    </div>
    <ul class="facts" aria-live="polite">
      <li><Icon name="check" size={13} /><span>{allows}</span></li>
      <li><Icon name="backup" size={13} /><span>{title} is backed up before each run; the change log lists every one.</span></li>
      <li><Icon name="x" size={13} /><span>Never another call: no other method, address or field, no link or mail address, nothing that deletes.</span></li>
    </ul>
    <small>You vouch such calls give nobody more rights and move no money: the platform cannot see that in a call.</small>
  {/if}
</div>

<style>
  .cr {
    display: grid;
    gap: 6px;
    margin: 4px 0 2px;
  }
  .tick {
    display: grid;
    grid-template-columns: auto 1fr;
    align-items: baseline;
    gap: 8px;
    font-size: var(--t-cap);
    color: var(--t2);
  }
  .n {
    font-size: var(--t-cap);
    color: var(--mute);
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 0 8px;
    margin-left: 4px;
    white-space: nowrap;
  }
  .parts {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 6px;
    align-items: center;
    font-family: var(--font-mono, ui-monospace, monospace);
    font-size: var(--t-cap);
  }
  .parts code {
    overflow-wrap: anywhere;
  }
  .k {
    color: var(--mute);
  }
  .part {
    font: inherit;
    border: 1px solid var(--line);
    border-radius: var(--r-sm);
    background: var(--bg-page);
    padding: 2px 8px;
    overflow-wrap: anywhere;
  }
  .part:hover {
    border-color: var(--ink);
  }
  .part.open {
    color: var(--warn-ink);
    border-color: color-mix(in oklch, var(--warn) 55%, transparent);
  }
  .facts {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 3px;
    font-size: var(--t-cap);
    color: var(--t2);
  }
  .facts li {
    display: flex;
    gap: 6px;
    align-items: baseline;
  }
  .facts li :global(svg) {
    flex: none;
    translate: 0 2px;
    color: var(--mute);
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
