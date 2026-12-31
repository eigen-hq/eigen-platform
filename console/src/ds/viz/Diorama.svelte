<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  import type { Mark } from "../../lib/logos";
  /** What stands on top of a part: a logo, a sign or a few letters. */
  export type Top = { key: string; /** How large the part is, in pixels. */ size: number; mark?: Mark; icon?: IconName; text?: string; title?: string; /** A point at its corner: how it stands. */ dot?: string; /** Something else is looked at. */ dim?: boolean; /** The color of its sign on a light part. */ ink?: string };
</script>

<script lang="ts">
  // The frame of a solid picture (E-1770): the canvas and what lies on its
  // parts. Everything it shows stands in a list beside it too, for the
  // keyboard and for who listens; here the mouse has a shortcut.
  import { onMount, type Snippet } from "svelte";
  import { letters } from "../../lib/appcolor";
  import Icon from "@cell/ui/Icon.svelte";
  import type { Kind } from "../../pages/solids";
  import { solid } from "./solid";

  let { label, high, data, kind, tops, hot = $bindable(""), lift, firm, onpick, otherwise }: { /** What the picture says, in words. */ label: string; high: number; data: object; /** What builds it. */ kind: Kind; tops: Top[]; hot?: string; lift?: number; /** It does not turn to the pointer: something drawn by the page lies on it. */ firm?: boolean; onpick?: (key: string) => void; /** Where this browser cannot draw in 3D. */ otherwise?: Snippet } = $props();

  let cv = $state<HTMLCanvasElement>(), flat = $state(false), over = $state("");
  const at: Record<string, HTMLElement | undefined> = $state({});
  const now = $derived({ data, hot, lift, firm });
  let live: ReturnType<typeof solid> | undefined;
  $effect(() => (void now, live?.kick()));
  $effect(() => (void tops, live?.lay()));
  onMount(() => {
    try {
      live = solid(cv!, kind, () => now, (key, matrix, shown) => {
        const el = at[key];
        if (el) (el.style.transform = matrix), (el.style.opacity = String(shown));
      }, () => (flat = true));
    } catch {
      flat = true;
    }
    return () => live?.stop();
  });
  // The pointer is at a part itself, not at what is written on it (E-1910).
  function point(e?: PointerEvent) {
    const k = (e && live?.at(e)) || "";
    if (k !== over) hot = over = k;
  }
  const pick = (e: MouseEvent) => {
    const k = live?.at(e);
    if (k) onpick?.(k);
  };
  const initials = (s: string) => letters(s).split(/\s+/).map((w) => w[0] ?? "").join("").slice(0, 2).toUpperCase();
</script>

{#if !flat}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
  <div class="dio" class:go={onpick && over} role="img" aria-label={label} style:height="{high}px" onpointermove={point} onpointerdown={point} onpointerleave={() => point()} onclick={pick}>
    <div class="in">
    <canvas bind:this={cv}></canvas>
    {#each tops as t (t.key)}
      {@const s = Math.min(t.size, 64)}
      <span bind:this={at[t.key]} class="top" class:dim={t.dim} style:color={t.ink} style:width="{t.size}px" style:height="{t.size}px" style:margin="{-t.size / 2}px 0 0 {-t.size / 2}px" style:--s="{s}px">
        {#if s < 13}<!-- too narrow to write on -->
        {:else if t.icon}<Icon name={t.icon} size={Math.round(s * 0.5)} />
        {:else if t.text}<b data-i={t.text}></b>
        {:else if t.mark && "url" in t.mark}<img src={t.mark.url} alt="" draggable="false" />
        {:else if t.mark && "path" in t.mark}<svg viewBox="0 0 24 24"><path d={t.mark.path} /></svg>
        {:else if t.title}<b data-i={initials(t.title)}></b>{/if}
        {#if t.dot}<i style:background={t.dot}></i>{/if}
      </span>
    {/each}
    </div>
  </div>
{:else}{@render otherwise?.()}{/if}

<style>
  .dio {
    position: relative;
  }
  /* Its light may fall a little over the edge, and fades out there. */
  .in {
    position: absolute;
    inset: 0 -20px;
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    /* Until it is drawn for a new size, the last one keeps its shape. */
    object-fit: contain;
    mask-image: linear-gradient(90deg, transparent, #000 36px, #000 calc(100% - 36px), transparent);
    pointer-events: none;
  }
  .top {
    position: absolute;
    left: 0;
    top: 0;
    display: grid;
    place-items: center;
    opacity: 0;
    color: var(--white);
    border-radius: 50%;
    backface-visibility: hidden;
    pointer-events: none;
  }
  .go {
    cursor: pointer;
  }
  .top > * {
    transition: opacity var(--d2) var(--ease);
  }
  .dim > * {
    opacity: 0.28;
  }
  .top > i {
    position: absolute;
    right: -4%;
    top: -4%;
    width: calc(var(--s) * 0.26);
    height: calc(var(--s) * 0.26);
    border-radius: 50%;
    box-shadow: 0 0 0 2px var(--surface);
  }
  .top > svg {
    width: calc(var(--s) * 0.5);
    height: calc(var(--s) * 0.5);
    fill: currentColor;
  }
  .top > img {
    width: calc(var(--s) * 0.58);
    height: calc(var(--s) * 0.58);
    object-fit: contain;
  }
  .top > b {
    font-size: calc(var(--s) * 0.34);
    font-weight: 700;
    line-height: 1;
  }
</style>
