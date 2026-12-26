<script lang="ts">
  // A tile whose number is still on its way (E-584): its name stands, and a
  // light wanders in it, as the one under the pointer does.
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import { holds } from "@cell/ui/holds";
  let { title, icon, kind = "", index = 0, hold = "" }: { title: string; icon: IconName; kind?: "" | "apps" | "door"; index?: number; /** Under which name the tile noted its height (Tile). */ hold?: string } = $props();
</script>

<div class="tw {kind}" style:--i={index} {@attach hold ? holds(hold, false) : undefined} aria-busy="true" aria-label="{title}: reading"><span><Icon name={icon} />{title}</span></div>

<style>
  @property --wx {
    syntax: "<percentage>";
    inherits: false;
    initial-value: 10%;
  }
  @property --wy {
    syntax: "<percentage>";
    inherits: false;
    initial-value: 90%;
  }
  .tw {
    min-width: 0;
    padding: var(--s5);
    border-radius: var(--r-lg);
    background: radial-gradient(280px circle at var(--wx) var(--wy), color-mix(in oklch, var(--g2) 24%, transparent), transparent 72%), radial-gradient(220px circle at calc(100% - var(--wx)) calc(100% - var(--wy)), color-mix(in oklch, var(--g4) 18%, transparent), transparent 72%), var(--surface);
    animation: rise 0.5s calc(var(--i) * 35ms) var(--ease) both, wander 3.4s calc(var(--i) * -700ms) ease-in-out infinite alternate;
  }
  span {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 20px;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--t2);
  }
  .apps {
    grid-column: span 2;
    grid-row: span 2;
  }
  .door {
    grid-column: span 2;
  }
  @keyframes wander {
    35% {
      --wx: 72%;
      --wy: 78%;
    }
    70% {
      --wx: 88%;
      --wy: 20%;
    }
    to {
      --wx: 24%;
      --wy: 34%;
    }
  }
  @container sheet (max-width: 751px) {
    .door {
      grid-column: auto;
    }
  }
  @container sheet (max-width: 611px) {
    .apps {
      grid-column: auto;
      grid-row: auto;
    }
  }
</style>
