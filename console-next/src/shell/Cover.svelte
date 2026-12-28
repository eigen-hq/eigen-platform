<script lang="ts">
  // The picture over the head of the page one is on, as Eigen Office draws it: from
  // the page's top to under its tabs. At its foot it does not fade to white but
  // turns light by its own colours: it gives way early to a blurred, brighter copy
  // of itself, which then runs into the page's ground. It stands beside the pages,
  // not in them, so it stays as it is from one tab to the next.
  import { onMount } from "svelte";
  import { fade } from "svelte/transition";
  import { coverFile, coverOf, coversAhead, type Cover } from "./covers.svelte";
  import { placeOf } from "./places";
  import { router } from "./router.svelte";
  import { time } from "./slide";

  const place = $derived(placeOf(router.path));
  /** Its files, in the light and in the dark; of theirs there is one. */
  const urls = (c: Cover) => ("name" in c ? [coverFile(c.name, "light"), coverFile(c.name, "dark")] : [c.url]);
  const next = $derived.by(() => {
    const cover = place && coverOf(place.href);
    return { urls: cover ? urls(cover) : [], ink: cover && "ink" in cover ? cover.ink : undefined };
  });

  // The last one stands until the next can be drawn, then they cross.
  let shown = $state.raw<{ urls: string[]; ink?: "light" | "dark" }>({ urls: [] });
  $effect(() => {
    const want = next;
    let wanted = true;
    const at = document.documentElement.classList.contains("dark") ? want.urls.length - 1 : 0;
    const image = new Image();
    image.src = want.urls[at] ?? "";
    const show = () => wanted && (shown = want);
    if (want.urls.length) void image.decode().then(show, show);
    else show();
    return () => (wanted = false);
  });
  onMount(coversAhead);
</script>

<div class={["cover", place?.column && "beside"]} aria-hidden="true">
  {#key shown.urls.join()}
    <div class="layer" data-ink={shown.ink} transition:fade={{ duration: time() }}>
      {#each shown.urls as url, i (url)}
        <div class={["layer", shown.urls.length > 1 && ["ours", i ? "opacity-0 dark:opacity-100" : "dark:opacity-0"]]}>
          <img src={url} alt="" draggable="false" class="glow" />
          <img src={url} alt="" draggable="false" class="picture" />
        </div>
      {/each}
    </div>
  {/key}
</div>

<style>
  /* From the path's row to under the tabs: four rows and a half of the page's grid (parts/Page.svelte). */
  .cover {
    position: absolute;
    inset: 0 0 auto;
    height: 9.25rem;
    overflow: hidden;
    pointer-events: none;
    user-select: none;
  }
  @media (pointer: coarse) {
    .cover {
      height: 10rem;
    }
  }
  @media (width >= 48rem) {
    .cover {
      inset: 0.5rem 0.5rem auto;
      height: 8.75rem;
      border-radius: var(--radius-lg) var(--radius-lg) 0 0;
    }
    @media (pointer: coarse) {
      .cover {
        height: 9.5rem;
      }
    }
  }
  /* Right of the column with the list. */
  @media (width >= 64rem) {
    .beside {
      left: 17.5rem;
    }
  }
  .layer {
    position: absolute;
    inset: 0;
  }
  .ours {
    transition: opacity var(--motion-ms) cubic-bezier(0.4, 0, 0.2, 1);
  }
  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
    mask-repeat: no-repeat;
  }
  /* Ours have what they are about in the upper half. */
  .ours img {
    object-position: 50% 25%;
  }
  .picture {
    mask-image: linear-gradient(to bottom, #000 20%, rgb(0 0 0 / 0.9) 30%, rgb(0 0 0 / 0.7) 40%, rgb(0 0 0 / 0.45) 50%, rgb(0 0 0 / 0.22) 60%, rgb(0 0 0 / 0.07) 70%, transparent 80%);
  }
  .glow {
    scale: 1.1;
    filter: blur(40px) brightness(1.25) saturate(1.5);
    mask-image: linear-gradient(to bottom, #000 45%, rgb(0 0 0 / 0.9) 54%, rgb(0 0 0 / 0.7) 64%, rgb(0 0 0 / 0.45) 73%, rgb(0 0 0 / 0.22) 82%, rgb(0 0 0 / 0.07) 91%, transparent 100%);
  }
  /* One of their own that the title cannot be read on, a dark one by light or a bright one in the
     dark: it has run out where the title begins. */
  :global(:root:not(.dark)) [data-ink="light"] img,
  :global(:root.dark) [data-ink="dark"] img {
    mask-image: linear-gradient(to bottom, #000 22%, rgb(0 0 0 / 0.9) 27%, rgb(0 0 0 / 0.7) 32%, rgb(0 0 0 / 0.45) 37%, rgb(0 0 0 / 0.22) 42%, rgb(0 0 0 / 0.07) 47%, transparent 52%);
  }
  :global(.dark) .glow {
    filter: blur(40px) brightness(0.75) saturate(1.5);
  }
</style>
