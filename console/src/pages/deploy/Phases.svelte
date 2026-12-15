<script lang="ts">
  // A deploy's phases as connected stations (E-410): from what was given to
  // the running app, each with where it stands. The one at work carries the
  // agent's gradient, the one that waits for the person the red dot. A
  // click opens what happened in it, one level deeper.
  import type { Phase, PhaseKey } from "../../lib/deploy";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";

  let { phases, lasted, onopen }: { phases: Phase[]; lasted: (k: PhaseKey) => string; onopen: (k: PhaseKey) => void } = $props();

  const ICON: Record<PhaseKey, IconName> = { read: "cloud", understand: "search", prepare: "tools", try: "copy", install: "apps", check: "eye", run: "go" };
  const WORD: Record<Phase["state"], string> = { done: "", live: "now", you: "waits for you", failed: "failed", stopped: "cancelled", todo: "", skipped: "not needed" };
  const note = (p: Phase) => WORD[p.state] || (p.state === "done" ? lasted(p.key) || "done" : "");
</script>

<ol class="phs" aria-label="Phases">
  {#each phases as p, i (p.key)}
    {#if i}<li class="pa" class:on={p.state !== "todo" && p.state !== "skipped"} aria-hidden="true"></li>{/if}
    <li class="pn {p.state}" class:agent={p.state === "live" && p.agent}>
      <button type="button" onclick={() => onopen(p.key)} aria-label="{p.title}: {note(p) || 'to come'}. Open what happens in it">
        <span class="pi">{#if p.state === "done"}<Icon name="check" />{:else if p.state === "failed" || p.state === "stopped"}<Icon name="x" />{:else}<Icon name={ICON[p.key]} />{/if}{#if p.state === "you"}<i class="pd"></i>{/if}</span>
        <b>{p.title}</b>
        <small>{note(p)}</small>
      </button>
    </li>
  {/each}
</ol>

<style>
  .phs {
    display: flex;
    align-items: flex-start;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .pn {
    flex: 1 1 0;
    min-width: 0;
  }
  .pn button {
    width: 100%;
    display: grid;
    justify-items: center;
    gap: 2px;
    padding: 4px 2px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
    outline: 0;
    text-align: center;
  }
  .pn button:hover .pi,
  .pn button:focus-visible .pi {
    box-shadow: 0 0 0 4px var(--tint2);
  }
  .pi {
    position: relative;
    width: 40px;
    height: 40px;
    margin-bottom: 8px;
    border-radius: var(--r-md);
    display: grid;
    place-items: center;
    background: var(--bg-page);
    color: var(--mute);
    transition: box-shadow var(--d1) var(--ease);
  }
  .pi :global(svg) {
    width: 18px;
    height: 18px;
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--mute);
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  small {
    min-height: 1.35em;
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  .done .pi {
    background: var(--ink);
    color: var(--bg-page);
  }
  .done b,
  .live b,
  .you b,
  .failed b {
    color: var(--ink);
  }
  .live .pi {
    background: var(--ink);
    color: var(--bg-page);
  }
  .live.agent .pi {
    background: linear-gradient(var(--surface), var(--surface)) padding-box, var(--grad) border-box;
    border: 2px solid transparent;
    color: var(--ink);
  }
  .live.agent small {
    background: var(--grad);
    background-clip: text;
    color: transparent;
    font-weight: 600;
  }
  .you .pi {
    background: var(--surface);
    color: var(--ink);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .you small,
  .failed small {
    color: var(--bad);
    font-weight: 600;
  }
  .pd {
    position: absolute;
    top: -3px;
    right: -3px;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--bad);
    box-shadow: 0 0 0 2px var(--surface);
  }
  .failed .pi {
    background: var(--bad);
    color: #fff;
  }
  .stopped .pi {
    background: var(--hl);
    color: var(--ink);
  }
  .skipped .pi {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--hl);
  }
  .pa {
    flex: 0 1 40px;
    min-width: 8px;
    height: 1.5px;
    margin-top: 24px;
    background: var(--hl);
  }
  .pa.on {
    background: var(--ink);
  }
  @container sec (max-width: 560px) {
    .phs {
      flex-direction: column;
      align-items: stretch;
    }
    .pn button {
      grid-template-columns: 32px minmax(0, 1fr) auto;
      justify-items: start;
      align-items: center;
      gap: 12px;
      text-align: left;
      padding: 0;
    }
    .pi {
      width: 32px;
      height: 32px;
      margin: 0;
    }
    .pi :global(svg) {
      width: 15px;
      height: 15px;
    }
    small {
      min-height: 0;
    }
    .pa {
      flex: none;
      width: 1.5px;
      height: 12px;
      margin: 2px 0 2px 15.25px;
    }
  }
</style>
