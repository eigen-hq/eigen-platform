<script lang="ts">
  // A computer as people know it (E-623): its screen shows the system it
  // runs, and the light of the screen says how it is. Lit when all is well,
  // warm when it needs something, dark when it has gone quiet; a computer
  // that cannot tell everything keeps a plain screen.
  import { mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "../Icon.svelte";

  let { state, os = "", size = 148 }: { state: "good" | "attention" | "unknown" | "quiet" | "waiting" | "off"; os?: string; size?: number } = $props();
  const logo = $derived(os ? mark([os.toLowerCase(), os.toLowerCase().split(/[^a-z]/)[0]!]) : undefined);
</script>

<span class="lap {state}" style:--w="{size}px" aria-hidden="true">
  <span class="scr">
    {#if state === "waiting"}<i class="cur"></i>
    {:else if logo}<AppIcon title={os} mark={logo} size={Math.round(size * 0.27)} />
    {:else if state !== "off"}<Icon name="desktop" size={Math.round(size * 0.22)} />{/if}
  </span>
  <span class="base"></span>
</span>

<style>
  .lap {
    display: grid;
    justify-items: center;
    width: 100%;
    max-width: var(--w);
    pointer-events: none;
  }
  .scr {
    position: relative;
    display: grid;
    place-items: center;
    width: 84%;
    aspect-ratio: 16 / 10;
    overflow: hidden;
    border: calc(var(--w) * 0.03) solid color-mix(in oklch, var(--ink) 78%, var(--surface));
    border-radius: calc(var(--w) * 0.06) calc(var(--w) * 0.06) 3px 3px;
    background: color-mix(in oklch, var(--ink) 8%, var(--surface));
    color: var(--mute);
  }
  .good .scr {
    background: radial-gradient(130% 120% at 50% 115%, color-mix(in oklch, var(--vz2) 78%, transparent), color-mix(in oklch, var(--vz4) 34%, transparent) 52%, transparent 88%), var(--surface);
  }
  .attention .scr {
    background: radial-gradient(130% 120% at 50% 115%, color-mix(in oklch, var(--warn) 80%, transparent), color-mix(in oklch, var(--warn) 26%, transparent) 55%, transparent 90%), var(--surface);
  }
  .quiet .scr,
  .off .scr {
    background: color-mix(in oklch, var(--ink) 30%, var(--surface));
  }
  .quiet .scr > :global(*) {
    opacity: 0.35;
  }
  .base {
    position: relative;
    width: 100%;
    height: calc(var(--w) * 0.05);
    border-radius: 2px 2px calc(var(--w) * 0.05) calc(var(--w) * 0.05);
    background: color-mix(in oklch, var(--ink) 34%, var(--surface));
  }
  .base::after {
    content: "";
    position: absolute;
    left: 42%;
    width: 16%;
    height: 40%;
    border-radius: 0 0 4px 4px;
    background: color-mix(in oklch, var(--ink) 52%, var(--surface));
  }
  .cur {
    width: calc(var(--w) * 0.05);
    height: calc(var(--w) * 0.11);
    background: var(--ink);
  }
  @media (prefers-reduced-motion: no-preference) {
    .cur {
      animation: cur 1.1s steps(1) infinite;
    }
  }
  @keyframes cur {
    50% {
      opacity: 0;
    }
  }
</style>
