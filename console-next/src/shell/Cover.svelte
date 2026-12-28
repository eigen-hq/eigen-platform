<script lang="ts">
  // The picture over the head of the page one is on, as Eigen Office draws it: from
  // the page's top to under its tabs. It stands beside the pages, not in them, so it
  // stays as it is from one tab to the next.
  import { onMount } from "svelte";
  import { fade } from "svelte/transition";
  import { coverOf, coversAhead, coverUrls } from "./covers.svelte";
  import Picture from "./Picture.svelte";
  import { placeOf } from "./places";
  import { router } from "./router.svelte";
  import { time } from "./slide";

  const place = $derived(placeOf(router.path));
  const next = $derived.by(() => {
    const cover = place && coverOf(place.href);
    return { urls: cover ? coverUrls(cover) : [], ink: cover && "ink" in cover ? cover.ink : undefined };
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
    <div class="absolute inset-0" transition:fade={{ duration: time() }}><Picture {...shown} /></div>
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
</style>
