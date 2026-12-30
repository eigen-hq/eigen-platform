<script lang="ts">
  // Something that was stopped, as a small creature in a jar (E-577): the same
  // find always looks the same. With the lid on it sleeps and reaches nothing;
  // without the lid it still runs, so it is awake.
  import { critter } from "./critter";

  let { seed, lid = true, tone = "", size = 84, empty = false }: { seed: string; lid?: boolean; tone?: "" | "need" | "agent"; size?: number; /** Something else is put into it. */ empty?: boolean } = $props();

  const X = 50;
  const y = $derived(lid ? 81 : 70);
</script>

<svg class="jar {tone}" class:off={!lid} viewBox="0 0 100 116" width={size} height={size * 1.16} aria-hidden="true">
  <path class="glass" d="M22 22V26C22 33 11 34 11 45V99A12 12 0 0 0 23 111H77A12 12 0 0 0 89 99V45C89 34 78 33 78 26V22" />
  {#if !empty}<g class="who">
    <path class="body" d={critter(seed, X, y, 21)} />
    {#if lid}<path class="eye" d="M{X - 10} {y}q3.5 4 7 0M{X + 3} {y}q3.5 4 7 0" />
    {:else}<path class="eye open" d="M{X - 6} {y - 3}v6M{X + 6} {y - 3}v6" />{/if}
  </g>{/if}
  <path class="shine" d="M21 52V82" />
  <rect class="lid" x="18" y="8" width="64" height="13" rx="4" />
</svg>

<style>
  .jar {
    --who: var(--ink);
    display: block;
    flex: none;
    overflow: visible;
    fill: none;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .need {
    --who: var(--bad);
  }
  .agent {
    --who: var(--warn);
  }
  .glass {
    stroke: color-mix(in oklch, var(--who) 42%, transparent);
    stroke-width: 2;
    fill: color-mix(in oklch, var(--who) 8%, transparent);
  }
  :global(:root[data-lv]) .who {
    filter: drop-shadow(0 0 7px color-mix(in oklch, var(--who) 60%, transparent));
  }
  .shine {
    stroke: color-mix(in oklch, var(--ink) 22%, transparent);
    stroke-width: 3;
  }
  .lid {
    fill: var(--who);
    transform-box: fill-box;
    transform-origin: 100% 100%;
    transition: transform var(--d2) var(--ease);
  }
  .off .lid {
    fill: none;
    stroke: var(--who);
    stroke-width: 2.5;
    transform: translate(6px, -2px) rotate(32deg);
  }
  .body {
    fill: var(--who);
    stroke: var(--who);
    stroke-width: 5;
  }
  .eye {
    stroke: var(--bg-page);
    stroke-width: 2.6;
  }
  .eye.open {
    stroke-width: 5;
  }
  @media (prefers-reduced-motion: no-preference) {
    /* It moves only while it really still runs. */
    :global(:root[data-lv]) .off .who {
      animation: hopj 2.6s var(--ease) infinite;
    }
    @keyframes hopj {
      0%, 55%, 100% {
        transform: none;
      }
      70% {
        transform: translateY(-7px);
      }
      82% {
        transform: translateY(1px);
      }
    }
  }
</style>
