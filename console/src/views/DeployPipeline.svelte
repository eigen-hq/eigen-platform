<script lang="ts">
  // A deploy's phases in a row, connected (E-409): what ran, what runs now,
  // what waits for a person, what failed and what comes. Each is a tab: a
  // click (or the arrow keys) shows what happens in it below. Only the line
  // into a live phase moves: the agent's colors when the packer works, a
  // quiet dash when the platform does.
  import type { Phase, PhaseKey } from "../lib/deploy";
  import Icon from "../lib/ui/Icon.svelte";
  import type { IconName } from "../lib/ui/icons";

  let { phases, selected, onselect, id }: { phases: Phase[]; selected: PhaseKey; onselect: (k: PhaseKey) => void; id: string } = $props();

  const ICON: Record<PhaseKey, IconName> = { read: "download", understand: "search", prepare: "spark", install: "box", check: "pulse", run: "check" };
  const said = (p: Phase): string => {
    switch (p.state) {
      case "done":
        return p.runs > 1 ? `done, ran ${p.runs} times` : "done";
      case "live":
        return p.key === "prepare" ? "the packer works" : "working";
      case "you":
        return "waits for you";
      case "failed":
        return "failed";
      case "stopped":
        return "cancelled";
      case "skipped":
        return "not needed";
      default:
        return p.runs ? `ran ${p.runs === 1 ? "once" : `${p.runs} times`}${over ? "" : ", again next"}` : over ? "not reached" : "to come";
    }
  };
  // The deploy ended before its end: nothing comes next.
  const over = $derived(phases.some((p) => p.state === "failed" || p.state === "stopped"));
  // A phase the deploy reached: the line up to it is drawn.
  const reached = (p: Phase | undefined) => !!p && p.state !== "todo" && p.state !== "skipped";

  function key(e: KeyboardEvent, i: number) {
    const j = e.key === "ArrowRight" ? i + 1 : e.key === "ArrowLeft" ? i - 1 : e.key === "Home" ? 0 : e.key === "End" ? phases.length - 1 : -1;
    const p = phases[j];
    if (!p) return;
    e.preventDefault();
    onselect(p.key);
    document.getElementById(`${id}-tab-${p.key}`)?.focus();
  }
</script>

