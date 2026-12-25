<script lang="ts">
  // The one shape of a message that needs an answer (E-730): the agent says
  // it, and a line leads from its face to the way out. The line is broken
  // where the trouble is; it closes when you point at the way out, and light
  // runs along it while something is under way. Failure and NoRoom fill it.
  import type { Snippet } from "svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Mood } from "@cell/ui/mascot";

  let {
    title,
    mood,
    broke = false,
    busy = false,
    mended = false,
    role = "status",
    says,
    way,
  }: {
    title: string;
    mood: Mood;
    /** Something of theirs does not work. */
    broke?: boolean;
    /** The way out is under way. */
    busy?: boolean;
    /** Somebody is at it with them. */
    mended?: boolean;
    role?: "status" | "alert";
    /** Why, in one or two paragraphs. */
    says?: Snippet;
    /** The way out: paragraphs, and the buttons in one .acts. */
    way?: Snippet;
  } = $props();
</script>

<div class="msg" class:broke class:busy class:mended {role}>
  <span class="face"><Mascot {mood} size={28} /></span>
  <div class="txt">
    <strong>{title}</strong>
    {@render says?.()}
  </div>
  {#if way}
    <i class="line" aria-hidden="true"></i>
    <div class="way">{@render way()}</div>
  {/if}
</div>

<style>
  @property --gap {
    syntax: "<length>";
    inherits: false;
    initial-value: 0px;
  }
  .msg {
    --tone: var(--g2, var(--accent));
    container: msg / inline-size;
    position: relative;
    isolation: isolate;
    overflow: hidden;
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr);
    gap: var(--s3) var(--s3);
    margin: var(--s3) 0;
    padding: var(--s4) var(--s5) var(--s4) var(--s4);
    border-radius: var(--r-lg);
    background: color-mix(in oklab, var(--ink) 5%, var(--surface));
    color: var(--ink);
    text-align: left;
    min-width: 0;
    /* A size container has no width of its own: beside others it takes the room. */
    justify-self: stretch;
    animation: in var(--d3) var(--ease);
  }
  .broke {
    --tone: var(--g4, var(--bad));
  }
  /* The mood as light behind the face, never as a box. */
  .msg::before {
    content: "";
    position: absolute;
    z-index: -1;
    left: -70px;
    top: -90px;
    width: 280px;
    height: 240px;
    background: radial-gradient(closest-side, color-mix(in oklch, var(--tone) 26%, transparent), transparent);
    transition: opacity var(--d3) var(--ease);
  }
  .face {
    grid-area: 1 / 1;
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    background: color-mix(in oklab, var(--tone) 16%, var(--bg-page));
  }
  .txt {
    grid-area: 1 / 2;
    align-self: center;
    display: grid;
    gap: var(--s1);
    min-width: 0;
  }
  strong {
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.35;
    letter-spacing: var(--tr-s);
    text-wrap: balance;
    overflow-wrap: anywhere;
  }
  :where(.txt) > :global(p),
  :where(.way) > :global(p) {
    margin: 0;
    max-width: 62ch;
    font-size: var(--t-body);
    line-height: 1.5;
    color: var(--t2);
    text-wrap: pretty;
    overflow-wrap: anywhere;
  }
  /* From the face to the way out: broken where the trouble is, whole once you act. */
  .line {
    --gap: 7px;
    grid-column: 1;
    grid-row: 1;
    align-self: stretch;
    margin: 46px 0 -27px 19px;
    width: 27px;
    min-height: 0;
    transition: --gap var(--d3) var(--ease);
    position: relative;
    overflow: hidden;
    -webkit-mask: linear-gradient(#000 0 4px, transparent 4px calc(4px + var(--gap)), #000 calc(4px + var(--gap)));
    mask: linear-gradient(#000 0 4px, transparent 4px calc(4px + var(--gap)), #000 calc(4px + var(--gap)));
  }
  .line::before {
    content: "";
    position: absolute;
    inset: -20px -20px 0 0;
    border: 2px solid color-mix(in oklab, var(--ink) 32%, transparent);
    border-radius: 14px;
    transition: border-color var(--d3) var(--ease);
  }
  .msg:has(:global(.acts .p:hover), :global(.acts .p:focus-visible)) .line,
  .busy .line,
  .mended .line {
    --gap: 0px;
  }
  .msg:has(:global(.acts .p:hover), :global(.acts .p:focus-visible)) .line::before,
  .mended .line::before {
    border-color: var(--g2, var(--accent));
  }
  .busy .line::after {
    content: "";
    position: absolute;
    left: 0;
    width: 100%;
    height: 14px;
    background: linear-gradient(transparent, var(--g1, var(--accent)), var(--g2, var(--accent)));
    animation: run 1.1s linear infinite;
    clip-path: inset(0 calc(100% - 2px) 0 0);
  }
  .way {
    grid-column: 2;
    display: grid;
    justify-items: start;
    gap: var(--s2);
    min-width: 0;
  }
  .way > :global(.acts) {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2);
    margin-top: 2px;
  }
  .way > :global(.acts .b) {
    height: var(--h-b);
    font-size: var(--t-sm);
    white-space: normal;
  }
  @keyframes in {
    from {
      opacity: 0;
      transform: translateY(6px);
    }
  }
  @keyframes run {
    from {
      top: -14px;
    }
    to {
      top: 100%;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .msg,
    .busy .line::after {
      animation: none;
    }
  }
</style>
