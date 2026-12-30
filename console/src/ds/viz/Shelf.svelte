<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  import type { IconName } from "@cell/ui/icons";
  /** One thing that was stopped. Without the lid it still runs. */
  export type Held = { id: string; kind: string; label: string; sub: string; href: string; lid: boolean; tone: "" | "need" | "agent"; mark?: Mark; /** The app it was in, for its tile; a file or mail has its sign instead. */ app?: string; icon: IconName };
</script>

<script lang="ts">
  // What was stopped, as jars on a shelf (E-577): each opens its story. An
  // empty shelf is the good news, so the agent sits on it.
  import AppIcon from "../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Jar from "./Jar.svelte";

  let { items, lit = "", empty, glad = true }: { items: Held[]; /** The kind that is looked at; the others step back. */ lit?: string; empty: string; /** Nothing else is wrong either. */ glad?: boolean } = $props();
</script>

{#if items.length}
  <ul class="shelf" aria-label="What was stopped">
    {#each items as x, i (x.id)}
      <li class:dim={lit && lit !== x.kind} style:--j={i}>
        <a href={x.href} title={x.label}>
          <span class="jar">
            <Jar seed={x.id} lid={x.lid} tone={x.tone} />
            <span class="by">{#if x.mark || x.app}<AppIcon title={x.app ?? x.label} mark={x.mark} size={26} />{:else}<i><Icon name={x.icon} size={14} /></i>{/if}</span>
          </span>
          <b>{x.label}</b>
          <small class={x.tone}>{x.sub}</small>
        </a>
      </li>
    {/each}
  </ul>
{:else}
  <div class="none"><span class="sit"><Mascot mood={glad ? "happy" : "neutral"} hover="wink" size={64} /></span><p>{empty}</p></div>
{/if}

<style>
  .shelf {
    --up: 122px;
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(5.75rem, 1fr));
    grid-auto-rows: 216px;
    /* The board under every row of jars. */
    background: repeating-linear-gradient(to bottom, transparent 0 var(--up), var(--hl) var(--up) calc(var(--up) + 3px), transparent calc(var(--up) + 3px) 216px);
  }
  li {
    min-width: 0;
    transition: opacity var(--d2) var(--ease);
  }
  .dim {
    opacity: 0.28;
  }
  a {
    display: grid;
    grid-template-rows: var(--up) auto auto;
    justify-items: center;
    align-content: start;
    padding: 0 4px;
    color: inherit;
    text-align: center;
    text-decoration: none;
    border-radius: var(--r-md);
  }
  .jar {
    position: relative;
    align-self: end;
    transform-origin: 50% 100%;
    transition: transform var(--d2) var(--ease);
  }
  a:hover .jar,
  a:focus-visible .jar {
    transform: translateY(-4px) rotate(-3deg);
  }
  .by {
    position: absolute;
    right: -12px;
    bottom: 4px;
  }
  .by i {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--ink);
    box-shadow: 0 0 0 1px var(--hl);
  }
  b {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    margin-top: 14px;
    max-width: 100%;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.25;
    overflow-wrap: anywhere;
  }
  small {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    margin-top: 2px;
    line-height: 1.3;
    font-size: var(--t-cap);
    color: var(--mute);
    text-wrap: balance;
  }
  small.need {
    color: var(--bad);
  }
  small.agent {
    color: var(--warn-ink);
  }
  .none {
    display: grid;
    justify-items: center;
    gap: 14px;
  }
  .sit {
    display: grid;
    justify-items: center;
    width: 100%;
    border-bottom: 3px solid var(--hl);
  }
  .sit :global(.m) {
    margin-bottom: -6px;
  }
  .none p {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
    text-align: center;
  }
  @media (prefers-reduced-motion: no-preference) {
    li {
      animation: drop 0.6s calc(0.5s + var(--j) * 80ms) var(--ease) backwards;
    }
    @keyframes drop {
      from {
        opacity: 0;
        transform: translateY(-46px);
      }
      60% {
        transform: translateY(3px);
      }
    }
  }
  @media (max-width: 480px) {
    .shelf {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