<ol class="pipe" role="tablist" aria-label="Phases of the deploy">
  {#each phases as p, i (p.key)}
    {@const next = phases[i + 1]}
    <li role="presentation" class={p.state} class:agent={p.key === "prepare"}>
      <span class="line l" class:on={reached(p)} class:live={p.state === "live"} aria-hidden="true"></span>
      <span class="line r" class:on={reached(next)} class:live={next?.state === "live"} class:agent-next={next?.key === "prepare"} aria-hidden="true"></span>
      <button
        type="button"
        role="tab"
        id="{id}-tab-{p.key}"
        aria-selected={selected === p.key}
        aria-controls="{id}-panel"
        tabindex={selected === p.key ? 0 : -1}
        class:sel={selected === p.key}
        onclick={() => onselect(p.key)}
        onkeydown={(e) => key(e, i)}
      >
        <span class="dot" aria-hidden="true">
          {#if p.state === "live" && p.key === "prepare"}<span class="ring-spin"></span>{/if}
          <span class="face">
            {#if p.state === "done"}<Icon name="check" size={14} stroke={2.4} />
            {:else if p.state === "failed"}<Icon name="alert" size={14} stroke={2.2} />
            {:else if p.state === "stopped"}<Icon name="x" size={13} stroke={2.2} />
            {:else if p.state === "you"}<Icon name="user" size={14} stroke={2.2} />
            {:else}<Icon name={ICON[p.key]} size={14} stroke={2} />{/if}
          </span>
        </span>
        <span class="tl">{p.title}</span>
        <span class="st" class:shimmer={p.state === "live"}>{said(p)}</span>
      </button>
    </li>
  {/each}
</ol>

<style>
  .pipe {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    display: flex;
    justify-content: center;
  }
  /* The rail: two halves per phase, at the height of the dot's middle. */
  .line {
    position: absolute;
    top: 25px;
    height: 2px;
    width: calc(50% - 20px);
    background: var(--color-line);
    border-radius: 1px;
  }
  .line.l {
    left: 0;
  }
  .line.r {
    right: 0;
  }
  li:first-child .line.l,
  li:last-child .line.r {
    display: none;
  }
  .line.on {
    background: var(--color-ink);
    opacity: 0.55;
  }
  /* Into a live phase the line moves: agent colors for the packer, a quiet dash for the platform. */
  .line.l.live,
  .line.r.live {
    opacity: 1;
    background: repeating-linear-gradient(90deg, var(--color-ink) 0 6px, transparent 6px 12px);
    background-size: 24px 2px;
    animation: dash 0.9s linear infinite;
  }
  .agent .line.l.live,
  .line.r.live.agent-next {
    background: linear-gradient(90deg in oklch, var(--color-agent), var(--color-warn), var(--color-agent));
    background-size: 200% 100%;
    animation: flow 2.8s linear infinite;
  }
  button {
    position: relative;
    z-index: 1;
    display: grid;
    justify-items: center;
    gap: 3px;
    width: 100%;
    max-width: 150px;
    padding: 6px 4px 10px;
    border: 0;
    border-radius: var(--radius-box);
    background: none;
    color: inherit;
    text-align: center;
  }
  button:hover .tl {
    color: var(--color-ink);
  }
  button:focus-visible {
    outline: 2px solid var(--color-agent);
    outline-offset: 2px;
  }
  .dot {
    position: relative;
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    margin-bottom: 6px;
    border-radius: 50%;
    overflow: hidden;
    isolation: isolate;
  }
  .face {
    position: relative;
    z-index: 1;
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    background: var(--color-bg);
    border: 1.5px solid var(--color-line-strong);
    color: var(--color-muted);
    transition:
      background-color 0.16s ease,
      border-color 0.16s ease;
  }
  .done .face {
    background: var(--color-ink);
    border-color: var(--color-ink);
    color: var(--color-on-ink);
  }
  .live .face {
    border-color: var(--color-ink);
    color: var(--color-ink);
  }
  .agent.live .face {
    border-color: transparent;
    background: var(--color-agent-tile);
    color: var(--color-agent-ink);
  }
  .you .face {
    background: var(--color-surface);
    border: 2px solid var(--color-ink);
    color: var(--color-ink);
  }
  .failed .face {
    background: var(--color-warn-bg);
    border-color: var(--color-warn-edge);
    color: var(--color-warn-ink);
  }
  .stopped .face {
    background: var(--color-tile);
    color: var(--color-text);
  }
  .skipped .face {
    border-style: dashed;
    opacity: 0.7;
  }
  .tl {
    font-size: 13.5px;
    font-weight: 600;
    color: var(--color-text);
  }
  .done .tl,
  .live .tl,
  .you .tl,
  .failed .tl {
    color: var(--color-ink);
  }
  .st {
    font-size: 12px;
    color: var(--color-muted);
  }
  .failed .st {
    color: var(--color-warn-ink);
  }
  .you .st {
    color: var(--color-ink);
    font-weight: 500;
  }
  /* The phase shown below: a bar under it, as a tab. */
  .sel::after {
    content: "";
    position: absolute;
    left: 50%;
    bottom: -1px;
    width: 28px;
    height: 3px;
    margin-left: -14px;
    border-radius: 2px;
    background: var(--color-ink);
  }
  .sel .face {
    box-shadow: 0 0 0 4px var(--color-tile);
  }
  @keyframes dash {
    to {
      background-position: 24px 0;
    }
  }
  @media (max-width: 720px) {
    .pipe {
      grid-template-columns: minmax(0, 1fr);
      gap: 2px;
    }
    li {
      justify-content: stretch;
    }
    button {
      grid-template-columns: auto 1fr auto;
      justify-items: start;
      align-items: center;
      gap: 12px;
      max-width: none;
      padding: 6px 8px;
      text-align: left;
    }
    .dot {
      width: 32px;
      height: 32px;
      margin: 0;
    }
    .face {
      width: 28px;
      height: 28px;
    }
    .line {
      display: none;
    }
    .sel {
      background: var(--color-tile);
    }
    .sel::after {
      display: none;
    }
    .sel .face {
      box-shadow: none;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .line.live,
    .line.l.live,
    .line.r.live {
      animation: none;
    }
  }
</style>
