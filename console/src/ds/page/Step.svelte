<script lang="ts">
  // One step of a thing done in steps (E-577), joined to the next by a
  // line: what is done carries a check, what is next stands dark, what
  // comes later waits in grey. Put several into an <ol class="steps">.
  import type { Snippet } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { n, title, note = "", state, always = false, onopen, children }: { n: number; title: string; note?: string; state: "done" | "now" | "later"; /** Show what a later step holds too, such as a plan's commands. */ always?: boolean; /** Only its title, which opens it. */ onopen?: () => void; children?: Snippet } = $props();
</script>

<li class="step {state}" aria-current={state === "now" ? "step" : undefined}>
  <span class="sn" aria-hidden="true">{#if state === "done"}<Icon name="check" size={14} />{:else}{n}{/if}</span>
  <div class="sb">
    {#if onopen}<b><button type="button" onclick={onopen}>{title}</button></b>{:else}<b>{title}</b>{/if}
    {#if note && !onopen}<small>{note}</small>{/if}
    {#if children && !onopen && (state !== "later" || always)}<div class="sc">{@render children()}</div>{/if}
  </div>
</li>

<style>
  .step {
    position: relative;
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr);
    gap: 14px;
    padding-bottom: var(--s5);
    list-style: none;
  }
  .step:last-child {
    padding-bottom: 0;
  }
  .step:not(:last-child)::before {
    content: "";
    position: absolute;
    left: 13.25px;
    top: 32px;
    bottom: 4px;
    width: 1.5px;
    background: var(--line);
    transform-origin: 50% 0;
  }
  .step.done:not(:last-child)::before {
    background: var(--ink);
  }
  .sn {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    color: var(--mute);
    box-shadow: inset 0 0 0 1.5px var(--line);
    transition: background var(--d2) var(--ease), color var(--d2) var(--ease);
  }
  .now .sn {
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: none;
  }
  .done .sn {
    color: var(--ink);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .sb {
    min-width: 0;
    padding-top: 3px;
  }
  .sb > b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.35;
  }
  .sb button {
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    letter-spacing: inherit;
    text-align: left;
    cursor: pointer;
  }
  .sb button:hover {
    color: var(--ink);
  }
  .later .sb > b {
    color: var(--mute);
    font-weight: 500;
  }
  .sb > small {
    display: block;
    margin-top: 3px;
    max-width: 60ch;
    font-size: var(--t-sm);
    line-height: 1.4;
    color: var(--mute);
    text-wrap: pretty;
  }
  .sc {
    margin-top: var(--s4);
  }
  .sc:not(:has(> *)) {
    display: none;
  }
  @media (prefers-reduced-motion: no-preference) {
    .step.done:not(:last-child)::before {
      animation: growy 0.4s var(--ease) both;
    }
    .sc {
      animation: popin 0.35s var(--ease) backwards;
    }
  }
</style>
