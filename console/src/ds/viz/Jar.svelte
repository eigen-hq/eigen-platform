<script lang="ts">
  // Something that was stopped, as a small creature in a jar (E-577): the same
  // find always looks the same. With the lid on it sleeps and reaches nothing;
  // without the lid it still runs, so it is awake.
  let { seed, lid = true, tone = "", size = 84 }: { seed: string; lid?: boolean; tone?: "" | "need" | "agent"; size?: number } = $props();

  const X = 50, R = 21;
  const hash = $derived([...seed].reduce((n, c) => (n * 31 + c.charCodeAt(0)) >>> 0, 7));
  const y = $derived(lid ? 81 : 70);
  const body = $derived.by(() => {
    const spikes = 6 + (hash % 5), inner = 0.62 + ((hash >>> 4) % 4) * 0.06, turn = ((hash >>> 8) % 60) * (Math.PI / 180);
    return `M${Array.from({ length: spikes * 2 }, (_, i) => {
      const r = i % 2 ? R * inner : R, a = turn + (i * Math.PI) / spikes;
      return `${(X + r * Math.cos(a)).toFixed(1)} ${(y + r * Math.sin(a)).toFixed(1)}`;
    }).join("L")}Z`;
  });
</script>

<svg class="jar {tone}" class:off={!lid} viewBox="0 0 100 116" width={size} height={size * 1.16} aria-hidden="true">
  <path class="glass" d="M22 22V26C22 33 11 34 11 45V99A12 12 0 0 0 23 111H77A12 12 0 0 0 89 99V45C89 34 78 33 78 26V22" />
  <g class="who">
    <path class="body" d={body} />
    {#if lid}<path class="eye" d="M{X - 10} {y}q3.5 4 7 0M{X + 3} {y}q3.5 4 7 0" />
    {:else}<path class="eye open" d="M{X - 6} {y - 3}v6M{X + 6} {y - 3}v6" />{/if}
  </g>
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
    stroke: var(--mute);
    stroke-width: 2.5;
    fill: color-mix(in oklch, var(--ink) 5%, transparent);
  }
  .need .glass {
    stroke: var(--bad);
  }
  .agent .glass {
    stroke: var(--warn);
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
    .off .who {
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
