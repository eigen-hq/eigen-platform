<script lang="ts">
  // One install as a journey (E-410): the app rides along the line from
  // where it comes from to the running app. Each station shows what happens
  // there and how long it took; the one at work carries the agent's
  // gradient, the one that waits for the person the red dot, a failed one
  // cuts the line. A tap opens what happened in it.
  import type { Phase, PhaseKey } from "../../lib/deploy";
  import type { Mark as M } from "../../lib/logos";
  import Mark from "../../lib/ui/Mark.svelte";
  import AppIcon, { type AppState } from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import Mascot from "../../ds/Mascot.svelte";

  let {
    title,
    logo,
    tile,
    phases,
    from,
    parts = [],
    lasted,
    onopen,
  }: {
    title: string;
    logo?: M;
    tile: AppState;
    phases: Phase[];
    /** The logo of where it comes from. */
    from?: M;
    /** The logos of what was found in it. */
    parts?: M[];
    lasted: (k: PhaseKey) => string;
    onopen: (k: PhaseKey) => void;
  } = $props();

  const ICON: Record<PhaseKey, IconName> = { read: "cloud", understand: "search", prepare: "tools", try: "copy", install: "lock", check: "eye", run: "globe" };
  const WORD: Record<Phase["state"], string> = { done: "", live: "now", you: "waits for you", failed: "failed", stopped: "cancelled", todo: "", skipped: "not needed" };
  const note = (p: Phase) => WORD[p.state] || (p.state === "done" ? lasted(p.key) : "");
  // Where the app stands: the station that works, waits or broke, else the last that is done.
  const at = $derived.by(() => {
    const i = phases.findIndex((p) => ["live", "you", "failed", "stopped"].includes(p.state));
    return i < 0 ? phases.findLastIndex((p) => p.state === "done") : i;
  });
</script>

<div class="way" style:--n={phases.length} style:--at={Math.max(at, 0)}>
  <span class="ride"><AppIcon {title} mark={logo} state={tile} size={64} /><i></i></span>
  <ol aria-label="The way of {title}">
    {#each phases as p, i (p.key)}
      <li class={p.state} class:agent={p.state === "live"} class:here={i === at} aria-current={i === at ? "step" : undefined}>
        <button type="button" onclick={() => onopen(p.key)} aria-label="{p.title}: {note(p) || (p.state === 'done' ? 'done' : 'to come')}. Open what happens in it">
          <span class="st">
            {#if p.state === "failed" || p.state === "stopped"}<Icon name="x" size={20} />
            {:else if p.key === "prepare" && p.state === "live"}<Mascot mood="think" size={30} />
            {:else if p.key === "read" && from}<Mark mark={from} size={20} />
            {:else if p.key === "understand" && parts.length && p.state === "done"}<span class="pts" class:one={parts.length === 1}>{#each parts.slice(0, 4) as m, j (j)}<Mark mark={m} size={parts.length === 1 ? 20 : 13} />{/each}</span>
            {:else}<Icon name={ICON[p.key]} size={20} />{/if}
            {#if p.state === "done"}<i class="ok"><Icon name="check" size={10} /></i>{/if}
            {#if p.state === "you"}<i class="dot"></i>{/if}
          </span>
          <b>{p.title}</b>
          <small>{note(p)}</small>
        </button>
      </li>
    {/each}
  </ol>
</div>

<style>
  .way {
    position: relative;
    padding-top: 84px;
  }
  /* The app itself, above the station it is at. */
  .ride {
    position: absolute;
    top: 0;
    left: calc((var(--at) + 0.5) / var(--n) * 100%);
    display: grid;
    justify-items: center;
    translate: -50% 0;
    transition: left 0.9s var(--ease);
  }
  .ride > i {
    width: 1.5px;
    height: 12px;
    margin-top: 4px;
    background: var(--ink);
  }
  ol {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    min-width: 0;
  }
  li + li::before {
    content: "";
    position: absolute;
    top: 25px;
    left: calc(-50% + 34px);
    right: calc(50% + 34px);
    height: 2px;
    background: var(--line);
    transform-origin: 0 50%;
  }
  li + li:is(.done, .live, .you, .failed, .stopped)::before {
    background: var(--ink);
  }
  li.failed::before,
  li.stopped::before {
    background: repeating-linear-gradient(90deg, var(--bad) 0 4px, transparent 4px 9px) !important;
  }
  li.agent::before {
    background: linear-gradient(90deg in oklch, var(--ink), var(--g2), var(--g3)) !important;
  }
  button {
    width: 100%;
    display: grid;
    justify-items: center;
    gap: 2px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--mute);
    font: inherit;
    cursor: pointer;
    outline: 0;
    text-align: center;
  }
  .st {
    position: relative;
    display: grid;
    place-items: center;
    width: 52px;
    height: 52px;
    margin-bottom: 8px;
    border-radius: 50%;
    border: 2px solid transparent;
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--line);
    transition: scale var(--d1) var(--ease);
  }
  button:hover .st,
  button:focus-visible .st {
    scale: 1.08;
  }
  button:focus-visible .st {
    outline: 2px solid var(--ink);
    outline-offset: 3px;
  }
  .done .st {
    color: var(--ink);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .you .st {
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: none;
  }
  .failed .st {
    background: var(--bad);
    color: #fff;
    box-shadow: none;
  }
  .stopped .st,
  .skipped .st {
    background: transparent;
  }
  .agent .st {
    color: var(--ink);
    box-shadow: none;
    background:
      linear-gradient(var(--bg-page), var(--bg-page)) padding-box,
      conic-gradient(from var(--ang) in oklch, var(--g1), var(--g2), var(--g3), var(--g4), var(--g1)) border-box;
  }
  .ok,
  .dot {
    position: absolute;
    top: -2px;
    right: -2px;
    display: grid;
    place-items: center;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 2px var(--surface);
  }
  .dot {
    top: 1px;
    right: 1px;
    width: 12px;
    height: 12px;
    background: var(--bad);
  }
  .pts {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 4px;
  }
  .pts.one {
    grid-template-columns: 1fr;
  }
  b {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .here b,
  .done b {
    color: var(--ink);
  }
  small {
    min-height: 1.35em;
    font-size: var(--t-cap);
    white-space: nowrap;
  }
  .you small,
  .failed small {
    color: var(--bad);
    font-weight: 600;
  }
  .agent small {
    font-weight: 600;
    background: var(--grad);
    background-clip: text;
    color: transparent;
  }
  @media (prefers-reduced-motion: no-preference) {
    .agent .st {
      animation: ang 2.6s linear infinite;
    }
    li + li:is(.done, .live, .you)::before {
      animation: growx 0.45s var(--ease) both;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .ride {
      transition: none;
    }
  }
  @container sec (max-width: 620px) {
    .st {
      width: 36px;
      height: 36px;
    }
    .st > :global(svg) {
      width: 15px;
      height: 15px;
    }
    li + li::before {
      top: 17px;
      left: calc(-50% + 20px);
      right: calc(50% + 20px);
    }
    .ok {
      width: 14px;
      height: 14px;
    }
    b,
    small {
      display: none;
    }
    /* One label fits: that of the station it is at, centered on it. */
    .here b,
    .here small {
      display: flex;
      justify-content: center;
      width: 0;
      overflow: visible;
    }
    .pts {
      scale: 0.72;
    }
  }
</style>
