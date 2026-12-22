<script lang="ts">
  // The way through the first setup (E-652): a stop per step, light on what
  // is done; each one opens, a done one on the page where it lives.
  import { WORDS, type Step, type StepId } from "../../lib/setup";
  import Icon from "../../ds/Icon.svelte";
  import Wires from "../../ds/viz/Wires.svelte";

  let { steps, at, onpick }: { steps: Step[]; at?: StepId; onpick: (id: StepId) => void } = $props();
  const MARK = { done: "check", later: "clock", skipped: "x", open: undefined } as const;
  const SAYS = { done: "done", later: "put off", skipped: "left out", open: "open" } as const;
</script>

<nav aria-label="The steps of the setup">
  <Wires wires={steps.slice(1).map((s, i) => ({ from: steps[i]!.id, to: s.id, state: steps[i]!.state === "done" ? "works" : "rest" }))} />
  <ol>
    {#each steps as s (s.id)}
      {@const w = WORDS[s.id]}
      <li class={s.state} class:now={s.id === at}>
        <svelte:element
          this={s.state === "done" ? "a" : "button"}
          role={s.state === "done" ? "link" : "button"}
          type={s.state === "done" ? undefined : "button"}
          href={s.state === "done" ? w.page : undefined}
          aria-current={s.id === at ? "step" : undefined}
          aria-label="{w.title}, {SAYS[s.state]}"
          onclick={s.state === "done" ? undefined : () => onpick(s.id)}
        >
          <span class="n" data-at={s.id}><Icon name={MARK[s.state] ?? w.icon} size={18} /></span>
          <b>{w.title}</b>
        </svelte:element>
      </li>
    {/each}
  </ol>
</nav>

<style>
  nav {
    position: relative;
    padding: 0 var(--pad);
  }
  ol {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
  }
  li > :global(*) {
    width: 100%;
    display: grid;
    justify-items: center;
    gap: 8px;
    padding: 8px 0;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--mute);
    font: inherit;
    font-size: var(--t-sm);
    text-decoration: none;
    cursor: pointer;
  }
  .n {
    width: 44px;
    height: 44px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--surface);
    color: var(--mute);
    transition: background var(--d2) var(--ease), color var(--d2) var(--ease), scale var(--d3) var(--ease);
  }
  li b {
    font-weight: 500;
  }
  li:hover .n {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .done .n {
    background: var(--ink);
    color: var(--bg-page);
  }
  .now:not(.done) .n {
    color: var(--ink);
  }
  .now .n {
    box-shadow: inset 0 0 0 2px var(--ink);
    scale: 1.12;
  }
  .now b {
    font-weight: 600;
    color: var(--ink);
  }
  @media (max-width: 720px) {
    nav {
      padding: 0 var(--s2);
    }
    .n {
      width: 36px;
      height: 36px;
    }
    li > :global(*) {
      font-size: var(--t-cap);
    }
  }
</style>
