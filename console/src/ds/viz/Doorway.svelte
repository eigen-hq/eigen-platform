<script lang="ts">
  // A door in the cell's wall (E-1790): its leaf fills the frame with the
  // sign of who comes in by it. Only one nobody signs in at stands open.
  // --door is its width; the row it stands in throws the light.
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";

  let { icon, open = false, shut = false }: { icon: IconName; open?: boolean; shut?: boolean } = $props();
</script>

<span class="door" class:open class:shut aria-hidden="true"><i class="leaf">{#if !open}<Icon name={icon} size={16} />{/if}</i></span>

<style>
  .door {
    position: relative;
    display: block;
    flex: none;
    width: var(--door, 46px);
    height: 72px;
    padding: 3px 3px 0;
    border-radius: 23px 23px 4px 4px;
    background: linear-gradient(180deg, color-mix(in oklch, var(--g1) 80%, var(--ink)), var(--g2));
    box-shadow: 0 0 0 5px var(--card, var(--bg-page)), 0 10px 18px -8px rgb(0 0 0 / 0.5);
    overflow: clip;
    perspective: 190px;
    transition: translate var(--d1) var(--ease);
  }
  .leaf {
    display: grid;
    place-items: center;
    height: 100%;
    border-radius: 20px 20px 2px 2px;
    background: linear-gradient(100deg, color-mix(in oklch, var(--g2) 26%, #0b0c0f), color-mix(in oklch, var(--g1) 12%, #0b0c0f));
    box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.16), inset -1px 0 0 rgb(255 255 255 / 0.05);
    color: #fff;
    transform-origin: 0 50%;
    transition: transform var(--d3, 0.4s) var(--ease);
  }
  :global(:is(button, .go):is(:hover, :focus-visible)):not(:disabled) .door {
    translate: 0 -2px;
  }
  .shut {
    background: var(--hl);
    box-shadow: 0 0 0 5px var(--card, var(--bg-page));
  }
  .shut .leaf {
    background: var(--bg-page);
    box-shadow: none;
    color: var(--mute);
  }
  .open {
    background: linear-gradient(180deg, color-mix(in oklch, var(--warn) 55%, white), var(--warn));
    box-shadow: 0 0 0 5px var(--card, var(--bg-page)), 0 0 34px color-mix(in oklch, var(--warn) 55%, transparent);
  }
  .open .leaf {
    background: linear-gradient(90deg, color-mix(in oklch, var(--warn) 45%, #1a0f00), color-mix(in oklch, var(--warn) 22%, #1a0f00));
    transform: rotateY(-58deg);
  }
  :global(button:hover) .open .leaf {
    transform: rotateY(-70deg);
  }
</style>
